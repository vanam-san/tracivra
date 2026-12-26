package diagnostic

import (
	"context"
	"crypto"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"

	"tracivra/internal/target"
)

func mustRR(t *testing.T, text string) dns.RR {
	t.Helper()
	rr, err := dns.NewRR(text)
	if err != nil {
		t.Fatal(err)
	}
	return rr
}

// serve starts UDP and TCP DNS on address and returns the port it used.
func serve(t *testing.T, address, port string, handler dns.HandlerFunc) string {
	t.Helper()
	listener, err := net.Listen("tcp4", net.JoinHostPort(address, port))
	if err != nil {
		t.Skipf("loopback address %s is unavailable: %v", address, err)
	}
	packet, err := net.ListenPacket("udp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range []*dns.Server{{Listener: listener, Handler: handler}, {PacketConn: packet, Handler: handler}} {
		started := make(chan struct{})
		server.NotifyStartedFunc = func() { close(started) }
		go func() { _ = server.ActivateAndServe() }()
		<-started
		t.Cleanup(func() { _ = server.Shutdown() })
	}
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

type fakeMail struct {
	txt map[string][]string
	mx  []*net.MX
}

func (f fakeMail) LookupMX(context.Context, string) ([]*net.MX, error) { return f.mx, nil }
func (f fakeMail) LookupTXT(_ context.Context, name string) ([]string, error) {
	if values, ok := f.txt[name]; ok {
		return values, nil
	}
	return nil, &net.DNSError{IsNotFound: true}
}
func (f fakeMail) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("192.0.2.25")}, nil
}

func fakeInternet(t *testing.T) iterator {
	t.Helper()
	key := &dns.DNSKEY{Hdr: dns.RR_Header{Name: "example.test.", Rrtype: dns.TypeDNSKEY, Class: dns.ClassINET, Ttl: 300}, Flags: 257, Protocol: 3, Algorithm: dns.ECDSAP256SHA256}
	private, err := key.Generate(256)
	if err != nil {
		t.Fatal(err)
	}
	signature := &dns.RRSIG{
		Hdr:       dns.RR_Header{Name: "example.test.", Rrtype: dns.TypeRRSIG, Class: dns.ClassINET, Ttl: 300},
		Algorithm: key.Algorithm, KeyTag: key.KeyTag(), SignerName: "example.test.",
		Inception: uint32(time.Now().Add(-time.Hour).Unix()), Expiration: uint32(time.Now().Add(10*24*time.Hour + time.Hour).Unix()),
	}
	if err := signature.Sign(private.(crypto.Signer), []dns.RR{key}); err != nil {
		t.Fatal(err)
	}
	digest := key.ToDS(dns.SHA256)
	refer := func(reply *dns.Msg, records ...string) {
		for _, text := range records {
			rr := mustRR(t, text)
			if rr.Header().Rrtype == dns.TypeA {
				reply.Extra = append(reply.Extra, rr)
			} else {
				reply.Ns = append(reply.Ns, rr)
			}
		}
	}
	port := serve(t, "127.0.0.1", "0", func(w dns.ResponseWriter, request *dns.Msg) {
		reply := new(dns.Msg).SetReply(request)
		refer(reply, "test. 60 IN NS ns.test.", "ns.test. 60 IN A 127.0.0.2")
		_ = w.WriteMsg(reply)
	})
	serve(t, "127.0.0.2", port, func(w dns.ResponseWriter, request *dns.Msg) {
		reply := new(dns.Msg).SetReply(request)
		switch {
		case request.Question[0].Name == "gone.test.":
			reply.Authoritative, reply.Rcode = true, dns.RcodeNameError
		case request.Question[0].Qtype == dns.TypeDS:
			reply.Authoritative = true
			reply.Answer = []dns.RR{digest}
		default:
			refer(reply, "example.test. 60 IN NS ns1.example.test.", "example.test. 60 IN NS ns2.example.test.",
				"ns1.example.test. 60 IN A 127.0.0.3", "ns2.example.test. 60 IN A 127.0.0.3")
		}
		_ = w.WriteMsg(reply)
	})
	serve(t, "127.0.0.3", port, func(w dns.ResponseWriter, request *dns.Msg) {
		reply := new(dns.Msg).SetReply(request)
		reply.Authoritative = true
		switch request.Question[0].Qtype {
		case dns.TypeA:
			reply.Answer = []dns.RR{mustRR(t, "www.example.test. 60 IN A 192.0.2.7")}
		case dns.TypeSOA:
			reply.Answer = []dns.RR{mustRR(t, "example.test. 60 IN SOA ns1.example.test. admin.example.test. 42 1 1 1 1")}
		case dns.TypeNS:
			reply.Answer = []dns.RR{mustRR(t, "example.test. 60 IN NS ns2.example.test."), mustRR(t, "example.test. 60 IN NS ns1.example.test.")}
		case dns.TypeDNSKEY:
			reply.Answer = []dns.RR{key, signature}
		case dns.TypeCAA:
			reply.Answer = []dns.RR{mustRR(t, `example.test. 60 IN CAA 0 issue "ca.test"`)}
		}
		_ = w.WriteMsg(reply)
	})
	return iterator{roots: []nameServer{{"root.", netip.MustParseAddr("127.0.0.1")}}, port: port, lookup: func(context.Context, string) ([]netip.Addr, error) {
		return nil, &net.DNSError{IsNotFound: true}
	}}
}

func TestDelegationFollowsReferrals(t *testing.T) {
	it := fakeInternet(t)
	result, err := it.trace(t.Context(), target.Target{Name: "www.example.test"}, "A")
	if err != nil || len(result.Steps) != 3 {
		t.Fatalf("%+v, %v", result, err)
	}
	last := result.Steps[2]
	if result.Steps[0].RefersTo != "test." || last.Zone != "example.test." || len(last.Records) != 1 || last.Records[0].Value != "192.0.2.7" {
		t.Fatalf("%+v", result)
	}
}

func TestReferralMustMoveCloser(t *testing.T) {
	for _, owner := range []string{".", "test.", "other.test."} {
		reply := &dns.Msg{Ns: []dns.RR{mustRR(t, owner+" 60 IN NS ns.evil.test.")}}
		if child, _ := referralNames(reply, "test.", "example.test."); child != "" {
			t.Fatalf("accepted referral to %q", child)
		}
	}
}

func TestHealthReport(t *testing.T) {
	mail := fakeMail{mx: []*net.MX{{Host: "mail.example.test.", Pref: 10}}, txt: map[string][]string{
		"example.test":        {"v=spf1 include:spf.test mx -all", "unrelated"},
		"spf.test":            {"v=spf1 a:one.test a:two.test ~all"},
		"_dmarc.example.test": {"v=DMARC1; p=none"},
	}}
	now := time.Now()
	authority := newAuthority(t, now)
	probe := certificateProbe{dial: serveCertificate(authority.issue(t, "example.test", now.Add(-time.Hour), now.AddDate(0, 0, 90))), roots: authority.pool()}
	result, err := fakeInternet(t).health(t.Context(), target.Target{Name: "example.test"}, mail, probe, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Delegation": CheckPass, "Responses": CheckPass, "SOA serial": CheckPass, "Network diversity": CheckReview,
		"DS and DNSKEY": CheckPass, "Signature": CheckPass, "CAA": CheckPass,
		"MX": CheckPass, "SPF": CheckPass, "DMARC": CheckReview, "MTA-STS record": CheckInfo,
		"DKIM": CheckInfo, "TLS expiry": CheckPass, "TLS hostname": CheckPass, "TLS trust": CheckPass,
	}
	if len(result.Checks) != len(want) {
		t.Fatalf("got %d checks: %+v", len(result.Checks), result.Checks)
	}
	for _, check := range result.Checks {
		if want[check.Name] != check.Status {
			t.Errorf("%s = %s (%s), want %s", check.Name, check.Status, check.Detail, want[check.Name])
		}
		if check.Name == "SPF" && !strings.Contains(check.Detail, "4 of 10") {
			t.Error(check.Detail)
		}
		if check.Name == "Signature" && !strings.Contains(check.Detail, "10 days") {
			t.Error(check.Detail)
		}
	}
	requireFixes(t, result.Checks)
	if text := result.String(); !strings.Contains(text, "Fix: Read the reports first") {
		t.Error(text)
	}
	if _, err := fakeInternet(t).health(t.Context(), target.Target{Name: "gone.test"}, mail, probe, nil, now); err == nil || !strings.Contains(err.Error(), "NXDOMAIN") {
		t.Fatalf("missing domain: %v", err)
	}
}

func TestSPFLoopEnds(t *testing.T) {
	mail := fakeMail{txt: map[string][]string{"a.test": {"v=spf1 include:b.test"}, "b.test": {"v=spf1 include:a.test"}}}
	count, err := spfLookups(t.Context(), mail, "v=spf1 include:a.test", map[string]bool{}, 0)
	if err != nil || count != 3 {
		t.Fatal(count, err)
	}
}

func TestDNSOverHTTPS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wrong" {
			w.Header().Set("Content-Type", "text/html")
			return
		}
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		request := new(dns.Msg)
		if request.Unpack(body) != nil || request.Id != 0 {
			t.Error("invalid DoH question")
		}
		reply := new(dns.Msg).SetReply(request)
		reply.Answer = []dns.RR{mustRR(t, "example.test. 60 IN A 192.0.2.1")}
		packed, _ := reply.Pack()
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(packed)
	}))
	defer server.Close()
	link := &upstream{endpoint: server.URL, client: dohClient(server.Client().Transport)}
	request := new(dns.Msg).SetQuestion("example.test.", dns.TypeA)
	reply, err := link.exchange(t.Context(), request)
	if err != nil || len(reply.Answer) != 1 || newRecord(reply.Answer[0]).Value != "192.0.2.1" {
		t.Fatal(reply, err)
	}
	link.endpoint += "/wrong"
	if _, err := link.exchange(t.Context(), request); err == nil {
		t.Fatal("accepted a non-DNS content type")
	}
}

func TestResolverValidation(t *testing.T) {
	valid := [][2]string{{"google", "doh"}, {"192.0.2.1", "udp"}, {"[2001:db8::1]:5353", "tcp"}, {"dns.example.com", "dot"}, {"https://dns.example.com/dns-query", "doh"}, {"system", "udp"}}
	for _, item := range valid {
		if err := ValidateResolver(item[0], item[1]); err != nil {
			t.Error(item, err)
		}
	}
	invalid := [][2]string{{"http://dns.example.com", "doh"}, {"https://user:pw@dns.example.com", "doh"}, {"dns.example.com", "udp"}, {"google", "quic"}, {"bad host", "dot"}}
	for _, item := range invalid {
		if ValidateResolver(item[0], item[1]) == nil {
			t.Error("accepted", item)
		}
	}
}
