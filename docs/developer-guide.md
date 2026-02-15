# Developer Guide

## Architecture Decisions (ADR Summary)

| ID | Decision | Why | Tradeoff |
|---|---|---|---|
| ADR-001 | Use Go single binary service | Low memory, simple deployment | Fewer dynamic extension points |
| ADR-002 | Use SQLite for dedup persistence | Zero external dependency, restart-safe dedup | Single-instance write model |
| ADR-003 | Per-feed loop with global semaphore | Isolated feed scheduling + bounded concurrency | No strict global ordering across feeds |
| ADR-004 | fsnotify config hot reload | Runtime updates without process restart | Need robust reload validation |
| ADR-005 | Retry only transport/429/5xx | Avoid retry storms on client-side permanent errors | Some transient 4xx are not retried |

## Component Boundaries and Dependency Direction

```mermaid
flowchart LR
    Main["cmd/rssd/main.go"] --> Config["internal/config"]
    Main --> Dispatcher["internal/dispatcher"]
    Dispatcher --> Fetcher["internal/fetcher"]
    Dispatcher --> Parser["internal/parser"]
    Dispatcher --> Retry["internal/retry"]
    Dispatcher --> Webhook["internal/webhook"]
    Dispatcher --> Dedup["internal/dedup"]
    Dispatcher --> Metrics["internal/metrics"]
    Main --> HTTP["internal/httpserver"]
```

Rules:
- `cmd/` wires dependencies only; business logic lives under `internal/`.
- `dispatcher` orchestrates module interactions and lifecycle.
- `retry` and `metrics` stay generic and side-effect light.

## Request/Data Flow

```mermaid
sequenceDiagram
    participant Loop as Feed Loop
    participant F as fetcher.Fetch
    participant P as parser.Parse
    participant D as dedup.Store
    participant W as webhook.Client
    Loop->>F: GET feed URL
    F-->>Loop: feed bytes
    Loop->>P: parse bytes
    P-->>Loop: items + ttl
    Loop->>D: Seen(feed_id, dedup_key)
    alt unseen item
        Loop->>W: POST webhook event
        W-->>Loop: status/error
        Loop->>D: RecordAttempt(...)
        Loop->>D: MarkSent(...)
    else seen item
        Loop-->>Loop: skip
    end
```

## Contributing Guidelines

1. Create a branch with prefix `codex/`.
2. Keep changes focused and small.
3. Add/adjust tests for behavior changes.
4. Run full test suite before PR.
5. Include config/docs updates when interfaces change.

Suggested flow:

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
git checkout -b codex/your-change
go test ./...
```

## Code Style Guide

- Go formatting: use `gofmt` on changed files.
- Keep comments concise and behavior-oriented.
- Prefer explicit errors with context (`fmt.Errorf("...: %w", err)`).
- Keep module boundaries strict; avoid cross-module leakage.
- Avoid introducing global mutable state.

## Local Development Setup

1. Prepare config and env.

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
cp config.example.yaml config.yaml
export RSSD_WEBHOOK_TOKEN='dev-token'
```

2. Run tests.

```bash
go test ./...
```

3. Start service.

```bash
go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

4. Verify health endpoints.

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
```

### What to do if this fails

- If startup fails, run with `RSSD_LOG_LEVEL=debug` and inspect config parsing logs.
- If feed fetch fails in local TLS testing, set `global.insecure_skip_verify: true` only for test configs.
- If hot reload does not trigger, ensure the edited file is the same path passed by `-config`.

## Troubleshooting

- Tests flaky around integration timing.
Action: rerun with `-count=1` and inspect dispatcher integration tests.

- Duplicate key behavior unclear.
Action: check `internal/parser/parser.go` (`DedupKey`) and `internal/dedup/store_sqlite.go` unique constraint.

- Webhook retry behavior unclear.
Action: inspect `internal/webhook/client.go` (`ShouldRetry`) and `internal/retry/retry.go`.

## What to do if this fails

- Minimal diagnosis command set:

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
go test ./... -count=1
RSSD_LOG_LEVEL=debug go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

- If blocked by environment-specific network issues, validate with a local mock webhook before external webhook testing.
