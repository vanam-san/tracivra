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

// Check states stay separate so "could not check" never reads as a failure.
const (
	CheckPass        = "pass"
	CheckReview      = "review"
	CheckFail        = "fail"
	CheckInfo        = "info"
	CheckUnavailable = "unavailable"
)

type HealthCheck struct {
	Group  string `json:"group"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type HealthResult struct {
	Zone   string        `json:"zone"`
	Checks []HealthCheck `json:"checks"`
}

func (r HealthResult) Count(status string) int {
	total := 0
	for _, check := range r.Checks {
		if check.Status == status {
			total++
		}
	}
	return total
}

func (r HealthResult) String() string {
	lines := []string{"Domain health for " + r.Zone}
	group := ""
	for _, check := range r.Checks {
		if check.Group != group {
			group = check.Group
			lines = append(lines, "", group)
		}
		lines = append(lines, fmt.Sprintf("  %-12s %-18s %s", check.Status, check.Name, check.Detail))
	}
	return strings.Join(lines, "\n")
}

// mailResolver is the part of net.Resolver that the email checks need.
type mailResolver interface {
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

const (
	groupServers = "Name servers"
	groupTrust   = "DNSSEC and certificates"
	groupMail    = "Email records"
)

// Health checks a domain against its own authoritative servers. Email records
// go through the system resolver. No public resolver receives the name.
func Health(ctx context.Context, t target.Target) (HealthResult, error) {
	return newIterator().health(ctx, t, net.DefaultResolver, time.Now())
}

func (it iterator) health(ctx context.Context, t target.Target, mail mailResolver, now time.Time) (HealthResult, error) {
	if t.IP.IsValid() || !strings.Contains(t.Name, ".") {
		return HealthResult{}, fmt.Errorf("domain health needs a domain name")
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cut, err := it.walk(ctx, t.Name, dns.TypeSOA, func(DelegationStep) {})
	if err != nil {
		return HealthResult{}, err
	}
	if cut.answer.Rcode == dns.RcodeNameError {
		return HealthResult{}, fmt.Errorf("%s does not exist (NXDOMAIN)", t.Name)
	}
	if cut.zone == "." || !strings.Contains(strings.TrimSuffix(cut.zone, "."), ".") {
		return HealthResult{}, fmt.Errorf("%s is not delegated as its own zone", t.Name)
	}
	result := HealthResult{Zone: strings.TrimSuffix(cut.zone, ".")}
	groups := make([][]HealthCheck, 3)
	var workers sync.WaitGroup
	workers.Go(func() { groups[0] = it.serverChecks(ctx, cut) })
	workers.Go(func() { groups[1] = it.trustChecks(ctx, cut, now) })
	workers.Go(func() { groups[2] = mailChecks(ctx, mail, result.Zone) })
	workers.Wait()
	for _, group := range groups {
		result.Checks = append(result.Checks, group...)
	}
	return result, ctx.Err()
}

func (it iterator) serverChecks(ctx context.Context, cut zoneCut) []HealthCheck {
	add := func(name, status, detail string) HealthCheck { return HealthCheck{groupServers, name, status, detail} }
	type answer struct {
		serial  uint32
		names   []string
		udp     bool
		tcp     bool
		hasSOA  bool
		subject nameServer
	}
	answers := make([]answer, len(cut.servers))
	limit := make(chan struct{}, 4)
	var workers sync.WaitGroup
	for i, server := range cut.servers {
		workers.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			entry := answer{subject: server}
			if reply, _, err := it.ask(ctx, server, cut.zone, dns.TypeSOA, "udp"); err == nil && reply.Authoritative {
				entry.udp = true
				for _, rr := range reply.Answer {
					if soa, ok := rr.(*dns.SOA); ok {
						entry.serial, entry.hasSOA = soa.Serial, true
					}
				}
			}
			if reply, _, err := it.ask(ctx, server, cut.zone, dns.TypeNS, "tcp"); err == nil && reply.Authoritative {
				entry.tcp = true
				for _, rr := range reply.Answer {
					if ns, ok := rr.(*dns.NS); ok {
						entry.names = append(entry.names, dns.CanonicalName(ns.Ns))
					}
				}
				slices.Sort(entry.names)
			}
			answers[i] = entry
		})
	}
	workers.Wait()

	var checks []HealthCheck
	var childNames []string
	var silent []string
	serials := map[uint32]bool{}
	networks := map[netip.Prefix]bool{}
	for _, entry := range answers {
		if childNames == nil && len(entry.names) > 0 {
			childNames = entry.names
		}
		if !entry.udp || !entry.tcp {
			silent = append(silent, strings.TrimSuffix(entry.subject.name, "."))
		}
		if entry.hasSOA {
			serials[entry.serial] = true
		}
		if prefix, err := entry.subject.address.Prefix(24); err == nil && entry.subject.address.Is4() {
			networks[prefix] = true
		}
	}
	switch {
	case childNames == nil:
		checks = append(checks, add("Delegation", CheckUnavailable, "No authoritative server returned its NS records"))
	case slices.Equal(childNames, cut.delegatedNames):
		checks = append(checks, add("Delegation", CheckPass, fmt.Sprintf("Parent and child list the same %d name servers", len(childNames))))
	default:
		checks = append(checks, add("Delegation", CheckReview, "The parent and the zone list different name servers"))
	}
	switch {
	case len(cut.unresolvedNames) > 0:
		checks = append(checks, add("Addresses", CheckReview, "No IPv4 address found for "+joinNames(cut.unresolvedNames)))
	case len(silent) == len(answers):
		checks = append(checks, add("Responses", CheckUnavailable, "No server answered this computer over both UDP and TCP"))
	case len(silent) > 0:
		checks = append(checks, add("Responses", CheckReview, "Did not answer over both UDP and TCP: "+strings.Join(silent, ", ")))
	default:
		checks = append(checks, add("Responses", CheckPass, fmt.Sprintf("All %d server addresses answer over UDP and TCP", len(answers))))
	}
	switch len(serials) {
	case 0:
		checks = append(checks, add("SOA serial", CheckUnavailable, "No SOA record was returned"))
	case 1:
		for serial := range serials {
			checks = append(checks, add("SOA serial", CheckPass, fmt.Sprintf("Every answering server reports %d", serial)))
		}
	default:
		checks = append(checks, add("SOA serial", CheckReview, "Servers report different serials. A recent change may still be copying."))
	}
	if len(cut.delegatedNames) < 2 {
		checks = append(checks, add("Redundancy", CheckReview, "Only one name server is listed"))
	} else if len(networks) == 1 {
		checks = append(checks, add("Network diversity", CheckReview, "All name servers share one IPv4 /24 network"))
	} else if len(networks) > 1 {
		checks = append(checks, add("Network diversity", CheckPass, fmt.Sprintf("Name servers use %d IPv4 /24 networks", len(networks))))
	}
	return checks
}

func (it iterator) trustChecks(ctx context.Context, cut zoneCut, now time.Time) []HealthCheck {
	add := func(name, status, detail string) HealthCheck { return HealthCheck{groupTrust, name, status, detail} }
	var checks []HealthCheck
	dsReply, _, _, dsErr := it.askAny(ctx, cut.parentServers, cut.zone, dns.TypeDS)
	keyReply, _, _, keyErr := it.askAny(ctx, cut.servers, cut.zone, dns.TypeDNSKEY)
	if dsErr != nil || keyErr != nil {
		checks = append(checks, add("DNSSEC", CheckUnavailable, "DS or DNSKEY records could not be read"))
	} else {
		checks = append(checks, dnssecChecks(dsReply, keyReply, now)...)
	}
	caa, _, _, err := it.askAny(ctx, cut.servers, cut.zone, dns.TypeCAA)
	if err != nil {
		return append(checks, add("CAA", CheckUnavailable, "CAA records could not be read"))
	}
	var issuers []string
	for _, rr := range caa.Answer {
		if record, ok := rr.(*dns.CAA); ok && record.Tag == "issue" {
			issuers = append(issuers, record.Value)
		}
	}
	if len(issuers) == 0 {
		return append(checks, add("CAA", CheckInfo, "No CAA record, so any certificate authority may issue"))
	}
	return append(checks, add("CAA", CheckPass, "Certificates limited to: "+strings.Join(issuers, ", ")))
}

func dnssecChecks(dsReply, keyReply *dns.Msg, now time.Time) []HealthCheck {
	add := func(name, status, detail string) HealthCheck { return HealthCheck{groupTrust, name, status, detail} }
	var digests []*dns.DS
	for _, rr := range dsReply.Answer {
		if ds, ok := rr.(*dns.DS); ok {
			digests = append(digests, ds)
		}
	}
	var keys []*dns.DNSKEY
	var keySet []dns.RR
	var signatures []*dns.RRSIG
	for _, rr := range keyReply.Answer {
		switch record := rr.(type) {
		case *dns.DNSKEY:
			keys, keySet = append(keys, record), append(keySet, record)
		case *dns.RRSIG:
			if record.TypeCovered == dns.TypeDNSKEY {
				signatures = append(signatures, record)
			}
		}
	}
	if len(digests) == 0 {
		if len(keys) > 0 {
			return []HealthCheck{add("DNSSEC", CheckReview, "Keys are published, but the parent has no DS record")}
		}
		return []HealthCheck{add("DNSSEC", CheckInfo, "This domain is not signed")}
	}
	var trusted []*dns.DNSKEY
	for _, key := range keys {
		for _, ds := range digests {
			if computed := key.ToDS(ds.DigestType); computed != nil && computed.KeyTag == ds.KeyTag && computed.Algorithm == ds.Algorithm && strings.EqualFold(computed.Digest, ds.Digest) {
				trusted = append(trusted, key)
			}
		}
	}
	if len(trusted) == 0 {
		return []HealthCheck{add("DS and DNSKEY", CheckFail, "No published key matches the parent's DS record")}
	}
	checks := []HealthCheck{add("DS and DNSKEY", CheckPass, "The parent's DS record matches a published key")}
	for _, signature := range signatures {
		for _, key := range trusted {
			if signature.KeyTag != key.KeyTag() || signature.Verify(key, keySet) != nil {
				continue
			}
			if !signature.ValidityPeriod(now) {
				return append(checks, add("Signature", CheckFail, "The key signature is outside its validity period"))
			}
			left := time.Unix(int64(signature.Expiration), 0).Sub(now)
			status := CheckPass
			if left < 48*time.Hour {
				status = CheckReview
			}
			return append(checks, add("Signature", status, fmt.Sprintf("The key signature is valid for another %s", days(left))))
		}
	}
	return append(checks, add("Signature", CheckFail, "No valid signature covers the published keys"))
}

func days(value time.Duration) string {
	count := int(value.Hours() / 24)
	if count == 1 {
		return "1 day"
	}
	if count < 1 {
		return fmt.Sprintf("%d hours", int(value.Hours()))
	}
	return fmt.Sprintf("%d days", count)
}

func mailChecks(ctx context.Context, resolver mailResolver, zone string) []HealthCheck {
	add := func(name, status, detail string) HealthCheck { return HealthCheck{groupMail, name, status, detail} }
	var checks []HealthCheck
	records, err := resolver.LookupMX(ctx, zone)
	acceptsMail := false
	switch {
	case err != nil && !notFound(err):
		checks = append(checks, add("MX", CheckUnavailable, "The system resolver could not read MX records"))
	case len(records) == 0:
		checks = append(checks, add("MX", CheckInfo, "No mail servers are listed"))
	case len(records) == 1 && strings.Trim(records[0].Host, ".") == "":
		checks = append(checks, add("MX", CheckInfo, "This domain states that it does not accept mail"))
	default:
		acceptsMail = true
		var broken []string
		for i, record := range records {
			if i == 10 {
				break
			}
			if _, err := resolver.LookupNetIP(ctx, "ip", record.Host); err != nil {
				broken = append(broken, record.Host)
			}
		}
		if len(broken) > 0 {
			checks = append(checks, add("MX", CheckReview, "No address found for "+joinNames(broken)))
		} else {
			checks = append(checks, add("MX", CheckPass, fmt.Sprintf("%d mail server(s), all resolve", len(records))))
		}
	}

	policies, err := prefixedTXT(ctx, resolver, zone, "v=spf1")
	switch {
	case err != nil:
		checks = append(checks, add("SPF", CheckUnavailable, "The system resolver could not read TXT records"))
	case len(policies) == 0 && acceptsMail:
		checks = append(checks, add("SPF", CheckReview, "No SPF record"))
	case len(policies) == 0:
		checks = append(checks, add("SPF", CheckInfo, "No SPF record"))
	case len(policies) > 1:
		checks = append(checks, add("SPF", CheckFail, "More than one SPF record is published"))
	default:
		count, err := spfLookups(ctx, resolver, policies[0], map[string]bool{zone: true}, 0)
		switch {
		case err != nil:
			checks = append(checks, add("SPF", CheckReview, "An included SPF record could not be read"))
		case count > 10:
			checks = append(checks, add("SPF", CheckFail, fmt.Sprintf("Needs %d DNS lookups, over the limit of 10", count)))
		default:
			checks = append(checks, add("SPF", CheckPass, fmt.Sprintf("One record, %d of 10 DNS lookups used", count)))
		}
	}

	policies, err = prefixedTXT(ctx, resolver, "_dmarc."+zone, "v=dmarc1")
	switch {
	case err != nil:
		checks = append(checks, add("DMARC", CheckUnavailable, "The DMARC record could not be read"))
	case len(policies) == 0:
		checks = append(checks, add("DMARC", CheckReview, "No DMARC record"))
	case len(policies) > 1:
		checks = append(checks, add("DMARC", CheckFail, "More than one DMARC record is published"))
	default:
		switch policy := tagValue(policies[0], "p"); policy {
		case "reject", "quarantine":
			checks = append(checks, add("DMARC", CheckPass, "Policy is "+policy))
		case "none":
			checks = append(checks, add("DMARC", CheckReview, "Policy is none, so failures are only reported"))
		default:
			checks = append(checks, add("DMARC", CheckFail, "The record has no valid policy"))
		}
	}

	policies, err = prefixedTXT(ctx, resolver, "_mta-sts."+zone, "v=stsv1")
	switch {
	case err != nil:
		checks = append(checks, add("MTA-STS record", CheckUnavailable, "The MTA-STS record could not be read"))
	case len(policies) == 0:
		checks = append(checks, add("MTA-STS record", CheckInfo, "No MTA-STS record"))
	default:
		checks = append(checks, add("MTA-STS record", CheckPass, "The DNS record is published"))
	}
	return checks
}

func prefixedTXT(ctx context.Context, resolver mailResolver, name, prefix string) ([]string, error) {
	values, err := resolver.LookupTXT(ctx, name)
	if err != nil && !notFound(err) {
		return nil, err
	}
	var matches []string
	for _, value := range values {
		lower := strings.ToLower(strings.TrimSpace(value))
		if lower == prefix || strings.HasPrefix(lower, prefix+" ") || strings.HasPrefix(lower, prefix+";") {
			matches = append(matches, value)
		}
	}
	return matches, nil
}

// spfLookups counts the terms that RFC 7208 limits to ten DNS lookups.
func spfLookups(ctx context.Context, resolver mailResolver, policy string, seen map[string]bool, depth int) (int, error) {
	count := 0
	for _, term := range strings.Fields(strings.ToLower(policy))[1:] {
		term = strings.TrimLeft(term, "+-~?")
		next := ""
		switch {
		case strings.HasPrefix(term, "include:"):
			next = strings.TrimPrefix(term, "include:")
		case strings.HasPrefix(term, "redirect="):
			next = strings.TrimPrefix(term, "redirect=")
		case term == "a", term == "mx", term == "ptr", strings.HasPrefix(term, "a:"), strings.HasPrefix(term, "a/"),
			strings.HasPrefix(term, "mx:"), strings.HasPrefix(term, "mx/"), strings.HasPrefix(term, "ptr:"), strings.HasPrefix(term, "exists:"):
			count++
			continue
		default:
			continue
		}
		count++
		// Macros depend on the sender, and loops or long chains already exceed the limit.
		if strings.Contains(next, "%") || seen[next] || depth >= 10 || count > 10 {
			continue
		}
		seen[next] = true
		nested, err := prefixedTXT(ctx, resolver, next, "v=spf1")
		if err != nil {
			return count, err
		}
		if len(nested) != 1 {
			return count, fmt.Errorf("%s has no single SPF record", next)
		}
		inner, err := spfLookups(ctx, resolver, nested[0], seen, depth+1)
		count += inner
		if err != nil {
			return count, err
		}
	}
	return count, nil
}

func tagValue(record, tag string) string {
	for _, field := range strings.Split(record, ";") {
		name, value, ok := strings.Cut(field, "=")
		if ok && strings.EqualFold(strings.TrimSpace(name), tag) {
			return strings.ToLower(strings.TrimSpace(value))
		}
	}
	return ""
}

func notFound(err error) bool {
	var failure *net.DNSError
	return errors.As(err, &failure) && failure.IsNotFound
}

func joinNames(names []string) string {
	trimmed := make([]string, len(names))
	for i, name := range names {
		trimmed[i] = strings.TrimSuffix(name, ".")
	}
	return strings.Join(trimmed, ", ")
}
