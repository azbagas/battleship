# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.1.0] - 2026-12-08

### Added
- **Single-Player AI Opponent (`F-09`):** Server-side Hunt & Target AI (`internal/game/ai.go`) with checkerboard parity and axis-aligned targeting, virtual solo AI rooms (`lobby.createAI`) starting directly in placement with an 800 ms turn delay, instant solo rematch, SQLite `is_ai` persistence, and **Play vs AI** CTAs in the lobby.
- **Live Online Player Count (`F-10`):** Real-time count of connected human players across the lobby and active rooms broadcast via `lobby.snapshot` and `lobby.update` (`presence`) and displayed in the lobby header.
- **Owner Analytics Dashboard (`F-11`):** Password-protected `/admin` route and `/api/admin/*` endpoints backed by read-only SQLite analytics (`24h`/`7d`/`30d`/`all` and `all`/`pvp`/`ai` filters, KPI cards, Recharts volume/outcome charts, paginated recent matches table) with fail-closed `ADMIN_PASSWORD` auth, per-IP login rate limiting, and HMAC-SHA256 `HttpOnly` `SameSite=Strict` cookies.
- **Post-Game Return to Room (`room.return`):** PvP players can return to the ready-up room after a finished match while seeing whether the opponent is still on Game Over (`WAITING`), promoting to an open waiting room if the opponent leaves.
- **Match Playtime Duration:** Server-authoritative match duration (`durationSec`) included in `game.over` and finished `room.state` payloads and displayed on the Game Over screen.
- **Fleet Placement UX:** Support for placing ships across gaps, dragging already-placed ships on the grid, and rotating mid-drag.
- **Session Inactivity & Battle AFK Timeouts:** 15-minute all-state session inactivity logout (`IDLE_TIMEOUT_SEC`, `SESSION_IDLE_TIMEOUT`) and 60-second battle AFK disconnect timer starting after a player's first auto-shot (cleared on manual fire).
- **CI/CD Pipeline (`Ops-01`):** GitHub Actions CI (backend `golangci-lint` v2, `go test -race`, build; frontend lint, Vitest, build; Playwright E2E; Docker build check) and CD workflows building `linux/amd64` GHCR images, deploying via SSH (`docker-compose.prod.yml` + `deploy/deploy.sh`), running `/healthz` smoke checks, auto-rolling back on failure, and pruning old images.

### Changed
- **Lobby Visibility & Layout:** Keep occupied PvP rooms visible as disabled rows until closed, center the title on Home and Lobby screens, remove redundant subtitles/footer taglines, and move the room capacity indicator beside the `Game Rooms` heading with an accessible tooltip.
- **Session Restore on Mount:** Only active rooms/matches auto-restore on page load (`resumeOnly: true`); roomless or expired sessions return to `HomeScreen` with the saved display name pre-filled.
- **Docker Compose:** Added CPU and memory resource limits to `docker-compose.yml`.

### Fixed
- **Room Capacity Accounting:** Count `finished` PvP rooms toward the 10-room public cap until deleted, and exclude solo AI rooms from the public PvP cap under a separate 20-room AI cap (`AI_ROOM_CAP_REACHED`).
- **Cross-Tab Session Conflict:** Automatically sign out the previous tab when starting a fresh session in another tab and clear stale handshake errors on `hello.ok`.

## [1.0.1] - 2026-11-17

### Changed
- **Docker & Reverse Proxy:** Load optional `backend/.env` via `env_file` in `docker-compose.yml`, add `restart: unless-stopped` to both services, bind `frontend` to `127.0.0.1:3000:80`, and preserve client IP headers (`X-Forwarded-For $proxy_add_x_forwarded_for`) in `frontend/nginx.conf`.

## [1.0.0] - 2026-11-17

### Added
- **Session Identity & Reconnection (`F-01`, `F-06`):** Frictionless display-name entry (1–20 chars), cryptographically random session tokens persisted in `localStorage`, single-active-tab enforcement (`SESSION_ALREADY_ACTIVE`), automatic exponential-backoff reconnection, and a 60-second disconnect grace window with live opponent countdown.
- **Live Public Lobby & Ready-Up (`F-02`, `F-03`):** Real-time public waiting room list (oldest-first, 10-room global cap), atomic room join, host cancel, and pre-game mutual ready-up confirmation.
- **Fleet Placement (`F-04`):** Timed 60-second setup phase on a 10×10 grid for the classic 5-ship fleet (Carrier 5, Battleship 4, Cruiser 3, Submarine 3, Destroyer 2) with desktop drag-and-drop, touch tap-to-place, keyboard shortcuts, ship rotation, **Randomize**, draft sync, and automatic placement of unplaced ships on timeout.
- **Turn-Based Battle (`F-05`):** Random starting player, strict alternating single-shot turns, 30-second turn timer with automatic random fallback shots (`auto: true`), hit/miss/sunk resolution, recent combat log, and SVG top-down ship blueprints.
- **Game Over, Rematch & Match Persistence (`F-07`):** Post-match debrief modal/screen with end reasons (`all_sunk`, `forfeit`, `disconnect_timeout`, `abandoned`), mutual rematch flow returning directly to placement, cancellation notifications when an opponent leaves, and SQLite match recording via pure-Go `modernc.org/sqlite` (WAL mode).
- **Responsive UX, Accessibility & Fair Play (`F-08`):** Mobile-first layout down to 360px with target/defense view toggle, color-blind-safe hit/miss/sunk shapes and patterns, keyboard grid navigation, and strict server-authoritative state hiding opponent coordinates until sunk or game end.
- **Operations, Security & Tooling:** Go `net/http` + `coder/websocket` backend (`/healthz`, `/ws`), structured `slog` logging, `TRUST_PROXY`-gated IP extraction, per-IP handshake/connection limits, per-connection message rate limiting, bounded async WebSocket outbox with slow-consumer disconnect, `crypto/rand` RNG, Docker Compose + Nginx deployment with security headers, and Vitest / Go `-race` / Playwright E2E test suites.
