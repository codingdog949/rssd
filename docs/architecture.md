# rssd 架构文档

## 1. 项目概述
`rssd` 是一个轻量级 RSS/Atom 监听服务。它按配置轮询多个 Feed，解析新条目，做幂等去重后，把事件推送到指定 Webhook。

核心目标：
- 多源并发监听，支持按源控制轮询策略
- 重启后不重复推送（SQLite 持久化去重）
- 对 Webhook 临时失败做指数退避重试
- 配置热重载，运行时动态生效
- 提供健康检查和基础 Prometheus 指标

入口程序在 `cmd/rssd/main.go`。

## 2. 目录与模块职责

### 2.1 顶层目录
- `cmd/rssd/main.go`：应用启动、依赖装配、优雅退出
- `internal/config`：配置加载、环境变量展开、默认值与校验
- `internal/dispatcher`：调度核心，管理每个 Feed 的轮询循环与并发控制
- `internal/fetcher`：拉取 RSS/Atom 原始内容
- `internal/parser`：解析 Feed 和条目，提取 TTL、构造去重键/EventID
- `internal/dedup`：SQLite 持久化去重和投递尝试记录
- `internal/webhook`：构造事件并发送 Webhook
- `internal/retry`：通用指数退避重试器
- `internal/httpserver`：`/healthz`、`/readyz`、`/metrics`
- `internal/metrics`：内存计数器，导出 Prometheus 文本格式

### 2.2 关键依赖
- `github.com/mmcdole/gofeed`：RSS/Atom 解析
- `modernc.org/sqlite`：纯 Go SQLite 驱动
- `github.com/fsnotify/fsnotify`：配置文件热重载监听
- `gopkg.in/yaml.v3`：配置文件解析

## 3. 启动流程
1. `main` 读取命令行参数：`-config` 和 `-db`。
2. 通过 `config.Load` 加载 YAML，并执行 `${ENV}` 变量展开。
3. 创建数据库目录并初始化 SQLite（建表、索引、WAL、busy_timeout）。
4. 初始化依赖：`Fetcher`、`Webhook Client`、`Metrics`、`Dispatcher Service`。
5. 启动健康检查 HTTP 服务（默认 `:8080`）。
6. 启动 `dispatcher.Run(ctx)`：
   - 应用当前配置并启动各 Feed loop（同时构建当前 fetcher/webhook 客户端）
   - 后台监听配置文件变更并热重载
7. 收到 `SIGINT/SIGTERM` 后优雅停止：停止调度并关闭 HTTP 服务。

## 4. 运行时架构与数据流

```mermaid
flowchart LR
    A[Config YAML] --> B[config.Load]
    B --> C[dispatcher.Service]
    C --> D[Feed Loop per feed]
    D --> E[fetcher.Fetch]
    E --> F[parser.Parse]
    F --> G[dedup.Seen]
    G -->|new item| H[webhook.BuildEvent]
    H --> I[retry.Do]
    I --> J[webhook.Send]
    J -->|success| K[dedup.MarkSent]
    I --> L[dedup.RecordAttempt]
    C --> M[metrics counters]
    C --> N[fsnotify watch config]
    M --> O[/metrics]
    C --> P[/readyz]
```

### 4.1 单次轮询执行（`runFeedOnce`）
1. 先占用全局并发信号量（容量 = `global.max_concurrency`）。
2. 拉取 Feed 内容，失败则计数 `feed_fetch_error_total` 并返回。
3. 解析 Feed 和条目，得到 `TTLSeconds`、`Items`。
4. 对每个条目：
   - 计算 `dedupKey` 并查重
   - 已发送过则跳过并计数 `items_deduped_total`
   - 未发送则构造事件，走重试发送 Webhook
   - 每次尝试写 `delivery_attempts`
   - 最终成功后写 `sent_items` 并计数 `items_sent_total`
5. 返回本次解析得到的 TTL 供下次调度间隔决策。

### 4.2 轮询间隔决策
优先级（`internal/dispatcher/interval.go`）：
1. `feeds[].force_interval_seconds`（强制值）
2. Feed 声明的 `ttl`（解析后转换为秒），再做 min/max 钳制
3. `global.default_interval_seconds`

最终还会经过：
- 下限：`feeds[].min_interval_seconds`（默认 15）
- 上限：`feeds[].max_interval_seconds`（默认 1800）

## 5. 数据模型

### 5.1 配置模型（YAML）
- `global`：默认轮询、HTTP 超时、并发、UA、健康端口、单次抓取最大字节数、测试环境 TLS 校验开关
- `webhook`：URL、Bearer Token、超时、是否带 raw 字段、是否允许不安全 HTTP
- `feeds[]`：Feed ID/URL、启用状态、轮询约束与强制周期

### 5.2 Webhook 事件模型
事件类型固定为 `rss.item.created`，字段包含：
- `event_id`
- `source`（feed_id/feed_url/feed_title）
- `item`（id/title/link/author/summary/content/categories/published/updated）
- `fetched_at`
- `raw`（可选，`include_raw=true` 时透传）

### 5.3 SQLite 表结构
1. `sent_items`
- 用途：最终去重依据（`UNIQUE(feed_id, dedup_key)`）
- 关键字段：`item_link`、`published_at`、`sent_at`、`webhook_status`

2. `delivery_attempts`
- 用途：记录每次投递尝试（调试/审计）
- 字段：`attempt_no`、`status_code`、`duration_ms`、`error_digest`、`created_at`

## 6. 可靠性设计

### 6.1 去重策略
`dedupKey` 生成优先级（`internal/parser/parser.go`）：
1. `item.GUID`
2. `item.Link`（小写+trim）
3. `title + published_at`
最终对 `feedID|base` 做 `sha256`，避免主键过长且稳定。

### 6.2 重试策略
`retry.Do` 使用指数退避（默认 base=1s）：
- 第 1~5 次间隔：1s, 2s, 4s, 8s, 16s
- 可重试条件（`webhook.ShouldRetry`）：
  - 网络错误（状态码 0）
  - HTTP 429
  - HTTP 5xx
- 每次尝试可回调写入 `delivery_attempts`

### 6.3 配置热重载
- `fsnotify` 监听配置目录，过滤目标文件的 Write/Create/Rename
- 重载后进行完整校验；失败保留旧配置
- 比较配置指纹（排序后 YAML 的 sha256），无变化则忽略
- 有变化则取消旧 Feed loops，按新配置重建

## 7. 可观测性

### 7.1 健康接口
- `GET /healthz`：进程存活即 200
- `GET /readyz`：调度服务完成初始化后 200

### 7.2 指标接口
- `GET /metrics`：Prometheus 文本格式
- 包含抓取、去重、发送、重试、配置重载等计数器

## 8. 部署与运行

### 8.1 本地
- `make test`
- `make run`

### 8.2 Docker
- 多阶段构建，最终镜像使用 distroless
- 运行时挂载 `config.yaml` 和数据库目录

## 9. 测试覆盖现状
已覆盖的关键行为：
- 轮询间隔优先级与边界钳制
- 重试直到成功
- 去重键稳定性
- 配置环境变量展开
- 事件 JSON 结构
- 集成级去重（同条目二次轮询不重复推送）

## 10. 当前边界与改进建议

当前边界：
- 指标仅内存计数，进程重启后归零
- `delivery_attempts` 仅记录，不带自动清理策略
- 缺少 ETag/Last-Modified 条件请求优化

建议优先改进：
1. 增加条件请求（ETag/If-Modified-Since）减少带宽与上游压力
2. 为 `delivery_attempts` 增加保留期清理机制
3. 加入结构化 tracing/span（如 OpenTelemetry）以提升排障效率
4. 增补配置热重载集成测试（包括 feed 启停切换场景）

## 11. 关键设计结论
- `dispatcher` 是系统中枢：负责配置编排、并发门控、生命周期管理。
- `dedup + retry` 组合保证了“尽力投递 + 不重复发送”。
- 通过热重载与轻量 HTTP 观测面，系统可在不中断服务的情况下持续调整。
