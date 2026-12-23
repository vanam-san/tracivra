package diagnostic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"tracivra/internal/target"
)

const maxRegistrationBytes = 2 << 20

type RegistrationResult struct {
	Protocol string               `json:"protocol"`
	Source   string               `json:"source"`
	Elapsed  string               `json:"elapsed"`
	Notice   string               `json:"notice,omitempty"`
	RDAP     json.RawMessage      `json:"rdap,omitempty"`
	WHOIS    string               `json:"whois,omitempty"`
	Details  *RegistrationDetails `json:"details,omitempty"`
}

func (r RegistrationResult) String() string {
	body := r.WHOIS
	if len(r.RDAP) != 0 {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(r.RDAP, &fields)
		var lines []string
		for _, field := range []string{"ldhName", "unicodeName", "name", "handle", "type", "startAddress", "endAddress", "country", "status", "events", "nameservers", "entities", "redacted", "remarks", "notices"} {
			if value := fields[field]; len(value) != 0 {
				var readable bytes.Buffer
				if json.Indent(&readable, value, "  ", "  ") == nil {
					lines = append(lines, field+": "+readable.String())
				}
			}
		}
		body = strings.Join(lines, "\n")
		if body == "" {
			body = "No recognized registration fields returned. Use --raw to inspect the response."
		}
	}
	return fmt.Sprintf("%s via %s (%s)\n%s\n%s", r.Protocol, r.Source, r.Elapsed, r.Notice, body)
}

func Registration(ctx context.Context, t target.Target, whoisOnly bool) (result RegistrationResult, err error) {
	started := time.Now()
	defer func() { result.Elapsed = time.Since(started).Round(time.Millisecond).String() }()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if !whoisOnly {
		result, err = rdap(ctx, t)
		var failure httpStatusError
		if err == nil || (errors.As(err, &failure) && (failure == http.StatusNotFound || failure == http.StatusTooManyRequests)) || ctx.Err() != nil {
			return
		}
	}
	if err != nil {
		result.Notice = "RDAP unavailable: " + err.Error()
	}
	result.Protocol = "WHOIS"
	result.Source, result.WHOIS, err = whois(ctx, t)
	if err == nil {
		result.Details = parseWhois(result.WHOIS)
	}
	return
}

type httpStatusError int

func (e httpStatusError) Error() string {
	return fmt.Sprintf("registration service returned HTTP %d %s", e, http.StatusText(int(e)))
}

func newRegistrationClient() *http.Client {
	return &http.Client{
		Timeout:   6 * time.Second,
		Transport: &http.Transport{DialContext: dialPublic},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 || req.URL.Scheme != "https" || req.URL.User != nil || (req.URL.Port() != "" && req.URL.Port() != "443") {
				return fmt.Errorf("invalid registration redirect")
			}
			return nil
		},
	}
}

func rdap(ctx context.Context, t target.Target) (RegistrationResult, error) {
	client := newRegistrationClient()
	defer client.CloseIdleConnections()
	kind, registry, key := "domain", "dns", t.Name
	if t.IP.IsValid() {
		kind, registry, key = "ip", "ipv6", t.IP.Unmap().WithZone("").String()
		if t.IP.Unmap().Is4() {
			registry = "ipv4"
		}
	} else if !strings.Contains(key, ".") {
		return RegistrationResult{}, fmt.Errorf("registration lookup requires a domain or IP address")
	}
	raw, _, err := fetchRegistration(ctx, client, "https://data.iana.org/rdap/"+registry+".json")
	if err != nil {
		return RegistrationResult{}, fmt.Errorf("IANA bootstrap: %v", err)
	}
	var bootstrap struct{ Services [][][]string }
	if err := json.Unmarshal(raw, &bootstrap); err != nil {
		return RegistrationResult{}, fmt.Errorf("invalid IANA bootstrap: %w", err)
	}
	base := bootstrapEndpoint(bootstrap.Services, t)
	if base == "" {
		return RegistrationResult{}, fmt.Errorf("no HTTPS RDAP service found for this target")
	}
	endpoint := strings.TrimRight(base, "/") + "/" + kind + "/" + url.PathEscape(key)
	raw, source, err := fetchRegistration(ctx, client, endpoint)
	if err != nil {
		return RegistrationResult{}, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil || len(object["objectClassName"]) == 0 {
		return RegistrationResult{}, fmt.Errorf("invalid RDAP response")
	}
	return RegistrationResult{Protocol: "RDAP", Source: source, RDAP: raw, Details: parseRDAP(raw)}, nil
}

func bootstrapEndpoint(services [][][]string, t target.Target) string {
	best, endpoint := -1, ""
	for _, service := range services {
		if len(service) != 2 {
			continue
		}
		for _, entry := range service[0] {
			score := -1
			if t.IP.IsValid() {
				if prefix, err := netip.ParsePrefix(entry); err == nil && prefix.Contains(t.IP.Unmap().WithZone("")) {
					score = prefix.Bits()
				}
			} else if t.Name == entry || strings.HasSuffix(t.Name, "."+entry) {
				score = len(entry)
			}
			if score > best {
				for _, candidate := range service[1] {
					u, err := url.Parse(candidate)
					if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Port() == "" || u.Port() == "443") {
						best, endpoint = score, candidate
						break
					}
				}
			}
		}
	}
	return endpoint
}

func fetchRegistration(ctx context.Context, client *http.Client, endpoint string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	response, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", httpStatusError(response.StatusCode)
	}
	body, err := readRegistration(response.Body)
	return body, response.Request.URL.String(), err
}

func readRegistration(reader io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, maxRegistrationBytes+1))
	if len(body) > maxRegistrationBytes {
		return nil, fmt.Errorf("registration response exceeds size limit")
	}
	return body, err
}

func whois(ctx context.Context, t target.Target) (string, string, error) {
	query, discovery := t.Name, t.Name
	if t.IP.IsValid() {
		query = t.IP.Unmap().WithZone("").String()
		discovery = query
	} else {
		index := strings.LastIndex(t.Name, ".")
		if index < 0 {
			return "", "", fmt.Errorf("WHOIS requires a domain or IP address")
		}
		discovery = t.Name[index+1:]
	}
	host := "whois.iana.org"
	seen := make(map[string]bool)
	for hop := 0; hop < 4; hop++ {
		seen[host] = true
		value := query
		if hop == 0 {
			value = discovery
		}
		body, err := queryWhois(ctx, host, value)
		if err != nil {
			return "", "", fmt.Errorf("%s: %w", host, err)
		}
		next := referral(body)
		if next == "" {
			if hop == 0 || strings.TrimSpace(body) == "" {
				return "", "", fmt.Errorf("no WHOIS service or result returned")
			}
			return host, body, nil
		}
		if seen[next] {
			if hop == 0 {
				return "", "", fmt.Errorf("WHOIS discovery referral loop")
			}
			return host, body, nil
		}
		host = next
	}
	return "", "", fmt.Errorf("WHOIS referral limit reached")
}

func referral(body string) string {
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		field, value, ok := strings.Cut(scanner.Text(), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(field)) {
		case "refer", "whois", "registrar whois server", "referralserver":
			host := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(value), "whois://"), ":43"))
			parsed, err := target.Parse(host)
			if err == nil && strings.Contains(host, ".") && parsed.Name == host {
				return host
			}
		}
	}
	return ""
}

func queryWhois(ctx context.Context, host, value string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	conn, err := dialPublic(ctx, "tcp", net.JoinHostPort(host, "43"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(conn, "%s\r\n", value); err != nil {
		return "", err
	}
	body, err := readRegistration(conn)
	return string(body), err
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	lastErr := fmt.Errorf("no public address for %s", host)
	for _, address := range addresses {
		address = address.Unmap()
		if !address.IsGlobalUnicast() || address.IsPrivate() || sharedAddressSpace.Contains(address) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(address.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// IsRegistrationNotFound reports an explicit "no such record" from RDAP. Other
// failures are not evidence that a domain is available.
func IsRegistrationNotFound(err error) bool {
	var failure httpStatusError
	return errors.As(err, &failure) && failure == http.StatusNotFound
}
