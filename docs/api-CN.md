# API Documentation

## Scope

本服务包含两类 API 面：
- `rssd` 对外暴露的运维接口。
- 发送到 OpenClaw 的出站 webhook 协议。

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
- Response `200`: Prometheus 文本格式。

示例指标名：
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

- 入站接口（`/healthz`、`/readyz`、`/metrics`）不需要认证。
- 出站 webhook 使用：
  - Header: `Authorization: Bearer <webhook.bearer_token>`
  - Header: `Content-Type: application/json`

## Outbound Webhook Contract

- Method: `POST`
- URL: 来自 `config.yaml` 的 `webhook.url`
- Event type: `rss.item.created`

请求体结构：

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

成功判定：
- 任意 `2xx` 都视为投递成功。

重试行为：
- 在传输错误、`429`、`5xx` 时重试。
- 指数退避：`1s, 2s, 4s, 8s, 16s`（最多 5 次）。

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

- `webhook status code 4xx (except 429)`：不重试，并在 `delivery_attempts` 记录一次尝试。
- `webhook status code 429/5xx`：按退避策略重试，直到成功或达到上限。
- Feed 抓取/解析失败：仅当前轮次失败，后续按调度继续。
- 配置热重载失败：保留旧配置继续运行。

## Troubleshooting

- `/metrics` 指标为空。
处理：确认进程已开始轮询且至少有一个启用 feed。

- webhook 接收端看不到请求。
处理：检查 `webhook.url`、`webhook.bearer_token`，并查看 `webhook send failed` 日志。

- 持续 `503 not_ready`。
处理：检查启动日志，确认配置校验通过。

## What to do if this fails

- 用显式命令复现：

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
RSSD_LOG_LEVEL=debug go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

- 校验端点可达性：

```bash
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

- 若 webhook 仍失败，先接一个临时 echo 接口，观察真实请求头和请求体。
