# AI Hub

English | [简体中文](./README.md)

_Unified LLM API gateway: one key for all major models, with an admin console, channel pooling, token distribution, usage billing and online top-up._

AI Hub is a fork of [One API](https://github.com/songquanpeng/one-api) (MIT). It exposes an OpenAI-compatible API and unifies upstream model providers behind a single entry point for management, distribution and billing.

## Features

- **Unified API**: OpenAI-compatible `/v1/chat/completions`, `/v1/models`, `/v1/embeddings`, `/v1/images/generations`, `/v1/audio/*`, with streaming (SSE) and pass-through `reasoning_content`
- **Many upstreams**: 30+ built-in adapters (OpenAI, Anthropic, Google Gemini, DeepSeek, Qwen, Zhipu GLM, Doubao, Moonshot, MiniMax, Ollama, ...) plus any OpenAI-compatible custom endpoint
- **Channel management**: multi-channel load balancing (priority + random), batch multi-key import, scheduled health checks, auto-disable / auto-enable on failure, model mapping, system prompt
- **Tokens & billing**: model ratio × completion ratio × group ratio; token quota, expiry, model whitelist, IP restriction; 2025-generation model prices included
- **Users**: sign-up / login / referral rewards; optional GitHub, Lark, OIDC and WeChat OAuth
- **Online top-up**: rainbow-epay compatible payment gateway (Alipay / WeChat / QQ Wallet) plus direct Alipay page-pay via gopay, with signature verification, idempotent callback and order query; redemption codes retained
- **Admin console**: dashboard, channel / token / log / redemption / user management, operation / system / payment settings
- **Easy deployment**: single binary (frontend embedded) or Docker Compose (app + MySQL + Redis)

## Quick start

### Docker Compose (recommended)

```bash
cp .env.production.example .env   # fill in MySQL passwords and SESSION_SECRET
docker compose up -d --build
```

Open <http://localhost:3000>; default admin is `root` / `123456` (**change the password immediately**).

> Compose defaults to a locally built image (`ai-hub-api`); set `AI_HUB_IMAGE=ghcr.io/saxon0710/ai-hub:latest` in `.env` to use the published image. See [docs/DEPLOY.md](./docs/DEPLOY.md) for reverse proxy (SSE), upgrades and backups. (The docs are in Chinese.)

### Single container (SQLite)

```bash
docker run -d --name ai-hub --restart always -p 3000:3000 \
  -e THEME=berry -e TZ=Asia/Shanghai \
  -v /opt/ai-hub/data:/data \
  ghcr.io/saxon0710/ai-hub:latest
```

### Local development

```bash
# Frontend (berry is the only maintained theme; output goes to web/build/berry for go:embed)
cd web/berry && npm install && npm run build && cd ../..

# Backend (CGO is required for SQLite; needs gcc)
go run . --port 3000 --log-dir ./logs
```

## Configuration

### Environment variables (common)

| Variable | Description | Default |
|---|---|---|
| `THEME` | Frontend theme (only `berry` ships) | `berry` |
| `SQL_DSN` | MySQL/PostgreSQL DSN, e.g. `user:pass@tcp(db:3306)/one-api`; SQLite if unset | empty (SQLite) |
| `SQLITE_PATH` | SQLite file path | `one-api.db` |
| `REDIS_CONN_STRING` | Redis connection string, e.g. `redis://redis` | empty |
| `SYNC_FREQUENCY` | Cache sync interval (seconds); **Redis requires both this and `REDIS_CONN_STRING`** | 600 |
| `MEMORY_CACHE_ENABLED` | In-memory caches for channels and ratios | false |
| `SESSION_SECRET` | Session secret, must match across nodes | random |
| `CHANNEL_TEST_FREQUENCY` | Periodic health-check interval (minutes, 0 = off) | 0 |
| `RELAY_PROXY` | HTTP proxy for upstream requests | empty |
| `TZ` | Timezone | `Asia/Shanghai` (compose) |

See comments in `docker-compose.yml` and [docs/DEPLOY.md](./docs/DEPLOY.md) for more (channel test/update intervals, rate limits, multi-node `NODE_TYPE=slave`, ...).

### Admin settings

- **System**: site name, logo, registration/login options, OAuth, SMTP, server address
- **Operation**: model / completion / group ratios, retry times, auto disable / enable channels
- **Payment**: epay gateway, merchant ID/secret, payment methods, price, min/max amount — see [docs/PAYMENT.md](./docs/PAYMENT.md)

### Upstream example (DeepSeek)

1. Create an API key on the DeepSeek open platform
2. Admin → Channels → New channel: type `DeepSeek`, paste the key, pick models `deepseek-chat` / `deepseek-reasoner` (leave base URL empty for the official endpoint; turn on batch-add to import multiple keys into a pool)
3. Admin → Tokens → New token to get an `sk-` token
4. Point your client's `base_url` to `http(s)://your-domain/v1`, use the AI Hub token as `api_key`, and `deepseek-chat` as `model`

## Documentation

- [docs/DEPLOY.md](./docs/DEPLOY.md) — deployment guide (Docker Compose, reverse proxy, upgrade/backup, server sizing)
- [docs/PAYMENT.md](./docs/PAYMENT.md) — epay online top-up configuration and API
- [docs/API.md](./docs/API.md) — management API (system access token)

## License & credits

Based on [One API](https://github.com/songquanpeng/one-api), licensed under the [MIT License](./LICENSE).

- One API — Copyright (c) 2023 [JustSong](https://github.com/songquanpeng), MIT
- berry theme — by [MartialBE](https://github.com/MartialBE)
- Upstream attribution links in the page footer are kept as required by the One API license
