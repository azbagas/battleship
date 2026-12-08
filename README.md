# Battleship

<p align="center">
  <img src="frontend/public/logo.svg" alt="Battleship Logo" width="96" />
</p>

A browser-based, real-time, two-player online Battleship game built as a React/TypeScript SPA frontend with a server-authoritative Go + SQLite backend over WebSockets.

## Documentation
- [PRD (Product Requirements)](docs/PRD.md): Scope, user flows, and success criteria.
- [Architecture](docs/ARCHITECTURE.md): Technical architecture, data model, and invariants.
- [Protocol Specification](docs/PROTOCOL.md): WebSocket wire protocol, state transitions, message schemas, and error codes.
- [Tasks](docs/TASKS.md): Current development plan and task progress.
- [Changelog](CHANGELOG.md): Release history and version notes.

## Prerequisites
- [Go](https://go.dev/) 1.26+
- [Node.js](https://nodejs.org/) 22+ & npm
- [Docker](https://www.docker.com/) & Docker Compose (optional for local containerized run)

## Quick Start

### Install
```bash
npm run install:all
# or install individually:
# npm install && cd frontend && npm install && cd ../backend && go mod download
```

### Run Locally
Run both backend and frontend concurrently with a single command:
```bash
npm run dev
```

Or run them in separate terminals if preferred:
```bash
# Backend:
cd backend
go run ./cmd/server

# Frontend:
cd frontend
npm run dev
```

### Run with Docker Compose
```bash
docker compose up --build
```
Access frontend at `http://localhost:3000` and backend health check at `http://localhost:8080/healthz`.

## Configuration
The backend runs zero-config with sensible defaults out of the box and automatically loads `backend/.env` (without overriding existing OS environment variables) when present. Key environment variables (full list in [`backend/.env.example`](backend/.env.example)):
- `PORT`: HTTP/WebSocket listening port (default: `8080`).
- `LOG_LEVEL` / `LOG_FORMAT`: Structured logging level (`INFO`, `DEBUG`, `WARN`, `ERROR`) and format (`text`, `json`).
- `DB_PATH`: SQLite database file path for finished game records (default: `battleship.db`).
- `ALLOWED_ORIGINS`: Comma-separated list of allowed WebSocket origins (default: `*` in development).
- `MAX_PAYLOAD_BYTES`: Maximum incoming message payload size (default: `32768` = 32 KB).
- `MAX_CONNS_PER_IP`: Max concurrent WebSocket connections per IP address (default: `10`).
- `TRUST_PROXY`: Whether to trust `X-Real-IP` / `X-Forwarded-For` headers from a reverse proxy (default: `false`; set `true` behind Nginx/Caddy).
- `RATE_LIMIT_MESSAGES_PER_SEC` / `RATE_LIMIT_BURST`: Per-connection token bucket rate limiter (defaults: `10.0` msg/s, `20.0` burst).
- `IDLE_TIMEOUT_SEC`: Inactivity timeout in seconds before a connected player with no client actions is automatically signed out (default: `900` = 15 minutes).
- `ADMIN_PASSWORD`: Password enabling the owner-only `/admin` analytics dashboard (disabled by default when empty).
- `ADMIN_COOKIE_SECRET` / `ADMIN_COOKIE_SECURE`: Optional HMAC signing secret and explicit `Secure` cookie override for `/api/admin` sessions.

### Test
```bash
cd backend && go test -race ./... && cd ../frontend && npm test
npm run test:e2e
```

### Lint
```bash
cd backend && golangci-lint run && cd ../frontend && npm run lint
```

### Build
```bash
cd backend && go build ./cmd/server && cd ../frontend && npm run build
```

## CI/CD & Production Deployment
- **CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)):** Runs on pull requests (`main`, `dev`) and pushes to `dev` — executes backend `golangci-lint` v2 + `go test -race` + `go build`, frontend lint + Vitest + production build, Playwright Chromium E2E tests, and `linux/amd64` Docker build verification.
- **CD ([`.github/workflows/cd.yml`](.github/workflows/cd.yml)):** Runs on pushes to `main` (and manual `workflow_dispatch`) — runs CI, builds and pushes `linux/amd64` images to GHCR (`ghcr.io/<owner>/battleship-backend` and `ghcr.io/<owner>/battleship-frontend`) tagged `sha-<7-char>` and `latest`, copies `docker-compose.yml`, `docker-compose.prod.yml`, and `deploy/deploy.sh` to the VPS, pulls with an ephemeral `GITHUB_TOKEN` login, restarts containers (`up -d --no-build --wait`), runs `/healthz` smoke checks on `:8080` and `:3000`, automatically rolls back to the previous recorded tag on failure, and prunes unused images older than 7 days.

### Required GitHub Actions Secrets
Configure these under **Settings → Secrets and variables → Actions**:
- `VPS_HOST`: VPS IP address or hostname (SSH port `22`).
- `VPS_USER`: SSH username with permission to run `docker` / `docker compose`.
- `VPS_SSH_KEY`: Private key of a dedicated SSH deploy keypair whose public key is in `~/.ssh/authorized_keys` on the VPS.
- `VPS_APP_DIR`: Absolute path to the existing Battleship directory on the VPS (must match the current folder so `backend/.env` and the `battleship_data` SQLite volume are preserved).

### Manual Deploy / Rollback
Trigger **Actions → CD → Run workflow**:
- Leave `image_tag` blank to run CI, build, and deploy the selected branch HEAD.
- Set `image_tag` to an existing GHCR tag (e.g., `sha-ecd08f5`) to immediately deploy or roll back to that image without rebuilding.


