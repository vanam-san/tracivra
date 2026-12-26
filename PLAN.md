# Tracivra implementation plan

| Milestone | Status |
| --- | --- |
| 0. Module, configuration, CLI, TUI shell, target validation, CI | Done |
| 1. DNS lookups and resolver comparison | Done |
| 2. RDAP and WHOIS registration | Done |
| 3. Native ICMP on Windows and Linux | Done |
| 4. JSON output, packaging, documentation | Done |
| 5. Route and delegation tracing, domain health, TCP connect, encrypted DNS | Done |
| 6. Desktop app for Windows, Ubuntu, and Fedora | Done |
| 7. DKIM, TLS certificate, and suggested fixes in domain health | Done |

## Decisions

- The desktop app is its own Go module, so the CLI builds without cgo or desktop libraries.
- Ping and route tracing use native APIs. Windows uses the ICMP helper API. Linux uses unprivileged ICMP sockets and the socket error queue. Neither needs administrator rights on a default installation.
- Installers are built in the containers under `docker/`, both locally and in the release workflow. Windows is cross-compiled there.
- Overview, DNS, comparison, registration, ping, and health share one state object in the frontend. Changing the target cancels running work and clears old results.

## Open items

- Certificates on mail servers. Many networks block port 25, so results would often be unavailable.
- Sign the Windows installer and the Linux packages.
- Desktop packages for arm64.
- macOS, if it becomes a target again.

Routine tests use local fixtures and fake services. The loopback ICMP test runs only when `TRACIVRA_TEST_ICMP=1` is set.
