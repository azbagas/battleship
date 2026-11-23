package lobby

import (
	"log/slog"

	"github.com/azbagas/battleship/backend/internal/game"
)

// AcceptRematch registers a player's acceptance of a rematch offer.
// If both players mutually accept (or immediately in AI games), the room restarts directly into PhasePlacement with re-randomized first turn on battle start.
func (m *LobbyManager) AcceptRematch(playerID string) error {
	m.mu.Lock()
	room, err := m.getPlayerRoomLocked(playerID)
	if err != nil {
		m.mu.Unlock()
		return err
	}

	if room.Phase != PhaseFinished {
		if room.Phase == PhaseReadyUp {
			role, opponentID, ok := room.roleAndOpponent(playerID)
			if ok && ((role == "host" && room.HostPendingGameOver) || (role == "guest" && room.GuestPendingGameOver)) {
				m.mu.Unlock()
				return ErrOpponentNotPresent
			}
			_ = opponentID
		}
		m.mu.Unlock()
		return ErrNotInFinished
	}

	if room.EndReason != endReasonAllSunk {
		m.mu.Unlock()
		return ErrRematchNotAllowed
	}

	role, opponentID, ok := room.roleAndOpponent(playerID)
	if !ok {
		m.mu.Unlock()
		return ErrNotInRoom
	}

	if room.IsAI {
		room.HostRematch = true
		room.GuestRematch = true
	} else {
		if opponentID == "" {
			m.mu.Unlock()
			return ErrOpponentNotPresent
		}

		// Opponent must still be attached to this room and connected
		oppRoom, err := m.registry.GetPlayerRoom(opponentID)
		if err != nil || oppRoom != room.ID {
			m.mu.Unlock()
			return ErrOpponentNotPresent
		}
		opp, oppOk := m.registry.GetByID(opponentID)
		if !oppOk || opp.ConnectionState == StateDisconnected {
			m.mu.Unlock()
			return ErrOpponentNotPresent
		}

		if role == "host" {
			room.HostRematch = true
		} else {
			room.GuestRematch = true
		}
	}

	slog.Info("rematch offer accepted by player", "roomId", room.ID, "playerId", playerID, "hostRematch", room.HostRematch, "guestRematch", room.GuestRematch, "isAi", room.IsAI)

	if !(room.HostRematch && room.GuestRematch) {
		m.mu.Unlock()
		m.sendToRoom(opponentID, playerID, "rematch.offered", RematchOfferedPayload{By: playerID})
		return nil
	}

	// Mutual rematch accepted: reset match state and transition directly to PhasePlacement
	room.resetMatchState()
	room.Phase = PhasePlacement
	if room.IsAI {
		room.GuestFleet = game.GenerateRandomFleet(m.rngOrCrypto())
		room.GuestFleetConfirmed = true
	}
	room.GameID = generateGameID()
	room.StartedAt = m.clock.Now()

	placementDeadline := m.schedulePlacementTimerLocked(room)
	hostView := m.buildRoomStateViewLocked(room, "host")
	guestView := m.buildRoomStateViewLocked(room, "guest")
	var lobbyRoomView WaitingRoomView
	var totalRooms int
	var subscribers []string
	if !room.IsAI {
		lobbyRoomView = m.buildLobbyRoomViewLocked(room)
		totalRooms = m.activeRoomsCountLocked()
		subscribers = m.subscriberListLocked()
	}
	hostID := room.HostPlayerID
	guestID := room.GuestPlayerID
	roomID := room.ID

	slog.Info("mutual rematch confirmed, room restarting into placement", "roomId", roomID, "newGameId", room.GameID, "deadline", placementDeadline)
	m.mu.Unlock()

	m.send(hostID, "room.state", hostView)
	m.send(guestID, "room.state", guestView)
	if lobbyRoomView.ID != "" {
		m.broadcastLobbyUpsert(subscribers, lobbyRoomView, totalRooms)
	}
	return nil
}

// DeclineRematch explicitly declines a pending rematch offer and cancels it for both players.
func (m *LobbyManager) DeclineRematch(playerID string) error {
	m.mu.Lock()
	room, err := m.getPlayerRoomLocked(playerID)
	if err != nil {
		m.mu.Unlock()
		return err
	}

	if room.Phase != PhaseFinished {
		m.mu.Unlock()
		return ErrNotInFinished
	}

	_, opponentID, ok := room.roleAndOpponent(playerID)
	if !ok {
		m.mu.Unlock()
		return ErrNotInRoom
	}

	room.HostRematch = false
	room.GuestRematch = false
	room.RematchCancelReason = "declined"

	otherInRoom := false
	if opponentID != "" {
		if oppRoom, err := m.registry.GetPlayerRoom(opponentID); err == nil && oppRoom == room.ID {
			otherInRoom = true
		}
	}

	slog.Info("rematch declined", "roomId", room.ID, "playerId", playerID)
	m.mu.Unlock()

	cancelled := RematchCancelledPayload{Reason: "declined"}
	if otherInRoom {
		m.send(opponentID, "rematch.cancelled", cancelled)
	}
	m.send(playerID, "rematch.cancelled", cancelled)
	return nil
}

// ReturnToRoom transitions the calling player from Game Over back into the room:
//   - If the opponent is already absent/disconnected, the caller immediately becomes host in PhaseWaiting.
//   - If the opponent is still on Game Over (PhaseFinished), the caller immediately enters PhaseReadyUp
//     while the opponent stays on Game Over marked as waiting (HostPendingGameOver/GuestPendingGameOver).
//   - When the second player later calls ReturnToRoom, their waiting flag clears to Standby for both players.
func (m *LobbyManager) ReturnToRoom(playerID string) error {
	m.mu.Lock()
	room, err := m.getPlayerRoomLocked(playerID)
	if err != nil {
		m.mu.Unlock()
		return err
	}

	if room.IsAI {
		m.mu.Unlock()
		return ErrReturnToRoomNotAllowed
	}

	role, opponentID, ok := room.roleAndOpponent(playerID)
	if !ok {
		m.mu.Unlock()
		return ErrNotInRoom
	}

	// Second player returning while first player is already waiting in PhaseReadyUp.
	if room.Phase == PhaseReadyUp {
		isPending := (role == "host" && room.HostPendingGameOver) || (role == "guest" && room.GuestPendingGameOver)
		if !isPending {
			m.mu.Unlock()
			return ErrNotInFinished
		}

		room.HostPendingGameOver = false
		room.GuestPendingGameOver = false

		readyState := RoomReadyStateView{
			RoomID:     room.ID,
			HostReady:  room.HostReady,
			GuestReady: room.GuestReady,
		}
		playerView := m.buildRoomStateViewLocked(room, role)
		hostID := room.HostPlayerID
		guestID := room.GuestPlayerID
		roomID := room.ID
		m.mu.Unlock()

		slog.Info("second player returned to ready-up room", "roomId", roomID, "playerId", playerID, "role", role)

		m.sendToRoom(hostID, guestID, "room.readyState", readyState)
		m.send(playerID, "room.state", playerView)
		return nil
	}

	if room.Phase != PhaseFinished {
		m.mu.Unlock()
		return ErrNotInFinished
	}

	opponentPresent := false
	if opponentID != "" {
		if oppRoom, err := m.registry.GetPlayerRoom(opponentID); err == nil && oppRoom == room.ID {
			if opp, oppOk := m.registry.GetByID(opponentID); oppOk && opp.ConnectionState == StateConnected {
				opponentPresent = true
			}
		}
	}

	wasAllSunk := room.EndReason == endReasonAllSunk
	room.stopDisconnectTimers()
	room.resetMatchState()

	if opponentPresent {
		room.Phase = PhaseReadyUp
		if role == "host" {
			room.GuestPendingGameOver = true
		} else {
			room.HostPendingGameOver = true
		}

		playerView := m.buildRoomStateViewLocked(room, role)
		readyState := RoomReadyStateView{
			RoomID:       room.ID,
			HostReady:    false,
			GuestReady:   false,
			HostWaiting:  room.HostPendingGameOver,
			GuestWaiting: room.GuestPendingGameOver,
		}
		lobbyRoomView := m.buildLobbyRoomViewLocked(room)
		totalRooms := m.activeRoomsCountLocked()
		subscribers := m.subscriberListLocked()
		roomID := room.ID
		m.mu.Unlock()

		slog.Info("first player returned to ready-up while opponent stays on game over", "roomId", roomID, "playerId", playerID, "role", role, "waitingId", opponentID)

		m.send(playerID, "room.readyState", readyState)
		m.send(playerID, "room.state", playerView)
		m.send(opponentID, "room.returnRequested", RoomReturnRequestedPayload{By: playerID})
		if wasAllSunk {
			m.send(opponentID, "rematch.cancelled", RematchCancelledPayload{Reason: "left"})
		}
		m.broadcastLobbyUpsert(subscribers, lobbyRoomView, totalRooms)
		return nil
	}

	// Opponent left or disconnected: clear any stale room attachment and reopen in PhaseWaiting.
	if opponentID != "" {
		if oppRoom, err := m.registry.GetPlayerRoom(opponentID); err == nil && oppRoom == room.ID {
			_ = m.registry.ClearCurrentRoom(opponentID)
		}
	}

	room.HostPlayerID = playerID
	room.GuestPlayerID = ""
	room.Phase = PhaseWaiting
	room.CreatedAt = m.clock.Now()

	hostView := m.buildRoomStateViewLocked(room, "host")
	lobbyRoomView := m.buildLobbyRoomViewLocked(room)
	totalRooms := m.activeRoomsCountLocked()
	subscribers := m.subscriberListLocked()
	roomID := room.ID
	m.mu.Unlock()

	slog.Info("finished room reopened as waiting room", "roomId", roomID, "hostId", playerID, "totalRooms", totalRooms)

	m.send(playerID, "room.state", hostView)
	m.broadcastLobbyUpsert(subscribers, lobbyRoomView, totalRooms)
	return nil
}
