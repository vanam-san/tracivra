<p align="center">
  <img src="docs/images/logo.svg" width="96" height="96" alt="">
</p>

<h1 align="center">Tracivra</h1>

<p align="center">
  Look up, compare, and test one domain or IP address, from your own computer.<br>
  A desktop app and command line tool for Windows, Ubuntu, and Fedora.
</p>

<p align="center">
  <a href="https://github.com/vanam-san/tracivra/actions/workflows/ci.yml"><img src="https://github.com/vanam-san/tracivra/actions/workflows/ci.yml/badge.svg?branch=master" alt="CI status"></a>
  <a href="https://github.com/vanam-san/tracivra/releases/latest"><img src="https://img.shields.io/github/v/release/vanam-san/tracivra" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT licence"></a>
</p>

<p align="center">
  <a href="https://github.com/vanam-san/tracivra/releases/latest"><strong>Download the latest release</strong></a>
</p>

![Tracivra overview of github.com, with finished checks, three items to review, and a ping chart](docs/images/overview.png)

Tracivra answers the questions that come up when a site or server misbehaves. What do its DNS records say? Do public resolvers agree? Who registered it, and when does it expire? Does it reply from here?

It keeps measurements apart that other tools often mix. DNS query time, ICMP ping, and TCP connect time each carry their own label. A host that ignores ping is never reported as down.

## What it does

| View | What you get |
| --- | --- |
| **Overview** | Runs the checks you select and lists what needs review |
| **DNS lookup** | A, AAAA, CNAME, MX, NS, TXT, SOA, SRV, CAA, HTTPS, and PTR records over UDP, TCP, DNS over TLS, or DNS over HTTPS, plus a delegation trace from the root servers |
| **Resolver compare** | The same question sent to several resolvers, with their answers and timing side by side |
| **Registration** | Registrar, dates, status, and name servers from RDAP, with WHOIS as fallback |
| **Ping and route** | Live ICMP chart, packet loss, jitter, and a hop-by-hop route |
| **Domain health** | MX, SPF, DKIM, DMARC, TLS certificate, delegation, DNSSEC, and CAA checks on one page, with a suggested fix for each problem |

Results can be exported as JSON, and DNS records copied as CSV. Press <kbd>Ctrl</kbd>+<kbd>K</kbd> to reach any view or action from the keyboard.

## Screenshots

Every result below came from a real check of a public domain.

| | |
| --- | --- |
| ![MX records for debian.org with DNSSEC status and the delegation path](docs/images/dns.png) | ![Three resolvers giving matching MX answers for debian.org, with timing](docs/images/compare.png) |
| DNS lookup and delegation trace | Resolver compare |
| ![Registrar, dates, and name servers for github.com](docs/images/registration.png) | ![Email record checks for github.com, with a suggested fix for each weak DKIM key](docs/images/health.png) |
| Registration | Domain health |
| ![Ping chart for github.com with loss, median, and jitter](docs/images/ping.png) | ![Command menu listing recent targets](docs/images/command.png) |
| Ping | Command menu with recent targets |
| ![Settings with two custom encrypted resolvers](docs/images/settings.png) | ![Overview of python.org in the dark theme](docs/images/dark.png) |
| Settings and custom resolvers | Dark theme |

The last hops of a route trace to wikipedia.org, showing hop, address, share of probes without a reply, and median round trip:

![The last five hops of a route, with replies and median round trip times](docs/images/route.png)

## Install

Download the file for your system from the [latest release](https://github.com/vanam-san/tracivra/releases/latest), or [build it yourself](#build-from-source).

| System | File | Install |
| --- | --- | --- |
| Windows 10 or 11, 64-bit Intel or AMD | `Tracivra-<version>-windows-amd64-setup.exe` | Open the file. It installs for your account only and needs no administrator rights. |
| Ubuntu 24.04 or later, amd64 | `tracivra_<version>_amd64.deb` | `sudo apt install ./tracivra_<version>_amd64.deb` |
| Fedora 45, x86_64 | `tracivra-<version>-1.x86_64.rpm` | `sudo dnf install ./tracivra-<version>-1.x86_64.rpm` |
| Command line only | `tracivra-cli-v<version>-<os>-<arch>` | Extract it and run `tracivra` |

The packages are not signed. Windows SmartScreen may warn that the publisher is unknown. Compare the file with `checksums.txt` from the same release before you continue.

macOS is not supported yet.

## Command line

The `tracivra` command runs the same checks. Add `--json` for scripts, or run it with no command to open the terminal interface.

```text
tracivra dns example.com --type MX
tracivra dns example.com --resolver cloudflare --transport doh
tracivra dns trace example.com
tracivra dns compare example.com --providers google,cloudflare
tracivra registration example.com --json
tracivra ping example.com --count 4
tracivra trace example.com
tracivra tcp example.com --port 443
tracivra health example.com
tracivra health example.com --dkim-selector mail2026
```

`tracivra health` exits with an error when any check fails. DNS cannot list DKIM selectors, so it tries common ones. Add yours with `--dkim-selector`.

Run `tracivra --help` for every command and option.

## Privacy

- Nothing is sent until you run a check. Typing or setting a target only parses it.
- The app uses your system resolver by default. It names each public resolver before sending anything to it.
- There is no telemetry.
- History is off by default. When you turn it on, it stays on your computer and can be cleared in Settings.

Settings are stored in `%AppData%\tracivra` on Windows and `~/.config/tracivra` on Linux.

| Check | Contacts |
| --- | --- |
| DNS lookup | The resolver you choose |
| Delegation trace | Root, registry, and the domain's own name servers |
| Domain health | The same name servers, your system resolver, and the target on port 443 to read its certificate. No page is requested. |
| Registration | IANA, then the registry's RDAP or WHOIS service |
| Ping, route, and TCP | The target, and the routers on the way to it |

## If ping is blocked

On Linux, ping needs the kernel to allow unprivileged ICMP sockets. If Tracivra says ping is blocked, an administrator can allow it until the next restart:

```bash
sudo sysctl -w net.ipv4.ping_group_range="0 2147483647"
```

DNS, registration, and TCP checks work without it.

## Build from source

The installers need only [Docker](https://docs.docker.com/engine/install/) and a Bash shell. They are written to `dist/`.

```bash
scripts/package.sh 1.0.0
```

The command line tool needs only [Go 1.26 or later](https://go.dev/dl/).

```bash
go build ./cmd/tracivra
```

[CONTRIBUTING.md](CONTRIBUTING.md) covers development and tests. [doc/architecture.md](doc/architecture.md) explains how the parts fit together.

## Credits and license

Made by [vanam-san](https://github.com/vanam-san). Built with [Wails](https://wails.io), [Vue](https://vuejs.org), and [shadcn-vue](https://www.shadcn-vue.com), from the [wails-template-vue-tailwind](https://github.com/vanam-san/wails-template-vue-tailwind) starter.

Tracivra is available under the [MIT License](LICENSE). Licences of bundled software are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
