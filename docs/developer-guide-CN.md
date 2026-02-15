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

规则：
- `cmd/` 只做依赖装配，业务逻辑放在 `internal/`。
- `dispatcher` 负责模块编排与生命周期管理。
- `retry` 与 `metrics` 保持通用、低副作用。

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

1. 使用 `codex/` 前缀创建分支。
2. 变更保持小而聚焦。
3. 行为变化必须补充或调整测试。
4. 提交 PR 前运行完整测试。
5. 接口变更时同步更新配置与文档。

建议流程：

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
git checkout -b codex/your-change
go test ./...
```

## Code Style Guide

- Go 格式化：对改动文件执行 `gofmt`。
- 注释简洁，聚焦行为和意图。
- 错误返回带上下文（`fmt.Errorf("...: %w", err)`）。
- 严格遵守模块边界，避免跨层泄漏。
- 避免引入全局可变状态。

## Local Development Setup

1. 准备配置和环境变量。

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
cp config.example.yaml config.yaml
export RSSD_WEBHOOK_TOKEN='dev-token'
```

2. 运行测试。

```bash
go test ./...
```

3. 启动服务。

```bash
go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

4. 验证健康接口。

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
```

### What to do if this fails

- 启动失败时，使用 `RSSD_LOG_LEVEL=debug` 查看配置解析与初始化日志。
- 本地 TLS 测试抓取失败时，仅在测试配置中设置 `global.insecure_skip_verify: true`。
- 热重载不生效时，确认你修改的是 `-config` 指向的同一路径。

## Troubleshooting

- 集成测试在时间窗口上偶发波动。
处理：使用 `-count=1` 重新执行并检查 dispatcher 集成测试。

- 去重行为不明确。
处理：查看 `internal/parser/parser.go` 的 `DedupKey` 和 `internal/dedup/store_sqlite.go` 的唯一约束。

- webhook 重试行为不明确。
处理：查看 `internal/webhook/client.go` 的 `ShouldRetry` 与 `internal/retry/retry.go`。

## What to do if this fails

- 最小诊断命令集：

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
go test ./... -count=1
RSSD_LOG_LEVEL=debug go run ./cmd/rssd -config ./config.yaml -db ./data/rssd.db
```

- 若受环境网络限制，先接本地 mock webhook 通过后，再切换外部 webhook 验证。
