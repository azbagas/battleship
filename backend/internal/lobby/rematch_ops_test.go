package lobby

import (
	"errors"
	"testing"
	"time"

	"github.com/azbagas/battleship/backend/internal/game"
)

// setupFinishedMatch creates a room and plays it to all_sunk victory by host.
func setupFinishedMatch(t *testing.T) (*SessionRegistry, *LobbyManager, *MockClock, *Player, *Player, *mockSender, *mockSender, *Room) {
	t.Helper()
	reg, mgr, clock, pHost, pGuest, sHost, sGuest, room := setupPlacementTest(t)

	if err := mgr.SubmitFleet(pHost.ID, validFleetForTest()); err != nil {
		t.Fatalf("SubmitFleet host failed: %v", err)
	}
	if err := mgr.SubmitFleet(pGuest.ID, validGuestFleetForTest()); err != nil {
		t.Fatalf("SubmitFleet guest failed: %v", err)
	}

	// Host sinks all ships on guest board:
	// Carrier: (5,0)..(5,4)
	// Battleship: (6,0)..(6,3)
	// Cruiser: (7,0)..(7,2)
	// Submarine: (8,0)..(8,2)
	// Destroyer: (9,0)..(9,1)
	guestTargets := []game.Coord{
		{X: 5, Y: 0}, {X: 5, Y: 1}, {X: 5, Y: 2}, {X: 5, Y: 3}, {X: 5, Y: 4},
		{X: 6, Y: 0}, {X: 6, Y: 1}, {X: 6, Y: 2}, {X: 6, Y: 3},
		{X: 7, Y: 0}, {X: 7, Y: 1}, {X: 7, Y: 2},
		{X: 8, Y: 0}, {X: 8, Y: 1}, {X: 8, Y: 2},
		{X: 9, Y: 0}, {X: 9, Y: 1},
	}

	// Ensure Host is the active shooter
	mgr.mu.Lock()
	room.TurnPlayerID = pHost.ID
	mgr.mu.Unlock()

	for i, target := range guestTargets {
		if err := mgr.FireShot(pHost.ID, target); err != nil {
			t.Fatalf("host shot %d at %v failed: %v", i, target, err)
		}
		if i < len(guestTargets)-1 {
			// Switch turn back to Host by firing guest dummy shot
			guestShot := game.Coord{X: i % 10, Y: 7 + (i / 10)}
			if err := mgr.FireShot(pGuest.ID, guestShot); err != nil {
				t.Fatalf("guest dummy shot %d failed: %v", i, err)
			}
		}
	}

	if room.Phase != PhaseFinished {
		t.Fatalf("expected room to be PhaseFinished, got %v", room.Phase)
	}
	if room.EndReason != "all_sunk" {
		t.Fatalf("expected endReason all_sunk, got %v", room.EndReason)
	}

	sHost.reset()
	sGuest.reset()

	return reg, mgr, clock, pHost, pGuest, sHost, sGuest, room
}

func TestRematch_NotAllowedOnForfeitOrTimeout(t *testing.T) {
	_, mgr, _, pHost, pGuest, _, _, room := setupPlacementTest(t)

	// Forfeit via leaveMatchLocked
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("LeaveRoom forfeit failed: %v", err)
	}
	if room.Phase != PhaseFinished || room.EndReason != "forfeit" {
		t.Fatalf("expected forfeit finish, got phase=%v reason=%v", room.Phase, room.EndReason)
	}

	// Rematch must be rejected
	err := mgr.AcceptRematch(pGuest.ID)
	if !errors.Is(err, ErrRematchNotAllowed) {
		t.Errorf("expected ErrRematchNotAllowed on forfeit, got %v", err)
	}
}

func TestRematch_RejectedIfNotInFinishedPhase(t *testing.T) {
	_, mgr, _, pHost, _, _, _, _ := setupPlacementTest(t)

	// In placement phase -> accept rematch must fail
	err := mgr.AcceptRematch(pHost.ID)
	if !errors.Is(err, ErrNotInFinished) {
		t.Errorf("expected ErrNotInFinished during placement, got %v", err)
	}
}

func TestRematch_MutualAcceptanceStartsPlacement(t *testing.T) {
	_, mgr, clock, pHost, pGuest, sHost, sGuest, room := setupFinishedMatch(t)

	// 1. Host accepts rematch
	if err := mgr.AcceptRematch(pHost.ID); err != nil {
		t.Fatalf("host AcceptRematch failed: %v", err)
	}

	// Both should receive rematch.offered with by: pHost.ID
	hostOffers := filterMessages(sHost, "rematch.offered")
	guestOffers := filterMessages(sGuest, "rematch.offered")
	if len(hostOffers) != 1 || len(guestOffers) != 1 {
		t.Fatalf("expected 1 rematch.offered for both, got host=%d guest=%d", len(hostOffers), len(guestOffers))
	}
	if hostOffers[0].payload.(RematchOfferedPayload).By != pHost.ID {
		t.Errorf("expected offer by host, got %v", hostOffers[0].payload)
	}

	sHost.reset()
	sGuest.reset()

	// 2. Guest accepts rematch -> triggers mutual transition to PhasePlacement
	if err := mgr.AcceptRematch(pGuest.ID); err != nil {
		t.Fatalf("guest AcceptRematch failed: %v", err)
	}

	if room.Phase != PhasePlacement {
		t.Fatalf("expected room to transition to PhasePlacement, got %v", room.Phase)
	}
	if room.PlacementDeadline.IsZero() {
		t.Fatalf("expected non-zero placement deadline")
	}
	if room.PlacementTimer == nil {
		t.Fatalf("expected active placement timer")
	}
	if room.HostBoard != nil || room.GuestBoard != nil {
		t.Errorf("expected cleared boards for rematch")
	}
	if len(room.ShotLog) != 0 {
		t.Errorf("expected cleared shot log for rematch, got %d", len(room.ShotLog))
	}

	// Both players receive room.state with phase: "placement"
	hostState := filterMessages(sHost, "room.state")
	guestState := filterMessages(sGuest, "room.state")
	if len(hostState) != 1 || len(guestState) != 1 {
		t.Fatalf("expected room.state on rematch start, got host=%d guest=%d", len(hostState), len(guestState))
	}
	hView := hostState[0].payload.(RoomStateView)
	if hView.Phase != PhasePlacement {
		t.Errorf("expected host view phase placement, got %v", hView.Phase)
	}

	sHost.reset()
	sGuest.reset()

	// 3. Confirm fleets in the rematched game and verify battle starts cleanly
	if err := mgr.SubmitFleet(pHost.ID, validFleetForTest()); err != nil {
		t.Fatalf("host SubmitFleet in rematch failed: %v", err)
	}
	if err := mgr.SubmitFleet(pGuest.ID, validGuestFleetForTest()); err != nil {
		t.Fatalf("guest SubmitFleet in rematch failed: %v", err)
	}

	if room.Phase != PhaseBattle {
		t.Fatalf("expected room to transition to PhaseBattle after placements, got %v", room.Phase)
	}
	if room.TurnPlayerID != pHost.ID && room.TurnPlayerID != pGuest.ID {
		t.Errorf("expected valid turn player, got %s", room.TurnPlayerID)
	}

	_ = clock
}

func TestRematch_DeclineCancelsOffer(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, sGuest, _ := setupFinishedMatch(t)

	// Host accepts rematch
	if err := mgr.AcceptRematch(pHost.ID); err != nil {
		t.Fatalf("host AcceptRematch failed: %v", err)
	}

	sHost.reset()
	sGuest.reset()

	// Guest declines rematch
	if err := mgr.DeclineRematch(pGuest.ID); err != nil {
		t.Fatalf("guest DeclineRematch failed: %v", err)
	}

	// Host and guest should receive rematch.cancelled with reason: "declined"
	hostCancelled := filterMessages(sHost, "rematch.cancelled")
	guestCancelled := filterMessages(sGuest, "rematch.cancelled")
	if len(hostCancelled) != 1 || len(guestCancelled) != 1 {
		t.Fatalf("expected rematch.cancelled on decline, got host=%d guest=%d", len(hostCancelled), len(guestCancelled))
	}
	if hostCancelled[0].payload.(RematchCancelledPayload).Reason != "declined" {
		t.Errorf("expected reason 'declined', got %v", hostCancelled[0].payload)
	}
}

func TestRematch_LeaveRoomCancelsOffer(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, sGuest, _ := setupFinishedMatch(t)
	_ = pGuest

	// Host accepts rematch
	if err := mgr.AcceptRematch(pHost.ID); err != nil {
		t.Fatalf("host AcceptRematch failed: %v", err)
	}

	sHost.reset()
	sGuest.reset()

	// Host leaves room -> returns to lobby and notifies Guest
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}

	guestCancelled := filterMessages(sGuest, "rematch.cancelled")
	if len(guestCancelled) != 1 {
		t.Fatalf("expected 1 rematch.cancelled to guest on host leave, got %d", len(guestCancelled))
	}
	if guestCancelled[0].payload.(RematchCancelledPayload).Reason != "left" {
		t.Errorf("expected reason 'left', got %v", guestCancelled[0].payload)
	}
}

func TestRematch_DisconnectCancelsOffer(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, sGuest, _ := setupFinishedMatch(t)

	// Host accepts rematch
	if err := mgr.AcceptRematch(pHost.ID); err != nil {
		t.Fatalf("host AcceptRematch failed: %v", err)
	}

	sHost.reset()
	sGuest.reset()

	// Guest disconnects
	mgr.HandleDisconnect(pGuest.ID)

	hostCancelled := filterMessages(sHost, "rematch.cancelled")
	if len(hostCancelled) != 1 {
		t.Fatalf("expected 1 rematch.cancelled to host on guest disconnect, got %d", len(hostCancelled))
	}
	if hostCancelled[0].payload.(RematchCancelledPayload).Reason != "disconnected" {
		t.Errorf("expected reason 'disconnected', got %v", hostCancelled[0].payload)
	}
}

func TestFinishedMatch_ReturnToLobbyActiveRoomsCountAndUpdate(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, sGuest, room := setupFinishedMatch(t)

	sHost.reset()
	sGuest.reset()

	// 1. Host clicks Return to Lobby first
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}

	// Host should receive lobby.snapshot showing 1 active room while guest remains on game over screen
	hostSnapshots := filterMessages(sHost, "lobby.snapshot")
	if len(hostSnapshots) != 1 {
		t.Fatalf("expected 1 lobby.snapshot to host, got %d", len(hostSnapshots))
	}
	snap := hostSnapshots[0].payload.(LobbySnapshotPayload)
	if snap.TotalRooms != 1 {
		t.Errorf("expected host to see 1 active room in lobby.snapshot while guest remains, got %d", snap.TotalRooms)
	}

	// The room still exists in memory and counts toward capacity because Guest has not left yet
	if mgr.TotalRoomsInMemory() != 1 {
		t.Errorf("expected 1 room in memory while guest remains on game over screen, got %d", mgr.TotalRoomsInMemory())
	}
	if mgr.TotalRooms() != 1 {
		t.Errorf("expected 1 active room while guest remains on game over screen, got %d", mgr.TotalRooms())
	}

	sHost.reset()
	sGuest.reset()

	// 2. Guest clicks Return to Lobby second
	if err := mgr.LeaveRoom(pGuest.ID); err != nil {
		t.Fatalf("guest LeaveRoom failed: %v", err)
	}

	// Guest should receive lobby.snapshot showing 0 active rooms
	guestSnapshots := filterMessages(sGuest, "lobby.snapshot")
	if len(guestSnapshots) != 1 {
		t.Fatalf("expected 1 lobby.snapshot to guest, got %d", len(guestSnapshots))
	}
	gSnap := guestSnapshots[0].payload.(LobbySnapshotPayload)
	if gSnap.TotalRooms != 0 {
		t.Errorf("expected guest to see 0 active rooms in lobby.snapshot, got %d", gSnap.TotalRooms)
	}

	// CRITICAL: Host (already in the lobby) MUST receive lobby.update showing TotalRooms: 0!
	hostUpdates := filterMessages(sHost, "lobby.update")
	if len(hostUpdates) != 1 {
		t.Fatalf("expected host to receive 1 lobby.update when room is cleaned up, got %d", len(hostUpdates))
	}
	upd := hostUpdates[0].payload.(LobbyUpdatePayload)
	if upd.TotalRooms != 0 {
		t.Errorf("expected host lobby.update TotalRooms to be 0, got %d", upd.TotalRooms)
	}
	if upd.RoomID != room.ID {
		t.Errorf("expected lobby.update RoomID to be %s, got %s", room.ID, upd.RoomID)
	}

	// The room should now be completely deleted from memory
	if mgr.TotalRoomsInMemory() != 0 {
		t.Errorf("expected 0 rooms in memory after both left, got %d", mgr.TotalRoomsInMemory())
	}
}

func TestFinishedMatch_OpponentDisconnectCleansUpRoom(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, _, _ := setupFinishedMatch(t)

	sHost.reset()

	// 1. Host clicks Return to Lobby
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}
	sHost.reset()

	// 2. Guest closes browser / disconnects
	mgr.HandleDisconnect(pGuest.ID)

	// Host should receive lobby.update confirming room deletion and 0 total rooms
	hostUpdates := filterMessages(sHost, "lobby.update")
	if len(hostUpdates) != 1 {
		t.Fatalf("expected host to receive 1 lobby.update on guest disconnect cleanup, got %d", len(hostUpdates))
	}
	upd := hostUpdates[0].payload.(LobbyUpdatePayload)
	if upd.TotalRooms != 0 {
		t.Errorf("expected TotalRooms 0, got %d", upd.TotalRooms)
	}

	// Room must be completely deleted from memory
	if mgr.TotalRoomsInMemory() != 0 {
		t.Errorf("expected 0 rooms in memory after guest disconnect, got %d", mgr.TotalRoomsInMemory())
	}
}

func TestRematch_LeaveRoomWithoutOfferNotifiesRemainingPlayer(t *testing.T) {
	_, mgr, _, pHost, pGuest, _, sGuest, room := setupFinishedMatch(t)

	// Host leaves to lobby BEFORE either player requests a rematch
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}

	guestCancelled := filterMessages(sGuest, "rematch.cancelled")
	if len(guestCancelled) != 1 {
		t.Fatalf("expected 1 rematch.cancelled to guest when host leaves without prior offer, got %d", len(guestCancelled))
	}
	if guestCancelled[0].payload.(RematchCancelledPayload).Reason != "left" {
		t.Errorf("expected reason 'left', got %v", guestCancelled[0].payload)
	}

	// Subsequent rematch attempt by guest must fail with ErrOpponentNotPresent
	if err := mgr.AcceptRematch(pGuest.ID); !errors.Is(err, ErrOpponentNotPresent) {
		t.Errorf("expected ErrOpponentNotPresent after host left, got %v", err)
	}

	// Reconnecting guest should receive RematchCancelReason: "left" in restored state
	view, err := mgr.HandleReconnect(pGuest.ID)
	if err != nil {
		t.Fatalf("HandleReconnect failed: %v", err)
	}
	if view == nil || view.RoomID != room.ID {
		t.Fatalf("expected restored view for room %s, got %+v", room.ID, view)
	}
	if view.RematchCancelReason != "left" {
		t.Errorf("expected RematchCancelReason 'left' on reconnect, got %q", view.RematchCancelReason)
	}
}

func TestRematch_DisconnectWithoutOfferNotifiesRemainingPlayer(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, _, _ := setupFinishedMatch(t)

	// Guest disconnects BEFORE either player requests a rematch
	mgr.HandleDisconnect(pGuest.ID)

	hostCancelled := filterMessages(sHost, "rematch.cancelled")
	if len(hostCancelled) != 1 {
		t.Fatalf("expected 1 rematch.cancelled to host when guest disconnects without prior offer, got %d", len(hostCancelled))
	}
	if hostCancelled[0].payload.(RematchCancelledPayload).Reason != "disconnected" {
		t.Errorf("expected reason 'disconnected', got %v", hostCancelled[0].payload)
	}

	// Subsequent rematch attempt by host must fail with ErrOpponentNotPresent
	if err := mgr.AcceptRematch(pHost.ID); !errors.Is(err, ErrOpponentNotPresent) {
		t.Errorf("expected ErrOpponentNotPresent after guest disconnected, got %v", err)
	}
}

func TestFinishedMatch_CountsTowardRoomCapUntilDeleted(t *testing.T) {
	reg, mgr, _, pHost, pGuest, _, _, _ := setupFinishedMatch(t)
	mgr.mu.Lock()
	mgr.maxRooms = 1
	mgr.mu.Unlock()

	pOther, err := reg.CreatePlayer("Other")
	if err != nil {
		t.Fatalf("CreatePlayer failed: %v", err)
	}

	// Finished room still counts toward the 1-room cap while both players are present
	if _, err := mgr.CreateRoom(pOther.ID); !errors.Is(err, ErrRoomCapReached) {
		t.Fatalf("expected ErrRoomCapReached while finished room still has both players, got %v", err)
	}

	// Still counts while one player remains on the game-over screen
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}
	if _, err := mgr.CreateRoom(pOther.ID); !errors.Is(err, ErrRoomCapReached) {
		t.Fatalf("expected ErrRoomCapReached while guest remains in finished room, got %v", err)
	}

	// Once both players have left and the room is deleted, a new room can be created
	if err := mgr.LeaveRoom(pGuest.ID); err != nil {
		t.Fatalf("guest LeaveRoom failed: %v", err)
	}
	if _, err := mgr.CreateRoom(pOther.ID); err != nil {
		t.Fatalf("expected CreateRoom to succeed after finished room deleted, got %v", err)
	}
}

func TestReturnToRoom_FirstPlayerEntersReadyUpWithOpponentWaiting(t *testing.T) {
	reg, mgr, _, pHost, pGuest, sHost, sGuest, room := setupFinishedMatch(t)

	pObserver, err := reg.CreatePlayer("LobbyObserver")
	if err != nil {
		t.Fatalf("CreatePlayer observer failed: %v", err)
	}
	sObserver := &mockSender{}
	mgr.RegisterConnection(pObserver.ID, sObserver)
	mgr.SubscribeToLobby(pObserver.ID)

	// 1. Guest (Rui) clicks Return to Room first while Host (Moskov) is still on Game Over
	if err := mgr.ReturnToRoom(pGuest.ID); err != nil {
		t.Fatalf("first ReturnToRoom failed: %v", err)
	}

	if room.Phase != PhaseReadyUp {
		t.Fatalf("expected room to enter PhaseReadyUp, got %v", room.Phase)
	}
	if !room.HostPendingGameOver || room.GuestPendingGameOver {
		t.Errorf("expected hostPending=true guestPending=false, got host=%v guest=%v", room.HostPendingGameOver, room.GuestPendingGameOver)
	}

	// Host must NOT receive room.state (stays on Game Over), only notifications
	if msgs := filterMessages(sHost, "room.state"); len(msgs) != 0 {
		t.Fatalf("expected no room.state sent to host, got %d", len(msgs))
	}
	if reqs := filterMessages(sHost, "room.returnRequested"); len(reqs) != 1 || reqs[0].payload.(RoomReturnRequestedPayload).By != pGuest.ID {
		t.Errorf("expected room.returnRequested for host, got %+v", reqs)
	}
	if cancels := filterMessages(sHost, "rematch.cancelled"); len(cancels) != 1 {
		t.Errorf("expected rematch.cancelled for host, got %+v", cancels)
	}

	// Guest receives room.readyState (HostWaiting: true) and room.state (phase: ready-up, HostWaiting: true)
	guestReadyStates := filterMessages(sGuest, "room.readyState")
	if len(guestReadyStates) != 1 || !guestReadyStates[0].payload.(RoomReadyStateView).HostWaiting {
		t.Fatalf("expected guest room.readyState with HostWaiting=true, got %+v", guestReadyStates)
	}
	guestStates := filterMessages(sGuest, "room.state")
	if len(guestStates) != 1 || guestStates[0].payload.(RoomStateView).Phase != PhaseReadyUp || !guestStates[0].payload.(RoomStateView).HostWaiting {
		t.Fatalf("expected guest room.state with phase ready-up & HostWaiting=true, got %+v", guestStates)
	}

	// Guest clicking Ready keeps HostWaiting=true and does not start placement yet
	sGuest.reset()
	if err := mgr.ReadyRoom(pGuest.ID); err != nil {
		t.Fatalf("ReadyRoom guest failed: %v", err)
	}
	if room.Phase != PhaseReadyUp {
		t.Fatalf("expected room to stay PhaseReadyUp while host is still waiting, got %v", room.Phase)
	}
	rs := filterMessages(sGuest, "room.readyState")[0].payload.(RoomReadyStateView)
	if !rs.HostWaiting || !rs.GuestReady {
		t.Errorf("expected HostWaiting=true and GuestReady=true, got %+v", rs)
	}

	sHost.reset()
	sGuest.reset()

	// 2. Host (Moskov) clicks Return to Room -> Host enters ReadyUp and HostWaiting becomes false (Standby)
	if err := mgr.ReturnToRoom(pHost.ID); err != nil {
		t.Fatalf("second ReturnToRoom failed: %v", err)
	}

	if room.HostPendingGameOver || room.GuestPendingGameOver {
		t.Errorf("expected pending flags cleared, got host=%v guest=%v", room.HostPendingGameOver, room.GuestPendingGameOver)
	}
	hostStates := filterMessages(sHost, "room.state")
	if len(hostStates) != 1 || hostStates[0].payload.(RoomStateView).Phase != PhaseReadyUp {
		t.Fatalf("expected host room.state phase ready-up, got %+v", hostStates)
	}
	for _, sender := range []*mockSender{sHost, sGuest} {
		msgs := filterMessages(sender, "room.readyState")
		if len(msgs) != 1 {
			t.Fatalf("expected 1 room.readyState, got %d", len(msgs))
		}
		v := msgs[0].payload.(RoomReadyStateView)
		if v.HostWaiting || v.GuestWaiting || v.HostReady || !v.GuestReady {
			t.Errorf("expected host Standby (HostWaiting=false, HostReady=false) and GuestReady=true, got %+v", v)
		}
	}

	// Host clicking Ready now advances both to placement
	if err := mgr.ReadyRoom(pHost.ID); err != nil {
		t.Fatalf("ReadyRoom host failed: %v", err)
	}
	if room.Phase != PhasePlacement {
		t.Fatalf("expected room to advance to placement, got %v", room.Phase)
	}
}

func TestReturnToRoom_PendingOpponentLeavePromotesReadyUpPlayerToHostWaiting(t *testing.T) {
	reg, mgr, clock, pHost, pGuest, sHost, sGuest, room := setupFinishedMatch(t)

	pObserver, err := reg.CreatePlayer("LobbyObserver")
	if err != nil {
		t.Fatalf("CreatePlayer observer failed: %v", err)
	}
	sObserver := &mockSender{}
	mgr.RegisterConnection(pObserver.ID, sObserver)
	mgr.SubscribeToLobby(pObserver.ID)

	// Guest (Rui) returns to room first
	if err := mgr.ReturnToRoom(pGuest.ID); err != nil {
		t.Fatalf("guest ReturnToRoom failed: %v", err)
	}
	sHost.reset()
	sGuest.reset()
	sObserver.reset()

	clock.Advance(15 * time.Second)
	reopenTime := clock.Now()

	// Host (Moskov) leaves from Game Over -> Rui becomes Host in PhaseWaiting
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}

	if room.Phase != PhaseWaiting {
		t.Fatalf("expected room in PhaseWaiting, got %v", room.Phase)
	}
	if room.HostPlayerID != pGuest.ID || room.GuestPlayerID != "" {
		t.Errorf("expected Rui (%s) promoted to host with empty guest, got host=%s guest=%s", pGuest.ID, room.HostPlayerID, room.GuestPlayerID)
	}
	if !room.CreatedAt.Equal(reopenTime) {
		t.Errorf("expected CreatedAt refreshed to %v, got %v", reopenTime, room.CreatedAt)
	}

	if snaps := filterMessages(sHost, "lobby.snapshot"); len(snaps) != 1 {
		t.Errorf("expected lobby.snapshot for departing host, got %d", len(snaps))
	}
	guestStates := filterMessages(sGuest, "room.state")
	if len(guestStates) != 1 {
		t.Fatalf("expected 1 room.state for promoted guest, got %d", len(guestStates))
	}
	gv := guestStates[0].payload.(RoomStateView)
	if gv.Phase != PhaseWaiting || gv.Role != "host" || gv.Host.ID != pGuest.ID {
		t.Errorf("expected promoted waiting room view for Rui, got %+v", gv)
	}
	obsUpdates := filterMessages(sObserver, "lobby.update")
	if len(obsUpdates) != 1 || obsUpdates[0].payload.(LobbyUpdatePayload).Room.Phase != PhaseWaiting {
		t.Errorf("expected lobby.update upsert with phase waiting, got %+v", obsUpdates)
	}
}

func TestReturnToRoom_PendingOpponentDisconnectPromotesReadyUpPlayerToHostWaiting(t *testing.T) {
	_, mgr, _, pHost, pGuest, _, sGuest, room := setupFinishedMatch(t)

	if err := mgr.ReturnToRoom(pGuest.ID); err != nil {
		t.Fatalf("guest ReturnToRoom failed: %v", err)
	}
	sGuest.reset()

	mgr.HandleDisconnect(pHost.ID)

	if room.Phase != PhaseWaiting || room.HostPlayerID != pGuest.ID || room.GuestPlayerID != "" {
		t.Fatalf("expected room in PhaseWaiting with Rui as host, got phase=%v host=%s guest=%s", room.Phase, room.HostPlayerID, room.GuestPlayerID)
	}
	if guestStates := filterMessages(sGuest, "room.state"); len(guestStates) != 1 || guestStates[0].payload.(RoomStateView).Phase != PhaseWaiting {
		t.Fatalf("expected room.state waiting for Rui, got %+v", guestStates)
	}
}

func TestReturnToRoom_ReadyUpPlayerLeavesBeforePendingOpponentReturns(t *testing.T) {
	_, mgr, _, pHost, pGuest, sHost, sGuest, room := setupFinishedMatch(t)

	// Guest returns to ReadyUp first
	if err := mgr.ReturnToRoom(pGuest.ID); err != nil {
		t.Fatalf("guest ReturnToRoom failed: %v", err)
	}
	sHost.reset()
	sGuest.reset()

	// Guest changes mind and leaves ReadyUp while Host is still on Game Over
	if err := mgr.LeaveRoom(pGuest.ID); err != nil {
		t.Fatalf("guest LeaveRoom failed: %v", err)
	}

	if room.Phase != PhaseFinished || room.HostPlayerID != pHost.ID || room.GuestPlayerID != "" {
		t.Fatalf("expected room back in PhaseFinished for host only, got phase=%v host=%s guest=%s", room.Phase, room.HostPlayerID, room.GuestPlayerID)
	}
	if cancelled := filterMessages(sHost, "room.returnCancelled"); len(cancelled) != 1 || cancelled[0].payload.(RoomReturnCancelledPayload).Reason != "left" {
		t.Fatalf("expected room.returnCancelled for host, got %+v", cancelled)
	}

	// Host now clicks Return to Room -> opens PhaseWaiting
	if err := mgr.ReturnToRoom(pHost.ID); err != nil {
		t.Fatalf("host ReturnToRoom failed: %v", err)
	}
	if room.Phase != PhaseWaiting {
		t.Fatalf("expected PhaseWaiting, got %v", room.Phase)
	}
}

func TestReturnToRoom_HostReopensWaitingAfterGuestLeft(t *testing.T) {
	reg, mgr, clock, pHost, pGuest, sHost, _, room := setupFinishedMatch(t)

	pObserver, err := reg.CreatePlayer("LobbyObserver")
	if err != nil {
		t.Fatalf("CreatePlayer observer failed: %v", err)
	}
	sObserver := &mockSender{}
	mgr.RegisterConnection(pObserver.ID, sObserver)
	mgr.SubscribeToLobby(pObserver.ID)

	if err := mgr.LeaveRoom(pGuest.ID); err != nil {
		t.Fatalf("guest LeaveRoom failed: %v", err)
	}
	sHost.reset()
	sObserver.reset()

	clock.Advance(45 * time.Second)
	reopenTime := clock.Now()

	if err := mgr.ReturnToRoom(pHost.ID); err != nil {
		t.Fatalf("host ReturnToRoom failed: %v", err)
	}

	if room.Phase != PhaseWaiting {
		t.Fatalf("expected phase waiting, got %v", room.Phase)
	}
	if room.HostPlayerID != pHost.ID || room.GuestPlayerID != "" {
		t.Errorf("expected host=%s guest='', got host=%s guest=%s", pHost.ID, room.HostPlayerID, room.GuestPlayerID)
	}
	if !room.CreatedAt.Equal(reopenTime) {
		t.Errorf("expected CreatedAt refreshed to %v, got %v", reopenTime, room.CreatedAt)
	}

	hostStates := filterMessages(sHost, "room.state")
	if len(hostStates) != 1 || hostStates[0].payload.(RoomStateView).Phase != PhaseWaiting {
		t.Fatalf("expected host room.state with waiting phase, got %+v", hostStates)
	}

	obsUpdates := filterMessages(sObserver, "lobby.update")
	if len(obsUpdates) != 1 || obsUpdates[0].payload.(LobbyUpdatePayload).Room.Phase != PhaseWaiting {
		t.Fatalf("expected observer lobby.update with waiting phase, got %+v", obsUpdates)
	}

	// New challenger can join the reopened waiting room
	pChallenger, err := reg.CreatePlayer("Challenger")
	if err != nil {
		t.Fatalf("CreatePlayer challenger failed: %v", err)
	}
	sChallenger := &mockSender{}
	mgr.RegisterConnection(pChallenger.ID, sChallenger)

	if _, err := mgr.JoinRoom(pChallenger.ID, room.ID); err != nil {
		t.Fatalf("JoinRoom on reopened room failed: %v", err)
	}
	if room.Phase != PhaseReadyUp || room.GuestPlayerID != pChallenger.ID {
		t.Fatalf("expected reopened room to transition to ready-up with challenger, got phase=%v guest=%s", room.Phase, room.GuestPlayerID)
	}
}

func TestReturnToRoom_GuestPromotedToHostAfterHostForfeit(t *testing.T) {
	reg, mgr, _, pHost, pGuest, _, sGuest, room := setupPlacementTest(t)

	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom forfeit failed: %v", err)
	}
	if room.Phase != PhaseFinished || room.EndReason != endReasonForfeit {
		t.Fatalf("expected finished forfeit room, got phase=%v reason=%v", room.Phase, room.EndReason)
	}

	sGuest.reset()
	if err := mgr.ReturnToRoom(pGuest.ID); err != nil {
		t.Fatalf("guest ReturnToRoom failed: %v", err)
	}

	if room.Phase != PhaseWaiting {
		t.Fatalf("expected phase waiting, got %v", room.Phase)
	}
	if room.HostPlayerID != pGuest.ID || room.GuestPlayerID != "" {
		t.Errorf("expected guest %s promoted to host, got host=%s guest=%s", pGuest.ID, room.HostPlayerID, room.GuestPlayerID)
	}

	guestStates := filterMessages(sGuest, "room.state")
	if len(guestStates) != 1 {
		t.Fatalf("expected 1 room.state for promoted guest, got %d", len(guestStates))
	}
	view := guestStates[0].payload.(RoomStateView)
	if view.Phase != PhaseWaiting || view.Role != "host" || view.Host.ID != pGuest.ID {
		t.Errorf("expected promoted host view, got %+v", view)
	}

	pNew, err := reg.CreatePlayer("NewOpponent")
	if err != nil {
		t.Fatalf("CreatePlayer failed: %v", err)
	}
	sNew := &mockSender{}
	mgr.RegisterConnection(pNew.ID, sNew)
	if _, err := mgr.JoinRoom(pNew.ID, room.ID); err != nil {
		t.Fatalf("JoinRoom failed on guest-promoted waiting room: %v", err)
	}
}

func TestReturnToRoom_HostReopensWaitingAfterDisconnectTimeout(t *testing.T) {
	reg, mgr, clock, pHost, pGuest, _, _, room := setupPlacementTest(t)

	reg.DetachConnection(pGuest.SessionToken)
	mgr.UnregisterConnection(pGuest.ID)
	mgr.HandleDisconnect(pGuest.ID)
	clock.Advance(61 * time.Second)

	if room.Phase != PhaseFinished || room.EndReason != endReasonDisconnectTimeout {
		t.Fatalf("expected disconnect_timeout finish, got phase=%v reason=%v", room.Phase, room.EndReason)
	}

	if err := mgr.ReturnToRoom(pHost.ID); err != nil {
		t.Fatalf("ReturnToRoom after disconnect timeout failed: %v", err)
	}
	if room.Phase != PhaseWaiting || room.HostPlayerID != pHost.ID || room.GuestPlayerID != "" {
		t.Errorf("expected waiting room owned by host, got phase=%v host=%s guest=%s", room.Phase, room.HostPlayerID, room.GuestPlayerID)
	}
}

func TestReturnToRoom_RejectsNonFinishedAndAIMatches(t *testing.T) {
	reg, mgr, _, pHost, _, _, _, _ := setupPlacementTest(t)

	if err := mgr.ReturnToRoom(pHost.ID); !errors.Is(err, ErrNotInFinished) {
		t.Errorf("expected ErrNotInFinished during placement, got %v", err)
	}

	pSolo, err := reg.CreatePlayer("Solo")
	if err != nil {
		t.Fatalf("CreatePlayer solo failed: %v", err)
	}
	sSolo := &mockSender{}
	mgr.RegisterConnection(pSolo.ID, sSolo)
	aiRoom, err := mgr.CreateAIRoom(pSolo.ID)
	if err != nil {
		t.Fatalf("CreateAIRoom failed: %v", err)
	}
	mgr.SetRoomFinishedForTesting(aiRoom.ID, pSolo.ID, endReasonAllSunk)

	if err := mgr.ReturnToRoom(pSolo.ID); !errors.Is(err, ErrReturnToRoomNotAllowed) {
		t.Errorf("expected ErrReturnToRoomNotAllowed for AI match, got %v", err)
	}
}
