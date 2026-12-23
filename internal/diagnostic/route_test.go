package diagnostic

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"

	"tracivra/internal/target"
)

var routeTarget = target.Target{IP: netip.MustParseAddr("192.0.2.10")}

func TestRouteStopsAtDestination(t *testing.T) {
	updates := 0
	result, err := traceRoute(t.Context(), routeTarget, DefaultRouteOptions(), func(_ context.Context, address netip.Addr, _ []byte, ttl, _ int) (hopReply, error) {
		switch ttl {
		case 1:
			return hopReply{address: netip.MustParseAddr("198.51.100.1"), rtt: time.Millisecond}, nil
		case 2:
			return hopReply{}, errEchoTimeout
		}
		return hopReply{address: address, rtt: 9 * time.Millisecond, reached: true}, nil
	}, func(RouteResult) { updates++ })
	if err != nil || !result.Reached || len(result.Hops) != 3 || updates != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	if result.Hops[1].NoReply != 100 || result.Hops[1].Address != "" || result.Hops[2].MedianMillis != 9 {
		t.Fatalf("%+v", result.Hops)
	}
}

func TestRouteStopsWhenSilentOrBlocked(t *testing.T) {
	result, err := traceRoute(t.Context(), routeTarget, DefaultRouteOptions(), func(context.Context, netip.Addr, []byte, int, int) (hopReply, error) {
		return hopReply{}, errEchoTimeout
	}, nil)
	if err != nil || result.Reached || len(result.Hops) != maxSilentHops || result.Note == "" {
		t.Fatalf("%+v %v", result, err)
	}
	_, err = traceRoute(t.Context(), routeTarget, DefaultRouteOptions(), func(context.Context, netip.Addr, []byte, int, int) (hopReply, error) {
		return hopReply{}, ErrRouteUnsupported
	}, nil)
	if !errors.Is(err, ErrRouteUnsupported) {
		t.Fatal(err)
	}
}

func TestContinuousPingRunsUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	options := DefaultPingOptions()
	options.Continuous, options.Count, options.Interval = true, 0, 100*time.Millisecond
	result, err := runPing(ctx, routeTarget, options, func(context.Context, netip.Addr, []byte, int) (time.Duration, bool, error) {
		return time.Millisecond, true, nil
	}, func(snapshot PingResult) {
		if snapshot.Sent == 3 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || result.Sent != 3 || result.Received != 3 || result.Stats == nil || result.Stats.Median != 1 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestRegistrationDetails(t *testing.T) {
	raw := json.RawMessage(`{"objectClassName":"domain","ldhName":"EXAMPLE.TEST","status":["active"],
	"events":[{"eventAction":"registration","eventDate":"2015-08-14T00:00:00Z"},{"eventAction":"expiration","eventDate":"2027-08-13T00:00:00Z"}],
	"nameservers":[{"ldhName":"NS1.EXAMPLE.TEST"}],"secureDNS":{"delegationSigned":true},
	"redacted":[{"name":{"description":"Registrant Name"}}],
	"entities":[{"roles":["registrar"],"vcardArray":["vcard",[["version",{},"text","4.0"],["fn",{},"text","Example Registrar"]]],
	"entities":[{"roles":["abuse"],"vcardArray":["vcard",[["email",{},"text","abuse@registrar.test"]]]}]}]}`)
	details := parseRDAP(raw)
	if details == nil || details.Name != "example.test" || details.Registrar != "Example Registrar" || details.AbuseContact != "abuse@registrar.test" ||
		!details.Redacted || details.DNSSEC != "signed" || details.Created == "" || details.Expires == "" || details.Updated != "" {
		t.Fatalf("%+v", details)
	}
	details = parseWhois("Domain Name: EXAMPLE.TEST\r\nRegistrar: Example Registrar\r\nRegistry Expiry Date: 2027-08-13\r\nRegistrant Name: REDACTED FOR PRIVACY\r\nName Server: NS1.EXAMPLE.TEST\r\n")
	if details.Registrar != "Example Registrar" || details.Expires != "2027-08-13" || !details.Redacted || details.Registrant != "" || len(details.NameServers) != 1 {
		t.Fatalf("%+v", details)
	}
}
