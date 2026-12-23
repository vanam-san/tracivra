package diagnostic

import (
	"context"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"

	"hostprobe/internal/target"
)

func TestDNSWireFallbackAndStatus(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	packet, err := net.ListenPacket("udp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = packet.Close() })
	handler := dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
		reply := new(dns.Msg).SetReply(request)
		switch {
		case request.Question[0].Name == "missing.example.":
			reply.Rcode = dns.RcodeNameError
		case w.LocalAddr().Network() == "udp":
			reply.Truncated = true
		default:
			reply.Answer = []dns.RR{&dns.A{
				Hdr: dns.RR_Header{Name: "example.test.", Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
				A:   net.IPv4(192, 0, 2, 1),
			}}
		}
		if err := w.WriteMsg(reply); err != nil {
			t.Error(err)
		}
	})
	for _, server := range []*dns.Server{{Listener: listener, Handler: handler}, {PacketConn: packet, Handler: handler}} {
		started := make(chan struct{})
		server.NotifyStartedFunc = func() { close(started) }
		finished := make(chan error, 1)
		go func() { finished <- server.ActivateAndServe() }()
		select {
		case <-started:
		case err := <-finished:
			t.Fatalf("start DNS test server: %v", err)
		}
		t.Cleanup(func() {
			if err := server.Shutdown(); err != nil {
				t.Error(err)
			}
			<-finished
		})
	}
	result := LookupDNS(t.Context(), target.Target{Name: "example.test"}, "A", listener.Addr().String(), "udp")
	if result.Status != "NOERROR" || result.Network != "udp → tcp" || len(result.Answers) != 1 || !strings.Contains(result.Answers[0], "\t60\tIN\tA\t192.0.2.1") {
		t.Fatalf("unexpected DNS result: %+v", result)
	}
	result = LookupDNS(t.Context(), target.Target{Name: "missing.example"}, "A", listener.Addr().String(), "udp")
	if result.Status != "NXDOMAIN" || len(result.Answers) != 0 {
		t.Fatalf("unexpected negative DNS result: %+v", result)
	}
}

func TestComparisonIgnoresTTLAndDomainCase(t *testing.T) {
	results := []DNSResult{
		{Status: "NOERROR", Answers: []string{"example.test. 60 IN MX 10 MAIL.Example.test."}},
		{Status: "NOERROR", Answers: []string{"EXAMPLE.test. 900 IN MX 10 mail.example.test."}},
	}
	if got := ComparisonSummary(results); !strings.Contains(got, "matching") {
		t.Fatal(got)
	}
	results[1].Answers[0] = "example.test. 60 IN MX 20 mail.example.test."
	if got := ComparisonSummary(results); !strings.Contains(got, "different") {
		t.Fatal(got)
	}
}

func TestBootstrapPrefersLongestAvailableHTTPSMatch(t *testing.T) {
	services := [][][]string{
		{{"192.0.0.0/8"}, {"https://wide.example/"}},
		{{"192.0.2.0/24"}, {"http://ignored.example/", "https://narrow.example/"}},
		{{"test"}, {"https://domains.example/"}},
	}
	tgt := target.Target{IP: netip.MustParseAddr("192.0.2.1")}
	if got := bootstrapEndpoint(services, tgt); got != "https://narrow.example/" {
		t.Fatal(got)
	}
	if got := bootstrapEndpoint(services, target.Target{Name: "example.test"}); got != "https://domains.example/" {
		t.Fatal(got)
	}
	if got := referral("ReferralServer: whois://whois.example:43\n"); got != "whois.example" {
		t.Fatal(got)
	}
}

func TestPingSummaryWithLostProbe(t *testing.T) {
	options := DefaultPingOptions()
	options.Count, options.Interval = 3, 100*time.Millisecond
	tgt := target.Target{IP: netip.MustParseAddr("127.0.0.1")}
	ping, err := runPing(t.Context(), tgt, options, func(_ context.Context, _ netip.Addr, _ []byte, seq int) (time.Duration, bool, error) {
		if seq == 2 {
			return 0, true, errEchoTimeout
		}
		return time.Duration(seq) * time.Millisecond, true, nil
	}, nil)
	if err != nil || ping.Sent != 3 || ping.Received != 2 || ping.Lost != 1 || ping.Median != "2ms" || ping.Jitter != "2ms" {
		t.Fatalf("unexpected ping summary: %+v, %v", ping, err)
	}
}

func TestNativeICMPLoopback(t *testing.T) {
	if os.Getenv("HOSTPROBE_TEST_ICMP") != "1" {
		t.Skip("set HOSTPROBE_TEST_ICMP=1 to exercise the host's native ICMP backend")
	}
	for _, address := range []string{"127.0.0.1", "::1"} {
		t.Run(address, func(t *testing.T) {
			options := DefaultPingOptions()
			options.Count = 1
			result, err := Ping(t.Context(), target.Target{IP: netip.MustParseAddr(address)}, options)
			if err != nil {
				if strings.Contains(err.Error(), "ICMP socket unavailable") {
					t.Skipf("host does not allow unprivileged ICMP: %v", err)
				}
				t.Fatal(err)
			}
			if result.Received != 1 {
				t.Fatalf("loopback did not reply: %+v", result)
			}
		})
	}
}
