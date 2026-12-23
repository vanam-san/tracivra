package diagnostic

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/miekg/dns"

	"tracivra/internal/target"
)

// DelegationStep is one non-recursive question on the way from the root.
type DelegationStep struct {
	Zone      string      `json:"zone"`
	Server    string      `json:"server"`
	Address   string      `json:"address"`
	Status    string      `json:"status"`
	RTTMillis float64     `json:"rtt_ms"`
	RefersTo  string      `json:"refers_to,omitempty"`
	Records   []DNSRecord `json:"records,omitempty"`
}

type DelegationResult struct {
	Query string           `json:"query"`
	Type  string           `json:"type"`
	Steps []DelegationStep `json:"steps"`
}

func (r DelegationResult) String() string {
	lines := []string{fmt.Sprintf("Delegation path for %s %s", r.Query, r.Type)}
	for _, step := range r.Steps {
		line := fmt.Sprintf("%s  %s (%s)  %s  %.1f ms", step.Zone, step.Server, step.Address, step.Status, step.RTTMillis)
		if step.RefersTo != "" {
			line += "  refers to " + step.RefersTo
		}
		lines = append(lines, line)
		for _, record := range step.Records {
			lines = append(lines, fmt.Sprintf("    %s %d %s %s", record.Name, record.TTL, record.Type, record.Value))
		}
	}
	return strings.Join(lines, "\n")
}

type nameServer struct {
	name    string
	address netip.Addr
}

var rootServers = []nameServer{
	{"a.root-servers.net.", netip.MustParseAddr("198.41.0.4")},
	{"e.root-servers.net.", netip.MustParseAddr("192.203.230.10")},
	{"k.root-servers.net.", netip.MustParseAddr("193.0.14.129")},
	{"m.root-servers.net.", netip.MustParseAddr("202.12.27.33")},
}

const maxDelegationSteps = 12

// iterator walks authoritative servers. Tests replace its roots, port, and lookup.
type iterator struct {
	roots  []nameServer
	port   string
	lookup func(ctx context.Context, name string) ([]netip.Addr, error)
}

func newIterator() iterator {
	return iterator{roots: rootServers, port: "53", lookup: func(ctx context.Context, name string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip4", name)
	}}
}

// ask sends one non-recursive question and retries over TCP when truncated.
func (it iterator) ask(ctx context.Context, server nameServer, name string, kind uint16, network string) (*dns.Msg, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request := new(dns.Msg).SetQuestion(dns.Fqdn(name), kind)
	request.RecursionDesired = false
	request.SetEdns0(1232, true)
	link := upstream{network: network, endpoint: net.JoinHostPort(server.address.String(), it.port)}
	started := time.Now()
	reply, err := link.exchange(ctx, request)
	if err == nil && reply.Truncated && network == "udp" {
		link.network = "tcp"
		reply, err = link.exchange(ctx, request)
	}
	elapsed := time.Since(started)
	if err == nil && (!matchesQuestion(reply, request.Question[0].Name, kind) || reply.Truncated) {
		err = fmt.Errorf("reply did not match the question")
	}
	return reply, elapsed, err
}

// askAny tries each server in turn, so one dead server does not end a walk.
func (it iterator) askAny(ctx context.Context, servers []nameServer, name string, kind uint16) (*dns.Msg, nameServer, time.Duration, error) {
	err := fmt.Errorf("no name server address is available")
	for i, server := range servers {
		if i == 4 || ctx.Err() != nil {
			break
		}
		reply, elapsed, askErr := it.ask(ctx, server, name, kind, "udp")
		if askErr == nil {
			return reply, server, elapsed, nil
		}
		err = fmt.Errorf("%s: %w", server.name, askErr)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return nil, nameServer{}, 0, err
}

// zoneCut records where a zone is served and by whom its parent is served.
type zoneCut struct {
	zone            string
	servers         []nameServer
	parentServers   []nameServer
	delegatedNames  []string
	answer          *dns.Msg
	unresolvedNames []string
}

func (it iterator) walk(ctx context.Context, name string, kind uint16, step func(DelegationStep)) (zoneCut, error) {
	name = dns.CanonicalName(name)
	cut := zoneCut{zone: ".", servers: it.roots}
	for range maxDelegationSteps {
		reply, server, elapsed, err := it.askAny(ctx, cut.servers, name, kind)
		if err != nil {
			return cut, fmt.Errorf("servers for %s did not answer: %w", cut.zone, err)
		}
		current := DelegationStep{Zone: cut.zone, Server: strings.TrimSuffix(server.name, "."), Address: server.address.String(), Status: rcode(reply), RTTMillis: millis(elapsed)}
		child, names := referralNames(reply, cut.zone, name)
		if child == "" {
			for _, rr := range reply.Answer {
				if rr.Header().Rrtype != dns.TypeRRSIG {
					current.Records = append(current.Records, newRecord(rr))
				}
			}
			step(current)
			cut.answer = reply
			if !reply.Authoritative && len(reply.Answer) == 0 && reply.Rcode == dns.RcodeSuccess {
				return cut, fmt.Errorf("%s returned neither an answer nor a referral", server.name)
			}
			return cut, nil
		}
		current.RefersTo = child
		step(current)
		next := zoneCut{zone: child, parentServers: cut.servers, delegatedNames: names}
		next.servers, next.unresolvedNames = it.addresses(ctx, names, reply.Extra)
		cut = next
	}
	return cut, fmt.Errorf("delegation exceeded %d steps", maxDelegationSteps)
}

// referralNames accepts only referrals that move strictly closer to the name.
func referralNames(reply *dns.Msg, zone, name string) (string, []string) {
	if reply.Authoritative || len(reply.Answer) != 0 || reply.Rcode != dns.RcodeSuccess {
		return "", nil
	}
	child, names := "", []string(nil)
	for _, rr := range reply.Ns {
		ns, ok := rr.(*dns.NS)
		if !ok {
			continue
		}
		owner := dns.CanonicalName(ns.Hdr.Name)
		if owner == zone || !dns.IsSubDomain(zone, owner) || !dns.IsSubDomain(owner, name) || (child != "" && child != owner) {
			continue
		}
		child = owner
		names = append(names, dns.CanonicalName(ns.Ns))
	}
	slices.Sort(names)
	return child, slices.Compact(names)
}

func (it iterator) addresses(ctx context.Context, names []string, extra []dns.RR) (servers []nameServer, missing []string) {
	for i, name := range names {
		if i == 13 {
			break
		}
		found := false
		for _, rr := range extra {
			if a, ok := rr.(*dns.A); ok && dns.CanonicalName(a.Hdr.Name) == name {
				if address, ok := netip.AddrFromSlice(a.A.To4()); ok {
					servers, found = append(servers, nameServer{name, address}), true
				}
			}
		}
		if found {
			continue
		}
		lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		addresses, err := it.lookup(lookupCtx, name)
		cancel()
		if err != nil || len(addresses) == 0 {
			missing = append(missing, name)
			continue
		}
		servers = append(servers, nameServer{name, addresses[0].Unmap()})
	}
	return servers, missing
}

// TraceDelegation follows referrals from the root to the authoritative answer.
func TraceDelegation(ctx context.Context, t target.Target, record string) (DelegationResult, error) {
	return newIterator().trace(ctx, t, record)
}

func (it iterator) trace(ctx context.Context, t target.Target, record string) (DelegationResult, error) {
	record = strings.ToUpper(record)
	if record == "" {
		record = "A"
	}
	kind, known := dns.StringToType[record]
	if t.IP.IsValid() || !known || !slices.Contains(supportedTypes, kind) || kind == dns.TypePTR {
		return DelegationResult{}, fmt.Errorf("delegation tracing needs a hostname and a supported record type")
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	result := DelegationResult{Query: t.Name, Type: record}
	_, err := it.walk(ctx, t.Name, kind, func(step DelegationStep) { result.Steps = append(result.Steps, step) })
	return result, err
}
