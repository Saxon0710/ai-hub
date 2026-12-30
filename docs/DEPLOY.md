# 部署指南

## 服务器要求

| 项 | 最低（SQLite 单二进制） | 推荐（Docker Compose 三件套） |
|---|---|---|
| CPU | 1 核 | 2 核 |
| 内存 | 512 MB | 4 GB（MySQL 8 空载约 400 MB） |
| 磁盘 | 10 GB | 20–40 GB SSD（镜像约 1 GB + 数据/日志增长） |
| 系统 | 任意 Linux（amd64 / arm64） | 同左，需 Docker Engine 20.10+ 与 Compose v2 |

实测空载占用：`ai-hub-api` ~58 MB 内存、MySQL ~376 MB、Redis ~4 MB。

**网络**：对外只开放 80/443（和 SSH），`3000` 端口仅监听本机由反代转发；服务器需能出站访问各上游 API（国内服务器访问海外上游可设 `RELAY_PROXY`）；支付回调要求公网可访问的 HTTPS 域名。

**构建资源**：首次 `docker compose build` 需要 1–1.5 GB 额外内存（前端 npm 构建 + Go 编译）；低配机建议使用已发布镜像 `ghcr.io/saxon0710/ai-hub:latest`。

---

## 方式一：Docker Compose（推荐）

### 1. 准备

```bash
git clone https://github.com/Saxon0710/ai-hub.git && cd ai-hub
cp .env.production.example .env
# 编辑 .env：填写 MYSQL_PASSWORD、MYSQL_ROOT_PASSWORD、SESSION_SECRET（openssl rand -hex 32）
```

### 2. 启动

```bash
# 使用本地构建的镜像（默认 image: ai-hub-api:latest）
docker compose up -d --build

# 或直接拉取已发布镜像：在 .env 中设置
#   AI_HUB_IMAGE=ghcr.io/saxon0710/ai-hub:latest
docker compose up -d
```

三容器：`ai-hub-api`（绑定 `127.0.0.1:3000`）、`ai-hub-mysql`（仅内网）、`ai-hub-redis`（仅内网）。

数据持久化：`./data/mysql`、`./data/redis`、`./data/oneapi`、`./logs`。

### 3. 首次登录

访问 `http://服务器IP:3000`（或反代后的域名），默认管理员 `root` / `123456`，**立即修改密码**。

后台「系统设置 → 服务器地址」填公网地址（如 `https://hub.example.com`）：支付回调与邮件里的链接依赖它。

---

## 方式二：单二进制 + SQLite（自用/小团队）

适用于不想维护 MySQL/Redis 的场景。

### 获取二进制

- 从 [GitHub Releases](https://github.com/Saxon0710/ai-hub/releases) 下载：`ai-hub`（linux amd64）、`ai-hub-arm64`、`ai-hub-macos`、`ai-hub.exe`
- 或自行构建（需 Go 1.22+ 与 gcc，SQLite 驱动依赖 CGO）：

```bash
cd web/berry && npm install && npm run build && cd ../..
CGO_ENABLED=1 go build -o ai-hub .
```

### 运行

```bash
./ai-hub --port 3000 --log-dir ./logs
```

环境变量：`THEME=berry`（默认）、`SQLITE_PATH=/opt/ai-hub/one-api.db`（默认当前目录 `one-api.db`）。

### systemd

见仓库根目录 `ai-hub.service` 模板：

```ini
[Unit]
Description=AI Hub Service
After=network.target

[Service]
User=ubuntu
WorkingDirectory=/opt/ai-hub
ExecStart=/opt/ai-hub/ai-hub --port 3000 --log-dir /opt/ai-hub/logs
Environment=THEME=berry
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

```bash
sudo cp ai-hub.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now ai-hub
```

---

## 反向代理与 HTTPS

### Nginx（注意 SSE 流式响应）

```nginx
server {
    listen 443 ssl;
    server_name hub.example.com;
    ssl_certificate     /etc/letsencrypt/live/hub.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/hub.example.com/privkey.pem;

    client_max_body_size 100m;   # 音频/图片上传

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;          # SSE 流式必须关闭缓冲
        proxy_cache off;
        proxy_read_timeout 300s;      # 长响应/慢模型
    }
}
```

### Caddy

```caddy
hub.example.com {
    reverse_proxy 127.0.0.1:3000
}
```

---

## 环境变量速查

| 变量 | 说明 | 默认 |
|---|---|---|
| `THEME` | 前端主题（仅 `berry`） | `berry` |
| `SQL_DSN` | MySQL/PostgreSQL DSN；不设用 SQLite | 空 |
| `SQLITE_PATH` | SQLite 路径 | `one-api.db` |
| `REDIS_CONN_STRING` | Redis 连接串 | 空 |
| `SYNC_FREQUENCY` | 配置/渠道缓存同步周期（秒）；**Redis 需同时设此项才启用** | 600 |
| `MEMORY_CACHE_ENABLED` | 内存缓存 | false |
| `SESSION_SECRET` | 会话密钥（多节点一致） | 随机 |
| `CHANNEL_TEST_FREQUENCY` | 定时测活周期（分钟） | 0 |
| `CHANNEL_UPDATE_FREQUENCY` | 定时更新渠道信息周期（分钟） | 0 |
| `GLOBAL_API_RATE_LIMIT` | 全局 API 限流（次/3 分钟） | 480 |
| `GLOBAL_WEB_RATE_LIMIT` | 全局 Web 限流（次/3 分钟） | 240 |
| `RELAY_PROXY` | 上游请求代理 | 空 |
| `RELAY_TIMEOUT` | 上游请求超时（秒，0 不限） | 0 |
| `NODE_TYPE=slave` | 多节点从节点 | 主节点 |
| `FRONTEND_BASE_URL` | 多节点时从节点跳转地址 | 空 |

更多见 `docker-compose.yml` 注释与 `common/config/config.go`。

---

## 升级、备份与恢复

**升级**

- Compose：`git pull && docker compose up -d --build`（或 `docker compose pull && docker compose up -d`）
- 升级前备份数据库，并固定版本 tag（如 `v0.1.0`）而非盲目跟 main

**备份**

```bash
# Compose（MySQL）
docker compose exec db mysqldump -u root -p"$MYSQL_ROOT_PASSWORD" one-api > backup-$(date +%F).sql
tar czf data-backup-$(date +%F).tar.gz data/ logs/

# SQLite 版
cp /opt/ai-hub/one-api.db /opt/ai-hub/one-api.db.bak
```

**恢复**：停止容器/服务 → 还原数据目录或导入 SQL → 重新启动。

---

## 常见问题

- **页面空白 / favicon 0 字节**：`THEME` 没设或设成了不存在的主题。本镜像只内置 `berry`，请设 `THEME=berry`
- **Redis 没启用**：日志出现 `SYNC_FREQUENCY not set, Redis is disabled` 时，确认同时设置了 `REDIS_CONN_STRING` 与 `SYNC_FREQUENCY`
- **首次启动 app 重启几次**：MySQL 初始化期间连接被拒，`restart: always` 会自动恢复
- **支付回调收不到**：确认「系统设置 → 服务器地址」是公网 HTTPS 地址，且 `https://域名/api/pay/epay/notify` 可从公网访问
- **改了渠道优先级/禁用渠道没立刻生效**：内存渠道缓存按 `SYNC_FREQUENCY` 周期刷新（compose 为 60 秒），等待或重启容器
