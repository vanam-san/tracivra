# Vanam Tracivra — Project Specification

**Product name:** Vanam Tracivra  
**Suggested command/binary:** `tracivra`  
**Product type:** Cross-platform domain/IP lookup and reachability workbench  
**Target OS:** Windows 10/11 and Linux (Ubuntu and Fedora). macOS is not a target for now.  
**Primary language:** Go  
**TUI framework:** Bubble Tea  
**Desktop framework:** Wails 3 with Vue, Tailwind CSS, and shadcn-vue  
**Specification status:** Build-ready project brief for Claude Code / Codex

---

## 0. Instructions for Claude Code / Codex

You are the senior Go engineer implementing **Vanam Tracivra (`tracivra`)**. Read this specification before changing files.

1. Inspect the repository and existing code before making changes. If it is empty, initialize a clean Go module and create the structure described below.
2. Create `PLAN.md` before implementation. Record the architecture, dependency choices, platform-specific ping decisions, milestones, risks, and test strategy. Then implement Milestone 0; do not stop after writing the plan.
3. Work in small, compiling increments. Run `gofmt`, `go test ./...`, `go vet ./...`, and native builds after meaningful changes. Add linting once configured.
4. Do not fabricate DNS records, WHOIS/RDAP fields, ping replies, latency values, resolver status, or registration data. Represent unavailable, filtered, redacted, unsupported, timed-out, and not-found states distinctly.
5. Do not claim that a public DNS provider pings a target on the user's behalf. DNS queries sent to Google/Cloudflare/Quad9 measure the client's DNS-query round-trip time to that resolver. ICMP ping is sent from the machine running Tracivra to the target. These are separate measurements and must be labelled separately in UI and output.
6. Public resolver comparison must be opt-in per query or clearly indicated in settings. Do not silently send user-entered hostnames to third-party DNS providers. Show which resolver(s) will receive the query.
7. Prefer RDAP for domain/IP registration lookup, using the IANA bootstrap registries to find the authoritative service. Offer classic WHOIS over TCP port 43 as a fallback when RDAP is unavailable or when the user explicitly requests raw WHOIS. Do not hardcode one universal RDAP or WHOIS server.
8. Keep platform-specific ICMP implementations behind an interface. Do not rely on parsing the output of the host operating system's `ping` command as the primary implementation. A TCP-connect test may be offered as a separate fallback, but never label it ICMP ping.
9. Keep DNS/RDAP/WHOIS/network operations off Bubble Tea's `Update` and `View` paths. Use cancellable workers, bounded channels, timeouts, and explicit cancellation.
10. Avoid unnecessary dependencies. Verify current versions, API compatibility, licensing, maintenance status, and Windows/Linux support before choosing dependencies. Pin selected versions in `go.mod` and commit `go.sum`.
11. Do not store queried domains, IPs, or registration responses by default. If optional history is implemented, make it opt-in, local-only, clearable, and documented.
12. At the end of each milestone, summarize files changed, tests run, known limitations, and the next milestone.

**Definition of success:** a polished, fast, honest domain/IP troubleshooting desktop app, TUI, and CLI that runs natively on Windows and Linux without requiring administrator privileges for ordinary DNS, RDAP, or supported unprivileged ping operations.

---

## 1. Product vision

Tracivra is a focused, single-target investigation tool. A user enters a domain name, hostname, IPv4 address, or IPv6 address and can quickly answer:

- What DNS records does this name have?
- Do Google Public DNS, Cloudflare, Quad9, and my system resolver return the same answer?
- How long does each DNS resolver take to answer?
- Who is the domain or IP network registered through, and what registration details are publicly available?
- Can my machine reach the host with ICMP, and what are the latency and packet-loss statistics?
- If the target is a domain, which resolved IP address is being pinged?

Tracivra combines three primary workflows:

1. **DNS Lookup & Resolver Compare** — query DNS record types using the system resolver or selected public resolvers.
2. **Registration Lookup** — RDAP-first domain and IP registration lookup, with legacy WHOIS fallback.
3. **Ping & Reachability** — ICMP ping from the local machine to a supplied IP or to IPs resolved for a domain.

### Target users

- Developers investigating domain and connectivity issues.
- System and network administrators.
- Homelab operators.
- Security and infrastructure engineers performing authorized diagnostics.
- Users who want a compact alternative to switching between `dig`, `nslookup`, `whois`, and `ping`.

### Product principles

1. **Cross-platform first:** Windows and Linux are first-class targets.
2. **One target, several views:** all modules operate on the same normalized domain/IP input.
3. **Measurements must be honest:** resolver RTT, ICMP RTT, and TCP-connect time are different metrics.
4. **Privacy by default:** no telemetry, no background lookups, no persistent query history by default.
5. **Least privilege:** ordinary lookups should work as a standard user; explain when ICMP permissions or OS policy prevent ping.
6. **Read-only:** Tracivra does not modify DNS settings, network configuration, or domain registration.
7. **Fast and keyboard-first:** responsive TUI, cancellable tasks, clear progress and error states.

---

## 2. Important product clarification: DNS resolver tests vs ping

The phrase “ping from Google DNS / Cloudflare DNS” is technically ambiguous. Google Public DNS (`8.8.8.8`) and Cloudflare DNS (`1.1.1.1`) are recursive DNS resolvers; they answer DNS questions. They do not provide a general-purpose feature that sends ICMP ping packets from their infrastructure to an arbitrary user-entered host.

Tracivra must provide these separate tests:

### A. Public DNS resolver response test

For an entered domain, send the same DNS question to selected resolvers, for example:

| Resolver | IPv4 address | Purpose |
|---|---|---|
| Google Public DNS | `8.8.8.8`, `8.8.4.4` | DNS answer and query RTT |
| Cloudflare | `1.1.1.1`, `1.0.0.1` | DNS answer and query RTT |
| Quad9 | `9.9.9.9`, `149.112.112.112` | DNS answer and query RTT |
| System resolver | OS-configured resolver | Compare with the user's normal DNS path |
| Custom resolver | User supplied | Optional troubleshooting |

Display DNS response code, answer records, TTL, and elapsed query time. Label elapsed time **DNS query RTT to resolver**, not ping latency. The request originates on the user's machine. Provider addresses should be configurable rather than permanently assumed to be exhaustive; include IPv6 resolver addresses in provider metadata where appropriate.

### B. Local ICMP ping to the target

- If the input is an IP address, ping that IP directly.
- If the input is a domain, resolve it using the selected resolver and ping the returned IPv4/IPv6 address or addresses.
- Display which resolver produced each address and which address is currently being pinged.
- Allow the user to choose IPv4, IPv6, or automatic selection.

### C. Optional ping to DNS resolver IPs

Allow the user to ping `8.8.8.8`, `1.1.1.1`, or other resolver IPs directly. This measures reachability from the local machine to that resolver IP. Keep this clearly distinct from DNS query RTT.

### D. Remote/global ping is not part of v1

A true test originating from remote locations requires a remote probe service, user-operated agents, or a third-party API. Do not pretend local ping or resolver response time represents a remote vantage-point ping. A remote-probe integration can be a future opt-in feature with its own provider disclosure and data-handling review.

---

## 3. Scope and non-goals

### In scope for v1

- A desktop app with Overview, DNS, Resolver Compare, Registration, Ping and Route, Domain Health, and Settings views.
- Domain health covers MX, SPF, DKIM, DMARC, the TLS certificate on port 443, delegation, DNSSEC, and CAA, with a suggested fix for each problem.
- Route tracing, DNS delegation tracing, domain health checks, TCP connect tests, DNS over TLS, and DNS over HTTPS.
- One TUI application with Overview, DNS, Resolver Compare, Registration, Ping, and Settings/Help views.
- Domain, hostname, IPv4, IPv6, and URL-to-host normalization.
- DNS lookups for A, AAAA, CNAME, MX, NS, TXT, SOA, SRV, CAA, and PTR where applicable.
- System resolver, Google Public DNS, Cloudflare, Quad9, and custom resolver selection.
- DNS response timing and side-by-side answer comparison.
- RDAP lookup for registered domains and IP networks using IANA bootstrap information.
- Legacy WHOIS lookup fallback, including raw response view.
- ICMP ping with count, interval, timeout, payload size, IPv4/IPv6 selection, and packet-loss/latency summary.
- Domain-to-IP resolution followed by local ping.
- Optional direct ping to selected public DNS resolver IPs.
- CLI commands and JSON output for automation.
- Windows and Linux CLI builds for amd64 and arm64, and desktop packages for amd64.

### Explicitly out of scope for v1

- Remote ping from Google, Cloudflare, or other DNS resolver infrastructure.
- A global network of probe agents.
- Full network packet capture or PCAP analysis; that belongs to Vanam Network Tools (`netkit`).
- Port scanning, vulnerability scanning, or exploit functionality.
- Changing the machine's DNS configuration.
- Domain purchasing, registration, renewal, or availability guarantees.
- Guaranteeing that WHOIS/RDAP exposes private registrant contact information.
- GeoIP location as a core feature.
- A hosted web service, or a GUI served to a web browser. The desktop app is a local window and is in scope.
- macOS builds, for now.

---

## 4. Platform support contract

### Required release targets

| OS | Architectures | Artifact |
|---|---|---|
| Windows 10/11 | amd64, arm64 | `tracivra.exe` in `.zip` |
| Linux | amd64, arm64 | `tracivra` in `.tar.gz` |
| Windows desktop | amd64 | Per-user installer (`.exe`) |
| Ubuntu 24.04+ desktop | amd64 | `.deb` |
| Fedora desktop | x86_64 | `.rpm` |

Native CI jobs must execute tests on Windows and Linux. Cross-compilation alone is not proof of runtime compatibility.

### Cross-platform ping requirements

Implement a `PingBackend` interface and select a native implementation by platform/build tags.

- **Windows:** evaluate the Windows ICMP APIs (`IcmpSendEcho` and the IPv6 equivalent) through supported Go system bindings. Do not require Npcap for ordinary ping.
- **Linux:** prefer unprivileged ICMP datagram sockets when enabled by system policy; report when the kernel's ping socket policy prevents use. Do not silently elevate or invoke `sudo`.
- **Fallback:** an optional TCP connect probe to a user-selected port may be provided as a separate test. Label it `TCP connect time`, not ICMP ping.
- Never parse localized `ping.exe`, `/sbin/ping`, or other command output as the primary implementation. An explicitly documented compatibility fallback may be considered only if native APIs cannot meet a platform requirement.

All implementations must support cancellation, deadlines, sequence numbers, and consistent result structures. TTL/hop-limit reporting is optional in v1 and must be marked unsupported where unavailable.

---

## 5. User experience and TUI specification

### Main layout

Use a compact terminal-first UI with a persistent target field and top-level tabs:

- `Overview`
- `DNS Lookup`
- `Resolver Compare`
- `Registration`
- `Ping`
- `Settings / Help`

The title bar should show `TRACIVRA`, current target, and a status indicator. Use the shared Bubble Tea/Lip Gloss visual language, but do not rely on color alone to communicate success or errors.

### Overview screen

For the current target show:

- Normalized hostname/IP and input type.
- Resolved A/AAAA records (if applicable).
- System resolver status.
- Selected public-resolver comparison summary, if requested.
- Registration lookup status.
- Latest ping status and summary, if requested.
- Clear actions to open DNS, Registration, or Ping views.

Do not automatically trigger every external query on startup. The user must initiate lookups or explicitly enable an opt-in “run selected checks” action.

### DNS Lookup screen

Controls:

- Target name/IP.
- Record type selector.
- Resolver selector: System, Google, Cloudflare, Quad9, Custom.
- Transport selector: UDP, TCP, and DoH where implemented.
- Timeout and retry settings.
- `Lookup` and `Cancel` actions.

Results table:

| Name | Type | TTL | Value | Resolver |
|---|---|---:|---|---|

Also show query start/end time, elapsed time, transport, response code (NOERROR, NXDOMAIN, SERVFAIL, REFUSED, timeout, etc.), truncation/TC status, and any DNSSEC-related status if explicitly checked.

### Resolver Compare screen

- Query the same name and record type against selected resolver providers concurrently, with a configurable concurrency limit.
- Show each provider's status, response code, DNS query RTT, answer set, and TTL.
- Highlight answer differences without declaring one provider “correct” solely because it differs.
- Display timeout separately from NXDOMAIN or an empty answer.
- Allow comparison of A and AAAA records independently.
- Offer an optional repeated test (for example, 5 or 10 samples) and show min/median/average/max query RTT. Do not call this ICMP ping.

Default providers for v1:

| Provider | IPv4 primary | IPv4 secondary |
|---|---|---|
| Google Public DNS | `8.8.8.8` | `8.8.4.4` |
| Cloudflare | `1.1.1.1` | `1.0.0.1` |
| Quad9 | `9.9.9.9` | `149.112.112.112` |

Include provider IPv6 addresses in configuration and provider metadata. Provide a custom resolver option. Keep addresses in one provider registry/config file rather than scattering literals throughout code.

### Registration screen

- Detect whether the target is a domain or IP address.
- For domains, use RDAP bootstrap lookup to find an authoritative RDAP service.
- For IPs, use the IP RDAP bootstrap registry to locate the responsible registry service.
- Show registrar/registry, status, events (creation/updated/expiry when published), nameservers, entities/roles, network range and abuse contact where returned.
- Clearly show redacted, privacy-protected, omitted, and unsupported fields.
- Provide a structured view and optional raw JSON/raw WHOIS response view.
- Add a `Copy` action for relevant fields and source URLs.
- Show source service, query time, and link/URL used.

### Ping screen

Controls:

- Target domain or IP.
- For a domain: resolver used for initial resolution.
- IPv4, IPv6, or Auto.
- Ping count (finite count by default; optional continuous mode).
- Interval and timeout.
- Payload size (within safe platform limits).
- Optional TTL/hop limit if supported.
- `Start`, `Stop`, and `Clear` actions.

Live result table:

| Seq | Address | Status | RTT | TTL/Hop Limit |
|---:|---|---|---:|---:|

Summary:

- Packets sent/received/lost.
- Packet loss percentage.
- Minimum, average, median, and maximum RTT.
- Jitter estimate (document its calculation).
- Address family and target address.
- Probe source: `local machine`.

For multi-address domains, allow the user to choose one address or run a bounded test against each returned address sequentially. Do not create unbounded parallel ICMP traffic.

### Keyboard shortcuts

- `Tab` / `Shift+Tab`: move focus.
- `1`–`6`: switch main views when focus is not inside a text input.
- `Enter`: activate selected action/row.
- `/`: focus target/search field where appropriate.
- `r`: rerun current lookup/test.
- `Esc`: cancel current operation or close detail panel.
- `?`: help.
- `q`: quit, with confirmation if a probe is running.

Shortcuts must not intercept normal text entry.

---

## 6. CLI specification

The TUI is the primary experience, but the CLI must be useful for scripting. Use Cobra or a comparably maintained CLI framework after dependency review.

Suggested commands:

```bash
# Launch the interactive TUI
tracivra
tracivra example.com
tracivra 1.1.1.1

# DNS lookup
tracivra dns example.com --type A --resolver system
tracivra dns example.com --type AAAA --resolver cloudflare
tracivra dns example.com --type MX --resolver google --json

# Compare answers from public resolvers
tracivra dns compare example.com --type A --providers google,cloudflare,quad9

# Registration information (RDAP-first, WHOIS fallback)
tracivra registration example.com
tracivra registration 1.1.1.1 --json
tracivra whois example.com --raw

# Local ICMP ping to a supplied IP or domain
tracivra ping example.com --resolver cloudflare --count 10
tracivra ping 1.1.1.1 --count 20 --interval 1s

# Ping public resolver IPs directly from this machine
tracivra ping-resolvers --providers google,cloudflare,quad9 --count 5

# DNS query RTT repeated samples (not ICMP)
tracivra dns benchmark example.com --type A --providers google,cloudflare --samples 10 --json
```

CLI requirements:

- Consistent exit codes for invalid input, timeout, DNS failure, registration failure, and ping loss.
- `--json` output must be stable, documented, and machine-readable.
- Human-readable mode should be concise and avoid terminal escape sequences when stdout is not a TTY.
- Support `--timeout`, `--count`, `--interval`, `--resolver`, `--type`, and `--family` where appropriate.
- Do not print secrets or environment variables.
- Respect Ctrl+C and cancel in-flight requests.

---

## 7. Architecture

Use a modular, layered architecture. Keep the UI independent of DNS protocol details, RDAP schemas, WHOIS transport, and platform ping APIs.

```text
        Wails desktop app / Bubble Tea TUI / Cobra CLI
                              |
                        Application Service
                              |
       +----------------------+----------------------+
       |                      |                      |
   DNS Service          Registration Service     Probe Service
       |                      |                      |
   Resolver Registry      RDAP Client             Ping Backend
   DNS Client             Bootstrap Cache        TCP Probe (optional)
   Answer Comparator      WHOIS Fallback              |
       |                      |                      |
       +----------------------+----------------------+
                              |
                    Shared Models / Config
                              |
                    Windows / Linux Backends
```

### Suggested repository structure

```text
tracivra/
├── cmd/
│   └── tracivra/
│       └── main.go
├── internal/
│   ├── app/
│   │   ├── app.go
│   │   └── services.go
│   ├── target/
│   │   ├── normalize.go
│   │   ├── validate.go
│   │   └── idna.go
│   ├── dnslookup/
│   │   ├── client.go
│   │   ├── records.go
│   │   ├── compare.go
│   │   ├── providers.go
│   │   └── transport/
│   │       ├── udp_tcp.go
│   │       └── doh.go
│   ├── registration/
│   │   ├── service.go
│   │   ├── rdap.go
│   │   ├── bootstrap.go
│   │   ├── whois.go
│   │   └── models.go
│   ├── probe/
│   │   ├── ping.go
│   │   ├── stats.go
│   │   ├── backend.go
│   │   ├── backend_windows.go
│   │   ├── backend_linux.go
│   │   └── tcp.go
│   ├── ui/
│   │   ├── model.go
│   │   ├── views/
│   │   ├── components/
│   │   └── styles/
│   ├── cli/
│   │   ├── root.go
│   │   ├── dns.go
│   │   ├── registration.go
│   │   └── ping.go
│   ├── config/
│   │   └── config.go
│   └── output/
│       ├── json.go
│       └── text.go
├── testdata/
│   ├── rdap/
│   ├── whois/
│   └── dns/
├── .github/workflows/
├── go.mod
├── go.sum
├── README.md
├── PLAN.md
├── LICENSE
└── .goreleaser.yaml
```

### Core interfaces (illustrative)

```go
type DNSClient interface {
    Lookup(ctx context.Context, q DNSQuery) (DNSResult, error)
}

type RegistrationClient interface {
    LookupDomain(ctx context.Context, domain string) (RegistrationResult, error)
    LookupIP(ctx context.Context, ip netip.Addr) (RegistrationResult, error)
}

type PingBackend interface {
    Ping(ctx context.Context, target netip.Addr, opts PingOptions) (<-chan PingResult, error)
}
```

Refine these interfaces as needed, but keep UI code dependent on interfaces and domain models rather than operating-system implementation details.

---

## 8. Domain/IP normalization and validation

Accept:

- `example.com`
- `www.example.com`
- `https://example.com/path` (extract hostname; do not make an HTTP request)
- IPv4 address
- IPv6 address, including bracketed form when supplied in a URL

Rules:

- Trim whitespace and normalize Unicode domain names to IDNA ASCII for DNS and registration requests; preserve the display form for the UI.
- Remove URL scheme, path, query, fragment, and port only when parsing an explicitly supplied URL/host:port input. Do not accidentally treat a colon in an IPv6 address as a port separator.
- Reject malformed labels, invalid IP literals, control characters, and empty hostnames with actionable messages.
- Do not resolve or query a hostname until the user requests an operation.
- Keep domain and IP targets typed in a shared `Target` model.
- For an IP input, DNS A/AAAA record lookup is not applicable; offer reverse PTR lookup instead.

---

## 9. DNS implementation requirements

### Record support

MVP:

- A
- AAAA
- CNAME
- MX
- NS
- TXT
- SOA
- PTR

Next iteration:

- SRV
- CAA
- HTTPS/SVCB
- DNSSEC-related records and validation status, if implemented correctly

### Resolver behavior

- System resolver: use the OS-configured resolver path, with timing measured around the query.
- Public/custom resolver: explicitly send a DNS query to the configured endpoint.
- Support UDP and TCP DNS; handle truncation (`TC`) by retrying over TCP.
- Add DNS-over-HTTPS (DoH) as an optional transport after ordinary DNS is stable. Use the standard HTTP client with strict timeouts, correct media types, and response validation.
- DNS-over-TLS (DoT) is optional and may follow DoH.
- Validate response IDs, question sections, message types, and response codes.
- Cap response sizes and bound concurrent lookups.
- Do not confuse an empty NOERROR answer with NXDOMAIN.
- Show TTL values; do not imply TTL is a guaranteed cache lifetime on every resolver.
- Cache only if explicitly configured; show cache state only when it can be known accurately.

### Resolver comparison semantics

- Measure client-side elapsed time from query dispatch to response receipt.
- State the transport (UDP, TCP, DoH, DoT) and resolver endpoint used.
- Run providers concurrently with a bounded worker count, default no more than four.
- Compare canonicalized RRsets while preserving the original answer for display.
- CDN answers may differ due to resolver location, anycast, EDNS Client Subnet, cache state, and authoritative DNS policy. Display differences neutrally.
- Do not infer that the fastest resolver is universally fastest; results describe this machine and this measurement window only.

---

## 10. RDAP and WHOIS implementation requirements

### RDAP-first lookup

- Use the IANA RDAP bootstrap registries to discover the authoritative RDAP base URL for a domain TLD or IP address range.
- Follow the current RDAP discovery/bootstrap standards (including RFC 9224 and query formats such as RFC 9082); do not hardcode a single provider endpoint.
- Cache bootstrap data with an explicit refresh policy and a safe stale-cache fallback.
- Use HTTPS with normal certificate verification, explicit timeouts, bounded response bodies, and redirect validation.
- Parse structured JSON into a stable internal model while preserving unknown fields in an optional raw view.
- Distinguish no registration record, unsupported TLD/range, rate limiting, service error, and timeout.

### WHOIS fallback

- WHOIS is a legacy TCP text protocol, usually on port 43. Use a maintained Go implementation only after verifying its license, maintenance, and cross-platform behavior, or implement a minimal bounded client.
- Keep server discovery/referrals controlled. Limit referral hops (for example, maximum three), prevent referral loops, enforce connect/read deadlines, and cap response size.
- Do not treat an empty or failed WHOIS response as proof that a domain is available.
- Preserve raw text for inspection and parse common fields opportunistically; registrar formats vary.
- Make clear that some registries redact or omit registrant data for privacy or policy reasons.
- Do not persist registration responses by default.

---

## 11. Ping and reachability implementation requirements

- Use a cross-platform ICMP implementation with native OS backends. Verify actual runtime behavior on all supported OSes; a dependency's build success is not sufficient.
- Use finite count by default (for example, 4 or 10 probes). Continuous ping must require an explicit user action and stop cleanly.
- Defaults: conservative interval (for example, 1 second), bounded timeout, and small payload. Make settings configurable.
- Use `context.Context` for cancellation and per-probe deadlines.
- Compute sent, received, lost, loss percentage, min/median/mean/max RTT, and documented jitter.
- Preserve IPv4/IPv6 result identity.
- Treat ICMP filtering/rate limiting separately from host-down conclusions. A timeout does not prove that a service or host is offline.
- A domain ping must show the resolver used, returned address, and address family. DNS resolution failure means the ping phase cannot begin.
- If ICMP is unavailable, offer a separate TCP connect probe to a chosen port (443 may be suggested, not silently assumed). Clearly identify that result as TCP.
- Never require administrator/root for the whole app. If a platform's ICMP API requires additional permission or policy, show an actionable explanation and keep DNS/RDAP functions usable.

---

## 12. Configuration, privacy, and safety

- Store configuration in the platform's user config directory.
- Configuration may include theme, default record type, resolver preferences, timeouts, ping defaults, and custom resolver endpoints.
- Do not store lookup history by default.
- Optional history must be disabled by default and have a clear “clear history” action.
- No telemetry, analytics, crash upload, or background network requests in v1.
- Show a small disclosure before running a public-resolver comparison: the selected resolver provider will receive the queried name and record type.
- Only make outbound requests needed for the action the user initiated.
- Do not send an entered target to third-party geolocation, threat-intelligence, or remote probe services in v1.
- Add per-operation timeouts, response-size limits, and concurrency limits to prevent hangs and resource exhaustion.

---

## 13. Testing strategy

All routine tests must be deterministic and must not depend on public DNS, RDAP, WHOIS, or ICMP availability.

### Unit tests

- Domain/URL/IPv4/IPv6 normalization, including IDNs.
- Invalid input and edge cases.
- DNS answer parsing and response-code handling.
- Resolver comparison and canonical RRset comparison.
- RDAP bootstrap selection and sample JSON parsing.
- WHOIS response parsing and referral-loop prevention.
- Ping statistics, packet loss, median, and jitter calculations.
- JSON output schema stability.

### Integration tests

- Local fake DNS server for UDP/TCP query behavior and truncation fallback.
- `httptest` RDAP service and bootstrap fixtures.
- Local WHOIS TCP test server using an ephemeral port.
- Injected fake `PingBackend` for deterministic TUI/CLI tests.
- Loopback ICMP tests may run as optional platform-specific integration tests and must skip with an explicit reason when unsupported.

### Native platform CI

- Windows amd64.
- Linux amd64.
- Run `gofmt`, tests, vet, and native build on each OS.
- Add `go test -race ./...` on supported CI runners.

---

## 14. Implementation milestones

### Milestone 0 — Project foundation

- Initialize Go module, app entry point, configuration, logging, Bubble Tea shell, and Cobra CLI.
- Implement target normalization and validation.
- Add CI for Windows and Linux.
- Add fake service interfaces and baseline tests.

**Exit criteria:** app launches on each OS, accepts a target, validates it, switches between placeholder views, and runs CLI help/version.

### Milestone 1 — DNS lookup and resolver comparison

- Implement record lookups and system resolver mode.
- Add Google, Cloudflare, and Quad9 provider definitions plus custom resolver support.
- Add UDP/TCP querying and truncation fallback.
- Add DNS query RTT and answer comparison UI/CLI.
- Add bounded concurrent provider checks and cancellation.

**Exit criteria:** deterministic tests pass; users can compare the same record query across selected resolvers with clearly labelled DNS RTT.

### Milestone 2 — Registration lookup

- Implement IANA domain/IP RDAP bootstrap discovery.
- Implement structured RDAP parsing and raw JSON display.
- Add bounded classic WHOIS fallback and raw response view.
- Add clear privacy/redaction and failure states.

**Exit criteria:** fixture-based domain and IP RDAP tests pass; fallback behavior is bounded and does not misreport errors as availability.

### Milestone 3 — ICMP ping

- Implement the platform `PingBackend` interface and native implementations.
- Add finite ping, cancellation, IPv4/IPv6 selection, and statistics.
- Add domain resolution followed by local ping.
- Add optional ping-to-resolver-IP feature.
- Add a separately labelled TCP-connect fallback if appropriate.

**Exit criteria:** native runtime tests demonstrate supported behavior on Windows and Linux; unsupported/blocked cases show actionable messages.

### Milestone 4 — Polish, export, and release

- Complete Overview and keyboard navigation.
- Add stable JSON output and human-readable CLI output.
- Add configuration, help, theme, and error-state polish.
- Add GoReleaser packaging, checksums, release notes, and installation instructions.
- Document resolver RTT vs ICMP RTT vs TCP connect time.

**Exit criteria:** all acceptance criteria below pass; releases are reproducible and include all supported artifacts.

---

## 15. Definition of done / acceptance criteria

- [ ] Builds and runs natively on Windows and Linux.
- [ ] Release artifacts target amd64 and arm64 where supported.
- [ ] Accepts domain, hostname, URL, IPv4, and IPv6 inputs.
- [ ] Performs supported DNS lookups using the system resolver.
- [ ] Performs DNS queries against Google, Cloudflare, and Quad9 when selected.
- [ ] Shows DNS response code, answers, TTL, resolver, transport, and measured DNS RTT.
- [ ] Compares resolver responses without incorrectly treating differences as errors.
- [ ] Uses IANA bootstrap discovery for RDAP domain and IP registration lookups.
- [ ] Offers bounded WHOIS fallback and raw response view.
- [ ] Pings a supplied IP locally using ICMP where supported.
- [ ] Resolves a supplied domain and then pings selected returned IP addresses locally.
- [ ] Can optionally ping public resolver IPs from the local machine.
- [ ] Never labels a DNS query time as ICMP ping latency.
- [ ] Never claims a public DNS resolver pinged the user's target remotely.
- [ ] Reports packet loss and latency statistics accurately.
- [ ] Handles timeouts, cancellation, DNS errors, ICMP restrictions, and unsupported features gracefully.
- [ ] Includes deterministic unit/integration tests and native platform CI.
- [ ] Does not collect telemetry or persist query history by default.
- [ ] Has README, architecture notes, screenshots, build instructions, and release artifacts.

---

## 16. Suggested README positioning

> **Vanam Tracivra** is a cross-platform Go toolkit for quick domain and IP investigations. Look up DNS records, compare answers and response times across public resolvers, inspect domain/IP registration data through RDAP with WHOIS fallback, and measure local ICMP reachability—all from one keyboard-driven terminal interface.

Suggested tags: `go`, `golang`, `bubbletea`, `tui`, `dns`, `rdap`, `whois`, `icmp`, `ping`, `networking`, `cross-platform`, `windows`, `linux`, `wails`.

---

## 17. Dependency research starting points

Verify versions and platform support before adding dependencies. These are starting points, not permission to skip review:

- Bubble Tea: <https://github.com/charmbracelet/bubbletea>
- Lip Gloss: <https://github.com/charmbracelet/lipgloss>
- Bubbles: <https://github.com/charmbracelet/bubbles>
- Go ICMP package: <https://pkg.go.dev/golang.org/x/net/icmp>
- Go ping library to evaluate: <https://github.com/go-ping/ping>
- DNS library upstream/status: <https://github.com/miekg/dns> (its README points readers to the newer v2 development location; verify the maintained module path before selecting a version)
- RDAP query format, RFC 9082: <https://www.rfc-editor.org/rfc/rfc9082.html>
- RDAP service discovery, RFC 9224: <https://www.rfc-editor.org/rfc/rfc9224.html>
- Google Public DNS setup and addresses: <https://developers.google.com/speed/public-dns/docs/using>
- GoReleaser CGO/cross-compilation considerations: <https://www.goreleaser.com/resources/limitations/cgo/>

**Final instruction:** prioritize correctness, transparent measurement semantics, and native cross-platform behavior over feature count. A small, dependable DNS/RDAP/ping workbench is better than a large tool that confuses DNS latency with ICMP latency or reports unsupported platform behavior as success.
