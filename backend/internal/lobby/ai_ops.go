package lobby

import (
	"log/slog"

	"github.com/azbagas/battleship/backend/internal/game"
)

// CreateAIRoom creates a single-player room against the server-side AI opponent
// and transitions directly into PhasePlacement with the AI fleet pre-confirmed.
func (m *LobbyManager) CreateAIRoom(playerID string) (*Room, error) {
	host, ok := m.registry.GetByID(playerID)
	if !ok {
		return nil, ErrSessionNotFound
	}

	m.mu.Lock()
	if total := m.activeRoomsCountLocked(); total >= m.maxRooms {
		m.mu.Unlock()
		slog.Warn("AI room creation rejected: room cap reached", "playerId", playerID, "totalRooms", total, "maxRooms", m.maxRooms)
		return nil, ErrRoomCapReached
	}

	if currentRoomID, err := m.registry.GetPlayerRoom(playerID); err == nil && currentRoomID != "" {
		m.mu.Unlock()
		slog.Warn("AI room creation rejected: already in room", "playerId", playerID, "currentRoomId", currentRoomID)
		return nil, ErrAlreadyInRoom
	}

	now := m.clock.Now()
	roomID := generateRoomID()
	aiFleet := game.GenerateRandomFleet(m.rngOrCrypto())

	room := &Room{
		ID:                  roomID,
		IsAI:                true,
		HostPlayerID:        playerID,
		GuestPlayerID:       AIPlayerID,
		Phase:               PhasePlacement,
		HostReady:           true,
		GuestReady:          true,
		CreatedAt:           now,
		StartedAt:           now,
		GameID:              generateGameID(),
		GuestFleet:          aiFleet,
		GuestFleetConfirmed: true,
	}

	m.rooms[roomID] = room
	_ = m.registry.SetCurrentRoom(playerID, roomID)
	delete(m.lobbySubscribers, playerID)

	placementDeadline := m.schedulePlacementTimerLocked(room)
	stateView := m.buildRoomStateViewLocked(room, "host")
	totalRooms := m.activeRoomsCountLocked()
	subscribers := m.subscriberListLocked()
	m.mu.Unlock()

	slog.Info("AI room created", "roomId", room.ID, "hostId", playerID, "hostName", host.DisplayName, "deadline", placementDeadline, "totalRooms", totalRooms, "maxRooms", m.maxRooms)

	m.send(playerID, "room.state", stateView)
	m.broadcastLobbyRemove(subscribers, roomID, totalRooms, playerID)

	return room, nil
}

// scheduleAITurnLocked arms the simulated thinking timer for the AI's next shot.
// Caller must hold m.mu.
func (m *LobbyManager) scheduleAITurnLocked(room *Room) {
	if room.AITurnTimer != nil {
		room.AITurnTimer.Stop()
		room.AITurnTimer = nil
	}
	roomID := room.ID
	room.AITurnTimer = m.clock.AfterFunc(m.aiTurnDelay, func() {
		m.executeAITurn(roomID)
	})
}

// executeAITurn computes and fires the AI's next shot against the human player's board.
func (m *LobbyManager) executeAITurn(roomID string) {
	m.mu.Lock()
	room, ok := m.rooms[roomID]
	if !ok || !room.IsAI || room.Phase != PhaseBattle || room.TurnPlayerID != AIPlayerID {
		m.mu.Unlock()
		return
	}

	room.AITurnTimer = nil

	if room.HostBoard == nil {
		m.mu.Unlock()
		return
	}

	cell, err := game.NextAIShot(room.HostBoard.Shots, m.rngOrCrypto())
	if err != nil {
		m.mu.Unlock()
		slog.Error("AI failed to choose target cell", "roomId", roomID, "error", err)
		return
	}

	dispatch, err := m.executeShotLocked(room, AIPlayerID, room.HostBoard, room.HostPlayerID, cell, false)
	m.mu.Unlock()
	if err != nil {
		slog.Error("AI shot execution failed", "roomId", roomID, "cell", cell, "error", err)
		return
	}

	m.dispatchShotOutcome(dispatch)
}
