# API Documentation

## Scope

This service has two API surfaces:
- Inbound operational endpoints exposed by `rssd`.
- Outbound webhook contract sent to OpenClaw.

## Endpoint Reference

### 1) GET /healthz

- Method: `GET`
- Path: `/healthz`
- Auth: none
- Response `200`:

```json
{"status":"ok"}
```

### 2) GET /readyz

- Method: `GET`
- Path: `/readyz`
- Auth: none
- Response `200`:

```json
{"status":"ready"}
```

- Response `503`:

```json
{"status":"not_ready"}
```

### 3) GET /metrics

- Method: `GET`
- Path: `/metrics`
- Auth: none
- Response `200`: Prometheus text format.

Example metric names:
- `rssd_feed_fetch_total`
- `rssd_feed_fetch_error_total`
- `rssd_items_seen_total`
- `rssd_items_sent_total`
- `rssd_items_deduped_total`
- `rssd_webhook_error_total`
- `rssd_webhook_retry_total`
- `rssd_config_reload_total`
- `rssd_config_reload_error_total`

## Authentication Guide

- Inbound endpoints (`/healthz`, `/readyz`, `/metrics`) do not require authentication.
- Outbound webhook delivery uses:
  - Header: `Authorization: Bearer <webhook.bearer_token>`
  - Header: `Content-Type: application/json`

## Outbound Webhook Contract

- Method: `POST`
- URL: `webhook.url` from `config.yaml`
- Event type: `rss.item.created`

Request body schema:

```json
{
  "event_id": "sha256(feed_id + item identity)",
  "event_type": "rss.item.created",
  "source": {
    "feed_id": "string",
    "feed_url": "string",
    "feed_title": "string"
  },
  "item": {
    "id": "string",
    "title": "string",
    "link": "string",
    "author": "string",
    "summary": "string",
    "content": "string",
    "categories": ["string"],
    "published_at": "RFC3339",
    "updated_at": "RFC3339"
  },
  "fetched_at": "RFC3339",
  "raw": {}
}
```

Success behavior:
- Any `2xx` response is treated as delivery success.

Retry behavior:
- Retries on transport error, `429`, and `5xx`.
- Exponential backoff: `1s, 2s, 4s, 8s, 16s` (max 5 attempts).

## Code Samples

### curl

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
curl -sS http://127.0.0.1:8080/metrics | head
```

### Python

```python
import requests

base = "http://127.0.0.1:8080"
for path in ["/healthz", "/readyz", "/metrics"]:
    r = requests.get(base + path, timeout=5)
    print(path, r.status_code)
```

### JavaScript (Node.js)

```javascript
const base = 'http://127.0.0.1:8080';

for (const path of ['/healthz', '/readyz', '/metrics']) {
  const res = await fetch(base + path);
  console.log(path, res.status);
}
```

## Error Handling Guide

- `webhook status code 4xx (except 429)`: no retry, attempt is recorded in `delivery_attempts`.
- `webhook status code 429/5xx`: retry with backoff until success or max attempts.
- Feed fetch or parse errors: current run fails, next scheduled poll continues.
- Config reload error: old config remains active.

## Troubleshooting

- `/metrics` returns empty counters.
Action: verify process has started polling at least one enabled feed.

- Webhook receiver sees no requests.
Action: check `webhook.url`, `webhook.bearer_token`, and logs for `webhook send failed`.

- Repeated `503 not_ready`.
Action: check startup logs and ensure configuration passes validation.

## What to do if this fails

- Reproduce with explicit command:

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
RSSD_LOG_LEVEL=debug go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

- Validate endpoint accessibility:

```bash
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

- If webhook integration still fails, use a temporary echo endpoint to inspect actual headers/body.
