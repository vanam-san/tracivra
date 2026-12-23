package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"hostprobe/internal/target"
)

type PingOptions struct {
	Count             int
	Interval, Timeout time.Duration
	Size              int
	Family            string
	Resolver          string
}

func DefaultPingOptions() PingOptions {
	return PingOptions{Count: 4, Interval: time.Second, Timeout: 2 * time.Second, Size: 32, Family: "auto", Resolver: "system"}
}

type PingSample struct {
	Sequence int    `json:"sequence"`
	RTT      string `json:"rtt,omitempty"`
	Status   string `json:"status"`
}

type PingResult struct {
	Address  string       `json:"address"`
	Resolver string       `json:"resolver,omitempty"`
	Source   string       `json:"source"`
	Samples  []PingSample `json:"samples"`
	Sent     int          `json:"sent"`
	Received int          `json:"received"`
	Lost     int          `json:"lost"`
	Loss     float64      `json:"loss_percent"`
	Min      string       `json:"min,omitempty"`
	Mean     string       `json:"mean,omitempty"`
	Median   string       `json:"median,omitempty"`
	Max      string       `json:"max,omitempty"`
	Jitter   string       `json:"jitter,omitempty"`
}

func (r PingResult) String() string {
	var lines []string
	lines = append(lines, "ICMP from "+r.Source+" to "+r.Address)
	if r.Resolver != "" {
		lines = append(lines, "Address resolved via "+r.Resolver)
	}
	for _, sample := range r.Samples {
		lines = append(lines, fmt.Sprintf("#%d  %s  %s", sample.Sequence, sample.Status, sample.RTT))
	}
	lines = append(lines, fmt.Sprintf("%d sent, %d received, %d lost (%.1f%%)", r.Sent, r.Received, r.Lost, r.Loss))
	if r.Received > 0 {
		lines = append(lines, fmt.Sprintf("RTT min/mean/median/max: %s / %s / %s / %s", r.Min, r.Mean, r.Median, r.Max))
	}
	if r.Jitter != "" {
		lines = append(lines, "Jitter (mean successive RTT difference): "+r.Jitter)
	}
	return strings.Join(lines, "\n")
}

type pingBackend func(context.Context, netip.Addr, []byte, int) (time.Duration, bool, error)

func Ping(ctx context.Context, t target.Target, options PingOptions) (PingResult, error) {
	return RunPing(ctx, t, options, nil)
}

func RunPing(ctx context.Context, t target.Target, options PingOptions, update func(PingResult)) (PingResult, error) {
	return runPing(ctx, t, options, echo, update)
}

func runPing(ctx context.Context, t target.Target, options PingOptions, backend pingBackend, update func(PingResult)) (result PingResult, err error) {
	if options.Count < 1 || options.Count > 60 || options.Interval < 100*time.Millisecond || options.Interval > time.Minute ||
		options.Timeout < time.Millisecond || options.Timeout > 5*time.Second || options.Size < 8 || options.Size > 1200 {
		return result, fmt.Errorf("use count 1–60, interval 100ms–1m, timeout 1ms–5s, and payload 8–1200 bytes")
	}
	if options.Family != "auto" && options.Family != "4" && options.Family != "6" {
		return result, fmt.Errorf("family must be auto, 4, or 6")
	}
	address := t.IP.Unmap()
	if !address.IsValid() {
		address, err = resolvePing(ctx, t, options)
		if err != nil {
			return result, err
		}
		result.Resolver = options.Resolver
	}
	if (options.Family == "4" && !address.Is4()) || (options.Family == "6" && !address.Is6()) {
		return result, fmt.Errorf("target does not match the selected address family")
	}
	if address.IsMulticast() || address.IsUnspecified() || address.String() == "255.255.255.255" {
		return result, fmt.Errorf("ping requires a unicast destination")
	}
	result.Address, result.Source = address.String(), "local machine"
	var times []time.Duration
	defer func() { result.summarize(times) }()
	for seq := 1; seq <= options.Count; seq++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		probe, cancel := context.WithTimeout(ctx, options.Timeout)
		rtt, sent, err := backend(probe, address, make([]byte, options.Size), seq)
		cancel()
		if !sent {
			return result, err
		}
		result.Sent++
		sample := PingSample{Sequence: seq, Status: "reply"}
		if err == nil {
			times = append(times, rtt)
			sample.RTT = formatRTT(rtt)
		} else {
			sample.Status = err.Error()
		}
		result.Samples = append(result.Samples, sample)
		if update != nil {
			snapshot := result
			snapshot.summarize(append([]time.Duration(nil), times...))
			update(snapshot)
		}
		if seq < options.Count {
			timer := time.NewTimer(options.Interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return result, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return result, ctx.Err()
}

func resolvePing(ctx context.Context, t target.Target, options PingOptions) (netip.Addr, error) {
	if options.Resolver == "system" {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		family := "ip"
		if options.Family != "auto" {
			family += options.Family
		}
		addresses, err := net.DefaultResolver.LookupNetIP(ctx, family, t.Name)
		if err != nil {
			return netip.Addr{}, fmt.Errorf("resolve target: %w", err)
		}
		if len(addresses) > 0 {
			return addresses[0].Unmap(), nil
		}
	} else {
		records := []string{"A", "AAAA"}
		if options.Family == "4" {
			records = records[:1]
		} else if options.Family == "6" {
			records = records[1:]
		}
		var status []string
		for _, record := range records {
			result := LookupDNS(ctx, t, record, options.Resolver, "udp")
			status = append(status, record+": "+result.Status)
			for _, answer := range result.Answers {
				fields := strings.Fields(answer)
				if len(fields) == 5 && fields[3] == record {
					if address, err := netip.ParseAddr(fields[4]); err == nil {
						return address.Unmap(), nil
					}
				}
			}
		}
		return netip.Addr{}, fmt.Errorf("no usable address from %s (%s)", options.Resolver, strings.Join(status, ", "))
	}
	return netip.Addr{}, fmt.Errorf("no usable address from the system resolver")
}

func (r *PingResult) summarize(times []time.Duration) {
	r.Received = len(times)
	r.Lost = r.Sent - r.Received
	if r.Sent > 0 {
		r.Loss = float64(r.Lost) * 100 / float64(r.Sent)
	}
	if len(times) == 0 {
		return
	}
	var total, variation time.Duration
	for i, value := range times {
		total += value
		if i > 0 {
			variation += max(value-times[i-1], times[i-1]-value)
		}
	}
	if len(times) > 1 {
		r.Jitter = formatRTT(variation / time.Duration(len(times)-1))
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	n := len(times)
	r.Min, r.Max = formatRTT(times[0]), formatRTT(times[n-1])
	r.Mean, r.Median = formatRTT(total/time.Duration(n)), formatRTT((times[(n-1)/2]+times[n/2])/2)
}

func formatRTT(value time.Duration) string {
	if value == 0 {
		return "0ms"
	}
	return value.Round(time.Microsecond).String()
}

var errEchoTimeout = errors.New("timeout")
