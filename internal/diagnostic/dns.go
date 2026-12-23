package diagnostic

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"hostprobe/internal/target"
)

var providers = map[string]string{
	"google": "8.8.8.8:53", "cloudflare": "1.1.1.1:53", "quad9": "9.9.9.9:53",
}

func ResolverIP(provider string) (netip.Addr, bool) {
	endpoint, ok := providers[provider]
	if !ok {
		return netip.Addr{}, false
	}
	return netip.MustParseAddrPort(endpoint).Addr(), true
}

type DNSResult struct {
	Resolver string   `json:"resolver"`
	Endpoint string   `json:"endpoint,omitempty"`
	Query    string   `json:"query"`
	Type     string   `json:"type"`
	Status   string   `json:"status"`
	Network  string   `json:"transport"`
	RTT      string   `json:"rtt"`
	Answers  []string `json:"answers"`
	Error    string   `json:"error,omitempty"`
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

func LookupDNS(ctx context.Context, t target.Target, record, resolver, transport string) (result DNSResult) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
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
	defer func() { result.RTT = time.Since(started).Round(time.Microsecond).String() }()

	kind, known := dns.StringToType[record]
	if !known || !slices.Contains(supportedTypes, kind) || (t.IP.IsValid() && kind != dns.TypePTR) || (!t.IP.IsValid() && kind == dns.TypePTR) {
		result.Status, result.Error = "invalid input", "Use PTR for IP targets and a hostname for other record types"
		return
	}
	if resolver == "system" {
		result.Network = "OS resolver"
		result.Answers, result.Error, result.Status = systemDNS(ctx, name, record)
		return
	}
	if transport != "udp" && transport != "tcp" {
		result.Status, result.Error = "invalid input", "Transport must be udp or tcp"
		return
	}
	endpoint, known := providers[resolver]
	if !known {
		if ip, err := netip.ParseAddr(resolver); err == nil {
			endpoint = net.JoinHostPort(ip.String(), "53")
		} else if address, err := netip.ParseAddrPort(resolver); err == nil && address.Port() != 0 {
			endpoint = address.String()
		} else {
			result.Status, result.Error = "invalid input", "Select system, google, cloudflare, quad9, or an IP endpoint"
			return
		}
	}
	result.Endpoint = endpoint
	query := dns.Fqdn(name)
	if kind == dns.TypePTR {
		var err error
		query, err = dns.ReverseAddr(t.IP.WithZone("").String())
		if err != nil {
			result.Error, result.Status = err.Error(), "invalid input"
			return
		}
	}
	request := new(dns.Msg).SetQuestion(query, kind)
	client := &dns.Client{Net: transport, Timeout: 5 * time.Second}
	reply, _, err := client.ExchangeContext(ctx, request, endpoint)
	if err == nil && matchesQuestion(reply, query, kind) && reply.Truncated && transport == "udp" {
		client.Net, result.Network = "tcp", "udp → tcp"
		reply, _, err = client.ExchangeContext(ctx, request, endpoint)
	}
	if err != nil {
		result.Error, result.Status = err.Error(), networkStatus(err)
		return
	}
	if !matchesQuestion(reply, query, kind) || reply.Truncated {
		result.Status, result.Error = "invalid response", "DNS reply did not match the question or remained truncated"
		return
	}
	result.Status = dns.RcodeToString[reply.Rcode]
	if result.Status == "" {
		result.Status = fmt.Sprintf("RCODE %d", reply.Rcode)
	}
	for _, answer := range reply.Answer {
		result.Answers = append(result.Answers, answer.String())
	}
	return
}

var supportedTypes = []uint16{dns.TypeA, dns.TypeAAAA, dns.TypeCNAME, dns.TypeMX, dns.TypeNS, dns.TypeTXT, dns.TypeSOA, dns.TypePTR, dns.TypeSRV, dns.TypeCAA}

func matchesQuestion(reply *dns.Msg, name string, kind uint16) bool {
	return reply.Response && reply.Opcode == dns.OpcodeQuery && len(reply.Question) == 1 &&
		strings.EqualFold(reply.Question[0].Name, name) && reply.Question[0].Qtype == kind && reply.Question[0].Qclass == dns.ClassINET
}

func CompareDNS(ctx context.Context, t target.Target, record string, resolvers []string) []DNSResult {
	results := make([]DNSResult, len(resolvers))
	var workers sync.WaitGroup
	limit := make(chan struct{}, 4)
	for i, resolver := range resolvers {
		limit <- struct{}{}
		workers.Go(func() {
			defer func() { <-limit }()
			results[i] = LookupDNS(ctx, t, record, resolver, "udp")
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
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() || err == context.DeadlineExceeded {
		return "timeout"
	}
	if err == context.Canceled {
		return "cancelled"
	}
	return "network error"
}
