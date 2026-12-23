# HostProbe implementation plan

1. Establish a portable Go executable with Cobra for CLI parsing and Bubble Tea for terminal interaction. Keep target parsing independent of both entry points. Use Go's structured logging and platform config directory. Use x/net/idna for internationalized hostnames, and pin dependencies with checksums.
2. Add cancellable DNS services behind the application boundary, with local fixtures covering UDP, TCP fallback, and resolver differences.
3. Add RDAP bootstrap discovery and bounded WHOIS fallback. Verify with local HTTP and TCP fixtures.
4. Add a common ping interface. Evaluate Windows ICMP APIs, Linux unprivileged datagram sockets, and macOS ICMP sockets. Verify permission and cancellation behavior on each OS. Keep TCP connect results separate.
5. Finish JSON output, accessibility, documentation, and native packages for amd64 and arm64.

Terminal behavior, OS-specific ping permissions, and system resolver capabilities need native verification. Routine tests use local fixtures and fake services. CI runs formatting checks, tests, vet, and executable smoke tests on Windows, Linux, and macOS.
