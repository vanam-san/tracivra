# Architecture

```mermaid
flowchart TD
  subgraph entry[Entry points]
    vue[Vue interface<br/>desktop/frontend]
    services[Desktop services<br/>desktop/*.go]
    cli[Cobra CLI<br/>internal/cli]
    tui[Bubble Tea TUI<br/>internal/ui]
  end
  subgraph core[Shared Go code]
    target[Target parser<br/>internal/target]
    config[Settings and history<br/>internal/config]
    diag[Diagnostics<br/>internal/diagnostic]
  end
  vue -- "Wails calls, cancellable" --> services
  services -- "ping and route progress events" --> vue
  cli --> tui
  services --> target & config & diag
  cli --> target & config & diag
  tui --> target & diag
  config --> diag
  diag --> target
  diag --> dns[(System and chosen<br/>DNS resolvers)]
  diag --> auth[(Root, registry, and<br/>authoritative name servers)]
  diag --> rdap[(IANA bootstrap,<br/>RDAP, WHOIS)]
  diag --> host[(Target host<br/>ICMP, TCP, and TLS)]
  config --> disk[(User config folder)]
```

- **Two modules.** The root module `tracivra` holds the CLI, TUI, and diagnostics. `tracivra/desktop` adds Wails and imports the root through a `replace` directive.
- **Cancellation.** Each desktop method takes a `context.Context`. Cancelling the call in the interface cancels that context, which stops the network work. `useTask.ts` also ignores replies from superseded runs.
- **Progress.** Ping and route send typed events that carry a run ID, so late events from an earlier run are dropped.
- **Platform code.** Files ending in `_windows.go`, `_linux.go`, and `_unix.go` in `internal/diagnostic` hold the native ICMP backends.
- **Storage.** `internal/config` writes `config.json`, and `history.json` only when history is on.
