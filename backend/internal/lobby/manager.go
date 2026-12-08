package lobby

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	mrand "math/rand"
	"slices"
	"sync"
	"time"

	"github.com/azbagas/battleship/backend/internal/game"
	"github.com/azbagas/battleship/backend/internal/store"
)

// Sentinel errors for lobby operations.
var (
	ErrRoomCapReached     = errors.New("maximum room capacity reached (10 rooms)")
	ErrAIRoomCapReached   = errors.New("maximum AI match capacity reached (20 matches)")
	ErrAlreadyInRoom      = errors.New("player already has an active room or game")
	ErrRoomNotFound       = errors.New("room not found")
	ErrRoomNotAvailable   = errors.New("game is no longer available")
	ErrNotInWaitingRoom   = errors.New("player is not hosting a waiting room")
	ErrCannotJoinOwnRoom  = errors.New("cannot join your own room")
	ErrNotInReadyUp       = errors.New("room is not in ready-up phase")
	ErrNotInRoom          = errors.New("player is not in an active room")
	ErrNotInPlacement     = errors.New("room is not in placement phase")
	ErrFleetAlreadyLocked = errors.New("fleet is already confirmed and locked")
	ErrInvalidPlacement   = errors.New("invalid fleet placement")
	ErrNotInBattle        = errors.New("room is not in battle phase")
	ErrNotYourTurn        = errors.New("not your turn to fire")
	ErrGameOver           = errors.New("game has already finished")
	ErrNotInFinished          = errors.New("room is not in finished phase")
	ErrRematchNotAllowed      = errors.New("rematch is only available after a normal game end")
	ErrReturnToRoomNotAllowed = errors.New("return to room is only available for PvP matches")
	ErrOpponentNotPresent     = errors.New("opponent is not in the room or disconnected")
)

// ClientSender specifies the interface for transmitting messages to a connected player.
type ClientSender interface {
	Send(msgType string, payload any) error
}

// Option configures LobbyManager instances.
type Option func(*LobbyManager)

// WithClock sets a custom Clock on the LobbyManager.
func WithClock(clock Clock) Option {
	return func(m *LobbyManager) {
		m.clock = clock
	}
}

// WithMaxRooms sets the maximum allowed concurrent public PvP rooms.
func WithMaxRooms(max int) Option {
	return func(m *LobbyManager) {
		m.maxRooms = max
	}
}

// WithMaxAIRooms sets the maximum allowed concurrent solo AI rooms.
func WithMaxAIRooms(max int) Option {
	return func(m *LobbyManager) {
		m.maxAIRooms = max
	}
}

// WithDisconnectGrace sets the disconnect grace duration.
func WithDisconnectGrace(d time.Duration) Option {
	return func(m *LobbyManager) {
		m.disconnectGrace = d
	}
}

// WithRNG sets a custom random number generator for deterministic placements in tests.
func WithRNG(rng *mrand.Rand) Option {
	return func(m *LobbyManager) {
		m.rng = rng
	}
}

// WithStore configures the SQLite persistence store for recording completed matches.
func WithStore(s store.Store) Option {
	return func(m *LobbyManager) {
		m.store = s
	}
}

// WithAITurnDelay sets the simulated thinking delay before the AI fires on its turn.
func WithAITurnDelay(d time.Duration) Option {
	return func(m *LobbyManager) {
		m.aiTurnDelay = d
	}
}

// WithBattleAFKTimeout sets the battle AFK disconnect timeout started after a player's first auto-shot.
// A duration <= 0 disables the battle AFK timer.
func WithBattleAFKTimeout(d time.Duration) Option {
	return func(m *LobbyManager) {
		m.battleAFKTimeout = d
	}
}

// LobbyManager coordinates public lobby state, room lifecycles, and broadcasts.
type LobbyManager struct {
	mu               sync.RWMutex
	registry         *SessionRegistry
	rooms            map[string]*Room
	lobbySubscribers map[string]struct{}
	senders          map[string]ClientSender
	clock            Clock
	maxRooms         int
	maxAIRooms       int
	disconnectGrace  time.Duration
	battleAFKTimeout time.Duration
	aiTurnDelay      time.Duration
	rng              *mrand.Rand
	store            store.Store
}

// NewLobbyManager constructs a thread-safe LobbyManager.
func NewLobbyManager(registry *SessionRegistry, opts ...Option) *LobbyManager {
	m := &LobbyManager{
		registry:         registry,
		rooms:            make(map[string]*Room),
		lobbySubscribers: make(map[string]struct{}),
		senders:          make(map[string]ClientSender),
		clock:            RealClock{},
		maxRooms:         10,
		maxAIRooms:       20,
		disconnectGrace:  60 * time.Second,
		battleAFKTimeout: battleAFKTimeout,
		aiTurnDelay:      defaultAITurnDelay,
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// generateRoomID creates a unique room ID prefixed with "r_".
func generateRoomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "r_" + hex.EncodeToString(b)
}

// generateGameID creates a unique match ID prefixed with "g_".
func generateGameID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "g_" + hex.EncodeToString(b)
}

func (m *LobbyManager) rngOrCrypto() *mrand.Rand {
	if m.rng != nil {
		return m.rng
	}
	return game.NewCryptoSeededRNG()
}

// RegisterConnection attaches a player's active message sender and notifies lobby
// subscribers when a newly connected player comes online.
func (m *LobbyManager) RegisterConnection(playerID string, sender ClientSender) {
	m.mu.Lock()
	_, alreadyConnected := m.senders[playerID]
	m.senders[playerID] = sender
	onlinePlayers := m.onlinePlayersCountLocked()
	totalRooms := m.activeRoomsCountLocked()
	subscribers := m.subscriberListLocked()
	m.mu.Unlock()

	if !alreadyConnected && len(subscribers) > 0 {
		m.broadcastLobbyPresence(subscribers, totalRooms, onlinePlayers, playerID)
	}
}

// UnregisterConnection detaches a player's active message sender and notifies lobby
// subscribers when the connected player count decreases.
func (m *LobbyManager) UnregisterConnection(playerID string) {
	m.mu.Lock()
	_, existed := m.senders[playerID]
	if existed {
		delete(m.senders, playerID)
	}
	onlinePlayers := m.onlinePlayersCountLocked()
	totalRooms := m.activeRoomsCountLocked()
	subscribers := m.subscriberListLocked()
	m.mu.Unlock()

	if existed && len(subscribers) > 0 {
		m.broadcastLobbyPresence(subscribers, totalRooms, onlinePlayers, playerID)
	}
}

// SubscribeToLobby marks a player as an active listener for public lobby updates.
func (m *LobbyManager) SubscribeToLobby(playerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lobbySubscribers[playerID] = struct{}{}
}

// UnsubscribeFromLobby removes a player from public lobby updates.
func (m *LobbyManager) UnsubscribeFromLobby(playerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.lobbySubscribers, playerID)
}

// getPlayerRoomLocked resolves the player's current room with m.mu held.
func (m *LobbyManager) getPlayerRoomLocked(playerID string) (*Room, error) {
	currentRoomID, err := m.registry.GetPlayerRoom(playerID)
	if err != nil || currentRoomID == "" {
		return nil, ErrNotInRoom
	}
	room, ok := m.rooms[currentRoomID]
	if !ok {
		return nil, ErrRoomNotFound
	}
	return room, nil
}

func (m *LobbyManager) playerDisplayName(playerID, fallback string) string {
	if playerID == "" {
		return fallback
	}
	if playerID == AIPlayerID {
		return AIDisplayName
	}
	if p, ok := m.registry.GetByID(playerID); ok && p.DisplayName != "" {
		return p.DisplayName
	}
	return fallback
}

// activeRoomsCountLocked returns the total number of public PvP rooms counting toward
// capacity (waiting, in-play, or finished with players still present). Solo AI rooms are
// tracked separately under maxAIRooms so public counts always match the lobby list.
// Caller must hold m.mu.
func (m *LobbyManager) activeRoomsCountLocked() int {
	count := 0
	for _, room := range m.rooms {
		if !room.IsAI {
			count++
		}
	}
	return count
}

// activeAIRoomsCountLocked returns the number of active solo AI rooms counting toward
// maxAIRooms until the human player leaves or disconnects past grace.
// Caller must hold m.mu.
func (m *LobbyManager) activeAIRoomsCountLocked() int {
	count := 0
	for _, room := range m.rooms {
		if room.IsAI {
			count++
		}
	}
	return count
}

// subscriberListLocked returns a snapshot slice of subscribed player IDs.
func (m *LobbyManager) subscriberListLocked() []string {
	list := make([]string, 0, len(m.lobbySubscribers))
	for id := range m.lobbySubscribers {
		list = append(list, id)
	}
	return list
}

// send sends a typed payload to a specific player connection without holding m.mu.
func (m *LobbyManager) send(playerID string, msgType string, payload any) {
	if playerID == "" || playerID == AIPlayerID {
		return
	}
	m.mu.RLock()
	sender, ok := m.senders[playerID]
	m.mu.RUnlock()

	if ok && sender != nil {
		_ = sender.Send(msgType, payload)
	}
}

// sendToRoom sends the same message to hostID and (if non-empty) guestID.
func (m *LobbyManager) sendToRoom(hostID, guestID, msgType string, payload any) {
	m.send(hostID, msgType, payload)
	if guestID != "" {
		m.send(guestID, msgType, payload)
	}
}

// broadcast sends a typed payload to all specified player connections without holding m.mu.
func (m *LobbyManager) broadcast(playerIDs []string, msgType string, payload any) {
	for _, id := range playerIDs {
		m.send(id, msgType, payload)
	}
}

// onlinePlayersCountLocked returns the number of currently connected human players.
// Caller must hold m.mu.
func (m *LobbyManager) onlinePlayersCountLocked() int {
	return len(m.senders)
}

// OnlinePlayers returns the number of currently connected human players across the server.
func (m *LobbyManager) OnlinePlayers() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.onlinePlayersCountLocked()
}

// excludeSubscribers returns subscribers excluding any listed player IDs.
func excludeSubscribers(subscribers []string, excludePlayerIDs ...string) []string {
	if len(excludePlayerIDs) == 0 {
		return subscribers
	}
	targets := make([]string, 0, len(subscribers))
	for _, sub := range subscribers {
		if !slices.Contains(excludePlayerIDs, sub) {
			targets = append(targets, sub)
		}
	}
	return targets
}

// broadcastLobbyPresence broadcasts an updated online player count to lobby subscribers.
func (m *LobbyManager) broadcastLobbyPresence(subscribers []string, totalRooms, onlinePlayers int, excludePlayerIDs ...string) {
	targets := excludeSubscribers(subscribers, excludePlayerIDs...)
	if len(targets) == 0 {
		return
	}

	m.broadcast(targets, "lobby.update", LobbyUpdatePayload{
		Action:        "presence",
		TotalRooms:    totalRooms,
		MaxRooms:      m.maxRooms,
		OnlinePlayers: onlinePlayers,
	})
}

// broadcastLobbyUpsert broadcasts a room upsert update to subscribers excluding any listed player IDs.
func (m *LobbyManager) broadcastLobbyUpsert(subscribers []string, room WaitingRoomView, totalRooms int, excludePlayerIDs ...string) {
	targets := excludeSubscribers(subscribers, excludePlayerIDs...)
	if len(targets) == 0 {
		return
	}

	roomCopy := room
	m.broadcast(targets, "lobby.update", LobbyUpdatePayload{
		Action:        "upsert",
		Room:          &roomCopy,
		TotalRooms:    totalRooms,
		MaxRooms:      m.maxRooms,
		OnlinePlayers: m.OnlinePlayers(),
	})
}

// broadcastLobbyRemove broadcasts a room removal update to subscribers excluding any listed player IDs.
func (m *LobbyManager) broadcastLobbyRemove(subscribers []string, roomID string, totalRooms int, excludePlayerIDs ...string) {
	targets := excludeSubscribers(subscribers, excludePlayerIDs...)
	if len(targets) == 0 {
		return
	}

	m.broadcast(targets, "lobby.update", LobbyUpdatePayload{
		Action:        "remove",
		RoomID:        roomID,
		TotalRooms:    totalRooms,
		MaxRooms:      m.maxRooms,
		OnlinePlayers: m.OnlinePlayers(),
	})
}

// buildLobbyRoomViewLocked constructs a WaitingRoomView for a PvP room in the lobby.
// Must be called with m.mu held.
func (m *LobbyManager) buildLobbyRoomViewLocked(room *Room) WaitingRoomView {
	var guestName string
	if room.GuestPlayerID != "" {
		guestName = m.playerDisplayName(room.GuestPlayerID, "Guest")
	}
	return WaitingRoomView{
		ID:        room.ID,
		HostName:  m.playerDisplayName(room.HostPlayerID, "Host"),
		GuestName: guestName,
		Phase:     room.Phase,
		CreatedAt: room.CreatedAt,
	}
}

// buildRoomStateViewLocked constructs a tailored RoomStateView for the given player role.
// Must be called with m.mu held.
func (m *LobbyManager) buildRoomStateViewLocked(room *Room, role string) RoomStateView {
	hostName := m.playerDisplayName(room.HostPlayerID, "Host")

	opponentName := ""
	if role == "guest" {
		opponentName = hostName
	} else if room.GuestPlayerID != "" {
		opponentName = m.playerDisplayName(room.GuestPlayerID, "")
	}

	var guestView *RoomPlayerView
	if room.GuestPlayerID != "" {
		gName := opponentName
		if role == "guest" {
			gName = m.playerDisplayName(room.GuestPlayerID, opponentName)
		}
		guestView = &RoomPlayerView{ID: room.GuestPlayerID, Name: gName}
	}

	view := RoomStateView{
		RoomID:         room.ID,
		IsAI:           room.IsAI,
		Phase:          room.Phase,
		Role:           role,
		OpponentName:   opponentName,
		Host:           RoomPlayerView{ID: room.HostPlayerID, Name: hostName},
		Guest:          guestView,
		HostReady:      room.HostReady,
		GuestReady:     room.GuestReady,
		HostWaiting:    room.HostPendingGameOver,
		GuestWaiting:   room.GuestPendingGameOver,
		CreatedAt:      room.CreatedAt,
		WinnerPlayerID: room.WinnerPlayerID,
		EndReason:      room.EndReason,
		ShotLog:        slices.Clone(room.ShotLog),
	}

	switch role {
	case "host":
		if room.GuestPlayerID != "" {
			if guest, ok := m.registry.GetByID(room.GuestPlayerID); ok && guest.ConnectionState == StateDisconnected && !room.GuestDisconnectDeadline.IsZero() {
				view.OpponentDisconnected = true
				dl := room.GuestDisconnectDeadline
				view.OpponentGraceDeadline = &dl
			}
		}
	case "guest":
		if host, ok := m.registry.GetByID(room.HostPlayerID); ok && host.ConnectionState == StateDisconnected && !room.HostDisconnectDeadline.IsZero() {
			view.OpponentDisconnected = true
			dl := room.HostDisconnectDeadline
			view.OpponentGraceDeadline = &dl
		}
	}

	switch room.Phase {
	case PhasePlacement:
		pd := room.PlacementDeadline
		view.PlacementDeadline = &pd
		if role == "host" {
			view.FleetConfirmed = room.HostFleetConfirmed
			view.OpponentConfirmed = room.GuestFleetConfirmed
			view.OwnFleet = slices.Clone(room.HostFleet)
		} else {
			view.FleetConfirmed = room.GuestFleetConfirmed
			view.OpponentConfirmed = room.HostFleetConfirmed
			view.OwnFleet = slices.Clone(room.GuestFleet)
		}
	case PhaseBattle, PhaseFinished:
		view.FleetConfirmed = true
		view.OpponentConfirmed = true
		view.TurnPlayerID = room.TurnPlayerID
		if !room.TurnDeadline.IsZero() {
			td := room.TurnDeadline
			view.TurnDeadline = &td
		}

		var ownBoard, targetBoard *game.Board
		if role == "host" {
			view.OwnFleet = room.HostFleet
			ownBoard = room.HostBoard
			targetBoard = room.GuestBoard
		} else {
			view.OwnFleet = room.GuestFleet
			ownBoard = room.GuestBoard
			targetBoard = room.HostBoard
		}

		if ownBoard != nil && targetBoard != nil {
			bv := game.BuildPlayerBattleView(ownBoard, targetBoard)
			view.BattleView = &bv
		}

		if room.Phase == PhaseFinished {
			dur := room.matchDurationSec(room.EndedAt)
			view.DurationSec = &dur
			if room.EndReason == endReasonAllSunk {
				if room.RematchCancelReason != "" {
					view.RematchCancelReason = room.RematchCancelReason
				} else if room.HostRematch {
					view.RematchOfferedBy = room.HostPlayerID
				} else if room.GuestRematch {
					view.RematchOfferedBy = room.GuestPlayerID
				}
			}
		}
	}

	return view
}

// TotalRooms returns the total number of public PvP rooms counting toward capacity
// (waiting, in-play, and finished rooms that still have players present).
func (m *LobbyManager) TotalRooms() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeRoomsCountLocked()
}

// TotalAIRooms returns the number of active solo AI rooms in memory.
func (m *LobbyManager) TotalAIRooms() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeAIRoomsCountLocked()
}

// TotalRoomsInMemory returns the total number of all room objects in memory, including finished.
func (m *LobbyManager) TotalRoomsInMemory() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.rooms)
}

// SetRoomFinishedForTesting sets a room's state to finished for integration testing purposes.
func (m *LobbyManager) SetRoomFinishedForTesting(roomID, winnerID, reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if room, ok := m.rooms[roomID]; ok {
		room.Phase = PhaseFinished
		room.WinnerPlayerID = winnerID
		room.EndReason = reason
	}
}

// GetRoomGameIDForTesting returns the current GameID for a room in integration tests.
func (m *LobbyManager) GetRoomGameIDForTesting(roomID string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if room, ok := m.rooms[roomID]; ok {
		return room.GameID
	}
	return ""
}
