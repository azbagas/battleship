# Online Battleship: Product Requirements

<!-- This file is the product truth. NO code, frameworks, or database schemas here.
     Describe WHAT the product does and for WHOM, never HOW it is built. -->

## Vision
Online Battleship is a browser-based, real-time, two-player implementation of the classic Battleship board game. It lets two strangers or friends start and finish a fair, cheat-proof game in a couple of clicks with zero sign-up friction, graceful handling of brief connection drops, and full support for both desktop and mobile browsers.

## Target User
Casual players on desktop or mobile browsers who want a quick game against another person online—either friends sharing the site URL or strangers finding each other in the public lobby—without creating an account or logging in.

## Success Criteria
- **Zero-friction entry:** A new visitor can enter a display name and reach the fleet placement screen in under 60 seconds when another player is waiting.
- **High completion rate:** At least 70% of started games end in a normal win (all ships sunk) rather than forfeit or abandonment.
- **Responsive feedback:** Shot results are delivered to both players with typical end-to-end latency under 300 ms on a normal connection.
- **Resilient sessions:** Fewer than 1% of games end due to server error, and the majority of reconnects within the 60-second grace period successfully resume the match.
- **Classic rules enforced:** 10×10 grids (columns A–J, rows 1–10); 5-ship fleet per player (Carrier 5, Battleship 4, Cruiser 3, Submarine 3, Destroyer 2); horizontal or vertical placement fully on the grid with no overlap (adjacent/touching ships allowed); alternating single-shot turns (no extra turn on hit); random starting player; first to sink all 5 opponent ships wins.

## MVP Features

<!-- Each feature gets an ID, a short description, and a "Done when" line.
     Tasks in TASKS.md reference these IDs. -->

### F-01 Display Name & Session Identity
**What:** Frictionless player identification using a chosen display name backed by an unguessable session identity that persists across page refreshes and brief disconnects.

**User flow:**
1. The player lands on the home screen, sees a short tagline, enters a display name (1–20 characters after trimming leading/trailing whitespace), and clicks **Play**.
2. The display name is remembered locally for future visits, and the player is assigned an opaque session identity.
3. If the player refreshes the page or reopens the site while in an active room or match (waiting room, ready-up, placement, battle, or game over), they are automatically restored to that room. If they are not in an active room or their session expired, they land on the home screen with their saved display name pre-filled.
4. If a connected player sends no actions for 15 minutes in any state (lobby, waiting room, ready-up, placement, battle, or game over), the server signs them out, releases any active room or forfeits any active match, and returns them to the home screen with an inactivity notice and their saved display name pre-filled.

**Done when:**
- Display names of 1–20 trimmed characters are accepted (control characters stripped, rendered strictly as plain text) and remembered locally across visits.
- Duplicate display names are allowed; the UI never relies on name uniqueness and always disambiguates by room or player role.
- Opening or refreshing the site with an existing session automatically restores an active room or match, lands on the home screen with the saved display name when no active room exists, and rejects a second browser tab with the same active session so the first stays active.
- Any connected player with no client activity for 15 minutes is automatically signed out across all states, returned to the home screen with an inactivity notice, and removed from any active room or match (releasing waiting/ready-up rooms or forfeiting in-progress matches).

### F-02 Live Public Lobby
**What:** Real-time public lobby where players browse waiting games, host a new room, or join an open room.

**User flow:**
1. Entering the lobby displays all open waiting rooms (oldest first) followed by active PvP rooms (`ready-up`, `placement`, `battle`, or `finished`) shown as disabled until closed, or an empty state inviting the player to host. Solo AI matches are not listed.
2. A player clicks **Create game** to open a waiting room and wait for an opponent, or clicks **Join** on an existing waiting room.
3. While waiting as host, the player can click **Cancel** to close the room and return to the lobby.

**Done when:**
- Lobby list updates live without manual refresh whenever PvP rooms are created, joined, change phase, return to waiting, or are closed/expired.
- A player can only be in one active room/game at a time.
- Joining a room is atomic: if two players click **Join** simultaneously, exactly one enters and the other sees a clear "game no longer available" message.
- Up to 10 public PvP rooms (waiting, in-play, or finished with players still on the post-game screen) can exist at once—a room continues to count toward the cap until all players have left or disconnected; when the cap is reached, **Create game** is disabled with an explanatory message.
- A waiting room is removed immediately if the host leaves or cancels, or after the 60-second grace period if the host disconnects.

### F-03 Pre-Game Ready-Up
**What:** Pre-game confirmation step after a guest joins a room so neither player begins placement until both are attentive and ready.

**User flow:**
1. When a guest joins a waiting room, the room remains visible in the public lobby as occupied/disabled and both players enter the ready-up screen.
2. Each player sees their opponent's display name, both players' ready status, and a **Ready** button.
3. Players click **Ready** (and may un-ready while waiting for the opponent); once both players are ready, the match advances to fleet placement.

**Done when:**
- Joining a room transitions it to ready-up without starting placement automatically.
- A player can toggle between Ready and Un-ready until both players are simultaneously ready, which immediately starts the placement phase (no timeout on ready-up).
- If a player leaves or disconnects past the 60-second grace period during ready-up, a departing guest returns the room to the waiting lobby for the host, whereas a departing host closes the room and returns the guest to the lobby.

### F-04 Fleet Placement Phase
**What:** Timed 60-second setup phase where both players position their 5 ships on their 10×10 grids manually or randomly and lock in their fleets.

**User flow:**
1. Each player sees their 10×10 grid, a ship dock containing their 5 unplaced ships, rotate and **Randomize** controls, a 60-second countdown, and an indicator showing whether the opponent has confirmed their fleet.
2. Players place ships via drag-and-drop on desktop or tap-to-select then tap-to-place on touch devices, rotate ships before or after placing, move already-placed ships, or click **Randomize** to place all 5 ships automatically.
3. The player clicks **Confirm fleet** to lock their arrangement; if the 60-second timer expires first, any remaining unplaced ships are auto-placed while keeping already-placed ships untouched, and the fleet is confirmed automatically.

**Done when:**
- Desktop drag-and-drop, touch tap-to-select/tap-to-place, ship rotation (button or key on desktop; button on mobile), moving placed ships, and **Randomize** all work smoothly.
- Out-of-bounds or overlapping placements are prevented in the UI and rejected by the server; adjacent/touching ships are permitted.
- **Confirm fleet** locks the player's board, updates the opponent's "opponent ready" indicator without leaking ship coordinates, and starts the battle phase once both fleets are confirmed (or auto-confirmed on the 60-second deadline).

### F-05 Turn-Based Battle Phase
**What:** Alternating single-shot combat with a 30-second turn timer, immediate hit/miss/sunk feedback, and automatic random shots on turn timeout.

**User flow:**
1. Once both fleets are confirmed, the starting player is chosen at random and a turn banner with a 30-second countdown appears.
2. On their turn, the active player selects an untargeted cell on the opponent's grid to fire; if the 30-second timer expires, a random untargeted cell is fired automatically on their behalf.
3. Both players see the shot result (**miss**, **hit**, or **sunk** with the sunk ship's type and cells revealed), updated remaining-ship counts, and an entry in the recent events log, and turns alternate until all 5 ships of one fleet are sunk.

**Done when:**
- First turn is chosen randomly, turns strictly alternate (one shot per turn, no bonus shot on hit), and previously targeted cells are visually distinct and unselectable.
- Every shot resolves as miss, hit, or sunk (revealing the sunk ship type and occupied cells) and is logged in a short recent-events feed.
- Expiring the 30-second turn timer fires a random untargeted cell labeled as an automatic shot and advances the turn. After a player's first automatic shot, a 60-second battle AFK timer starts for that player; firing a manual shot clears it, while letting the 60 seconds expire without a manual shot disconnects and signs out the AFK player and awards the win to the opponent.
- Both grids (own fleet with incoming shots; target grid with outgoing shots), active turn indicator, 30-second countdown, and remaining ships per side are clearly displayed.

### F-06 Disconnect Handling, Reconnection & Forfeit
**What:** Graceful handling of dropped connections during placement or battle via a 60-second reconnection window, plus explicit forfeit and server-restart recovery.

**User flow:**
1. If a player's connection drops, their client automatically attempts to reconnect and shows a reconnecting indicator, while the opponent sees a disconnect banner with a 60-second countdown.
2. If the disconnected player returns within 60 seconds, play resumes seamlessly (active placement or turn timers continue running during the disconnect).
3. If the 60-second grace period expires—or if a player clicks **Leave game** and confirms—the match ends immediately.

**Done when:**
- Clients automatically reconnect with backoff and restore full match state when returning within 60 seconds.
- Disconnect expiry forfeits the disconnected player and awards the win to the connected opponent, or records the match as *abandoned* with no winner if both players are disconnected when the grace period expires.
- Clicking **Leave game** prompts for confirmation and immediately forfeits the match in favor of the opponent.
- If the server restarts while a match is in progress, reconnecting clients are returned cleanly to the home/lobby screen with a message that their in-progress game was lost.

### F-07 Game Over, Rematch & Match History Recording
**What:** End-of-match summary screen with a mutual rematch flow, a return-to-room option for PvP matches, and persistent server-side recording of finished games.

**User flow:**
1. When a match ends, both players see the Game Over screen displaying the outcome (win, loss, or abandoned), reason (all ships sunk, forfeit, or opponent disconnected), fleet losses, total shots fired, and match playtime duration.
2. After a normal game end, players can click **Rematch**, **Return to room** (PvP only), or **Return to lobby**; if both accept **Rematch**, a new game starts directly in the placement phase with a re-randomized starting player.
3. On any PvP game-over screen (`all_sunk`, `forfeit`, or `disconnect_timeout`), either player can click **Return to room**: if the opponent is still on the Game Over screen, the returning player immediately enters the pre-game ready-up room showing the opponent's status as **Waiting** while the opponent stays on Game Over until they choose; if the opponent then clicks **Return to room**, they enter the ready-up room and their status updates to **Standby**, whereas if the opponent clicks **Return to lobby** (or disconnects), the waiting player becomes the room host in a waiting room open in the public lobby. If the opponent had already left or disconnected before the first player clicked **Return to room**, the player enters the waiting room directly as host.
4. If either player clicks **Return to lobby** or disconnects, any pending rematch offer is cancelled and the remaining player is notified.

**Done when:**
- Result screen accurately displays the outcome, end reason (`all_sunk`, `forfeit`, `disconnect_timeout`, or `abandoned`), and match summary stats (playtime duration and total shots fired).
- **Rematch** is offered only after a normal game end where both players are present, starts a new placement phase once both accept, and cancels cleanly if either leaves or disconnects.
- **Return to room** is offered on all PvP game-over screens (hidden in Solo AI matches): returning while the opponent is still on Game Over enters `ready-up` showing the opponent as `WAITING` until the opponent returns (`STANDBY`) or leaves (promoting the waiting player to host in `waiting`); returning when the opponent is already absent re-opens `waiting` directly as host and updates the live public lobby.
- Every finished game (win, forfeit, disconnect timeout, or abandoned) is persistently recorded once on completion with timestamps, display names, winner, end reason, total shots, and ordered shot log.

### F-08 Responsive UX, Accessibility & Fair Play
**What:** Responsive desktop and mobile layout, accessible visual and keyboard controls, and strict cheat prevention so hidden ship coordinates are never exposed prematurely.

**User flow:**
1. Desktop players view own and opponent grids side by side and can select cells, rotate ships, and confirm actions via mouse or keyboard.
2. Mobile players (down to ~360 px width) view the firing target grid as the primary view during battle with a toggle or compact view of their own fleet and touch-friendly cell sizes.
3. Color-blind players distinguish hit, miss, and sunk cells via distinct symbols and patterns in addition to color.

**Done when:**
- Layouts and grids remain usable without horizontal overflow from 360 px mobile screens up to desktop viewports.
- Hit, miss, and sunk markers use distinct shapes/symbols/patterns in addition to color, and core desktop interactions (cell selection, ship rotation, confirming) are keyboard accessible.
- Opponent ship positions are never transmitted to a client until revealed by a sunk ship event or the end of the game.

## Out of Scope
- Player accounts, authentication, passwords, OAuth, or persistent player profiles (owner-only `/admin` access is covered by F-11).
- Spectators.
- In-game or lobby chat of any kind (free text or preset emotes/messages).
- Rankings, ELO, leaderboards, skill-based matchmaking, or player-facing match history/replay UI.
- Alternate rule sets (salvo mode, shoot-again-on-hit, custom board sizes, custom fleets, ship-spacing rules).
- Sound effects or background audio.
- Name moderation/profanity filters.
- Multi-instance horizontal scaling and native mobile apps.

## Open Questions
- None. All v1 and v1.1 F-09 product questions (server-side single Hunt & Target AI, 800 ms delay, standard timers, separate 20-room AI cap, instant rematch after normal end, SQLite `is_ai` persistence) are resolved.

## v1.1 Features

### F-09 Single-Player AI Opponent
**What:** Server-authoritative single-player mode allowing a solo player to launch a full Battleship match against a smart computer opponent directly from the public lobby.

**User flow:**
1. From the public lobby (either the header action bar or the empty-lobby state), the player clicks **Play vs AI**.
2. The match skips waiting and ready-up and opens directly on the Fleet Placement screen against **AI Opponent**, whose fleet is already locked in.
3. The player places and confirms their fleet (or lets the 60-second timer auto-place), then plays a standard turn-based battle (30-second turn timer, random first turn) where the AI fires back after a brief natural delay using Hunt & Target tactics.
4. After a normal all-sunk finish, clicking **Rematch** immediately starts a fresh placement phase against the AI; clicking **Leave game** during placement or battle forfeits and returns the player to the lobby.

**Done when:**
- Clicking **Play vs AI** in the lobby starts a placement-phase room immediately (subject to a separate 20-room AI cap and the single-active-room rule, independent of the 10-room public PvP cap) with the AI's fleet pre-confirmed and hidden from the client.
- The AI uses fair Hunt & Target targeting (checkerboard hunting + following hits along ship axes) based solely on its own shot results, firing after a short (~800 ms) delay.
- Standard 60s placement, 30s turn, and 60s reconnect grace timers work identically to PvP; refreshing restores the active AI match, and grace expiry ends it as `disconnect_timeout` with the AI winning.
- Rematch after an `all_sunk` finish immediately begins a new placement phase with a re-randomized AI fleet, and every finished AI match is persisted to SQLite marked as an AI game.

### F-10 Live Online Player Count
**What:** Real-time indicator in the public lobby header showing how many human players are currently connected across the server.

**User flow:**
1. When a player enters the public lobby, the header bar displays the current count of connected players next to the connection status badge.
2. As other players connect to or disconnect from the server (whether browsing the lobby, waiting in a room, or playing a match), the displayed count updates live without refreshing.

**Done when:**
- The lobby header displays the live count of all connected human players (across lobby and active rooms, excluding AI) next to the connection badge without horizontal overflow on 360 px+ viewports.
- The count updates automatically in real time as players connect or disconnect, and restores accurately when returning to the lobby from a room or match.

## v1.2 Features

### F-11 Owner Analytics Dashboard
**What:** Password-protected `/admin` analytics dashboard for the site owner to inspect historical match metrics and completed game records stored in SQLite.

**User flow:**
1. Navigating to `/admin` displays a password sign-in form without opening a player game session.
2. After signing in with the configured admin password, the owner views historical KPI summary cards, a match-volume-over-time chart (PvP vs AI), an end-reason outcome breakdown, and a paginated table of recent matches.
3. The owner can filter all metrics, charts, and the match list by date range (`24h`, `7d`, `30d`, `All time`) and game mode (`All`, `PvP`, `AI`), refresh data on demand, and sign out.

**Done when:**
- `/admin` and all `/api/admin/*` endpoints fail closed when `ADMIN_PASSWORD` is unset and require a valid signed `HttpOnly` session cookie otherwise, with per-IP rate limiting on login attempts.
- Dashboard displays total games, PvP vs AI split, completion rate (`all_sunk` %), average match duration, average shots per match, a time-series volume chart, an end-reason breakdown, and a paginated recent-matches table sourced from SQLite.
- Date range (`24h`, `7d`, `30d`, `All time`) and mode (`All`, `PvP`, `AI`) filters update KPIs, charts, and the recent matches table consistently, and the layout remains usable from 360 px mobile screens up to desktop viewports.
