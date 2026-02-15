# rssd

轻量级 RSS/Atom 监听服务：轮询订阅源、对新条目去重，并将标准化事件推送到 OpenClaw webhook。

## Project Overview

`rssd` 是一个单二进制 Go 服务，目标是低运维成本：
- 并发轮询多个 RSS/Atom 源。
- 使用 SQLite 持久化去重，避免重复发送。
- 对 webhook 投递失败执行指数退避重试。
- YAML 配置热重载，无需重启进程。
- 暴露健康检查与指标接口。

主入口：`cmd/rssd/main.go`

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

1. 准备依赖。

```bash
go version
docker version
```

2. 准备配置。

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
cp config.example.yaml config.yaml
```

3. 导出必需密钥。

```bash
export RSSD_WEBHOOK_TOKEN='your-token'
```

4. 运行测试。

```bash
make test
```

### What to do if this fails

- 如果 `go version` 失败，安装 Go 1.22+ 后重试。
- 如果 `make test` 在下载依赖时报错，先配置代理再执行 `go mod tidy`。
- 如果配置校验失败，重点检查 `webhook.url`、`webhook.bearer_token` 以及至少一个启用的 feed。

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

快速检查：

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
curl -sS http://127.0.0.1:8080/metrics | head
```

## Configuration Options

配置文件：`config.yaml`

- `global.default_interval_seconds`：无 TTL 时的默认轮询间隔。
- `global.http_timeout_seconds`：抓取 feed 的 HTTP 超时。
- `global.max_concurrency`：全局最大并发处理数。
- `global.max_feed_bytes`：单次 feed 响应最大字节数。
- `global.insecure_skip_verify`：跳过 feed TLS 校验（仅测试环境）。
- `global.user_agent`：抓取 feed 时使用的 HTTP User-Agent。
- `global.health_addr`：`/healthz`、`/readyz`、`/metrics` 监听地址。
- `webhook.url`：目标 webhook 地址。
- `webhook.bearer_token`：webhook Bearer Token（支持 `${ENV}` 替换）。
- `webhook.timeout_seconds`：webhook 请求超时。
- `webhook.include_raw`：是否在 `raw` 中附带原始解析字段。
- `webhook.allow_insecure_http`：是否允许 `http://` webhook 地址。
- `feeds[].id`：feed 唯一 ID。
- `feeds[].url`：feed URL。
- `feeds[].enabled`：可选，省略时默认启用。
- `feeds[].min_interval_seconds`：轮询最小间隔钳制值。
- `feeds[].max_interval_seconds`：轮询最大间隔钳制值。
- `feeds[].force_interval_seconds`：强制固定轮询间隔。

## Environment Variables Reference

- `RSSD_WEBHOOK_TOKEN`：通过 `${RSSD_WEBHOOK_TOKEN}` 注入到 `webhook.bearer_token`。
- `RSSD_LOG_LEVEL`：日志级别（`debug`、`info`、`warn`、`error`），默认 `info`。
- `RSSD_VERSION`：可选版本号，会写入日志字段。

## Troubleshooting

- 启动即退出。
原因：配置非法或 SQLite 打开失败。
处理：执行 `go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db` 查看启动日志。

- `readyz` 长时间 `not_ready`。
原因：调度器未完成初始化。
处理：检查配置解析是否成功，并确认至少一个 feed 被启用。

- 没有 webhook 投递。
原因：feed 抓取失败或 webhook 拒绝。
处理：查看日志中的 `feed run failed` 和 `webhook send failed`，并检查 DB 的 `delivery_attempts`。

- 改动后出现重复投递。
原因：测试使用了新的 DB 路径。
处理：重启时复用同一个持久化 `-db` 文件。

## What to do if this fails

- 先切换到本地调试模式：

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
RSSD_LOG_LEVEL=debug go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

- 校验 DB 文件与表结构：

```bash
sqlite3 ./data/rssd.db '.tables'
sqlite3 ./data/rssd.db 'select count(*) from sent_items;'
```

- 若服务仍不健康，先用全新测试 DB 启动定位，再恢复到生产 DB 路径。
