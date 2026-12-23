# Vanam HostProbe

Read [HOSTPROBE_PROJECT_SPEC.md](HOSTPROBE_PROJECT_SPEC.md) before implementing changes. It defines the product scope, architecture, milestones, and acceptance criteria. HostProbe is a Go CLI and Bubble Tea TUI for single-target DNS, registration, and local reachability diagnostics.

## Build order

1. Inspect the checkout and identify the current milestone. Before initial implementation, create `PLAN.md` covering architecture, dependencies, platform-specific ICMP decisions, risks, milestones, and testing.
2. Implement Milestone 0 first. Set up the Go module, configuration, logging, Cobra CLI, Bubble Tea shell, target validation, injectable service interfaces, baseline tests, and native CI. Verify CLI help and version, target validation, and navigation between placeholder views.
3. Follow the remaining milestones in order. Implement DNS and resolver comparison, then RDAP and WHOIS, then local ICMP, then output polish and release packaging. Use the spec's exit criteria to close each milestone.
4. Verify dependency versions, licenses, maintenance, API compatibility, and target platform support before selecting dependencies. Pin versions in `go.mod` and track `go.sum`.

## Implementation rules

- Keep CLI and TUI presentation separate from DNS, registration, and probe implementations. Pass contexts through service calls. Run network operations outside Bubble Tea's `Update` and `View` paths with bounded concurrency, timeouts, and cancellation.
- Share typed target normalization across entry points. Parse URL hosts without fetching the URL, handle IPv4 and IPv6, convert IDNs to ASCII for network requests, and reject malformed input before starting an operation.
- Use the system resolver by default. Disclose the selected public resolvers and require explicit selection before sending queries to them. Distinguish empty answers, NXDOMAIN, timeouts, and other failures.
- Discover authoritative RDAP services through the IANA bootstrap registries. Bound response sizes and WHOIS referrals, and preserve distinctions between unavailable, redacted, unsupported, and not-found data.
- Keep ICMP behind native platform backends and use finite probes by default. Label DNS query RTT, local ICMP RTT, and TCP connect time separately. Show the address and family used for domain ping. Report unsupported or blocked ICMP explicitly.
- Make only the outbound requests needed for the user's action. Keep telemetry and persistent query history off by default. Stay within the spec's single-target diagnostic scope.

## Build and verify

After the Go module exists, format changed Go files with `gofmt -w`, then run these commands from the repository root:

```text
go test ./...
go vet ./...
go build ./cmd/hostprobe
```

Keep routine tests deterministic with fixtures, local test servers, and injected fake services. Run tests and builds on native Windows, Linux, and macOS CI runners. Use cross-compilation to verify additional build targets and native runs to verify runtime behavior. At each milestone, report what changed, checks run, known limitations, and the next milestone.
