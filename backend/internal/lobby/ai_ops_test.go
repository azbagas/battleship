package lobby

import (
	"context"
	"errors"
	mrand "math/rand"
	"testing"
	"time"

	"github.com/azbagas/battleship/backend/internal/game"
)

func setupAITest(t *testing.T, opts ...Option) (*SessionRegistry, *LobbyManager, *MockClock, *Player, *mockSender, *testMockStore) {
	t.Helper()
	clock := NewMockClock(time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC))
	rng := mrand.New(mrand.NewSource(101))
	mockStore := &testMockStore{}

	baseOpts := []Option{
		WithClock(clock),
		WithRNG(rng),
		WithStore(mockStore),
	}
	baseOpts = append(baseOpts, opts...)

	reg, mgr := setupLobbyTest(t, baseOpts...)
	p, err := reg.CreatePlayer("Solo Commander")
	if err != nil {
		t.Fatalf("CreatePlayer failed: %v", err)
	}
	sender := &mockSender{}
	mgr.RegisterConnection(p.ID, sender)
	mgr.SubscribeToLobby(p.ID)

	return reg, mgr, clock, p, sender, mockStore
}

func TestCreateAIRoom_StartsInPlacementWithLockedAIFleetAndSeparateCap(t *testing.T) {
	reg, mgr, _, p, sender, _ := setupAITest(t, WithMaxRooms(1), WithMaxAIRooms(2))

	sub, err := reg.CreatePlayer("Observer")
	if err != nil {
		t.Fatalf("CreatePlayer observer failed: %v", err)
	}
	subSender := &mockSender{}
	mgr.RegisterConnection(sub.ID, subSender)
	mgr.SubscribeToLobby(sub.ID)

	third, err := reg.CreatePlayer("Third")
	if err != nil {
		t.Fatalf("CreatePlayer third failed: %v", err)
	}

	pvpHost, err := reg.CreatePlayer("PvPHost")
	if err != nil {
		t.Fatalf("CreatePlayer pvpHost failed: %v", err)
	}

	// Fill the PvP cap (maxRooms=1) first to prove AI capacity is independent.
	if _, err := mgr.CreateRoom(pvpHost.ID); err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}
	if mgr.TotalRooms() != 1 {
		t.Fatalf("expected TotalRooms=1, got %d", mgr.TotalRooms())
	}
	subSender.reset()

	room, err := mgr.CreateAIRoom(p.ID)
	if err != nil {
		t.Fatalf("CreateAIRoom failed even though PvP cap was full: %v", err)
	}

	if !room.IsAI {
		t.Fatalf("expected room.IsAI true")
	}
	if room.Phase != PhasePlacement {
		t.Fatalf("expected PhasePlacement, got %s", room.Phase)
	}
	if room.GuestPlayerID != AIPlayerID {
		t.Fatalf("expected GuestPlayerID %q, got %q", AIPlayerID, room.GuestPlayerID)
	}
	if !room.GuestFleetConfirmed || len(room.GuestFleet) != 5 {
		t.Fatalf("expected 5-ship confirmed AI fleet, got confirmed=%v len=%d", room.GuestFleetConfirmed, len(room.GuestFleet))
	}
	if err := game.ValidateFleet(room.GuestFleet); err != nil {
		t.Fatalf("AI fleet invalid: %v", err)
	}
	if mgr.TotalRooms() != 1 {
		t.Fatalf("expected public TotalRooms to remain 1 (AI excluded), got %d", mgr.TotalRooms())
	}
	if mgr.TotalAIRooms() != 1 {
		t.Fatalf("expected TotalAIRooms=1, got %d", mgr.TotalAIRooms())
	}
	if snap := mgr.GetLobbySnapshot(); snap.TotalRooms != 1 || len(snap.Rooms) != 1 {
		t.Fatalf("expected snapshot TotalRooms=1 and 1 PvP room, got total=%d len=%d", snap.TotalRooms, len(snap.Rooms))
	}

	// Host receives room.state with isAi=true and opponentConfirmed=true
	states := filterMessages(sender, "room.state")
	if len(states) != 1 {
		t.Fatalf("expected 1 room.state, got %d", len(states))
	}
	view := states[0].payload.(RoomStateView)
	if !view.IsAI || !view.OpponentConfirmed || view.OpponentName != AIDisplayName {
		t.Fatalf("unexpected AI RoomStateView: %+v", view)
	}

	// Observer receives NO lobby.update when an AI room is created
	if updates := filterMessages(subSender, "lobby.update"); len(updates) != 0 {
		t.Fatalf("expected 0 lobby.updates for observer on AI room creation, got %+v", updates)
	}

	// Same player cannot create another room while already in AI room
	if _, err := mgr.CreateAIRoom(p.ID); !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("expected ErrAlreadyInRoom, got %v", err)
	}

	// Second player fills the remaining AI capacity (maxAIRooms=2)
	if _, err := mgr.CreateAIRoom(sub.ID); err != nil {
		t.Fatalf("second CreateAIRoom failed: %v", err)
	}
	if mgr.TotalAIRooms() != 2 || mgr.TotalRooms() != 1 {
		t.Fatalf("expected TotalAIRooms=2 and TotalRooms=1, got ai=%d pvp=%d", mgr.TotalAIRooms(), mgr.TotalRooms())
	}

	// Third player hits AI room cap
	if _, err := mgr.CreateAIRoom(third.ID); !errors.Is(err, ErrAIRoomCapReached) {
		t.Fatalf("expected ErrAIRoomCapReached, got %v", err)
	}
}

func TestAIRoom_TurnDelayAndFullMatchToAllSunkAndRematch(t *testing.T) {
	_, mgr, clock, p, sender, mockStore := setupAITest(t)

	room, err := mgr.CreateAIRoom(p.ID)
	if err != nil {
		t.Fatalf("CreateAIRoom failed: %v", err)
	}

	sender.reset()
	if err := mgr.SubmitFleet(p.ID, validFleetForTest()); err != nil {
		t.Fatalf("SubmitFleet failed: %v", err)
	}

	if room.Phase != PhaseBattle {
		t.Fatalf("expected PhaseBattle after human submits fleet, got %s", room.Phase)
	}

	// Collect all 17 coordinates of the AI's fleet so the human can win reliably.
	var aiTargets []game.Coord
	for _, s := range room.GuestFleet {
		cells, err := s.Cells()
		if err != nil {
			t.Fatalf("AI ship cells error: %v", err)
		}
		aiTargets = append(aiTargets, cells...)
	}

	targetIdx := 0
	for room.Phase == PhaseBattle {
		if room.TurnPlayerID == AIPlayerID {
			// Advance clock past the 800ms AI thinking delay
			clock.Advance(defaultAITurnDelay)
			continue
		}

		// Human's turn
		if targetIdx >= len(aiTargets) {
			t.Fatalf("ran out of AI targets without winning")
		}
		cell := aiTargets[targetIdx]
		targetIdx++
		if err := mgr.FireShot(p.ID, cell); err != nil {
			t.Fatalf("human FireShot(%v) failed: %v", cell, err)
		}
	}

	if room.Phase != PhaseFinished {
		t.Fatalf("expected PhaseFinished, got %s", room.Phase)
	}
	if room.WinnerPlayerID != p.ID || room.EndReason != endReasonAllSunk {
		t.Fatalf("expected human win by all_sunk, got winner=%q reason=%q", room.WinnerPlayerID, room.EndReason)
	}

	// Wait briefly for async persistence goroutine
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		rec, err := mockStore.GetGame(context.Background(), room.GameID)
		if err == nil && rec != nil {
			if !rec.IsAI {
				t.Fatalf("expected persisted GameRecord.IsAI=true")
			}
			if rec.Player2Name != AIDisplayName {
				t.Fatalf("expected Player2Name %q, got %q", AIDisplayName, rec.Player2Name)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Instant rematch starts a new PhasePlacement with a fresh AI fleet
	prevGameID := room.GameID
	sender.reset()
	if err := mgr.AcceptRematch(p.ID); err != nil {
		t.Fatalf("AcceptRematch in AI room failed: %v", err)
	}
	if room.Phase != PhasePlacement {
		t.Fatalf("expected PhasePlacement after AI rematch, got %s", room.Phase)
	}
	if room.GameID == prevGameID {
		t.Fatalf("expected new GameID on rematch, still %q", room.GameID)
	}
	if !room.GuestFleetConfirmed || room.HostFleetConfirmed {
		t.Fatalf("expected AI fleet confirmed and human fleet unconfirmed on rematch")
	}
	states := filterMessages(sender, "room.state")
	if len(states) != 1 || states[0].payload.(RoomStateView).Phase != PhasePlacement {
		t.Fatalf("expected room.state(placement) on AI rematch, got %+v", states)
	}
}

func TestAIRoom_ForfeitCleansUpRoomAndRejectsRematch(t *testing.T) {
	_, mgr, _, p, sender, mockStore := setupAITest(t)

	room, err := mgr.CreateAIRoom(p.ID)
	if err != nil {
		t.Fatalf("CreateAIRoom failed: %v", err)
	}
	gameID := room.GameID

	if err := mgr.SubmitFleet(p.ID, validFleetForTest()); err != nil {
		t.Fatalf("SubmitFleet failed: %v", err)
	}

	sender.reset()
	if err := mgr.LeaveRoom(p.ID); err != nil {
		t.Fatalf("LeaveRoom forfeit failed: %v", err)
	}

	if mgr.TotalRooms() != 0 || mgr.TotalRoomsInMemory() != 0 {
		t.Fatalf("expected forfeited AI room cleaned up, got active=%d memory=%d", mgr.TotalRooms(), mgr.TotalRoomsInMemory())
	}

	snaps := filterMessages(sender, "lobby.snapshot")
	if len(snaps) != 1 {
		t.Fatalf("expected lobby.snapshot on leave, got %d", len(snaps))
	}

	// Wait for async persistence
	deadline := time.Now().Add(time.Second)
	var saved bool
	for time.Now().Before(deadline) {
		if rec, err := mockStore.GetGame(context.Background(), gameID); err == nil && rec != nil {
			if rec.EndReason != endReasonForfeit || !rec.IsAI || rec.WinnerSlot == nil || *rec.WinnerSlot != 2 {
				t.Fatalf("unexpected persisted AI forfeit record: %+v", rec)
			}
			saved = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !saved {
		t.Fatalf("forfeited AI game was not persisted")
	}
}

func TestAIRoom_DisconnectReconnectAndTimeout(t *testing.T) {
	reg, mgr, clock, p, _, mockStore := setupAITest(t)

	room, err := mgr.CreateAIRoom(p.ID)
	if err != nil {
		t.Fatalf("CreateAIRoom failed: %v", err)
	}
	gameID := room.GameID

	// 1. Disconnect and reconnect within grace window restores placement room
	reg.DetachConnection(p.SessionToken)
	mgr.HandleDisconnect(p.ID)

	clock.Advance(20 * time.Second)
	if _, err := reg.AttachConnection(p.SessionToken); err != nil {
		t.Fatalf("AttachConnection failed: %v", err)
	}
	restored, err := mgr.HandleReconnect(p.ID)
	if err != nil || restored == nil {
		t.Fatalf("expected restored AI room on reconnect, got restored=%v err=%v", restored, err)
	}
	if restored.RoomID != room.ID || !restored.IsAI || restored.Phase != PhasePlacement {
		t.Fatalf("unexpected restored AI room view: %+v", restored)
	}

	// 2. Disconnect past 60s grace ends match as disconnect_timeout with AI winning and cleans up room
	reg.DetachConnection(p.SessionToken)
	mgr.HandleDisconnect(p.ID)
	clock.Advance(61 * time.Second)

	if mgr.TotalRooms() != 0 || mgr.TotalRoomsInMemory() != 0 {
		t.Fatalf("expected AI room cleaned up after disconnect timeout, got active=%d memory=%d", mgr.TotalRooms(), mgr.TotalRoomsInMemory())
	}

	deadline := time.Now().Add(time.Second)
	var saved bool
	for time.Now().Before(deadline) {
		if rec, err := mockStore.GetGame(context.Background(), gameID); err == nil && rec != nil {
			if rec.EndReason != endReasonDisconnectTimeout || !rec.IsAI || rec.WinnerSlot == nil || *rec.WinnerSlot != 2 {
				t.Fatalf("unexpected persisted disconnect_timeout record: %+v", rec)
			}
			saved = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !saved {
		t.Fatalf("disconnect_timeout AI game was not persisted")
	}
}
