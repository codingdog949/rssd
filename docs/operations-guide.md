# Operations Guide

## Deployment Procedures

## Deployment Topology

- Single process or single container deployment.
- Persistent volume required for SQLite DB path (for dedup durability).
- Config file mounted read-only and reloadable at runtime.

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

1. Backup DB file.
2. Start new container with same DB mount and config.
3. Validate `/readyz` and webhook delivery.
4. Remove old container.

### What to do if this fails

- If container exits immediately, run `docker logs rssd` and validate required config fields.
- If DB mount is missing, recreate container with correct `-v $(pwd)/data:/data`.
- If health endpoint is unreachable, verify port mapping and `global.health_addr`.

## Monitoring and Alerting

## Health and Readiness

- Liveness: `GET /healthz` should return `200`.
- Readiness: `GET /readyz` should return `200` after feed loops are active.

## Metrics

Scrape `GET /metrics` and alert on trends:
- `rssd_feed_fetch_error_total` growth rate
- `rssd_webhook_error_total` growth rate
- `rssd_webhook_retry_total` spike
- `rssd_config_reload_error_total` non-zero increments

Recommended alerts:
- Readiness failure over 3 minutes.
- Sudden webhook error burst.
- Persistent fetch errors from all feeds.

## Troubleshooting Common Issues

- Symptom: high webhook retries.
Action: inspect downstream webhook latency and response codes; verify token validity.

- Symptom: no new items sent.
Action: check whether items are deduped (`sent_items` growth without `items_sent_total` increase means old data).

- Symptom: config edit has no effect.
Action: verify file path watched by `-config` and check `rssd_config_reload_total`.

- Symptom: SQLite lock warnings.
Action: ensure single writer process for one DB file and avoid sharing same DB across multiple instances.

## Incident Runbook

## 1) Detect

- Alert from readiness failure or error counters.
- User report that webhook events stopped.

## 2) Triage

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS http://127.0.0.1:8080/readyz
curl -sS http://127.0.0.1:8080/metrics | head -n 40
```

- Inspect service logs for:
  - `feed run failed`
  - `webhook send failed`
  - `config reload failed`

## 3) Mitigate

- Temporary downstream webhook failure: keep service running; retry logic will continue.
- Persistent webhook auth failure: rotate token and restart with updated env.
- Bad config pushed: revert config file to last known good state.

## 4) Recover

- Confirm readiness is `200`.
- Confirm `rssd_items_sent_total` increases again.
- Confirm webhook receiver gets `2xx` accepted requests.

## 5) Postmortem

- Record timeline and user impact.
- Classify root cause (source feed, network, webhook, config, storage).
- Add preventive action (test, monitor, docs update).

### What to do if this fails

- If triage cannot isolate cause quickly, switch to debug logs and a single feed config to reduce noise.
- If external dependencies are unstable, route webhook to a temporary echo endpoint to validate sender behavior first.
- If state appears corrupted, backup DB and run a clean DB in test mode to compare behavior.
