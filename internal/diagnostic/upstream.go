package diagnostic

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/miekg/dns"

	"tracivra/internal/target"
)

// Transports lists the values accepted for public and custom resolvers.
var Transports = []string{"udp", "tcp", "dot", "doh"}

type upstream struct {
	network, endpoint, serverName string
	client                        *http.Client
}

// newUpstream turns a provider name, IP endpoint, host, or HTTPS URL into a
// resolver connection. It never contacts the network.
func newUpstream(resolver, transport string) (*upstream, error) {
	entry, known := providers[resolver]
	switch transport {
	case "udp", "tcp":
		if known {
			return &upstream{network: transport, endpoint: net.JoinHostPort(entry.address, "53")}, nil
		}
		endpoint, err := ipEndpoint(resolver, "53")
		if err != nil {
			return nil, err
		}
		return &upstream{network: transport, endpoint: endpoint}, nil
	case "dot":
		if known {
			return &upstream{network: "tcp-tls", endpoint: net.JoinHostPort(entry.address, "853"), serverName: entry.host}, nil
		}
		host, port := resolver, "853"
		if h, p, err := net.SplitHostPort(resolver); err == nil {
			host, port = h, p
		}
		parsed, err := target.Parse(host)
		if err != nil {
			return nil, fmt.Errorf("enter a DNS over TLS host or IP address")
		}
		if parsed.IP.IsValid() {
			host = parsed.IP.String()
		} else {
			host = parsed.Name
		}
		return &upstream{network: "tcp-tls", endpoint: net.JoinHostPort(host, port), serverName: host}, nil
	case "doh":
		if known {
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			transport := &http.Transport{
				ForceAttemptHTTP2: true,
				// Connect to the published address so the lookup does not depend on another resolver.
				DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return dialer.DialContext(ctx, network, net.JoinHostPort(entry.address, "443"))
				},
			}
			return &upstream{network: "https", endpoint: "https://" + entry.host + "/dns-query", client: dohClient(transport)}, nil
		}
		address, err := url.Parse(resolver)
		if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil {
			return nil, fmt.Errorf("enter an https:// address for DNS over HTTPS")
		}
		return &upstream{network: "https", endpoint: address.String(), client: dohClient(&http.Transport{ForceAttemptHTTP2: true})}, nil
	}
	return nil, fmt.Errorf("transport must be udp, tcp, dot, or doh")
}

func dohClient(transport http.RoundTripper) *http.Client {
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func ipEndpoint(resolver, port string) (string, error) {
	if ip, err := netip.ParseAddr(resolver); err == nil {
		return net.JoinHostPort(ip.String(), port), nil
	}
	if address, err := netip.ParseAddrPort(resolver); err == nil && address.Port() != 0 {
		return address.String(), nil
	}
	return "", fmt.Errorf("select system, google, cloudflare, quad9, or an IP endpoint")
}

// ValidateResolver reports whether a resolver and transport can be used together.
func ValidateResolver(resolver, transport string) error {
	if resolver == "system" {
		return nil
	}
	_, err := newUpstream(resolver, transport)
	return err
}

func (u *upstream) exchange(ctx context.Context, request *dns.Msg) (*dns.Msg, error) {
	if u.client != nil {
		return u.exchangeHTTPS(ctx, request)
	}
	timeout := defaultDNSTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = time.Until(deadline)
	}
	client := &dns.Client{Net: u.network, Timeout: timeout}
	if u.serverName != "" {
		client.TLSConfig = &tls.Config{ServerName: u.serverName, MinVersion: tls.VersionTLS12}
	}
	reply, _, err := client.ExchangeContext(ctx, request, u.endpoint)
	return reply, err
}

func (u *upstream) exchangeHTTPS(ctx context.Context, request *dns.Msg) (*dns.Msg, error) {
	defer u.client.CloseIdleConnections()
	// RFC 8484 recommends an ID of zero so identical questions can be cached.
	message := request.Copy()
	message.Id = 0
	packed, err := message.Pack()
	if err != nil {
		return nil, err
	}
	post, err := http.NewRequestWithContext(ctx, http.MethodPost, u.endpoint, bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	post.Header.Set("Content-Type", "application/dns-message")
	post.Header.Set("Accept", "application/dns-message")
	response, err := u.client.Do(post)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("resolver returned HTTP %d", response.StatusCode)
	}
	if kind, _, err := mime.ParseMediaType(response.Header.Get("Content-Type")); err != nil || !strings.EqualFold(kind, "application/dns-message") {
		return nil, fmt.Errorf("resolver returned an unexpected content type")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, dns.MaxMsgSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > dns.MaxMsgSize {
		return nil, fmt.Errorf("resolver response exceeds the DNS size limit")
	}
	reply := new(dns.Msg)
	return reply, reply.Unpack(body)
}
