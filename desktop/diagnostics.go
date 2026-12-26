package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tracivra/internal/config"
	"tracivra/internal/diagnostic"
	"tracivra/internal/target"
)

const (
	pingProgress  = "ping:progress"
	routeProgress = "route:progress"
)

// TargetInfo is the normalized form of what was typed. Parsing sends nothing.
type TargetInfo struct {
	Display string `json:"display"`
	Value   string `json:"value"`
	Kind    string `json:"kind"`
}

type CompareResult struct {
	Results []diagnostic.DNSResult `json:"results"`
	Summary string                 `json:"summary"`
}

type PingRequest struct {
	Count      int    `json:"count"`
	Continuous bool   `json:"continuous"`
	IntervalMS int    `json:"interval_ms"`
	Family     string `json:"family"`
	Resolver   string `json:"resolver"`
}

// PingUpdate and RouteUpdate carry the caller's run ID so stale events can be dropped.
type PingUpdate struct {
	Run    string                `json:"run"`
	Result diagnostic.PingResult `json:"result"`
}

type RouteUpdate struct {
	Run    string                 `json:"run"`
	Result diagnostic.RouteResult `json:"result"`
}

// PingOutcome keeps "the OS blocked ICMP" apart from "the target did not reply".
type PingOutcome struct {
	Result  diagnostic.PingResult `json:"result"`
	Blocked bool                  `json:"blocked"`
	Error   string                `json:"error"`
}

type RouteOutcome struct {
	Result      diagnostic.RouteResult `json:"result"`
	Blocked     bool                   `json:"blocked"`
	Unsupported bool                   `json:"unsupported"`
	Error       string                 `json:"error"`
}

type RegistrationOutcome struct {
	Result   diagnostic.RegistrationResult `json:"result"`
	NotFound bool                          `json:"not_found"`
	Error    string                        `json:"error"`
}

type DelegationOutcome struct {
	Result diagnostic.DelegationResult `json:"result"`
	Error  string                      `json:"error"`
}

// Diagnostics exposes one method per check. Each takes the call's context, so
// cancelling the call in the window stops the network work.
type Diagnostics struct {
	emit func(name string, data any)
}

func NewDiagnostics() *Diagnostics {
	return &Diagnostics{emit: func(name string, data any) { application.Get().Event.Emit(name, data) }}
}

func (d *Diagnostics) Validate(input string) (TargetInfo, error) {
	t, err := target.Parse(input)
	if err != nil {
		return TargetInfo{}, err
	}
	if t.IP.IsValid() {
		return TargetInfo{Display: t.Display, Value: t.IP.String(), Kind: "ip"}, nil
	}
	return TargetInfo{Display: t.Display, Value: t.Name, Kind: "domain"}, nil
}

// begin parses the target and records it only when the user turned history on.
func begin(input string) (target.Target, config.Settings, error) {
	t, err := target.Parse(input)
	if err != nil {
		return t, config.Settings{}, err
	}
	settings, err := config.Load()
	if err != nil {
		return t, settings, err
	}
	if settings.History {
		name := t.Name
		if t.IP.IsValid() {
			name = t.IP.String()
		}
		err = config.Remember(name)
	}
	return t, settings, err
}

// options maps a resolver name to its address. Custom resolvers keep their saved transport.
func options(settings config.Settings, resolver, transport string) diagnostic.DNSOptions {
	choice := diagnostic.DNSOptions{Resolver: resolver, Transport: transport, Timeout: time.Duration(settings.TimeoutSeconds) * time.Second}
	index := slices.IndexFunc(settings.CustomResolvers, func(c config.CustomResolver) bool { return c.Name == resolver })
	if index >= 0 {
		choice.Resolver, choice.Transport = settings.CustomResolvers[index].Endpoint, settings.CustomResolvers[index].Transport
	}
	return choice
}

func (d *Diagnostics) DNS(ctx context.Context, input, record, resolver, transport string) (diagnostic.DNSResult, error) {
	t, settings, err := begin(input)
	if err != nil {
		return diagnostic.DNSResult{}, err
	}
	result := diagnostic.QueryDNS(ctx, t, record, options(settings, resolver, transport))
	result.Resolver = resolver
	return result, ctx.Err()
}

func (d *Diagnostics) Compare(ctx context.Context, input, record string, resolvers []string) (CompareResult, error) {
	t, settings, err := begin(input)
	if err != nil {
		return CompareResult{}, err
	}
	if len(resolvers) < 2 || len(resolvers) > 8 {
		return CompareResult{}, fmt.Errorf("choose between two and eight resolvers")
	}
	choices := make([]diagnostic.DNSOptions, len(resolvers))
	for i, resolver := range resolvers {
		choices[i] = options(settings, resolver, "udp")
	}
	results := diagnostic.CompareDNSWith(ctx, t, record, choices)
	for i := range results {
		results[i].Resolver = resolvers[i]
	}
	return CompareResult{Results: results, Summary: diagnostic.ComparisonSummary(results)}, ctx.Err()
}

func (d *Diagnostics) Delegation(ctx context.Context, input, record string) (DelegationOutcome, error) {
	t, _, err := begin(input)
	if err != nil {
		return DelegationOutcome{}, err
	}
	result, err := diagnostic.TraceDelegation(ctx, t, record)
	return DelegationOutcome{Result: result, Error: message(err)}, ctx.Err()
}

func (d *Diagnostics) Registration(ctx context.Context, input string, whois bool) (RegistrationOutcome, error) {
	t, _, err := begin(input)
	if err != nil {
		return RegistrationOutcome{}, err
	}
	result, err := diagnostic.Registration(ctx, t, whois)
	return RegistrationOutcome{Result: result, NotFound: diagnostic.IsRegistrationNotFound(err), Error: message(err)}, ctx.Err()
}

func (d *Diagnostics) Ping(ctx context.Context, run, input string, request PingRequest) (PingOutcome, error) {
	t, settings, err := begin(input)
	if err != nil {
		return PingOutcome{}, err
	}
	choice := diagnostic.DefaultPingOptions()
	choice.Count, choice.Continuous, choice.Family = request.Count, request.Continuous, request.Family
	choice.Interval = time.Duration(request.IntervalMS) * time.Millisecond
	choice.Resolver = pingResolver(settings, request.Resolver)
	result, err := diagnostic.RunPing(ctx, t, choice, func(snapshot diagnostic.PingResult) {
		d.emit(pingProgress, PingUpdate{Run: run, Result: snapshot})
	})
	return PingOutcome{Result: result, Blocked: errors.Is(err, diagnostic.ErrICMPUnavailable), Error: message(err)}, ctx.Err()
}

func (d *Diagnostics) Route(ctx context.Context, run, input, family, resolver string) (RouteOutcome, error) {
	t, settings, err := begin(input)
	if err != nil {
		return RouteOutcome{}, err
	}
	choice := diagnostic.DefaultRouteOptions()
	choice.Family, choice.Resolver = family, pingResolver(settings, resolver)
	result, err := diagnostic.TraceRoute(ctx, t, choice, func(snapshot diagnostic.RouteResult) {
		d.emit(routeProgress, RouteUpdate{Run: run, Result: snapshot})
	})
	return RouteOutcome{
		Result: result, Blocked: errors.Is(err, diagnostic.ErrICMPUnavailable),
		Unsupported: errors.Is(err, diagnostic.ErrRouteUnsupported), Error: message(err),
	}, ctx.Err()
}

// pingResolver falls back to the system for resolvers that cannot answer over plain UDP.
func pingResolver(settings config.Settings, resolver string) string {
	choice := options(settings, resolver, "udp")
	if choice.Transport != "udp" && choice.Resolver != "system" {
		return "system"
	}
	return choice.Resolver
}

func (d *Diagnostics) TCP(ctx context.Context, input string, port int, family string) (diagnostic.TCPResult, error) {
	t, _, err := begin(input)
	if err != nil {
		return diagnostic.TCPResult{}, err
	}
	return diagnostic.TCPConnect(ctx, t, port, family, "system")
}

// Health also tries the given DKIM selectors, which DNS cannot list.
func (d *Diagnostics) Health(ctx context.Context, input string, selectors []string) (diagnostic.HealthResult, error) {
	t, _, err := begin(input)
	if err != nil {
		return diagnostic.HealthResult{}, err
	}
	return diagnostic.Health(ctx, t, selectors)
}

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
