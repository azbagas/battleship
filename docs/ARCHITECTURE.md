# Architecture

<!-- The technical counterpart to PRD.md. This is where stack, structure, data, and design decisions live.
     Keep it current: describe the system as it IS, not its history. -->

## Overview
Online Battleship is built as a monorepo with a React + TypeScript single-page application (SPA) frontend and a single-process, server-authoritative Go backend. All live state (sessions, lobby rooms, boards, turns, and timers) lives in memory inside the Go server, while real-time lobby and game events flow over WebSockets. When a match finishes, the backend writes a single summary record to an embedded SQLite database. The system deploys on a single VPS via Docker Compose behind a reverse proxy that terminates TLS and serves the static frontend build.

## Tech Stack
| Layer | Choice | Why |
|-------|--------|-----|
| Language | TypeScript (Frontend), Go (Backend) | Type safety on the client; fast, simple concurrency and single-binary deployment on the server. |
| Framework | React + Vite + `lucide-react` + `react-router-dom` + `recharts` (Frontend), Go `net/http` + WebSocket library (`github.com/coder/websocket`) | Lightweight SPA setup with dedicated `/admin` routing and charts on the client; minimal backend overhead with one goroutine per connection. |
| Database | SQLite via pure-Go driver (`modernc.org/sqlite`) | Zero-ops single-file persistence for finished game records without requiring CGO in Docker builds. |
| Testing | Go `testing` (`-race`, injectable clock), Vitest + React Testing Library, Playwright | Exhaustive unit, timer, concurrency, and two-browser end-to-end verification. |
| Hosting/Deploy | GitHub Actions CI/CD → GHCR (`linux/amd64`) + Docker Compose on a single VPS (behind host Caddy reverse proxy) | Offloads container builds from the VPS, provides SHA-tagged images for fast rollback, and preserves the mounted SQLite volume and `backend/.env`. |

## Folder Structure
```
battleship/
├── frontend/            # React app (Vite + TypeScript)
│   └── src/
│       ├── features/    # Screen modules (home, lobby, ready-up, placement, battle, game-over, admin)
│       ├── components/  # Cross-screen UI primitives (GridFrame, ConfirmDialog, ReconnectingBanner, ShipSvg, etc.)
│       ├── hooks/       # Shared hooks (useCountdown, useGridKeyboardNav, useElapsedTime)
│       ├── context/     # SessionProvider & LobbyProvider (+ roomStateMappers, lobbyErrorMessages)
│       ├── services/    # wsClient and localStorage sessionStore
│       ├── types/       # WebSocket protocol types and error codes
│       └── utils/       # Pure placement validation, coordinate notation, sanitization, roomParticipants
├── backend/             # Go module
│   ├── cmd/server/      # main entrypoint, HTTP/WS server, config.go env loader, graceful shutdown
│   ├── internal/admin/  # owner-only /api/admin/* cookie auth, login rate limiting, analytics endpoints
│   ├── internal/game/   # pure game logic (board, ships, shots, win check, per-player views, Hunt & Target AI)
│   ├── internal/lobby/  # session registry, Room timers, typed events, & phase ops (*_ops.go, ai_ops.go, persistence.go)
│   ├── internal/ws/     # WebSocket transport, sender.go outbox, protocol aliases, rate/IP limits
│   └── internal/store/  # SQLite persistence and read-only analytics queries for completed games
├── .github/workflows/   # GitHub Actions CI (ci.yml) and GHCR/SSH CD (cd.yml) pipelines
├── deploy/              # VPS deployment script (deploy.sh) with smoke checks & rollback
├── docker-compose.yml   # Local & base Docker Compose stack
├── docker-compose.prod.yml # Production Compose override pulling GHCR images
├── README.md            # Human-facing setup and usage
└── docs/                # PRD.md, ARCHITECTURE.md, TASKS.md, PROTOCOL.md
```

## Components & Responsibilities
- **`frontend`:** Organized by feature module under `frontend/src/features/` (`home`, `lobby`, `ready-up`, `placement`, `battle`, `game-over`, `admin`), backed by shared cross-screen primitives in `components/`, reusable hooks in `hooks/`, and pure helpers in `utils/`. `AppRoutes` routes `/admin` directly to the owner-only `AdminPage` without opening a WebSocket, while all other routes render the game SPA (`SessionProvider` + `LobbyProvider`) projecting server messages into UI state without computing authoritative game outcomes locally.
- **`backend/cmd/server`:** Application entrypoint (`main.go`) and Viper-backed configuration loader (`config.go`, reading `.env` and OS environment variables via `github.com/spf13/viper`). Parses runtime settings (port, log level/format, allowed origins, SQLite path, payload/rate/IP limits, proxy trust, admin auth settings), exposes `/healthz`, `/ws`, and `/api/admin/*`, wires `store`, `lobby`, `ws`, and `admin`, and handles `SIGTERM` for graceful shutdown.
- **`backend/internal/admin`:** Serves the owner-only `/api/admin/*` HTTP API (`login`, `logout`, `me`, `analytics`, `matches`). Fails closed (`503`) unless `ADMIN_PASSWORD` is configured, enforces per-IP login rate limiting (`5/min`, burst `5`) using `ws.ExtractClientIP`/`ws.HandshakeLimiter`, verifies passwords in constant time, and issues HMAC-SHA256 signed `HttpOnly` `SameSite=Strict` session cookies.
- **`backend/internal/game`:** Pure, deterministic game engine with zero I/O and no timers. Validates ship placements (10×10 bounds, 5-ship fleet, no overlaps, adjacent ships allowed), generates random fleets and partial auto-placements, resolves shots (miss, hit, sunk), selects random untargeted cells for timed-out turns, runs fair Hunt & Target AI shot selection (`ai.go`) from outgoing shot history alone, checks win conditions, and builds per-player board views so unrevealed opponent ships never leak.
- **`backend/internal/lobby`:** Manages the in-memory session registry (`session.go`), `Room` models and timer lifecycle (`room.go`), typed outbound event payloads (`events.go`), SQLite match recording (`persistence.go`), and `LobbyManager` operations organized by feature/phase (`manager.go`, `lobby_ops.go`, `ai_ops.go`, `ready_ops.go`, `placement_ops.go`, `battle_ops.go`, `disconnect_ops.go`, `rematch_ops.go`). Owns room timers (60s placement, 30s turn, 800ms AI turn delay, 60s disconnect grace) via an injectable `Clock` interface and serializes state mutations under `LobbyManager.mu`.
- **`backend/internal/ws`:** Manages WebSocket upgrades, origin checks, opt-in proxy IP extraction (`TRUST_PROXY`), per-IP handshake rate limiting and concurrent connection caps (`ip_tracker.go`), ping/pong heartbeats (`handler.go`), per-connection message rate limits (`rate_limiter.go`), bounded non-blocking outbound queues with write timeouts (`sender.go`), and JSON envelope/payload aliases (`protocol.go`). Rejects a second concurrent connection attempting to use an already-connected `sessionToken`.
- **`backend/internal/store`:** Initializes the SQLite schema (including `idx_games_ended_at` and `idx_games_is_ai_ended_at` indexes), writes a single immutable record to the `games` table whenever a game concludes (`all_sunk`, `forfeit`, `disconnect_timeout`, or `abandoned`), and provides read-only analytics and paginated match queries (`analytics.go`) for `/api/admin/*`.

## Data Model

### In-Memory Entities

#### `Player`
- `playerId`: `string` — internal server-generated unique identifier; sole basis of authority.
- `displayName`: `string` — 1–20 trimmed characters, control characters stripped, non-unique.
- `sessionToken`: `string` — cryptographically random, unguessable token stored by the client in `localStorage`.
- `connectionState`: `enum (connected | disconnected)` — current WebSocket attachment status.
- `currentRoomId`: `string | null` — enforces at most one active room/game per player.
- `disconnectedAt`: `timestamp | null` — set when connection drops to track the 60s grace window.

#### `Room`
- `roomId`: `string` — unique room identifier.
- `isAI`: `bool` — marks single-player rooms against the server-side `ai_opponent`.
- `hostPlayerId`: `string` — creator of the room.
- `guestPlayerId`: `string | null` — joined opponent (`"ai_opponent"` for AI rooms, `null` while waiting).
- `phase`: `enum (waiting | ready-up | placement | battle | finished)` — lifecycle stage.
- `hostReady` / `guestReady`: `bool` — ready-up flags during `ready-up` phase and rematch acceptance flags during `finished` phase.
- `createdAt`: `timestamp` — used to sort waiting rooms oldest-first and show wait duration.
- `timers`: room-owned handles for placement deadline (60s), turn deadline (30s), AI turn thinking delay (800ms), and per-player disconnect grace deadlines (60s).

#### `Game`
- `boards`: `map[playerId]Board` — each player's 10×10 grid containing ship placements (Carrier 5, Battleship 4, Cruiser 3, Submarine 3, Destroyer 2) and incoming shots received.
- `fleetConfirmed`: `map[playerId]bool` — whether each player has locked in their fleet.
- `turnPlayerId`: `string` — player whose turn it currently is.
- `placementDeadline`: `timestamp` — UTC timestamp when the 60s placement timer expires.
- `turnDeadline`: `timestamp` — UTC timestamp when the current 30s turn timer expires.
- `shotLog`: `[]ShotRecord` — ordered history of shots (`shooterSlot`, `cell`, `result`, `sunkShip`, `auto`, `timestamp`).

### SQLite Schema (`games` table)
Written once per finished game (no personal data beyond self-chosen display names):
- `id`: `TEXT PRIMARY KEY` — unique game ID.
- `started_at`: `TIMESTAMP NOT NULL` — when placement/battle started.
- `ended_at`: `TIMESTAMP NOT NULL` — when the game concluded.
- `player1_name`: `TEXT NOT NULL` — host display name at match time.
- `player2_name`: `TEXT NOT NULL` — guest display name at match time.
- `winner_slot`: `INTEGER NULL` — `1`, `2`, or `NULL` if `abandoned`.
- `end_reason`: `TEXT NOT NULL` — one of `all_sunk`, `forfeit`, `disconnect_timeout`, `abandoned`.
- `total_shots`: `INTEGER NOT NULL` — total shots fired in the match.
- `shot_log`: `TEXT NOT NULL` — JSON array of ordered shots and results for future analytics/replay.
- `is_ai`: `INTEGER NOT NULL DEFAULT 0` — `1` for single-player AI matches, `0` for PvP matches.

### WebSocket Protocol Summary
All messages are JSON envelopes of the form `{ "type": string, "payload": object }` (full wire specification documented in `docs/PROTOCOL.md` during implementation):
- **Client → Server:**
  - `hello` (`name`, optional `sessionToken`, optional `resumeOnly`)
  - `lobby.create`, `lobby.createAI`, `lobby.cancel`, `lobby.join` (`roomId`)
  - `placement.submit` (`ships`), `placement.ready`
  - `room.ready`, `room.unready`, `room.leave`, `room.return`
  - `battle.fire` (`cell`)
  - `game.leave`
  - `rematch.accept`, `rematch.decline`
- **Server → Client:**
  - `hello.ok` (`playerId`, `sessionToken`, `restoredState`)
  - `lobby.snapshot` (visible PvP rooms list with open rooms first then occupied rooms, room capacity, `onlinePlayers`), `lobby.update` (room `upsert`/`remove` or player `presence` count update)
  - `room.state` (`phase`, `opponentName`, `deadlines`), `room.readyState` (`hostReady`, `guestReady`)
  - `placement.confirmed` (`confirmed`, `ships?`, `auto?`), `placement.opponentReady` (`roomId`)
  - `battle.start` (`firstPlayerId`), `battle.shotResult` (`by`, `cell`, `result`, `sunkShip?`, `auto?`), `battle.turn` (`turnPlayerId`, `deadline`)
  - `opponent.disconnected` (`graceDeadline`), `opponent.reconnected`
  - `game.over` (`winnerPlayerId`, `reason`)
  - `rematch.offered`, `rematch.cancelled`
  - `room.returnRequested`, `room.returnCancelled`
  - `error` (`code`, `message`)

## Data Flow
1. **Session Handshake:** Client opens a WebSocket connection and sends `hello` with `name`, any stored `sessionToken`, and `resumeOnly: true` on initial page mount. Server validates/sanitizes the name and rejects expired idle sessions in `AttachConnection`. When `resumeOnly` is true, the server only resumes sessions with an active room (`CurrentRoomID != ""`) and otherwise returns `SESSION_NOT_RESUMABLE` so the client clears the stale token and lands on the home screen with the saved display name pre-filled. On explicit login (or live reconnect), the server resumes or creates a new cryptographically random `sessionToken` and `playerId`, replying with `hello.ok` and either `room.state` or `lobby.snapshot`.
2. **Lobby & Ready-Up:** When a player sends `lobby.create` (and total rooms < 10), the server allocates a `waiting` room and broadcasts `lobby.update` (`upsert`) to lobby clients. When a guest sends `lobby.join`, the lobby manager atomically transitions the room to `ready-up`, broadcasts `lobby.update` (`upsert` with `guestName` and `phase: "ready-up"`) so the room stays visible as disabled in the public lobby across all active phases (`ready-up`, `placement`, `battle`, `finished`) until deleted, and sends `room.state` to both players. Once both send `room.ready`, the room transitions to `placement` and starts the 60s placement timer.
3. **Fleet Placement:** Each player sends `placement.submit` / `placement.ready` with their 5 ship coordinates. The room calls `game.ValidateFleet`; if valid, the fleet is locked and the opponent receives `placement.opponentReady`. If the 60s timer fires first, the room invokes `game.AutoPlaceRemaining` for any unconfirmed player. Once both fleets are locked, the server randomly picks the starting player, transitions to `battle`, sends `battle.start` and `battle.turn`, and starts the 30s turn timer.
4. **Battle Loop:** On their turn, the active player sends `battle.fire` (`cell`). The room verifies turn ownership and phase, invokes `game.FireShot`, and broadcasts `battle.shotResult` (miss, hit, or sunk with ship type and cells) to both players. If the 30s turn timer expires, the room calls `game.FireRandomShot` (`auto: true`). If all 5 ships of a fleet are sunk, the room transitions to `finished`, emits `game.over`, and writes the match record to SQLite via `store`.
5. **Disconnects, Rematches & Return to Room:** WebSocket ping/pong heartbeats detect dropped connections and start a 60s grace timer (`opponent.disconnected`). Reconnecting with the same `sessionToken` within 60s cancels the grace timer, sends a filtered `hello.ok` snapshot, and notifies the opponent (`opponent.reconnected`). Expiry of the grace timer ends the game as `disconnect_timeout` (or `abandoned` if both are disconnected). After a normal `all_sunk` finish, mutual `rematch.accept` messages create a fresh `Game` in the `placement` phase with a re-randomized starting player. After any PvP finish, the first player to send `room.return` immediately enters `ready-up` seeing the opponent as `WAITING` (`hostWaiting`/`guestWaiting`) while the opponent stays on Game Over (`room.returnRequested`); if the opponent then sends `room.return`, they join `ready-up` and flip to `STANDBY`, whereas if the opponent leaves or disconnects, the waiting player becomes host in an open `waiting` room (which also happens immediately if the opponent was already absent).

## External Services & Integrations
- None.

## Key Decisions
- **Pure game engine (`internal/game`):** Holds no timers, goroutines, or I/O. Takes `(state, action)` and returns `(newState, events)`. Trade-off: Requires the `lobby`/room layer to translate timer ticks and network intents into engine calls, but makes core game rules 100% deterministic and trivial to unit test.
- **Room-owned timers with injectable clock:** Placement (60s), turn (30s), and disconnect grace (60s) timers live in the room coordinator using an injectable clock interface. Trade-off: Slight boilerplate for clock abstraction, but enables fast, deterministic timeout testing without real sleeps.
- **Per-player state projection:** The server builds tailored views per player and never serializes raw opponent board structs to clients. Trade-off: Two serialization passes per state snapshot, guaranteeing zero information leakage of unrevealed ships.
- **In-memory live state + SQLite only on game end:** Active rooms and boards live exclusively in Go memory; SQLite is written once when a game finishes using pure-Go `modernc.org/sqlite`. Trade-off: A server restart drops in-flight games, which is explicitly acceptable for v1 in exchange for low latency and zero CGO/external DB dependencies.
- **Single active connection per session token:** A second WebSocket connection presenting an already-connected `sessionToken` is rejected so the existing tab stays active. Trade-off: Users cannot mirror the same game across two open tabs simultaneously, avoiding split-brain client state.
- **In-memory token bucket rate limiting, session eviction, and IP connection tracking:** Per-connection message rate limiting (10 msg/s, burst 20) and per-IP handshake rate limiting (5/s, burst 20) are managed via in-memory token buckets, while client IPs default to `RemoteAddr` unless `TRUST_PROXY=true` is enabled and are capped at 10 concurrent conns/IP. Idle disconnected sessions without an active room are pruned after 5 minutes (or oldest-first above 2,000 sessions) to bound memory. Trade-off: Limits and session state are local to the process and reset on restart, matching the single-VPS in-memory architecture without requiring Redis.
- **Feature-module frontend layout (`src/features/`):** Each game phase owns a folder containing its screen composer, phase-specific hooks, and sub-components, while only cross-screen UI (`GridFrame`, `ConfirmDialog`, `ReconnectingBanner`, `ShipSvg`, `ConnectionBadge`, `BrandLogo`, `OpponentDisconnectBanner`) lives in `src/components/`. `LobbyProvider` keeps its single `useLobby()` context API while isolating pure message mappers (`roomStateMappers.ts`) and error translation (`lobbyErrorMessages.ts`). Trade-off: Preserves zero consumer/mock churn while eliminating multi-hundred-line screen components and duplicated timers, grid chrome, and room-state hydration logic.
- **Feature-scoped files inside `internal/lobby` (`*_ops.go`) + typed `events.go`:** Backend packages stay organized by bounded domain (`game`, `lobby`, `ws`, `store`) because all phases mutate the shared `Room` state under a single `LobbyManager.mu` lock, while `LobbyManager` methods are split into feature-scoped operation files (`lobby_ops.go`, `ready_ops.go`, `placement_ops.go`, `battle_ops.go`, `disconnect_ops.go`, `rematch_ops.go`). `ws/protocol.go` aliases `lobby` event payload structs so both layers share a single typed schema without circular imports. Trade-off: Avoids artificial cross-package lock/visibility exports while removing monolith duplication.
- **GitHub Actions CI/CD with GHCR prebuilt images and SSH Compose override:** `ci.yml` runs backend (`golangci-lint` v2, `go test -race`, `go build`), frontend (`eslint`, `vitest`, `tsc`/`vite build`), Playwright E2E, and Docker build checks on PRs and `dev` pushes. `cd.yml` gates `main` deploys on `ci.yml`, builds and pushes `linux/amd64` images to GHCR tagged `sha-<short>` and `latest`, syncs compose files + `deploy/deploy.sh` to the existing VPS folder, pulls using an ephemeral `GITHUB_TOKEN` login, verifies `/healthz` on both `:8080` and `:3000`, automatically rolls back to `.last_deployed_tag` on failure, and prunes unused images older than 7 days. Trade-off: Adds GHCR as an artifact registry compared to building on the VPS, in exchange for zero VPS build load, fast container swaps, and deterministic SHA-based rollbacks.

## Constraints & Non-Goals
- **Fairness & Validation (NFR-1 to NFR-4):** Server is the sole source of truth; every client message is validated for schema, size (max 32 KB via `conn.SetReadLimit`), game phase, and turn ownership. Malformed or out-of-turn messages return an `error` event and never crash the server.
- **Abuse & Resource Limits (NFR-5 to NFR-7):** Cap of 10 concurrent public PvP rooms (waiting + active + occupied finished) plus a separate cap of 20 concurrent solo AI rooms; per-connection message rate limit (10 msg/s, burst 20, returning `RATE_LIMIT_EXCEEDED`); per-IP upgrade rate limit (5/s, burst 20) and concurrent connection cap of 10 (`429 Too Many Requests`, ignoring `X-Forwarded-For`/`X-Real-IP` unless `TRUST_PROXY=true`); max read payload size of 32 KB (default 4 KB in `ws.NewHandler`); bounded 64-frame outbound queue with 5s write timeout to drop slow consumers; strict WebSocket `Origin` header verification (`ALLOWED_ORIGINS` pattern matching); CSPRNG-backed randomization (`crypto/rand`) for auto-placements, first-turn selection, and auto-shots; plain-text rendering of display names (1–20 chars, control chars stripped, immutable while in an active room).
- **Scale & Latency Targets (NFR-8 to NFR-10):** Single VPS instance supports ~100 concurrent connections (tens of concurrent games) with < 300 ms typical shot turnaround and prompt dead-peer detection via WebSocket ping/pong heartbeats.
- **Operability (NFR-12, NFR-13):** `/healthz` HTTP endpoint for container health checks; graceful `SIGTERM` handling draining active WebSocket connections cleanly with code 1001 (`websocket.StatusGoingAway`) within 5 seconds; operational limits and timeouts configurable via environment variables (`PORT`, `LOG_LEVEL`, `LOG_FORMAT`, `DB_PATH`, `ALLOWED_ORIGINS`, `TRUST_PROXY`, `MAX_PAYLOAD_BYTES`, `MAX_CONNS_PER_IP`, `RATE_LIMIT_MESSAGES_PER_SEC`, `RATE_LIMIT_BURST`, `IDLE_TIMEOUT_SEC`, `ADMIN_PASSWORD`, `ADMIN_COOKIE_SECRET`, `ADMIN_COOKIE_SECURE`).
- **Deliberate Non-Goals:** No horizontal scaling, no multi-node state synchronization, no persistent accounts, and no audio in v1.

## Known Technical Debt
- **Volatile in-flight state on restart:** Restarting the Go server clears the lobby and terminates in-progress games (reconnecting clients receive a clean notice and return to the home/lobby screen).
