# Changelog

## 1.1.0 (2026-12-26)

### Added

- Domain health checks DKIM keys at common selectors and at any you enter, and the TLS certificate's expiry, hostname, and trust on port 443.
- A suggested fix for each health check that needs review or fails.
- `tracivra health --dkim-selector`.

### Changed

- Domain health now connects to the target on port 443. It requests no page.
- SPF fails when the record ends with `+all`, and needs review when it has no `all` or `redirect`. `tracivra health` exits with an error on any failed check, including certificate failures.

## 1.0.0 (2026-12-24)

### Added

- Desktop app for Windows, Ubuntu, and Fedora, with light and dark themes.
- Route tracing, DNS delegation tracing, domain health checks, and TCP connect tests.
- DNS over TLS and DNS over HTTPS.
- Custom resolvers, continuous ping, and optional local history.
- Installers for Windows (`.exe`), Ubuntu (`.deb`), and Fedora (`.rpm`).

### Changed

- HostProbe is now Tracivra. The command is `tracivra`, and settings are read from the `tracivra` folder. Existing HostProbe settings are not moved.
- Building from source needs Go 1.26 or later.

### Removed

- macOS builds, for now.

### Security

- Updated `golang.org/x/net` and `golang.org/x/text` to fix three published vulnerabilities, including one that could hang on invalid input.
