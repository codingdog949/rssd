# Operations Guide

## Deployment Procedures

## Deployment Topology

- 单进程或单容器部署。
- SQLite DB 路径必须挂持久卷（保证去重状态可恢复）。
- 配置文件建议只读挂载，并支持运行时热重载。

## Local Binary Deployment

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
make build
export RSSD_WEBHOOK_TOKEN='prod-token'
./bin/rssd -config ./config.yaml -db ./data/rssd.db
```

## Docker Deployment

```bash
cd /Users/huangshuting/codingdog/project/codex_proj/rssd
docker build -t rssd:latest .
mkdir -p data

docker run -d --name rssd \
  -p 8080:8080 \
  -e RSSD_WEBHOOK_TOKEN='prod-token' \
  -e RSSD_LOG_LEVEL='info' \
  -v $(pwd)/config.yaml:/config.yaml:ro \
  -v $(pwd)/data:/data \
  rssd:latest \
  -config /config.yaml -db /data/rssd.db
```

## Rolling Update (Single Instance)

1. 先备份 DB 文件。
2. 用同一 DB 挂载和配置启动新容器。
3. 验证 `/readyz` 与 webhook 投递。
4. 下线旧容器。

### What to do if this fails

- 容器启动即退出：执行 `docker logs rssd` 并检查必填配置项。
- DB 挂载缺失：重新创建容器并确认 `-v $(pwd)/data:/data`。
- 健康接口不可达：检查端口映射和 `global.health_addr`。

## Monitoring and Alerting

## Health and Readiness

- 存活检查：`GET /healthz` 返回 `200`。
- 就绪检查：feed loops 启动后 `GET /readyz` 返回 `200`。

## Metrics

抓取 `GET /metrics`，重点关注：
- `rssd_feed_fetch_error_total` 增长速率
- `rssd_webhook_error_total` 增长速率
- `rssd_webhook_retry_total` 突增
- `rssd_config_reload_error_total` 非零增长

建议告警：
- 就绪失败持续 3 分钟以上。
- webhook 错误短时间突增。
- 所有 feed 持续抓取失败。

## Troubleshooting Common Issues

- 现象：webhook 重试明显升高。
处理：检查下游 webhook 延迟、响应码和 token 有效性。

- 现象：没有新条目发送。
处理：检查是否被去重（`sent_items` 增长但 `items_sent_total` 不增通常是旧数据）。

- 现象：修改配置后无效果。
处理：确认修改的是 `-config` 指向的文件，并查看 `rssd_config_reload_total`。

- 现象：SQLite 锁冲突告警。
处理：同一 DB 文件仅保持单写入进程，不要多实例共享同一 SQLite 文件。

## Incident Runbook

## 1) Detect

- 通过就绪告警或错误计数发现异常。
- 用户反馈 webhook 事件停止。

## 2) Triage

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
curl -sS http://127.0.0.1:8080/metrics | head -n 40
```

- 检查日志关键字：
  - `feed run failed`
  - `webhook send failed`
  - `config reload failed`

## 3) Mitigate

- 下游 webhook 暂时不可用：保持服务运行，等待重试机制恢复。
- webhook 鉴权持续失败：轮换 token 并用新环境变量重启。
- 配置错误发布：回滚到最近可用配置文件。

## 4) Recover

- 确认 readiness 返回 `200`。
- 确认 `rssd_items_sent_total` 恢复增长。
- 确认 webhook 接收端持续返回 `2xx`。

## 5) Postmortem

- 记录时间线与影响范围。
- 归类根因（feed 源、网络、webhook、配置、存储）。
- 制定预防动作（测试、监控、文档更新）。

### What to do if this fails

- 若短时间内无法定位，切换 debug 日志并只保留单 feed 配置降低噪音。
- 若外部依赖不稳定，先把 webhook 指向临时 echo 接口验证发送端行为。
- 若怀疑状态损坏，先备份 DB，再用全新测试 DB 对比行为。
