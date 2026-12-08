package lobby

import (
	"errors"
	"log/slog"
	"time"

	"github.com/azbagas/battleship/backend/internal/game"
)

type shotDispatch struct {
	roomID        string
	hostID        string
	guestID       string
	shooterID     string
	cell          game.Coord
	outcome       game.ShotOutcome
	auto          bool
	isWon         bool
	isAI          bool
	winnerID      string
	endReason     string
	totalShots    int
	durationSec   int64
	nextTurnID    string
	nextDeadline  time.Time
	hostView      RoomStateView
	guestView     RoomStateView
	lobbyRoomView WaitingRoomView
	subscribers   []string
	totalRooms    int
}

// initBattleLocked initializes the battle state for a room whose fleets are confirmed.
// Must be called with m.mu locked.
func (m *LobbyManager) initBattleLocked(room *Room) (string, time.Time, RoomStateView, RoomStateView) {
	if room.PlacementTimer != nil {
		room.PlacementTimer.Stop()
		room.PlacementTimer = nil
	}
	room.Phase = PhaseBattle

	room.HostBoard, _ = game.NewBoard(room.HostFleet)
	room.GuestBoard, _ = game.NewBoard(room.GuestFleet)
	room.ShotLog = make([]ShotRecord, 0)

	firstPlayerID := game.ChooseFirstPlayer(room.HostPlayerID, room.GuestPlayerID, m.rngOrCrypto())
	room.TurnPlayerID = firstPlayerID
	turnDeadline := m.scheduleTurnTimerLocked(room)
	if room.IsAI && firstPlayerID == AIPlayerID {
		m.scheduleAITurnLocked(room)
	}

	hostView := m.buildRoomStateViewLocked(room, "host")
	guestView := m.buildRoomStateViewLocked(room, "guest")

	slog.Info("battle phase initialized", "roomId", room.ID, "firstPlayerId", firstPlayerID, "turnDeadline", turnDeadline)
	return firstPlayerID, turnDeadline, hostView, guestView
}

func (m *LobbyManager) scheduleTurnTimerLocked(room *Room) time.Time {
	deadline := m.clock.Now().Add(turnTimeout)
	room.TurnDeadline = deadline
	roomID := room.ID
	room.TurnTimer = m.clock.AfterFunc(turnTimeout, func() {
		m.expireTurnTimer(roomID)
	})
	return deadline
}

// FireShot executes a shot action by an active player against the opponent grid during PhaseBattle.
func (m *LobbyManager) FireShot(playerID string, cell game.Coord) error {
	m.mu.Lock()
	room, err := m.getPlayerRoomLocked(playerID)
	if err != nil {
		m.mu.Unlock()
		slog.Warn("fire shot rejected", "playerId", playerID, "error", err)
		return err
	}

	if room.Phase == PhaseFinished {
		m.mu.Unlock()
		slog.Warn("fire shot rejected: game already finished", "playerId", playerID, "roomId", room.ID)
		return ErrGameOver
	}

	if room.Phase != PhaseBattle {
		phase := room.Phase
		m.mu.Unlock()
		slog.Warn("fire shot rejected: not in battle phase", "playerId", playerID, "roomId", room.ID, "phase", phase)
		return ErrNotInBattle
	}

	if room.TurnPlayerID != playerID {
		turnID := room.TurnPlayerID
		m.mu.Unlock()
		slog.Warn("fire shot rejected: not your turn", "playerId", playerID, "turnPlayerId", turnID)
		return ErrNotYourTurn
	}

	targetBoard, opponentID := targetBoardForShooter(room, playerID)
	if targetBoard == nil {
		m.mu.Unlock()
		return errors.New("target board not initialized")
	}

	dispatch, err := m.executeShotLocked(room, playerID, targetBoard, opponentID, cell, false)
	m.mu.Unlock()
	if err != nil {
		slog.Warn("fire shot rejected: invalid shot", "playerId", playerID, "cell", cell, "error", err)
		return err
	}

	m.dispatchShotOutcome(dispatch)
	return nil
}

// expireTurnTimer automatically executes a random untargeted shot on behalf of an active player upon 30s timeout.
func (m *LobbyManager) expireTurnTimer(roomID string) {
	m.mu.Lock()
	room, ok := m.rooms[roomID]
	if !ok || room.Phase != PhaseBattle {
		m.mu.Unlock()
		return
	}

	if room.TurnTimer != nil {
		room.TurnTimer.Stop()
		room.TurnTimer = nil
	}

	activePlayerID := room.TurnPlayerID
	targetBoard, opponentID := targetBoardForShooter(room, activePlayerID)
	if targetBoard == nil {
		m.mu.Unlock()
		return
	}

	cell, err := game.RandomUntargetedCell(targetBoard, m.rngOrCrypto())
	if err != nil {
		m.mu.Unlock()
		slog.Error("failed to find untargeted cell for auto-shot", "roomId", roomID, "error", err)
		return
	}

	dispatch, err := m.executeShotLocked(room, activePlayerID, targetBoard, opponentID, cell, true)
	m.mu.Unlock()
	if err != nil {
		slog.Error("failed to execute auto-shot", "roomId", roomID, "cell", cell, "error", err)
		return
	}

	m.dispatchShotOutcome(dispatch)
}

func targetBoardForShooter(room *Room, shooterID string) (*game.Board, string) {
	if shooterID == room.HostPlayerID {
		return room.GuestBoard, room.GuestPlayerID
	}
	return room.HostBoard, room.HostPlayerID
}

// executeShotLocked applies a manual or automatic shot, updates turn/win state, and captures views.
// Caller must hold m.mu.
func (m *LobbyManager) executeShotLocked(
	room *Room,
	shooterID string,
	targetBoard *game.Board,
	opponentID string,
	cell game.Coord,
	auto bool,
) (shotDispatch, error) {
	outcome, err := targetBoard.FireShot(cell)
	if err != nil {
		return shotDispatch{}, err
	}

	if room.TurnTimer != nil {
		room.TurnTimer.Stop()
		room.TurnTimer = nil
	}

	record := ShotRecord{
		ShooterID: shooterID,
		Cell:      cell,
		Result:    outcome.Result,
		SunkShip:  outcome.SunkShip,
		Auto:      auto,
		Timestamp: m.clock.Now(),
	}
	room.ShotLog = append(room.ShotLog, record)

	slog.Info("shot executed", "roomId", room.ID, "shooterId", shooterID, "cell", cell.String(), "result", outcome.Result, "auto", auto)

	dispatch := shotDispatch{
		roomID:    room.ID,
		hostID:    room.HostPlayerID,
		guestID:   room.GuestPlayerID,
		shooterID: shooterID,
		cell:      cell,
		outcome:   outcome,
		auto:      auto,
		isWon:     targetBoard.AllShipsSunk(),
		isAI:      room.IsAI,
	}

	if dispatch.isWon {
		room.stopMatchTimers()
		room.Phase = PhaseFinished
		room.WinnerPlayerID = shooterID
		room.EndReason = endReasonAllSunk
		room.EndedAt = m.clock.Now()
		dispatch.winnerID = shooterID
		dispatch.endReason = endReasonAllSunk
		dispatch.durationSec = room.matchDurationSec(room.EndedAt)
		slog.Info("game over: all ships sunk", "roomId", room.ID, "winnerId", shooterID, "totalShots", len(room.ShotLog), "durationSec", dispatch.durationSec, "auto", auto)
		m.recordGameLocked(room)
		if !room.IsAI {
			dispatch.lobbyRoomView = m.buildLobbyRoomViewLocked(room)
			dispatch.subscribers = m.subscriberListLocked()
			dispatch.totalRooms = m.activeRoomsCountLocked()
		}
	} else {
		if shooterID != AIPlayerID {
			if auto {
				if m.battleAFKTimeout > 0 {
					if slot := room.afkTimerFor(shooterID); slot != nil && *slot == nil {
						roomID := room.ID
						afkPlayerID := shooterID
						*slot = m.clock.AfterFunc(m.battleAFKTimeout, func() {
							m.expireBattleAFK(roomID, afkPlayerID)
						})
					}
				}
			} else {
				room.stopAFKTimer(shooterID)
			}
		}

		room.TurnPlayerID = opponentID
		dispatch.nextTurnID = opponentID
		dispatch.nextDeadline = m.scheduleTurnTimerLocked(room)
		if room.IsAI && opponentID == AIPlayerID {
			m.scheduleAITurnLocked(room)
		}
	}

	dispatch.hostView = m.buildRoomStateViewLocked(room, "host")
	dispatch.guestView = m.buildRoomStateViewLocked(room, "guest")
	dispatch.totalShots = len(room.ShotLog)

	return dispatch, nil
}

func (m *LobbyManager) dispatchShotOutcome(d shotDispatch) {
	m.sendToRoom(d.hostID, d.guestID, "battle.shotResult", BattleShotResultPayload{
		By:       d.shooterID,
		Cell:     d.cell,
		Result:   d.outcome.Result,
		SunkShip: d.outcome.SunkShip,
		Auto:     d.auto,
	})

	if d.isWon {
		m.sendToRoom(d.hostID, d.guestID, "game.over", GameOverPayload{
			WinnerPlayerID: d.winnerID,
			Reason:         d.endReason,
			TotalShots:     d.totalShots,
			DurationSec:    d.durationSec,
		})
		if !d.isAI && d.lobbyRoomView.ID != "" {
			m.broadcastLobbyUpsert(d.subscribers, d.lobbyRoomView, d.totalRooms)
		}
	} else {
		m.sendToRoom(d.hostID, d.guestID, "battle.turn", BattleTurnPayload{
			TurnPlayerID: d.nextTurnID,
			Deadline:     d.nextDeadline,
		})
	}

	m.send(d.hostID, "room.state", d.hostView)
	if d.guestID != "" {
		m.send(d.guestID, "room.state", d.guestView)
	}
}

type closeableSender interface {
	SendAndClose(msgType string, payload any, reason string) error
}

// HandleIdleTimeout cleans up any room or match owned by a player who hit the session inactivity timeout.
func (m *LobbyManager) HandleIdleTimeout(playerID string) {
	m.mu.RLock()
	var phase RoomPhase
	inRoom := false
	if p, ok := m.registry.GetByID(playerID); ok && p.CurrentRoomID != "" {
		if room, exists := m.rooms[p.CurrentRoomID]; exists {
			phase = room.Phase
			inRoom = true
		}
	}
	m.mu.RUnlock()

	if !inRoom {
		return
	}

	switch phase {
	case PhaseWaiting:
		_ = m.CancelRoom(playerID)
	case PhaseReadyUp, PhasePlacement, PhaseBattle, PhaseFinished:
		_ = m.LeaveRoom(playerID)
	}
}

// expireBattleAFK disconnects a player who stayed AFK for battleAFKTimeout after their first auto-shot
// and awards the win to their opponent.
func (m *LobbyManager) expireBattleAFK(roomID, afkPlayerID string) {
	m.mu.Lock()
	room, ok := m.rooms[roomID]
	if !ok || room.Phase != PhaseBattle {
		m.mu.Unlock()
		return
	}

	role, opponentID, belongs := room.roleAndOpponent(afkPlayerID)
	if !belongs {
		m.mu.Unlock()
		return
	}

	opponentRole := "guest"
	if role == "guest" {
		opponentRole = "host"
	}

	room.stopAllTimers()
	room.Phase = PhaseFinished
	room.WinnerPlayerID = opponentID
	room.EndReason = endReasonDisconnectTimeout
	room.EndedAt = m.clock.Now()

	totalShots := len(room.ShotLog)
	durationSec := room.matchDurationSec(room.EndedAt)
	m.recordGameLocked(room)

	var (
		oppView       RoomStateView
		lobbyRoomView WaitingRoomView
		notifyOpp     bool
	)
	if room.IsAI {
		delete(m.rooms, roomID)
	} else {
		oppView = m.buildRoomStateViewLocked(room, opponentRole)
		lobbyRoomView = m.buildLobbyRoomViewLocked(room)
		notifyOpp = true
	}

	_ = m.registry.ClearCurrentRoom(afkPlayerID)
	m.registry.DeleteSession(afkPlayerID)

	afkSender, hadSender := m.senders[afkPlayerID]
	delete(m.senders, afkPlayerID)
	delete(m.lobbySubscribers, afkPlayerID)

	onlinePlayers := m.onlinePlayersCountLocked()
	totalRooms := m.activeRoomsCountLocked()
	subscribers := m.subscriberListLocked()
	m.mu.Unlock()

	slog.Info("game over via battle AFK timeout", "roomId", roomID, "winnerId", opponentID, "afkPlayerId", afkPlayerID, "totalShots", totalShots, "durationSec", durationSec)

	idleErrPayload := map[string]string{
		"code":    "SESSION_IDLE_TIMEOUT",
		"message": "Signed out due to inactivity in battle.",
	}
	if afkSender != nil {
		if closer, ok := afkSender.(closeableSender); ok {
			_ = closer.SendAndClose("error", idleErrPayload, "battle afk timeout")
		} else {
			_ = afkSender.Send("error", idleErrPayload)
		}
	}

	if notifyOpp {
		m.send(opponentID, "game.over", GameOverPayload{
			WinnerPlayerID: opponentID,
			Reason:         endReasonDisconnectTimeout,
			TotalShots:     totalShots,
			DurationSec:    durationSec,
		})
		m.send(opponentID, "room.state", oppView)
		m.broadcastLobbyUpsert(subscribers, lobbyRoomView, totalRooms)
	}
	if hadSender && len(subscribers) > 0 {
		m.broadcastLobbyPresence(subscribers, totalRooms, onlinePlayers, afkPlayerID)
	}
}
