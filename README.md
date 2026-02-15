# rssd

Lightweight RSS/Atom listener that polls feeds, deduplicates new items, and pushes normalized events to an OpenClaw webhook.

## Project Overview

`rssd` is a single-binary Go service designed for low operational overhead:
- Poll multiple RSS/Atom feeds concurrently.
- Deduplicate sent items with SQLite persistence.
- Retry webhook delivery with exponential backoff.
- Hot-reload YAML configuration without process restart.
- Expose health and metrics endpoints for operations.

Main entrypoint: `cmd/rssd/main.go`

## Architecture Diagram

### System Context

```mermaid
flowchart LR
    FeedProviders["RSS/Atom Providers"] --> RSSD["rssd Service"]
    ConfigFile["config.yaml"] --> RSSD
    EnvVars["Process Env Vars"] --> RSSD
    RSSD --> Webhook["OpenClaw Webhook"]
    RSSD --> SQLite[("SQLite DB")]
    Ops["Operator/Platform"] --> RSSD
    RSSD --> Health["/healthz /readyz /metrics"]
```

### Component Diagram

```mermaid
flowchart TB
    Main["cmd/rssd/main.go"] --> Config["internal/config"]
    Main --> Dispatcher["internal/dispatcher"]
    Main --> HTTP["internal/httpserver"]
    Dispatcher --> Fetcher["internal/fetcher"]
    Dispatcher --> Parser["internal/parser"]
    Dispatcher --> Retry["internal/retry"]
    Dispatcher --> Webhook["internal/webhook"]
    Dispatcher --> Dedup["internal/dedup"]
    Dispatcher --> Metrics["internal/metrics"]
    Dedup --> SQLite[("SQLite")]
```

## Installation

1. Prerequisites.

```bash
go version
docker version
```

2. Prepare config.

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
cp config.example.yaml config.yaml
```

3. Export required secret.

```bash
export RSSD_WEBHOOK_TOKEN='your-token'
```

4. Run tests.

```bash
make test
```

### What to do if this fails

- If `go version` fails, install Go 1.22+ and retry.
- If `make test` fails on dependency download, configure proxy then run `go mod tidy`.
- If config validation fails, check `webhook.url`, `webhook.bearer_token`, and at least one enabled feed.

## 5-Minute Quick Start

### Local

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
export RSSD_WEBHOOK_TOKEN='your-token'
make run
```

### Docker

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
docker build -t rssd:latest .
mkdir -p data

docker run --rm \
  -p 8080:8080 \
  -e RSSD_WEBHOOK_TOKEN='your-token' \
  -v $(pwd)/config.yaml:/config.yaml:ro \
  -v $(pwd)/data:/data \
  rssd:latest \
  -config /config.yaml -db /data/rssd.db
```

Smoke-check:

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
curl -sS http://127.0.0.1:8080/metrics | head
```

## Configuration Options

Configuration file: `config.yaml`

- `global.default_interval_seconds`: fallback poll interval when feed TTL is absent.
- `global.http_timeout_seconds`: HTTP timeout for feed fetch requests.
- `global.max_concurrency`: max concurrent feed processing workers.
- `global.max_feed_bytes`: max bytes accepted per feed response.
- `global.insecure_skip_verify`: skip TLS verification for feed fetching (test only).
- `global.user_agent`: HTTP User-Agent used for feed requests.
- `global.health_addr`: bind address for `/healthz`, `/readyz`, `/metrics`.
- `webhook.url`: target webhook endpoint.
- `webhook.bearer_token`: webhook Bearer token (supports `${ENV}` interpolation).
- `webhook.timeout_seconds`: webhook request timeout.
- `webhook.include_raw`: include raw parsed feed fields in `raw`.
- `webhook.allow_insecure_http`: allow `http://` webhook URL.
- `feeds[].id`: unique feed ID.
- `feeds[].url`: feed URL.
- `feeds[].enabled`: optional, defaults to enabled when omitted.
- `feeds[].min_interval_seconds`: minimum poll interval clamp.
- `feeds[].max_interval_seconds`: maximum poll interval clamp.
- `feeds[].force_interval_seconds`: fixed interval override.

## Environment Variables Reference

- `RSSD_WEBHOOK_TOKEN`: secret token injected into `webhook.bearer_token` via `${RSSD_WEBHOOK_TOKEN}`.
- `RSSD_LOG_LEVEL`: logger level (`debug`, `info`, `warn`, `error`), default `info`.
- `RSSD_VERSION`: optional version string written to logs.

## Troubleshooting

- Service exits on startup.
Cause: invalid config or SQLite open failure.
Action: run `go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db` and inspect startup logs.

- `readyz` stays `not_ready`.
Cause: dispatcher not initialized.
Action: verify config parsing and ensure at least one feed is enabled.

- No webhook deliveries.
Cause: feed fetch failures or webhook rejections.
Action: check logs for `feed run failed` and `webhook send failed`, then inspect `delivery_attempts` in DB.

- Duplicate deliveries after changes.
Cause: testing with a fresh DB path.
Action: reuse persistent `-db` file across restarts.

## What to do if this fails

- Fallback to local dry run:

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
RSSD_LOG_LEVEL=debug go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

- Validate DB file and schema:

```bash
sqlite3 ./data/rssd.db '.tables'
sqlite3 ./data/rssd.db 'select count(*) from sent_items;'
```

- If runtime remains unhealthy, restart with clean test DB first, then restore production DB path.
