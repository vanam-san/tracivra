# Changelog

## 1.0.0 (not yet released)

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
