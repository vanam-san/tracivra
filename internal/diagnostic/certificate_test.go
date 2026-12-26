package diagnostic

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// testAuthority issues certificates that only the returned pool trusts.
type testAuthority struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

func newAuthority(t *testing.T, now time.Time) testAuthority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test\nCA"}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: now.AddDate(-5, 0, 0), NotAfter: now.AddDate(5, 0, 0),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testAuthority{certificate, key}
}

func (a testAuthority) pool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(a.certificate)
	return pool
}

func (a testAuthority) issue(t *testing.T, host string, from, until time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), DNSNames: []string{host}, NotBefore: from, NotAfter: until,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.certificate, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// serveCertificate answers every dial in memory with a TLS server.
func serveCertificate(certificate tls.Certificate) func(context.Context, string, string) (net.Conn, error) {
	return func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			_ = tls.Server(server, &tls.Config{Certificates: []tls.Certificate{certificate}}).Handshake()
		}()
		return client, nil
	}
}

func statuses(checks []HealthCheck) map[string]string {
	result := map[string]string{}
	for _, check := range checks {
		result[check.Name] = check.Status
	}
	return result
}

func requireFixes(t *testing.T, checks []HealthCheck) {
	t.Helper()
	for _, check := range checks {
		problem := check.Status == CheckReview || check.Status == CheckFail
		if problem != (check.Fix != "") {
			t.Errorf("%s is %s with fix %q", check.Name, check.Status, check.Fix)
		}
	}
}

func TestCertificateChecks(t *testing.T) {
	now := time.Now()
	authority := newAuthority(t, now)
	day := 24 * time.Hour
	past := now.Add(-100 * day)
	tests := []struct {
		name                    string
		host                    string
		from, until             time.Time
		roots                   *x509.CertPool
		expiry, hostname, trust string
	}{
		{"valid", "example.test", past, now.Add(90 * day), authority.pool(), CheckPass, CheckPass, CheckPass},
		{"just over the limit", "example.test", past, now.Add(31 * day), authority.pool(), CheckPass, CheckPass, CheckPass},
		{"expiring", "example.test", past, now.Add(29 * day), authority.pool(), CheckReview, CheckPass, CheckPass},
		// An expired certificate from a trusted authority is reported once, not also as untrusted.
		{"expired", "example.test", past, now.Add(-day), authority.pool(), CheckFail, CheckPass, CheckPass},
		{"not yet valid", "example.test", now.Add(day), now.Add(90 * day), authority.pool(), CheckFail, CheckPass, CheckPass},
		{"wrong host", "other.test", past, now.Add(90 * day), authority.pool(), CheckPass, CheckFail, CheckPass},
		{"untrusted", "example.test", past, now.Add(90 * day), x509.NewCertPool(), CheckPass, CheckPass, CheckFail},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			probe := certificateProbe{dial: serveCertificate(authority.issue(t, test.host, test.from, test.until)), roots: test.roots}
			checks := probe.certificateChecks(t.Context(), "example.test", now)
			got := statuses(checks)
			if len(checks) != 3 || got["TLS expiry"] != test.expiry || got["TLS hostname"] != test.hostname || got["TLS trust"] != test.trust {
				t.Fatalf("%+v", checks)
			}
			requireFixes(t, checks)
			if strings.Contains(checks[2].Detail, "\n") {
				t.Error("the issuer name can add lines to the report")
			}
		})
	}
}

// resetConn accepts the first message, then fails as a reset socket does.
type resetConn struct{ net.Conn }

func (resetConn) Write(data []byte) (int, error) { return len(data), nil }
func (resetConn) Close() error                   { return nil }
func (resetConn) Read([]byte) (int, error) {
	return 0, &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")}
}

func TestCertificateUnavailable(t *testing.T) {
	refused := certificateProbe{dial: func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") }}
	if checks := refused.certificateChecks(t.Context(), "example.test", time.Now()); len(checks) != 1 || checks[0].Status != CheckUnavailable {
		t.Fatalf("refused: %+v", checks)
	}
	plain := certificateProbe{dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			_, _ = server.Read(make([]byte, 4096))
			_, _ = server.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		}()
		return client, nil
	}}
	checks := plain.certificateChecks(t.Context(), "example.test", time.Now())
	if len(checks) != 1 || checks[0].Status != CheckReview {
		t.Fatalf("not TLS: %+v", checks)
	}
	requireFixes(t, checks)

	reset := certificateProbe{dial: func(context.Context, string, string) (net.Conn, error) { return resetConn{}, nil }}
	if checks := reset.certificateChecks(t.Context(), "example.test", time.Now()); len(checks) != 1 || checks[0].Status != CheckUnavailable {
		t.Fatalf("reset: %+v", checks)
	}

	ctx, cancel := context.WithCancel(t.Context())
	silent := certificateProbe{dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		t.Cleanup(func() { _ = server.Close() })
		cancel()
		return client, nil
	}}
	if checks := silent.certificateChecks(ctx, "example.test", time.Now()); len(checks) != 1 || checks[0].Status != CheckUnavailable {
		t.Fatalf("cancelled: %+v", checks)
	}
}
