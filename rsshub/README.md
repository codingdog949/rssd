# RSSHub Docker 模板（Nginx + HTTPS + 基础认证 + Redis + 超时配置）

## 1. 初始化环境变量

```bash
cp .env.example .env
```

编辑 `.env`，至少修改以下变量：

- `REDIS_PASSWORD`
- `BASIC_AUTH_PASS`
- `TLS_CN`（建议填你的域名；本模板默认自签证书）

## 2. 启动

```bash
docker compose up -d
```

启动后访问：

- `https://localhost/`（或你的域名）
- 首次会提示证书不受信任（自签证书正常现象）
- 输入 `.env` 里的 `BASIC_AUTH_USER` / `BASIC_AUTH_PASS`

## 3. 目录说明

- `docker-compose.yml`：完整编排（RSSHub、Redis、Nginx、初始化容器）
- `rsshub` 使用 `diygod/rsshub:chromium-bundled`，内置浏览器环境（用于 B 站等依赖浏览器渲染的路由）
- `nginx/nginx.conf`：HTTPS、Basic Auth、反向代理超时配置
- `redis/redis.conf`：Redis 基础参数与空闲超时
- `scripts/init-secrets.sh`：自动生成 `.htpasswd` 和 TLS 证书
- `secrets/`：运行后自动生成密钥文件

## 4. 超时配置位置

- Nginx（`nginx/nginx.conf`）
  - `proxy_connect_timeout`
  - `proxy_send_timeout`
  - `proxy_read_timeout`
  - `client_header_timeout`
  - `client_body_timeout`
  - `send_timeout`
- RSSHub（`.env`）
  - `RSSHUB_REQUEST_TIMEOUT`（毫秒）
- Redis（`redis/redis.conf`）
  - `timeout`
  - `tcp-keepalive`

## 5. 重新生成证书/认证文件

设置 `.env` 里的 `FORCE_REGENERATE=1` 后重启：

```bash
docker compose up -d
```

完成后建议改回 `FORCE_REGENERATE=0`。

## 6. 停止与清理

```bash
docker compose down
```

清理 Redis 数据卷：

```bash
docker compose down -v
```
