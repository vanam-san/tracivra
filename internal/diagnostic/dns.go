package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"tracivra/internal/target"
)

type provider struct{ address, host string }

// The registry is the only place that names public resolver endpoints.
var providers = map[string]provider{
	"google":     {"8.8.8.8", "dns.google"},
	"cloudflare": {"1.1.1.1", "cloudflare-dns.com"},
	"quad9":      {"9.9.9.9", "dns.quad9.net"},
}

func ResolverIP(name string) (netip.Addr, bool) {
	entry, ok := providers[name]
	if !ok {
		return netip.Addr{}, false
	}
	return netip.MustParseAddr(entry.address), true
}

// DNSRecord is one answer split into its presentation fields. TTL is -1 when
// the operating system resolver does not expose it.
type DNSRecord struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	TTL   int64  `json:"ttl"`
	Value string `json:"value"`
}

type DNSResult struct {
	Resolver  string      `json:"resolver"`
	Endpoint  string      `json:"endpoint,omitempty"`
	Query     string      `json:"query"`
	Type      string      `json:"type"`
	Status    string      `json:"status"`
	Network   string      `json:"transport"`
	RTT       string      `json:"rtt"`
	Answers   []string    `json:"answers"`
	Error     string      `json:"error,omitempty"`
	Records   []DNSRecord `json:"records,omitempty"`
	RTTMillis float64     `json:"rtt_ms"`
	// Validated is the resolver's own DNSSEC claim (the AD bit), not a local check.
	Validated bool `json:"resolver_validated,omitempty"`
}

func (r DNSResult) String() string {
	source := r.Resolver
	if r.Endpoint != "" {
		source += " (" + r.Endpoint + ")"
	}
	timing := "DNS query RTT to resolver"
	if r.Endpoint == "" {
		timing = "OS lookup elapsed time"
	}
	lines := []string{fmt.Sprintf("%s %s via %s [%s]  %s", r.Query, r.Type, source, r.Network, r.Status),
		timing + ": " + r.RTT}
	switch {
	case r.Error != "":
		lines = append(lines, r.Error)
	case len(r.Answers) == 0:
		lines = append(lines, "No answer records")
	default:
		lines = append(lines, r.Answers...)
	}
	return strings.Join(lines, "\n")
}

// DNSOptions selects who receives the question and how it travels.
type DNSOptions struct {
	Resolver  string
	Transport string
	Timeout   time.Duration
}

const defaultDNSTimeout = 5 * time.Second

func LookupDNS(ctx context.Context, t target.Target, record, resolver, transport string) DNSResult {
	return QueryDNS(ctx, t, record, DNSOptions{Resolver: resolver, Transport: transport})
}

// QueryDNS asks one resolver one question and keeps the outcome distinct:
// response codes, timeouts, cancellation, and invalid input all differ.
func QueryDNS(ctx context.Context, t target.Target, record string, options DNSOptions) (result DNSResult) {
	timeout := options.Timeout
	if timeout <= 0 || timeout > time.Minute {
		timeout = defaultDNSTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resolver, transport := options.Resolver, options.Transport
	name := t.Name
	record = strings.ToUpper(record)
	if t.IP.IsValid() {
		name = t.IP.String()
		if record == "" {
			record = "PTR"
		}
	} else if record == "" {
		record = "A"
	}
	result = DNSResult{Resolver: resolver, Query: name, Type: record, Network: transport, Status: "OK"}
	started := time.Now()
	var elapsed time.Duration
	defer func() {
		if elapsed == 0 {
			elapsed = time.Since(started)
		}
		result.RTT = elapsed.Round(time.Microsecond).String()
		result.RTTMillis = millis(elapsed)
	}()

	kind, known := dns.StringToType[record]
	if !known || !slices.Contains(supportedTypes, kind) || (t.IP.IsValid() && kind != dns.TypePTR) || (!t.IP.IsValid() && kind == dns.TypePTR) {
		result.Status, result.Error = "invalid input", "Use PTR for IP targets and a hostname for other record types"
		return
	}
	if resolver == "system" {
		result.Network = "OS resolver"
		result.Answers, result.Error, result.Status = systemDNS(ctx, name, record)
		for _, value := range result.Answers {
			result.Records = append(result.Records, DNSRecord{Name: name, Type: record, TTL: -1, Value: value})
		}
		return
	}
	query := dns.Fqdn(name)
	if kind == dns.TypePTR {
		var err error
		query, err = dns.ReverseAddr(t.IP.WithZone("").String())
		if err != nil {
			result.Error, result.Status = err.Error(), "invalid input"
			return
		}
	}
	upstream, err := newUpstream(resolver, transport)
	if err != nil {
		result.Status, result.Error = "invalid input", err.Error()
		return
	}
	result.Endpoint = upstream.endpoint
	request := new(dns.Msg).SetQuestion(query, kind)
	request.AuthenticatedData = true
	request.SetEdns0(1232, false)
	started = time.Now()
	reply, err := upstream.exchange(ctx, request)
	if err == nil && matchesQuestion(reply, query, kind) && reply.Truncated && transport == "udp" {
		upstream.network, result.Network = "tcp", "udp → tcp"
		reply, err = upstream.exchange(ctx, request)
	}
	elapsed = time.Since(started)
	if err != nil {
		result.Error, result.Status = err.Error(), networkStatus(err)
		return
	}
	if !matchesQuestion(reply, query, kind) || reply.Truncated {
		result.Status, result.Error = "invalid response", "DNS reply did not match the question or remained truncated"
		return
	}
	result.Status = rcode(reply)
	result.Validated = reply.AuthenticatedData
	for _, answer := range reply.Answer {
		result.Answers = append(result.Answers, answer.String())
		result.Records = append(result.Records, newRecord(answer))
	}
	return
}

func rcode(reply *dns.Msg) string {
	if name := dns.RcodeToString[reply.Rcode]; name != "" {
		return name
	}
	return fmt.Sprintf("RCODE %d", reply.Rcode)
}

func newRecord(rr dns.RR) DNSRecord {
	header := rr.Header()
	return DNSRecord{
		Name: header.Name, Type: dns.TypeToString[header.Rrtype], TTL: int64(header.Ttl),
		Value: strings.TrimSpace(strings.TrimPrefix(rr.String(), header.String())),
	}
}

func millis(value time.Duration) float64 {
	return float64(value.Microseconds()) / 1000
}

var supportedTypes = []uint16{dns.TypeA, dns.TypeAAAA, dns.TypeCNAME, dns.TypeMX, dns.TypeNS, dns.TypeTXT, dns.TypeSOA, dns.TypePTR, dns.TypeSRV, dns.TypeCAA, dns.TypeHTTPS, dns.TypeSVCB, dns.TypeDS, dns.TypeDNSKEY}

func matchesQuestion(reply *dns.Msg, name string, kind uint16) bool {
	return reply.Response && reply.Opcode == dns.OpcodeQuery && len(reply.Question) == 1 &&
		strings.EqualFold(reply.Question[0].Name, name) && reply.Question[0].Qtype == kind && reply.Question[0].Qclass == dns.ClassINET
}

func CompareDNS(ctx context.Context, t target.Target, record string, resolvers []string) []DNSResult {
	options := make([]DNSOptions, len(resolvers))
	for i, resolver := range resolvers {
		options[i] = DNSOptions{Resolver: resolver, Transport: "udp"}
	}
	return CompareDNSWith(ctx, t, record, options)
}

// CompareDNSWith sends the same question to each resolver, at most four at once.
func CompareDNSWith(ctx context.Context, t target.Target, record string, resolvers []DNSOptions) []DNSResult {
	results := make([]DNSResult, len(resolvers))
	var workers sync.WaitGroup
	limit := make(chan struct{}, 4)
	for i, resolver := range resolvers {
		limit <- struct{}{}
		workers.Go(func() {
			defer func() { <-limit }()
			results[i] = QueryDNS(ctx, t, record, resolver)
		})
	}
	workers.Wait()
	return results
}

func ComparisonSummary(results []DNSResult) string {
	var reference []string
	compared := 0
	for _, result := range results {
		if result.Status != "NOERROR" {
			continue
		}
		records := make([]string, 0, len(result.Answers))
		for _, answer := range result.Answers {
			rr, err := dns.NewRR(answer)
			if err != nil {
				records = append(records, answer)
				continue
			}
			rr.Header().Ttl = 0
			rr.Header().Name = strings.ToLower(rr.Header().Name)
			switch typed := rr.(type) {
			case *dns.CNAME:
				typed.Target = strings.ToLower(typed.Target)
			case *dns.NS:
				typed.Ns = strings.ToLower(typed.Ns)
			case *dns.MX:
				typed.Mx = strings.ToLower(typed.Mx)
			case *dns.PTR:
				typed.Ptr = strings.ToLower(typed.Ptr)
			case *dns.SRV:
				typed.Target = strings.ToLower(typed.Target)
			case *dns.SOA:
				typed.Ns, typed.Mbox = strings.ToLower(typed.Ns), strings.ToLower(typed.Mbox)
			}
			records = append(records, rr.String())
		}
		slices.Sort(records)
		records = slices.Compact(records)
		if compared > 0 && !slices.Equal(reference, records) {
			return "Successful resolvers returned different answer sets."
		}
		reference = records
		compared++
	}
	if compared < 2 {
		return "Fewer than two successful wire responses to compare."
	}
	return "Successful resolvers returned matching answer sets (ignoring TTL)."
}

func systemDNS(ctx context.Context, name, record string) ([]string, string, string) {
	resolver := net.DefaultResolver
	var values []string
	var err error
	switch record {
	case "A", "AAAA":
		family := "ip4"
		if record == "AAAA" {
			family = "ip6"
		}
		var ips []netip.Addr
		ips, err = resolver.LookupNetIP(ctx, family, name)
		for _, ip := range ips {
			values = append(values, ip.String())
		}
	case "CNAME":
		var value string
		value, err = resolver.LookupCNAME(ctx, name)
		if err == nil && !strings.EqualFold(dns.Fqdn(name), value) {
			values = append(values, value)
		}
	case "MX":
		var records []*net.MX
		records, err = resolver.LookupMX(ctx, name)
		for _, rr := range records {
			values = append(values, fmt.Sprintf("%d %s", rr.Pref, rr.Host))
		}
	case "NS":
		var records []*net.NS
		records, err = resolver.LookupNS(ctx, name)
		for _, rr := range records {
			values = append(values, rr.Host)
		}
	case "SRV":
		var records []*net.SRV
		_, records, err = resolver.LookupSRV(ctx, "", "", name)
		for _, rr := range records {
			values = append(values, fmt.Sprintf("%d %d %d %s", rr.Priority, rr.Weight, rr.Port, rr.Target))
		}
	case "TXT":
		values, err = resolver.LookupTXT(ctx, name)
	case "PTR":
		values, err = resolver.LookupAddr(ctx, name)
	default:
		return nil, "Select a public or custom resolver to query this record type", "unsupported via OS resolver"
	}
	if err != nil {
		if dnsErr, ok := err.(*net.DNSError); ok && dnsErr.IsNotFound {
			return values, err.Error(), "not found or no data (OS resolver)"
		}
		return values, err.Error(), networkStatus(err)
	}
	return values, "", "OK (wire status and TTL unavailable)"
}

func networkStatus(err error) string {
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	return "network error"
}
