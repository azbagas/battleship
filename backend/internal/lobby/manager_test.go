package lobby

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// mockSender records sent messages in a thread-safe manner.
type mockSender struct {
	mu       sync.Mutex
	messages []sentMessage
}

type sentMessage struct {
	msgType string
	payload any
}

func (s *mockSender) Send(msgType string, payload any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, sentMessage{msgType: msgType, payload: payload})
	return nil
}

func (s *mockSender) getMessages() []sentMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make([]sentMessage, len(s.messages))
	copy(copied, s.messages)
	return copied
}

func setupLobbyTest(t *testing.T, opts ...Option) (*SessionRegistry, *LobbyManager) {
	t.Helper()
	reg := NewSessionRegistry()
	mgr := NewLobbyManager(reg, opts...)
	return reg, mgr
}

func TestCreateRoom_SuccessAndBroadcast(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	p1, err := reg.CreatePlayer("Alice")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	p2, err := reg.CreatePlayer("Bob")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	s1 := &mockSender{}
	s2 := &mockSender{}
	mgr.RegisterConnection(p1.ID, s1)
	mgr.RegisterConnection(p2.ID, s2)
	mgr.SubscribeToLobby(p1.ID)
	mgr.SubscribeToLobby(p2.ID)

	room, err := mgr.CreateRoom(p1.ID)
	if err != nil {
		t.Fatalf("failed to create room: %v", err)
	}

	if room.Phase != PhaseWaiting {
		t.Errorf("expected phase %s, got %s", PhaseWaiting, room.Phase)
	}

	// Host should receive room.state
	p1Msgs := s1.getMessages()
	if len(p1Msgs) != 1 || p1Msgs[0].msgType != "room.state" {
		t.Errorf("host did not receive room.state: %+v", p1Msgs)
	}

	// Subscriber Bob should receive lobby.update (action: upsert)
	p2Msgs := s2.getMessages()
	if len(p2Msgs) != 1 || p2Msgs[0].msgType != "lobby.update" {
		t.Fatalf("subscriber did not receive lobby.update: %+v", p2Msgs)
	}

	update, ok := p2Msgs[0].payload.(LobbyUpdatePayload)
	if !ok || update.Action != "upsert" || update.Room.ID != room.ID || update.TotalRooms != 1 {
		t.Errorf("unexpected update payload: %+v", p2Msgs[0].payload)
	}

	// Snapshot should show 1 waiting room
	snap := mgr.GetLobbySnapshot()
	if len(snap.Rooms) != 1 || snap.Rooms[0].ID != room.ID || snap.TotalRooms != 1 {
		t.Errorf("unexpected snapshot: %+v", snap)
	}
}

func TestCreateRoom_MaxRoomsCap(t *testing.T) {
	reg, mgr := setupLobbyTest(t, WithMaxRooms(3))

	for i := 1; i <= 3; i++ {
		p, _ := reg.CreatePlayer(fmt.Sprintf("Player%d", i))
		_, err := mgr.CreateRoom(p.ID)
		if err != nil {
			t.Fatalf("room %d failed to create: %v", i, err)
		}
	}

	// 4th room exceeds cap of 3
	p4, _ := reg.CreatePlayer("Player4")
	_, err := mgr.CreateRoom(p4.ID)
	if !errors.Is(err, ErrRoomCapReached) {
		t.Fatalf("expected ErrRoomCapReached, got %v", err)
	}
}

func TestCreateRoom_AlreadyInRoom(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	p, _ := reg.CreatePlayer("Host")
	_, err := mgr.CreateRoom(p.ID)
	if err != nil {
		t.Fatalf("first create failed: %v", err)
	}

	// Second attempt while still hosting
	_, err = mgr.CreateRoom(p.ID)
	if !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("expected ErrAlreadyInRoom, got %v", err)
	}
}

func TestCancelRoom_Success(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	host, _ := reg.CreatePlayer("Host")
	guest, _ := reg.CreatePlayer("Guest")

	hostSender := &mockSender{}
	guestSender := &mockSender{}
	mgr.RegisterConnection(host.ID, hostSender)
	mgr.RegisterConnection(guest.ID, guestSender)
	mgr.SubscribeToLobby(guest.ID)

	room, err := mgr.CreateRoom(host.ID)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	err = mgr.CancelRoom(host.ID)
	if err != nil {
		t.Fatalf("cancel failed: %v", err)
	}

	if mgr.TotalRooms() != 0 {
		t.Errorf("expected 0 total rooms, got %d", mgr.TotalRooms())
	}

	// Guest should receive lobby.update (action: remove)
	gMsgs := guestSender.getMessages()
	foundRemove := false
	for _, m := range gMsgs {
		if m.msgType == "lobby.update" {
			if u, ok := m.payload.(LobbyUpdatePayload); ok && u.Action == "remove" && u.RoomID == room.ID {
				foundRemove = true
			}
		}
	}
	if !foundRemove {
		t.Errorf("guest did not receive remove update: %+v", gMsgs)
	}
}

func TestJoinRoom_CannotJoinOwnRoom(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	host, _ := reg.CreatePlayer("Host")
	room, _ := mgr.CreateRoom(host.ID)

	_, err := mgr.JoinRoom(host.ID, room.ID)
	if !errors.Is(err, ErrCannotJoinOwnRoom) {
		t.Fatalf("expected ErrCannotJoinOwnRoom, got %v", err)
	}
}

func TestJoinRoom_AtomicSimultaneousJoins(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	host, _ := reg.CreatePlayer("Host")
	hostSender := &mockSender{}
	mgr.RegisterConnection(host.ID, hostSender)

	room, err := mgr.CreateRoom(host.ID)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	const numJoiners = 20
	var wg sync.WaitGroup
	var successCount int64
	var notAvailableCount int64

	startBarrier := make(chan struct{})

	for i := 0; i < numJoiners; i++ {
		wg.Add(1)
		player, _ := reg.CreatePlayer(fmt.Sprintf("Joiner%d", i))
		sender := &mockSender{}
		mgr.RegisterConnection(player.ID, sender)

		go func(p *Player) {
			defer wg.Done()
			<-startBarrier
			_, joinErr := mgr.JoinRoom(p.ID, room.ID)
			if joinErr == nil {
				atomic.AddInt64(&successCount, 1)
			} else if errors.Is(joinErr, ErrRoomNotAvailable) {
				atomic.AddInt64(&notAvailableCount, 1)
			} else {
				t.Errorf("unexpected error: %v", joinErr)
			}
		}(player)
	}

	// Unleash all joiners simultaneously
	close(startBarrier)
	wg.Wait()

	if successCount != 1 {
		t.Fatalf("expected exactly 1 successful join, got %d", successCount)
	}
	if notAvailableCount != int64(numJoiners-1) {
		t.Fatalf("expected %d ROOM_NOT_AVAILABLE errors, got %d", numJoiners-1, notAvailableCount)
	}

	// Room should now be in PhaseReadyUp
	if room.Phase != PhaseReadyUp {
		t.Errorf("expected phase %s, got %s", PhaseReadyUp, room.Phase)
	}

	// Joined room should remain visible in snapshot with PhaseReadyUp and GuestName
	snap := mgr.GetLobbySnapshot()
	if len(snap.Rooms) != 1 {
		t.Fatalf("expected 1 occupied room in snapshot after join, got %d", len(snap.Rooms))
	}
	if snap.Rooms[0].ID != room.ID || snap.Rooms[0].Phase != PhaseReadyUp || snap.Rooms[0].GuestName == "" {
		t.Errorf("unexpected occupied room in snapshot: %+v", snap.Rooms[0])
	}
}

func TestWaitingRoomHostDisconnect_GracePeriod(t *testing.T) {
	start := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	mockClock := NewMockClock(start)
	reg, mgr := setupLobbyTest(t, WithClock(mockClock), WithDisconnectGrace(60*time.Second))

	host, _ := reg.CreatePlayer("Host")
	guest, _ := reg.CreatePlayer("LobbyBrowser")

	hostSender := &mockSender{}
	guestSender := &mockSender{}
	mgr.RegisterConnection(host.ID, hostSender)
	mgr.RegisterConnection(guest.ID, guestSender)
	mgr.SubscribeToLobby(guest.ID)

	room, err := mgr.CreateRoom(host.ID)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	// Host disconnects
	reg.DetachConnection(host.SessionToken)
	mgr.UnregisterConnection(host.ID)
	mgr.HandleDisconnect(host.ID)

	// Advance clock by 30s (within 60s grace period)
	mockClock.Advance(30 * time.Second)
	if mgr.TotalRooms() != 1 {
		t.Errorf("room should still exist within grace period, total: %d", mgr.TotalRooms())
	}

	// Advance clock past 60s deadline
	mockClock.Advance(31 * time.Second)
	if mgr.TotalRooms() != 0 {
		t.Errorf("room should be removed after 60s grace period expired, total: %d", mgr.TotalRooms())
	}

	// Guest should receive lobby.update remove
	foundRemove := false
	for _, m := range guestSender.getMessages() {
		if m.msgType == "lobby.update" {
			if u, ok := m.payload.(LobbyUpdatePayload); ok && u.Action == "remove" && u.RoomID == room.ID {
				foundRemove = true
			}
		}
	}
	if !foundRemove {
		t.Errorf("guest did not receive remove update upon grace period expiration")
	}
}

func TestWaitingRoomHostDisconnect_ReconnectCancelsGracePeriod(t *testing.T) {
	start := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	mockClock := NewMockClock(start)
	reg, mgr := setupLobbyTest(t, WithClock(mockClock), WithDisconnectGrace(60*time.Second))

	host, _ := reg.CreatePlayer("Host")
	hostSender := &mockSender{}
	mgr.RegisterConnection(host.ID, hostSender)

	room, err := mgr.CreateRoom(host.ID)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	// Disconnect
	reg.DetachConnection(host.SessionToken)
	mgr.UnregisterConnection(host.ID)
	mgr.HandleDisconnect(host.ID)

	// Advance 30s
	mockClock.Advance(30 * time.Second)

	// Reconnect
	_, err = reg.AttachConnection(host.SessionToken)
	if err != nil {
		t.Fatalf("reconnect attach failed: %v", err)
	}
	newHostSender := &mockSender{}
	mgr.RegisterConnection(host.ID, newHostSender)
	reconnectedRoom, err := mgr.HandleReconnect(host.ID)
	if err != nil || reconnectedRoom.RoomID != room.ID {
		t.Fatalf("reconnect handle failed: %v, room: %+v", err, reconnectedRoom)
	}

	// Advance another 60s -> should NOT expire because host reconnected
	mockClock.Advance(60 * time.Second)
	if mgr.TotalRooms() != 1 {
		t.Errorf("expected room to still be alive after reconnect, got total %d", mgr.TotalRooms())
	}
}

func TestOnlinePlayersCountAndPresenceBroadcasts(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	p1, _ := reg.CreatePlayer("Alice")
	p2, _ := reg.CreatePlayer("Bob")
	p3, _ := reg.CreatePlayer("Charlie")

	s1 := &mockSender{}
	s2 := &mockSender{}
	s3 := &mockSender{}

	// 1. Alice connects and subscribes to lobby
	mgr.RegisterConnection(p1.ID, s1)
	mgr.SubscribeToLobby(p1.ID)

	if got := mgr.OnlinePlayers(); got != 1 {
		t.Fatalf("expected 1 online player, got %d", got)
	}
	if snap := mgr.GetLobbySnapshot(); snap.OnlinePlayers != 1 {
		t.Fatalf("expected snapshot OnlinePlayers=1, got %d", snap.OnlinePlayers)
	}

	// 2. Bob connects -> Alice receives lobby.update presence with OnlinePlayers=2
	mgr.RegisterConnection(p2.ID, s2)
	mgr.SubscribeToLobby(p2.ID)

	p1Msgs := s1.getMessages()
	if len(p1Msgs) != 1 || p1Msgs[0].msgType != "lobby.update" {
		t.Fatalf("expected 1 lobby.update for Alice, got %+v", p1Msgs)
	}
	upd1 := p1Msgs[0].payload.(LobbyUpdatePayload)
	if upd1.Action != "presence" || upd1.OnlinePlayers != 2 {
		t.Fatalf("expected presence update with OnlinePlayers=2, got %+v", upd1)
	}

	// Re-registering an existing connection should not emit duplicate presence
	s1Replaced := &mockSender{}
	mgr.RegisterConnection(p1.ID, s1Replaced)
	if len(s2.getMessages()) != 0 {
		t.Fatalf("expected no presence broadcast on sender replacement, got %+v", s2.getMessages())
	}

	// 3. Charlie connects and starts an AI match -> counted as online (AI excluded)
	mgr.RegisterConnection(p3.ID, s3)
	if _, err := mgr.CreateAIRoom(p3.ID); err != nil {
		t.Fatalf("CreateAIRoom failed: %v", err)
	}

	if got := mgr.OnlinePlayers(); got != 3 {
		t.Fatalf("expected 3 online human players (excluding AI), got %d", got)
	}
	if snap := mgr.GetLobbySnapshot(); snap.OnlinePlayers != 3 {
		t.Fatalf("expected snapshot OnlinePlayers=3, got %d", snap.OnlinePlayers)
	}

	// 4. Bob unsubscribes and disconnects -> Alice receives presence update OnlinePlayers=2
	mgr.UnsubscribeFromLobby(p2.ID)
	mgr.UnregisterConnection(p2.ID)

	replacedMsgs := s1Replaced.getMessages()
	last := replacedMsgs[len(replacedMsgs)-1]
	if last.msgType != "lobby.update" {
		t.Fatalf("expected lobby.update on disconnect, got %s", last.msgType)
	}
	updDisconnect := last.payload.(LobbyUpdatePayload)
	if updDisconnect.Action != "presence" || updDisconnect.OnlinePlayers != 2 {
		t.Fatalf("expected presence update OnlinePlayers=2, got %+v", updDisconnect)
	}
}

func TestGetLobbySnapshot_SortsOpenBeforeOccupiedAndExcludesAI(t *testing.T) {
	start := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	mockClock := NewMockClock(start)
	reg, mgr := setupLobbyTest(t, WithClock(mockClock))

	pOccupiedHost, _ := reg.CreatePlayer("OccupiedHost")
	pOccupiedGuest, _ := reg.CreatePlayer("OccupiedGuest")
	pOpenOlder, _ := reg.CreatePlayer("OpenOlder")
	pOpenNewer, _ := reg.CreatePlayer("OpenNewer")
	pAIHost, _ := reg.CreatePlayer("AIHost")

	// Create oldest room and join it so it becomes occupied (ready-up)
	rOccupied, err := mgr.CreateRoom(pOccupiedHost.ID)
	if err != nil {
		t.Fatalf("create occupied room failed: %v", err)
	}
	if _, err := mgr.JoinRoom(pOccupiedGuest.ID, rOccupied.ID); err != nil {
		t.Fatalf("join occupied room failed: %v", err)
	}

	// Advance clock and create two open waiting rooms + an AI room
	mockClock.Advance(10 * time.Second)
	rOpenOlder, err := mgr.CreateRoom(pOpenOlder.ID)
	if err != nil {
		t.Fatalf("create open older failed: %v", err)
	}

	mockClock.Advance(10 * time.Second)
	if _, err := mgr.CreateAIRoom(pAIHost.ID); err != nil {
		t.Fatalf("create AI room failed: %v", err)
	}

	mockClock.Advance(10 * time.Second)
	rOpenNewer, err := mgr.CreateRoom(pOpenNewer.ID)
	if err != nil {
		t.Fatalf("create open newer failed: %v", err)
	}

	snap := mgr.GetLobbySnapshot()
	// TotalRooms excludes the AI room (3), matching visible snapshot Rooms (3)
	if snap.TotalRooms != 3 {
		t.Fatalf("expected TotalRooms=3 (AI excluded), got %d", snap.TotalRooms)
	}
	if mgr.TotalAIRooms() != 1 || mgr.TotalRoomsInMemory() != 4 {
		t.Fatalf("expected TotalAIRooms=1 and TotalRoomsInMemory=4, got ai=%d mem=%d", mgr.TotalAIRooms(), mgr.TotalRoomsInMemory())
	}
	if len(snap.Rooms) != 3 {
		t.Fatalf("expected 3 visible PvP rooms in snapshot, got %d", len(snap.Rooms))
	}

	// Open rooms must appear before occupied rooms, each oldest-first
	if snap.Rooms[0].ID != rOpenOlder.ID || snap.Rooms[0].Phase != PhaseWaiting || snap.Rooms[0].GuestName != "" {
		t.Errorf("expected first room to be open older %s, got %+v", rOpenOlder.ID, snap.Rooms[0])
	}
	if snap.Rooms[1].ID != rOpenNewer.ID || snap.Rooms[1].Phase != PhaseWaiting || snap.Rooms[1].GuestName != "" {
		t.Errorf("expected second room to be open newer %s, got %+v", rOpenNewer.ID, snap.Rooms[1])
	}
	if snap.Rooms[2].ID != rOccupied.ID || snap.Rooms[2].Phase != PhaseReadyUp || snap.Rooms[2].GuestName != "OccupiedGuest" {
		t.Errorf("expected third room to be occupied %s, got %+v", rOccupied.ID, snap.Rooms[2])
	}
}

func TestLobbyUpdateBroadcastsAcrossPvPPhasesUntilDeleted(t *testing.T) {
	reg, mgr := setupLobbyTest(t)

	pHost, _ := reg.CreatePlayer("Host")
	pGuest, _ := reg.CreatePlayer("Guest")
	pObs, _ := reg.CreatePlayer("Observer")

	sHost := &mockSender{}
	sGuest := &mockSender{}
	sObs := &mockSender{}
	mgr.RegisterConnection(pHost.ID, sHost)
	mgr.RegisterConnection(pGuest.ID, sGuest)
	mgr.RegisterConnection(pObs.ID, sObs)
	mgr.SubscribeToLobby(pObs.ID)

	assertLastUpsert := func(wantPhase RoomPhase, wantGuest string) {
		t.Helper()
		updates := filterMessages(sObs, "lobby.update")
		if len(updates) == 0 {
			t.Fatalf("expected lobby.update upsert for phase %s, got none", wantPhase)
		}
		last := updates[len(updates)-1].payload.(LobbyUpdatePayload)
		if last.Action != "upsert" || last.Room == nil {
			t.Fatalf("expected upsert payload for phase %s, got %+v", wantPhase, last)
		}
		if last.Room.Phase != wantPhase || last.Room.GuestName != wantGuest {
			t.Fatalf("expected phase=%s guestName=%q, got phase=%s guestName=%q", wantPhase, wantGuest, last.Room.Phase, last.Room.GuestName)
		}
		sObs.reset()
	}

	// 1. Create room -> upsert waiting
	room, err := mgr.CreateRoom(pHost.ID)
	if err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}
	assertLastUpsert(PhaseWaiting, "")

	// 2. Join room -> upsert ready-up with GuestName
	if _, err := mgr.JoinRoom(pGuest.ID, room.ID); err != nil {
		t.Fatalf("JoinRoom failed: %v", err)
	}
	assertLastUpsert(PhaseReadyUp, "Guest")

	// 3. Both ready -> upsert placement
	if err := mgr.ReadyRoom(pHost.ID); err != nil {
		t.Fatalf("host ReadyRoom failed: %v", err)
	}
	if err := mgr.ReadyRoom(pGuest.ID); err != nil {
		t.Fatalf("guest ReadyRoom failed: %v", err)
	}
	assertLastUpsert(PhasePlacement, "Guest")

	// 4. Both place fleets -> upsert battle
	fleet := validFleetForTest()
	if err := mgr.SubmitFleet(pHost.ID, fleet); err != nil {
		t.Fatalf("host SubmitFleet failed: %v", err)
	}
	if err := mgr.SubmitFleet(pGuest.ID, fleet); err != nil {
		t.Fatalf("guest SubmitFleet failed: %v", err)
	}
	assertLastUpsert(PhaseBattle, "Guest")

	// 5. Guest forfeits -> upsert finished (Host still in room)
	if err := mgr.LeaveRoom(pGuest.ID); err != nil {
		t.Fatalf("guest LeaveRoom failed: %v", err)
	}
	assertLastUpsert(PhaseFinished, "Guest")

	// 6. Host leaves finished room -> remove
	if err := mgr.LeaveRoom(pHost.ID); err != nil {
		t.Fatalf("host LeaveRoom failed: %v", err)
	}
	updates := filterMessages(sObs, "lobby.update")
	if len(updates) != 1 {
		t.Fatalf("expected 1 lobby.update remove when room deleted, got %d", len(updates))
	}
	last := updates[0].payload.(LobbyUpdatePayload)
	if last.Action != "remove" || last.RoomID != room.ID || last.TotalRooms != 0 {
		t.Fatalf("expected remove for room %s with TotalRooms=0, got %+v", room.ID, last)
	}
}

