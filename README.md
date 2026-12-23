# Vanam HostProbe

HostProbe is a terminal workbench for domain and IP diagnostics. Look up DNS records, compare public resolvers, inspect RDAP or WHOIS registration data, and measure ICMP reachability from your machine.

## Screenshots

![HostProbe terminal overview with example.com validated](docs/screenshots/overview.png)

![PowerShell showing HostProbe normalize an internationalized hostname and an IPv6 address](docs/screenshots/validation.png)

## Run HostProbe

### From a release

1. Open the repository’s **Releases** tab and download the archive for your operating system and CPU. Choose `amd64` for Intel or AMD x86-64, or `arm64` for ARM64, including Apple silicon. macOS archives have `darwin` in the filename.
2. Extract the archive and open a terminal in the extracted directory.
3. Start HostProbe with the command for your platform.

| Platform | Command |
| --- | --- |
| Windows PowerShell | `.\hostprobe.exe` |
| macOS or Linux | `./hostprobe` |

Pass a target to open it directly, for example `.\hostprobe.exe example.com` on Windows or `./hostprobe example.com` on macOS and Linux. Release binaries run without Go installed. If the Releases tab is empty, use the source instructions below.

### From source

Install [Go 1.25 or later](https://go.dev/dl/), open a terminal in the source directory, and run:

```text
go run ./cmd/hostprobe
go run ./cmd/hostprobe validate https://example.com/path
go run ./cmd/hostprobe --help
```

These commands work in PowerShell and in macOS and Linux shells. The first build downloads Go dependencies. You can build a standalone executable with `go build ./cmd/hostprobe`. Start it with `./hostprobe` on macOS and Linux or `.\hostprobe.exe` in PowerShell. No configuration or administrator access is required.

Enter a target and press Enter to validate it. Choose a view with **2** for DNS, **3** for Resolver Compare, **4** for Registration, or **5** for Ping. Press **Enter** again to run the selected check. Use **↑/↓** or **Page Up/Page Down** to scroll, **Esc** to cancel, `/` to edit the target, and `q` outside the target field to quit.

| View | Options and details |
| --- | --- |
| DNS Lookup | **t** changes record type and **s** changes resolver. Public and custom DNS results include the response code and record TTLs. The OS resolver exposes elapsed lookup time and records for its supported types. |
| Resolver Compare | **t** changes record type. Pressing Enter sends the question to the public resolvers named on screen. Results show DNS query RTT and whether the successful answer sets match. |
| Registration | Shows public RDAP registration details or a WHOIS fallback. Press **v** to toggle the raw response. |
| Ping | **f** changes the address family. Results show the resolved destination, individual replies, packet loss, and RTT statistics. |

You can also run individual checks from any supported shell:

```text
go run ./cmd/hostprobe dns example.com --type MX
go run ./cmd/hostprobe dns compare example.com --providers google,cloudflare,quad9
go run ./cmd/hostprobe registration example.com --json
go run ./cmd/hostprobe ping 127.0.0.1 --count 4
```

Optional settings are read from `hostprobe/config.json` under the OS user configuration directory. The default resolver setting is `system`.

## Verification

```text
go test ./...
go vet ./...
go build ./cmd/hostprobe
```

See [PLAN.md](PLAN.md) for the implementation order.

## Automated releases

Pushes to `master` publish a GitHub Release after tests, vet, and packaging pass. Releases start at `v1.0.0`, including when only `v0` tags exist. After that, the highest applicable bump wins and uses the highest stable version tag as its base.

| Bump | Commit signal | Example from `v1.2.3` |
| --- | --- | --- |
| Major | A breaking-change marker such as `feat!:` or a `BREAKING CHANGE:` footer | `v2.0.0` |
| Minor | A feature subject such as `feat(dns): add TXT lookup` or `Add TXT lookup` | `v1.3.0` |
| Patch | Other commits, including bug fixes and documentation | `v1.2.4` |

Each release includes Windows ZIPs and Linux and macOS tarballs for amd64 and arm64, plus SHA-256 checksums. Release notes list commit subjects since the previous release tag. Start feature commits with `feat:` or `Add` to place them under **Added**. Other commits appear under **Changed**.
