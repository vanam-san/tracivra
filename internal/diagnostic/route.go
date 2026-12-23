package diagnostic

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"tracivra/internal/target"
)

// ErrRouteUnsupported marks systems without an unprivileged route backend.
var ErrRouteUnsupported = errors.New("route tracing is not supported on this system")

type RouteOptions struct {
	MaxHops  int
	Probes   int
	Timeout  time.Duration
	Family   string
	Resolver string
}

func DefaultRouteOptions() RouteOptions {
	return RouteOptions{MaxHops: 30, Probes: 3, Timeout: time.Second, Family: "auto", Resolver: "system"}
}

type RouteHop struct {
	TTL          int     `json:"ttl"`
	Address      string  `json:"address,omitempty"`
	Sent         int     `json:"sent"`
	Received     int     `json:"received"`
	NoReply      float64 `json:"no_reply_percent"`
	MedianMillis float64 `json:"median_ms,omitempty"`
	Reached      bool    `json:"reached,omitempty"`
}

type RouteResult struct {
	Address  string     `json:"address"`
	Resolver string     `json:"resolver,omitempty"`
	Hops     []RouteHop `json:"hops"`
	Reached  bool       `json:"reached"`
	Note     string     `json:"note,omitempty"`
}

func (r RouteResult) String() string {
	lines := []string{"ICMP route from local machine to " + r.Address}
	for _, hop := range r.Hops {
		if hop.Received == 0 {
			lines = append(lines, fmt.Sprintf("%2d  no reply", hop.TTL))
			continue
		}
		lines = append(lines, fmt.Sprintf("%2d  %s  %.1f ms median  %.0f%% no reply", hop.TTL, hop.Address, hop.MedianMillis, hop.NoReply))
	}
	if r.Note != "" {
		lines = append(lines, r.Note)
	}
	return strings.Join(lines, "\n")
}

type hopReply struct {
	address netip.Addr
	rtt     time.Duration
	reached bool
}

type hopBackend func(ctx context.Context, address netip.Addr, payload []byte, ttl, sequence int) (hopReply, error)

// Six silent hops in a row usually means a firewall, so stop there.
const maxSilentHops = 6

func TraceRoute(ctx context.Context, t target.Target, options RouteOptions, update func(RouteResult)) (RouteResult, error) {
	return traceRoute(ctx, t, options, probeHop, update)
}

func traceRoute(ctx context.Context, t target.Target, options RouteOptions, backend hopBackend, update func(RouteResult)) (RouteResult, error) {
	var result RouteResult
	if options.MaxHops < 1 || options.MaxHops > 64 || options.Probes < 1 || options.Probes > 10 || options.Timeout < 10*time.Millisecond || options.Timeout > 5*time.Second {
		return result, fmt.Errorf("use 1–64 hops, 1–10 probes, and a timeout of 10ms–5s")
	}
	address, resolver, err := destination(ctx, t, options.Family, options.Resolver)
	if err != nil {
		return result, err
	}
	result.Address, result.Resolver = address.String(), resolver
	silent, sequence := 0, 0
	for ttl := 1; ttl <= options.MaxHops; ttl++ {
		hop := RouteHop{TTL: ttl}
		var times []time.Duration
		for range options.Probes {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			sequence++
			payload := make([]byte, 32)
			if _, err := rand.Read(payload); err != nil {
				return result, err
			}
			probe, cancel := context.WithTimeout(ctx, options.Timeout)
			reply, err := backend(probe, address, payload, ttl, sequence)
			cancel()
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			if err != nil && !errors.Is(err, errEchoTimeout) {
				return result, err
			}
			hop.Sent++
			if err == nil {
				hop.Received++
				hop.Address = reply.address.String()
				hop.Reached = hop.Reached || reply.reached
				times = append(times, reply.rtt)
			}
		}
		hop.NoReply = float64(hop.Sent-hop.Received) * 100 / float64(hop.Sent)
		if len(times) > 0 {
			slices.Sort(times)
			hop.MedianMillis = millis((times[(len(times)-1)/2] + times[len(times)/2]) / 2)
			silent = 0
		} else {
			silent++
		}
		result.Hops = append(result.Hops, hop)
		result.Reached = hop.Reached
		if update != nil {
			snapshot := result
			snapshot.Hops = slices.Clone(result.Hops)
			update(snapshot)
		}
		if hop.Reached {
			return result, nil
		}
		if silent == maxSilentHops {
			result.Note = fmt.Sprintf("Stopped after %d hops in a row without a reply. A firewall may block probes; this does not mean the host is down.", silent)
			return result, nil
		}
	}
	result.Note = fmt.Sprintf("The destination did not reply within %d hops.", options.MaxHops)
	return result, nil
}
