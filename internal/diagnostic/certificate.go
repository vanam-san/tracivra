package diagnostic

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	groupCertificate   = "Website certificate"
	certificateWarning = 30 * 24 * time.Hour
)

// certificateProbe opens one TLS connection. Nil roots means the system's trusted authorities.
type certificateProbe struct {
	dial  func(ctx context.Context, network, address string) (net.Conn, error)
	roots *x509.CertPool
}

// certificateChecks reads the certificate served for host on port 443. It
// stops after the TLS handshake and requests no page.
func (p certificateProbe) certificateChecks(ctx context.Context, host string, now time.Time) []HealthCheck {
	add := checksIn(groupCertificate)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := p.dial(ctx, "tcp", net.JoinHostPort(host, "443"))
	if err != nil {
		return []HealthCheck{add("TLS", CheckUnavailable, fmt.Sprintf("Could not connect to %s on port 443: %v", host, err))}
	}
	defer raw.Close()
	// Verification runs below, so that an expired or untrusted certificate can still be described.
	conn := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true})
	if err := conn.HandshakeContext(ctx); err != nil {
		if status := networkStatus(err); status != "network error" {
			return []HealthCheck{add("TLS", CheckUnavailable, fmt.Sprintf("The TLS handshake with %s did not finish: %s", host, status))}
		}
		// A dropped connection says nothing about the certificate. TLS alerts use other Op values.
		var dropped *net.OpError
		if errors.As(err, &dropped) && (dropped.Op == "read" || dropped.Op == "write") {
			return []HealthCheck{add("TLS", CheckUnavailable, fmt.Sprintf("The connection to %s was dropped during the TLS handshake: %v", host, dropped.Err))}
		}
		return []HealthCheck{add("TLS", CheckReview, fmt.Sprintf("Port 443 on %s is open, but the TLS handshake failed: %v", host, err),
			"Check that the web server on port 443 serves HTTPS for this name and supports TLS 1.2 or later.")}
	}
	chain := conn.ConnectionState().PeerCertificates
	leaf := chain[0]
	return []HealthCheck{
		expiryCheck(leaf, host, now),
		hostnameCheck(leaf, host),
		p.trustCheck(chain, now),
	}
}

func expiryCheck(leaf *x509.Certificate, host string, now time.Time) HealthCheck {
	add := checksIn(groupCertificate)
	const name = "TLS expiry"
	date := leaf.NotAfter.UTC().Format(time.DateOnly)
	left := leaf.NotAfter.Sub(now)
	switch {
	case now.Before(leaf.NotBefore):
		return add(name, CheckFail, fmt.Sprintf("The certificate for %s is not valid until %s", host, leaf.NotBefore.UTC().Format(time.DateOnly)),
			"Check the clock on this computer. If it is right, install a certificate that is already valid.")
	case left < 0:
		return add(name, CheckFail, fmt.Sprintf("The certificate for %s expired on %s", host, date),
			"Renew the certificate, install it, and reload the web server.")
	case left < certificateWarning:
		return add(name, CheckReview, fmt.Sprintf("The certificate for %s expires on %s, in %s", host, date, days(left)),
			"Check that automatic renewal is working, or renew the certificate before this date.")
	}
	return add(name, CheckPass, fmt.Sprintf("The certificate for %s is valid until %s, for another %s", host, date, days(left)))
}

func hostnameCheck(leaf *x509.Certificate, host string) HealthCheck {
	add := checksIn(groupCertificate)
	if leaf.VerifyHostname(host) != nil {
		return add("TLS hostname", CheckFail, "The certificate does not cover "+host,
			fmt.Sprintf("Issue a certificate that lists %s, and check that the web server selects it for this name.", host))
	}
	return add("TLS hostname", CheckPass, "The certificate covers "+host)
}

func (p certificateProbe) trustCheck(chain []*x509.Certificate, now time.Time) HealthCheck {
	add := checksIn(groupCertificate)
	const name = "TLS trust"
	leaf := chain[0]
	// Expiry has its own check, so judge trust at a time when the certificate was valid.
	if now.After(leaf.NotAfter) {
		now = leaf.NotAfter
	} else if now.Before(leaf.NotBefore) {
		now = leaf.NotBefore
	}
	options := x509.VerifyOptions{Roots: p.roots, Intermediates: x509.NewCertPool(), CurrentTime: now}
	for _, certificate := range chain[1:] {
		options.Intermediates.AddCert(certificate)
	}
	issuer := strings.Join(strings.Fields(leaf.Issuer.CommonName), " ")
	if issuer == "" {
		issuer = strings.Join(strings.Fields(strings.Join(leaf.Issuer.Organization, ", ")), " ")
	}
	if issuer == "" {
		issuer = "an unnamed authority"
	}
	if _, err := leaf.Verify(options); err != nil {
		var noRoots x509.SystemRootsError
		if errors.As(err, &noRoots) {
			return add(name, CheckUnavailable, "This computer's trusted certificate authorities could not be read")
		}
		return add(name, CheckFail, fmt.Sprintf("This computer does not trust the certificate, issued by %s", issuer),
			"Install a certificate from a public certificate authority, and configure the server to send its full chain, including intermediate certificates.")
	}
	return add(name, CheckPass, "Trusted by this computer, issued by "+issuer)
}
