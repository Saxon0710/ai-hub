# AI Hub

[English](./README.en.md) | 简体中文

_统一的大模型 API 网关：一个 Key 调用所有主流大模型，自带管理后台、渠道号池、令牌分发、用量计费与在线充值。_

AI Hub 基于 [One API](https://github.com/songquanpeng/one-api)（MIT）二次开发，提供标准的 OpenAI 兼容接口，把各家上游模型统一成一套入口进行管理、分发与计费。

## 特性

- **统一接口**：兼容 OpenAI `/v1/chat/completions`、`/v1/models`、`/v1/embeddings`、`/v1/images/generations`、`/v1/audio/*` 等端点，流式（SSE）与推理模型 `reasoning_content` 原样透传
- **多上游渠道**：内置 OpenAI、Anthropic、Google Gemini、DeepSeek、通义千问、智谱、豆包、月之暗面、百川、MiniMax、Ollama 等 30+ 适配器，以及任意 OpenAI 兼容自定义渠道
- **渠道管理**：多渠道负载均衡（优先级 + 随机）、批量多 Key 导入、定时测活、失败自动禁用 / 恢复、模型映射、系统提示词
- **令牌与计费**：按「模型倍率 × 补全倍率 × 分组倍率」计费，支持令牌额度、过期时间、模型白名单、IP 限制；2025 代际模型价目表已内置
- **用户体系**：注册 / 登录 / 邀请返利，可选 GitHub、Lark、OIDC、微信 OAuth 登录
- **在线充值**：兼容彩虹易支付协议的聚合支付（支付宝 / 微信 / QQ 钱包），以及基于 gopay 的支付宝官方电脑网站支付直连；签名校验、幂等回调、订单查询；另保留兑换码体系
- **管理后台**：总览看板、渠道 / 令牌 / 日志 / 兑换 / 用户管理、运营 / 系统 / 支付设置
- **部署简单**：单二进制（前端已内嵌）或 Docker Compose（App + MySQL + Redis）

## 快速开始

### Docker Compose（推荐，生产可用）

```bash
cp .env.production.example .env   # 按提示填写 MySQL 密码与 SESSION_SECRET
docker compose up -d --build
```

访问 <http://localhost:3000>，默认管理员账号 `root` / `123456`（**首次登录后请立即修改密码**）。

> Compose 默认使用本机构建的镜像（`ai-hub-api`）；在 `.env` 中设置 `AI_HUB_IMAGE=ghcr.io/saxon0710/ai-hub:latest` 可改用已发布镜像。详细部署、反向代理（含 SSE 配置）、升级与备份见 [docs/DEPLOY.md](./docs/DEPLOY.md)。

### Docker 单容器（SQLite，自用/小团队）

```bash
docker run -d --name ai-hub --restart always -p 3000:3000 \
  -e THEME=berry -e TZ=Asia/Shanghai \
  -v /opt/ai-hub/data:/data \
  ghcr.io/saxon0710/ai-hub:latest
```

### 本地开发

```bash
# 前端（只需 berry 主题；产物移动到 web/build/berry 供 Go 内嵌）
cd web/berry && npm install && npm run build && cd ../..

# 后端（SQLite 需要 CGO，需本机有 gcc）
go run . --port 3000 --log-dir ./logs
```

## 配置

### 环境变量（常用）

| 变量 | 说明 | 默认 |
|---|---|---|
| `THEME` | 前端主题（仅内置 `berry`） | `berry` |
| `SQL_DSN` | MySQL/PostgreSQL DSN，如 `user:pass@tcp(db:3306)/one-api`；不设则用 SQLite | 空（SQLite） |
| `SQLITE_PATH` | SQLite 文件路径 | `one-api.db` |
| `REDIS_CONN_STRING` | Redis 连接串，如 `redis://redis` | 空 |
| `SYNC_FREQUENCY` | 配置/渠道缓存同步周期（秒）；**同时设置 Redis 与该项才会启用 Redis** | 600 |
| `MEMORY_CACHE_ENABLED` | 内存缓存渠道与倍率 | false |
| `SESSION_SECRET` | 会话密钥，多节点必须一致 | 随机 |
| `CHANNEL_TEST_FREQUENCY` | 定时测活周期（分钟，0 关闭） | 0 |
| `RELAY_PROXY` | 访问上游的 HTTP 代理 | 空 |
| `TZ` | 时区 | `Asia/Shanghai`（compose） |

其余变量（渠道更新频率、全局限流、多节点 `NODE_TYPE=slave` 等）见 `docker-compose.yml` 注释与 [docs/DEPLOY.md](./docs/DEPLOY.md)。

### 后台设置

- **系统设置**：站点名、Logo、注册/登录方式、OAuth、SMTP、服务器地址等
- **运营设置**：模型倍率、补全倍率、分组倍率、重试次数、失败自动禁用 / 成功自动启用等
- **支付设置**：易支付网关、商户 ID/密钥、支付方式、充值价格、金额上下限——详见 [docs/PAYMENT.md](./docs/PAYMENT.md)

### 接入上游示例（DeepSeek）

1. 在 DeepSeek 开放平台创建 API Key
2. 后台「渠道 → 新建渠道」：类型选 `DeepSeek`，密钥填 Key，模型选 `deepseek-chat` / `deepseek-reasoner`（渠道 API 地址留空即官方地址；打开「批量添加」可一次导入多个 Key 形成号池）
3. 后台「令牌 → 新建令牌」得到 `sk-` 令牌
4. 客户端把 `base_url` 指向 `http(s)://你的域名/v1`、`api_key` 用 AI Hub 令牌、`model` 用 `deepseek-chat` 即可

## 文档

- [docs/DEPLOY.md](./docs/DEPLOY.md) — 部署指南（Docker Compose / 反向代理 / 升级备份 / 服务器要求）
- [docs/PAYMENT.md](./docs/PAYMENT.md) — 易支付在线充值配置与接口说明
- [docs/API.md](./docs/API.md) — 管理 API（系统访问令牌调用）

## 目录结构

```
common/      公共库（配置、支付签名、数据库、工具）
controller/  管理 API 与支付回调控制器
middleware/  鉴权、限流、渠道分发
model/       数据模型（渠道、令牌、用户、日志、充值订单）
relay/       转发核心（adaptor 适配器、计费、渠道类型）
router/      路由注册
web/berry/   berry 前端（唯一维护主题）
docs/        文档
```

## 许可证与致谢

本项目基于 [One API](https://github.com/songquanpeng/one-api) 开发，遵循 [MIT License](./LICENSE)。

- One API — Copyright (c) 2023 [JustSong](https://github.com/songquanpeng)，MIT
- berry 主题 — 来自 [MartialBE](https://github.com/MartialBE)
- 按 One API 的许可要求，页面底部保留了原项目与作者的署名链接
