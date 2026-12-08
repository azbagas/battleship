package lobby

import (
	"math"
	"time"

	"github.com/azbagas/battleship/backend/internal/game"
)

const (
	placementTimeout   = 60 * time.Second
	turnTimeout        = 30 * time.Second
	battleAFKTimeout   = 60 * time.Second
	defaultAITurnDelay = 800 * time.Millisecond

	// AIPlayerID is the virtual player identifier assigned to the server-side AI opponent.
	AIPlayerID = "ai_opponent"
	// AIDisplayName is the public display name shown for the AI opponent.
	AIDisplayName = "AI Opponent"

	endReasonAllSunk           = "all_sunk"
	endReasonForfeit           = "forfeit"
	endReasonDisconnectTimeout = "disconnect_timeout"
	endReasonAbandoned         = "abandoned"
)

// RoomPhase represents the lifecycle stage of a game room.
type RoomPhase string

const (
	PhaseWaiting   RoomPhase = "waiting"
	PhaseReadyUp   RoomPhase = "ready-up"
	PhasePlacement RoomPhase = "placement"
	PhaseBattle    RoomPhase = "battle"
	PhaseFinished  RoomPhase = "finished"
)

// Room represents an in-memory game room.
type Room struct {
	ID                      string
	IsAI                    bool
	HostPlayerID            string
	GuestPlayerID           string
	Phase                   RoomPhase
	HostReady               bool
	GuestReady              bool
	CreatedAt               time.Time
	DisconnectTimer         Timer
	HostDisconnectTimer     Timer
	GuestDisconnectTimer    Timer
	HostDisconnectDeadline  time.Time
	GuestDisconnectDeadline time.Time
	PlacementDeadline       time.Time
	PlacementTimer          Timer
	HostFleet               []game.PlacedShip
	GuestFleet              []game.PlacedShip
	HostFleetConfirmed      bool
	GuestFleetConfirmed     bool
	HostBoard               *game.Board
	GuestBoard              *game.Board
	TurnPlayerID            string
	TurnDeadline            time.Time
	TurnTimer               Timer
	HostAFKTimer            Timer
	GuestAFKTimer           Timer
	AITurnTimer             Timer
	ShotLog                 []ShotRecord
	WinnerPlayerID          string
	EndReason               string
	GameID                  string
	StartedAt               time.Time
	EndedAt                 time.Time
	Recorded                bool
	HostRematch             bool
	GuestRematch            bool
	RematchCancelReason     string
	HostPendingGameOver     bool
	GuestPendingGameOver    bool
}

// stopDisconnectTimers stops all disconnect grace timers and clears their deadlines.
func (r *Room) stopDisconnectTimers() {
	if r.DisconnectTimer != nil {
		r.DisconnectTimer.Stop()
		r.DisconnectTimer = nil
	}
	if r.HostDisconnectTimer != nil {
		r.HostDisconnectTimer.Stop()
		r.HostDisconnectTimer = nil
	}
	if r.GuestDisconnectTimer != nil {
		r.GuestDisconnectTimer.Stop()
		r.GuestDisconnectTimer = nil
	}
	r.HostDisconnectDeadline = time.Time{}
	r.GuestDisconnectDeadline = time.Time{}
}

// stopMatchTimers stops active placement, turn, AFK, and AI thinking timers.
func (r *Room) stopMatchTimers() {
	if r.PlacementTimer != nil {
		r.PlacementTimer.Stop()
		r.PlacementTimer = nil
	}
	if r.TurnTimer != nil {
		r.TurnTimer.Stop()
		r.TurnTimer = nil
	}
	if r.HostAFKTimer != nil {
		r.HostAFKTimer.Stop()
		r.HostAFKTimer = nil
	}
	if r.GuestAFKTimer != nil {
		r.GuestAFKTimer.Stop()
		r.GuestAFKTimer = nil
	}
	if r.AITurnTimer != nil {
		r.AITurnTimer.Stop()
		r.AITurnTimer = nil
	}
}

func (r *Room) afkTimerFor(playerID string) *Timer {
	switch playerID {
	case r.HostPlayerID:
		return &r.HostAFKTimer
	case r.GuestPlayerID:
		return &r.GuestAFKTimer
	default:
		return nil
	}
}

func (r *Room) stopAFKTimer(playerID string) {
	if slot := r.afkTimerFor(playerID); slot != nil && *slot != nil {
		(*slot).Stop()
		*slot = nil
	}
}

// stopAllTimers stops all disconnect and match timers associated with the room.
func (r *Room) stopAllTimers() {
	r.stopDisconnectTimers()
	r.stopMatchTimers()
}

// resetMatchState clears per-match boards, fleets, turns, outcome, and ready/rematch flags.
func (r *Room) resetMatchState() {
	r.stopMatchTimers()
	r.HostReady = false
	r.GuestReady = false
	r.PlacementDeadline = time.Time{}
	r.HostFleet = nil
	r.GuestFleet = nil
	r.HostFleetConfirmed = false
	r.GuestFleetConfirmed = false
	r.HostBoard = nil
	r.GuestBoard = nil
	r.TurnPlayerID = ""
	r.TurnDeadline = time.Time{}
	r.ShotLog = make([]ShotRecord, 0)
	r.WinnerPlayerID = ""
	r.EndReason = ""
	r.HostRematch = false
	r.GuestRematch = false
	r.RematchCancelReason = ""
	r.HostPendingGameOver = false
	r.GuestPendingGameOver = false
	r.GameID = ""
	r.StartedAt = time.Time{}
	r.EndedAt = time.Time{}
	r.Recorded = false
}

// roleAndOpponent returns the player's role ("host" or "guest"), their opponent's ID,
// and whether playerID belongs to this room.
func (r *Room) roleAndOpponent(playerID string) (string, string, bool) {
	switch playerID {
	case r.HostPlayerID:
		return "host", r.GuestPlayerID, true
	case r.GuestPlayerID:
		return "guest", r.HostPlayerID, true
	default:
		return "", "", false
	}
}

// matchDurationSec returns the rounded whole-second duration of the match from StartedAt
// (falling back to CreatedAt) through endedAt, clamped to >= 0.
func (r *Room) matchDurationSec(endedAt time.Time) int64 {
	if endedAt.IsZero() {
		return 0
	}
	startedAt := r.StartedAt
	if startedAt.IsZero() {
		startedAt = r.CreatedAt
	}
	if startedAt.IsZero() {
		return 0
	}
	dur := int64(math.Round(endedAt.Sub(startedAt).Seconds()))
	if dur < 0 {
		return 0
	}
	return dur
}

// ShotRecord logs an individual shot fired during battle.
type ShotRecord struct {
	ShooterID string             `json:"shooterId"`
	Cell      game.Coord         `json:"cell"`
	Result    game.ShotResult    `json:"result"`
	SunkShip  *game.SunkShipInfo `json:"sunkShip,omitempty"`
	Auto      bool               `json:"auto"`
	Timestamp time.Time          `json:"timestamp"`
}

// WaitingRoomView describes a PvP room visible to lobby browsers.
type WaitingRoomView struct {
	ID        string    `json:"id"`
	HostName  string    `json:"hostName"`
	GuestName string    `json:"guestName,omitempty"`
	Phase     RoomPhase `json:"phase"`
	CreatedAt time.Time `json:"createdAt"`
}

// RoomPlayerView contains the public identifier and display name of a player in a room.
type RoomPlayerView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RoomReadyStateView carries real-time ready-up status for both players.
type RoomReadyStateView struct {
	RoomID       string `json:"roomId"`
	HostReady    bool   `json:"hostReady"`
	GuestReady   bool   `json:"guestReady"`
	HostWaiting  bool   `json:"hostWaiting,omitempty"`
	GuestWaiting bool   `json:"guestWaiting,omitempty"`
}

// RoomStateView is sent to players upon entering or updating a room.
type RoomStateView struct {
	RoomID                 string                 `json:"roomId"`
	IsAI                   bool                   `json:"isAi,omitempty"`
	Phase                  RoomPhase              `json:"phase"`
	Role                   string                 `json:"role"` // "host" or "guest"
	OpponentName           string                 `json:"opponentName,omitempty"`
	Host                   RoomPlayerView         `json:"host"`
	Guest                  *RoomPlayerView        `json:"guest,omitempty"`
	HostReady              bool                   `json:"hostReady"`
	GuestReady             bool                   `json:"guestReady"`
	HostWaiting            bool                   `json:"hostWaiting,omitempty"`
	GuestWaiting           bool                   `json:"guestWaiting,omitempty"`
	CreatedAt              time.Time              `json:"createdAt"`
	PlacementDeadline      *time.Time             `json:"placementDeadline,omitempty"`
	FleetConfirmed         bool                   `json:"fleetConfirmed"`
	OpponentConfirmed      bool                   `json:"opponentConfirmed"`
	OwnFleet               []game.PlacedShip      `json:"ownFleet,omitempty"`
	TurnPlayerID           string                 `json:"turnPlayerId,omitempty"`
	TurnDeadline           *time.Time             `json:"turnDeadline,omitempty"`
	BattleView             *game.PlayerBattleView `json:"battleView,omitempty"`
	ShotLog                []ShotRecord           `json:"shotLog,omitempty"`
	WinnerPlayerID          string                 `json:"winnerPlayerId,omitempty"`
	EndReason               string                 `json:"endReason,omitempty"`
	DurationSec             *int64                 `json:"durationSec,omitempty"`
	OpponentDisconnected    bool                   `json:"opponentDisconnected,omitempty"`
	OpponentGraceDeadline  *time.Time             `json:"opponentGraceDeadline,omitempty"`
	RematchOfferedBy        string                 `json:"rematchOfferedBy,omitempty"`
	RematchCancelReason     string                 `json:"rematchCancelReason,omitempty"`
	ReturnToRoomRequestedBy string                 `json:"returnToRoomRequestedBy,omitempty"`
}

// LobbySnapshotPayload represents the full list of waiting rooms sent on entry.
type LobbySnapshotPayload struct {
	Rooms         []WaitingRoomView `json:"rooms"`
	TotalRooms    int               `json:"totalRooms"`
	MaxRooms      int               `json:"maxRooms"`
	OnlinePlayers int               `json:"onlinePlayers"`
}

// LobbyUpdatePayload broadcasts incremental updates to lobby subscribers.
type LobbyUpdatePayload struct {
	Action        string           `json:"action"` // "upsert", "remove", or "presence"
	Room          *WaitingRoomView `json:"room,omitempty"`
	RoomID        string           `json:"roomId,omitempty"`
	TotalRooms    int              `json:"totalRooms"`
	MaxRooms      int              `json:"maxRooms"`
	OnlinePlayers int              `json:"onlinePlayers"`
}

