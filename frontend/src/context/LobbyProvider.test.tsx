import { describe, it, expect, vi, beforeEach } from 'vitest'
import { renderHook, act } from '@testing-library/react'
import React from 'react'
import { LobbyProvider } from './LobbyProvider'
import { useLobby } from './LobbyContext'
import { SessionContext, SessionContextValue } from './SessionContext'
import { WebSocketClient } from '../services/wsClient'
import {
  ErrorCode,
  LobbySnapshotPayload,
  LobbyUpdatePayload,
  RoomStatePayload,
  WaitingRoomView,
} from '../types/protocol'

describe('LobbyProvider', () => {
  let mockClient: WebSocketClient
  let messageHandlers: Map<string, (payload: unknown) => void>
  let errorHandlers: ((err: unknown) => void)[]
  let helloOKHandlers: ((payload: unknown) => void)[]

  const mockSession: SessionContextValue = {
    connectionStatus: 'connected',
    player: {
      playerId: 'p1',
      sessionToken: 'tok1',
      displayName: 'Admiral Nimitz',
      restoredState: null,
    },
    savedDisplayName: 'Admiral Nimitz',
    errorMessage: null,
    isSessionConflict: false,
    isRestored: false,
    login: vi.fn(),
    logout: vi.fn(),
    retry: vi.fn(),
    clearConflictAndReset: vi.fn(),
    client: {} as WebSocketClient,
  }

  beforeEach(() => {
    messageHandlers = new Map()
    errorHandlers = []
    helloOKHandlers = []

    mockClient = {
      send: vi.fn().mockReturnValue(true),
      onMessage: vi.fn((type: string, handler: (payload: unknown) => void) => {
        messageHandlers.set(type, handler)
        return () => messageHandlers.delete(type)
      }),
      onError: vi.fn((handler: (err: unknown) => void) => {
        errorHandlers.push(handler)
        return () => {
          errorHandlers = errorHandlers.filter((h) => h !== handler)
        }
      }),
      onHelloOK: vi.fn((handler: (payload: unknown) => void) => {
        helloOKHandlers.push(handler)
        return () => {
          helloOKHandlers = helloOKHandlers.filter((h) => h !== handler)
        }
      }),
    } as unknown as WebSocketClient

    mockSession.client = mockClient
  })

  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <SessionContext.Provider value={mockSession}>
      <LobbyProvider client={mockClient}>{children}</LobbyProvider>
    </SessionContext.Provider>
  )

  it('initializes with empty rooms and default limits', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    expect(result.current.rooms).toEqual([])
    expect(result.current.totalRooms).toBe(0)
    expect(result.current.maxRooms).toBe(10)
    expect(result.current.onlinePlayers).toBe(0)
    expect(result.current.isRoomCapReached).toBe(false)
    expect(result.current.activeRoom).toBeNull()
  })

  it('processes lobby.snapshot and sorts rooms oldest first', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const snapshotHandler = messageHandlers.get('lobby.snapshot')
    expect(snapshotHandler).toBeDefined()

    const roomNewer: WaitingRoomView = {
      id: 'r_2',
      hostName: 'Captain Kirk',
      createdAt: '2026-11-09T10:05:00Z',
    }
    const roomOlder: WaitingRoomView = {
      id: 'r_1',
      hostName: 'Admiral Nimitz',
      createdAt: '2026-11-09T10:00:00Z',
    }

    const snapshot: LobbySnapshotPayload = {
      rooms: [roomNewer, roomOlder],
      totalRooms: 5,
      maxRooms: 10,
      onlinePlayers: 4,
    }

    act(() => {
      snapshotHandler!(snapshot)
    })

    expect(result.current.rooms).toEqual([roomOlder, roomNewer])
    expect(result.current.totalRooms).toBe(5)
    expect(result.current.maxRooms).toBe(10)
    expect(result.current.onlinePlayers).toBe(4)
    expect(result.current.isRoomCapReached).toBe(false)
  })

  it('updates live with lobby.update upsert, remove, and presence', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const updateHandler = messageHandlers.get('lobby.update')
    expect(updateHandler).toBeDefined()

    const newRoom: WaitingRoomView = {
      id: 'r_3',
      hostName: 'Spock',
      createdAt: '2026-11-09T10:10:00Z',
    }

    // Upsert
    act(() => {
      updateHandler!({
        action: 'upsert',
        room: newRoom,
        totalRooms: 1,
        maxRooms: 10,
        onlinePlayers: 3,
      } as LobbyUpdatePayload)
    })

    expect(result.current.rooms).toEqual([newRoom])
    expect(result.current.totalRooms).toBe(1)
    expect(result.current.onlinePlayers).toBe(3)

    // Presence-only update
    act(() => {
      updateHandler!({
        action: 'presence',
        totalRooms: 1,
        maxRooms: 10,
        onlinePlayers: 5,
      } as LobbyUpdatePayload)
    })

    expect(result.current.rooms).toEqual([newRoom])
    expect(result.current.totalRooms).toBe(1)
    expect(result.current.onlinePlayers).toBe(5)

    // Remove
    act(() => {
      updateHandler!({
        action: 'remove',
        roomId: 'r_3',
        totalRooms: 0,
        maxRooms: 10,
        onlinePlayers: 2,
      } as LobbyUpdatePayload)
    })

    expect(result.current.rooms).toEqual([])
    expect(result.current.totalRooms).toBe(0)
    expect(result.current.onlinePlayers).toBe(2)
  })

  it('sorts open waiting rooms above occupied rooms and updates phase in place on upsert', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const snapshotHandler = messageHandlers.get('lobby.snapshot')
    const updateHandler = messageHandlers.get('lobby.update')

    const occupiedOld: WaitingRoomView = {
      id: 'r_occ',
      hostName: 'Alice',
      guestName: 'Bob',
      phase: 'battle',
      createdAt: '2026-11-09T10:00:00Z',
    }
    const openNewer: WaitingRoomView = {
      id: 'r_open',
      hostName: 'Carol',
      phase: 'waiting',
      createdAt: '2026-11-09T10:05:00Z',
    }

    act(() => {
      snapshotHandler!({
        rooms: [occupiedOld, openNewer],
        totalRooms: 2,
        maxRooms: 10,
      } as LobbySnapshotPayload)
    })

    // Open room appears first even though occupied room was created earlier
    expect(result.current.rooms.map((r) => r.id)).toEqual(['r_open', 'r_occ'])

    // When r_open is joined (upsert with phase ready-up), it stays visible and sorts by createdAt among occupied
    const openNowReadyUp: WaitingRoomView = {
      id: 'r_open',
      hostName: 'Carol',
      guestName: 'Dave',
      phase: 'ready-up',
      createdAt: '2026-11-09T10:05:00Z',
    }
    act(() => {
      updateHandler!({
        action: 'upsert',
        room: openNowReadyUp,
        totalRooms: 2,
        maxRooms: 10,
      } as LobbyUpdatePayload)
    })

    expect(result.current.rooms).toEqual([occupiedOld, openNowReadyUp])
  })

  it('indicates when room cap is reached', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    const snapshotHandler = messageHandlers.get('lobby.snapshot')

    act(() => {
      snapshotHandler!({
        rooms: [],
        totalRooms: 10,
        maxRooms: 10,
      })
    })

    expect(result.current.isRoomCapReached).toBe(true)
  })

  it('sends lobby.create, lobby.join, and lobby.cancel messages', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    act(() => {
      result.current.createRoom()
    })
    expect(mockClient.send).toHaveBeenCalledWith('lobby.create', {})

    act(() => {
      result.current.joinRoom('r_target')
    })
    expect(mockClient.send).toHaveBeenCalledWith('lobby.join', { roomId: 'r_target' })

    act(() => {
      result.current.cancelRoom()
    })
    expect(mockClient.send).toHaveBeenCalledWith('lobby.cancel', {})
  })

  it('updates activeRoom when room.state is received', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    const roomStateHandler = messageHandlers.get('room.state')

    const roomState: RoomStatePayload = {
      roomId: 'r_100',
      phase: 'waiting',
      role: 'host',
      host: { id: 'p1', name: 'Admiral Nimitz' },
      createdAt: '2026-11-09T10:00:00Z',
    }

    act(() => {
      roomStateHandler!(roomState)
    })

    expect(result.current.activeRoom).toEqual(roomState)
  })

  it('formats human-readable error on ROOM_NOT_AVAILABLE', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    act(() => {
      for (const handler of errorHandlers) {
        handler({
          code: ErrorCode.RoomNotAvailable,
          message: 'game is no longer available',
        })
      }
    })

    expect(result.current.lobbyError).toBe(
      'Game is no longer available. Another commander joined or the room was cancelled.',
    )

    act(() => {
      result.current.clearLobbyError()
    })
    expect(result.current.lobbyError).toBeNull()
  })

  it('ignores session-handshake errors and clears lobbyError on hello.ok', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    act(() => {
      for (const handler of errorHandlers) {
        handler({
          code: ErrorCode.SessionAlreadyActive,
          message: 'Session is already active in another connection',
        })
      }
    })

    expect(result.current.lobbyError).toBeNull()

    act(() => {
      for (const handler of errorHandlers) {
        handler({
          code: ErrorCode.RoomNotAvailable,
          message: 'game is no longer available',
        })
      }
    })
    expect(result.current.lobbyError).not.toBeNull()

    act(() => {
      for (const handler of helloOKHandlers) {
        handler({
          playerId: 'p1',
          sessionToken: 'tok-fresh',
          displayName: 'Admiral Nimitz',
          restoredState: null,
        })
      }
    })

    expect(result.current.lobbyError).toBeNull()
  })

  it('updates readyState on room.readyState message and handles toggleReady', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    const roomStateHandler = messageHandlers.get('room.state')
    const readyStateHandler = messageHandlers.get('room.readyState')

    // Transition into ready-up room
    act(() => {
      roomStateHandler!({
        roomId: 'r_ready1',
        phase: 'ready-up',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        createdAt: '2026-11-09T10:00:00Z',
      })
    })

    expect(result.current.readyState).toBeNull()

    // Host clicks toggleReady -> should send room.ready
    act(() => {
      result.current.toggleReady()
    })
    expect(mockClient.send).toHaveBeenCalledWith('room.ready', {})

    // Server broadcasts room.readyState with hostReady: true
    act(() => {
      readyStateHandler!({
        roomId: 'r_ready1',
        hostReady: true,
        guestReady: false,
      })
    })

    expect(result.current.readyState).toEqual({ hostReady: true, guestReady: false })

    // Host clicks toggleReady again -> should send room.unready
    act(() => {
      result.current.toggleReady()
    })
    expect(mockClient.send).toHaveBeenCalledWith('room.unready', {})
  })

  it('sends room.leave when leaveRoom is invoked', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    act(() => {
      result.current.leaveRoom()
    })

    expect(mockClient.send).toHaveBeenCalledWith('room.leave', {})
  })

  it('resets activeRoom and readyState when receiving lobby.snapshot', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    const roomStateHandler = messageHandlers.get('room.state')
    const snapshotHandler = messageHandlers.get('lobby.snapshot')

    act(() => {
      roomStateHandler!({
        roomId: 'r_ready2',
        phase: 'ready-up',
        role: 'guest',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Captain Picard' },
        createdAt: '2026-11-09T10:00:00Z',
      })
    })
    expect(result.current.activeRoom).not.toBeNull()

    act(() => {
      snapshotHandler!({
        rooms: [],
        totalRooms: 0,
        maxRooms: 10,
      })
    })

    expect(result.current.activeRoom).toBeNull()
    expect(result.current.readyState).toBeNull()
  })

  it('resets activeRoom and isCancelling when lobby.snapshot arrives with null rooms', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    const roomStateHandler = messageHandlers.get('room.state')
    const snapshotHandler = messageHandlers.get('lobby.snapshot')

    act(() => {
      roomStateHandler!({
        roomId: 'r_waiting1',
        phase: 'waiting',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        createdAt: '2026-11-09T10:00:00Z',
      })
    })

    act(() => {
      result.current.cancelRoom()
    })
    expect(result.current.isCancelling).toBe(true)

    // Backend sends rooms: null when empty
    act(() => {
      snapshotHandler!({
        rooms: null as unknown as WaitingRoomView[],
        totalRooms: 0,
        maxRooms: 10,
      })
    })

    expect(result.current.activeRoom).toBeNull()
    expect(result.current.isCancelling).toBe(false)
    expect(result.current.rooms).toEqual([])
  })

  it('handles placement phase orchestration messages and submitFleet', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })
    const roomStateHandler = messageHandlers.get('room.state')
    const placementConfirmedHandler = messageHandlers.get('placement.confirmed')
    const opponentReadyHandler = messageHandlers.get('placement.opponentReady')

    // Room enters placement
    act(() => {
      roomStateHandler!({
        roomId: 'r_place1',
        phase: 'placement',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        opponentName: 'Commander Spock',
        placementDeadline: '2026-11-10T12:01:00Z',
        fleetConfirmed: false,
        opponentConfirmed: false,
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.activeRoom?.phase).toBe('placement')
    expect(result.current.placementDeadline).toBe('2026-11-10T12:01:00Z')
    expect(result.current.isFleetConfirmed).toBe(false)
    expect(result.current.isOpponentConfirmed).toBe(false)

    // Player submits fleet
    const testShips = [
      { type: 'destroyer' as const, origin: { x: 0, y: 0 }, orientation: 'horizontal' as const },
    ]
    act(() => {
      result.current.submitFleet(testShips)
    })
    expect(mockClient.send).toHaveBeenCalledWith('placement.submit', { ships: testShips })

    // Server sends placement.confirmed
    act(() => {
      placementConfirmedHandler!({
        confirmed: true,
        ships: testShips,
      })
    })
    expect(result.current.isFleetConfirmed).toBe(true)
    expect(result.current.ownFleet).toEqual(testShips)

    // Server sends placement.opponentReady
    act(() => {
      opponentReadyHandler!({
        roomId: 'r_place1',
      })
    })
    expect(result.current.isOpponentConfirmed).toBe(true)
  })

  it('handles opponent.disconnected and opponent.reconnected events', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const roomStateHandler = messageHandlers.get('room.state')
    const oppDisconnectHandler = messageHandlers.get('opponent.disconnected')
    const oppReconnectHandler = messageHandlers.get('opponent.reconnected')

    expect(oppDisconnectHandler).toBeDefined()
    expect(oppReconnectHandler).toBeDefined()

    // Enter battle room
    act(() => {
      roomStateHandler!({
        roomId: 'r_battle1',
        phase: 'battle',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        opponentName: 'Commander Spock',
        turnPlayerId: 'p1',
        turnDeadline: '2026-11-10T12:00:30Z',
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.opponentDisconnectDeadline).toBeNull()

    // Opponent disconnects
    const graceDeadline = '2026-11-10T12:01:00Z'
    act(() => {
      oppDisconnectHandler!({
        roomId: 'r_battle1',
        playerId: 'p2',
        graceDeadline,
      })
    })

    expect(result.current.opponentDisconnectDeadline).toBe(graceDeadline)

    // Opponent reconnects
    act(() => {
      oppReconnectHandler!({
        roomId: 'r_battle1',
        playerId: 'p2',
      })
    })

    expect(result.current.opponentDisconnectDeadline).toBeNull()
  })

  it('forfeitGame sends game.leave message and resets leaving state on error', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    act(() => {
      result.current.forfeitGame()
    })

    expect(mockClient.send).toHaveBeenCalledWith('game.leave', {})
    expect(result.current.isLeavingRoom).toBe(true)

    // On error, isLeavingRoom should reset
    act(() => {
      errorHandlers.forEach((h) =>
        h({
          code: ErrorCode.InvalidState,
          message: 'Cannot forfeit',
        }),
      )
    })

    expect(result.current.isLeavingRoom).toBe(false)
  })

  it('sets serverRestartNotice when reconnecting and server returns restoredState: null after active game', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const roomStateHandler = messageHandlers.get('room.state')

    // Player was in an active room
    act(() => {
      roomStateHandler!({
        roomId: 'r_active1',
        phase: 'battle',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        opponentName: 'Commander Spock',
        turnPlayerId: 'p1',
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.activeRoom).not.toBeNull()

    // Server restarted: hello.ok arrives with restoredState: null
    act(() => {
      helloOKHandlers.forEach((h) =>
        h({
          playerId: 'p1',
          displayName: 'Admiral Nimitz',
          sessionToken: 'tok1',
          restoredState: null,
        }),
      )
    })

    expect(result.current.activeRoom).toBeNull()
    expect(result.current.serverRestartNotice).toContain(
      'Your in-progress game was lost because the server restarted.',
    )

    // User dismisses notification
    act(() => {
      result.current.clearServerRestartNotice()
    })

    expect(result.current.serverRestartNotice).toBeNull()
  })

  it('sends draft placement sync and preserves totalShots and recentEvents on room.state', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const roomStateHandler = messageHandlers.get('room.state')
    const gameOverHandler = messageHandlers.get('game.over')

    act(() => {
      roomStateHandler!({
        roomId: 'r_draft1',
        phase: 'placement',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    const draftShips = [
      { type: 'carrier' as const, origin: { x: 0, y: 0 }, orientation: 'horizontal' as const },
    ]
    act(() => {
      result.current.syncDraftFleet?.(draftShips)
    })
    expect(mockClient.send).toHaveBeenCalledWith('placement.submit', {
      ships: draftShips,
      draft: true,
    })

    // Simulate game.over followed by room.state with shotLog
    act(() => {
      gameOverHandler!({
        winnerPlayerId: 'p1',
        reason: 'all_sunk',
        totalShots: 25,
        durationSec: 142,
      })
      roomStateHandler!({
        roomId: 'r_draft1',
        phase: 'finished',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        winnerPlayerId: 'p1',
        endReason: 'all_sunk',
        durationSec: 142,
        shotLog: [
          {
            shooterId: 'p1',
            cell: { x: 0, y: 0 },
            result: 'hit',
          },
          {
            shooterId: 'p2',
            cell: { x: 1, y: 1 },
            result: 'miss',
          },
        ],
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.gameOverResult?.totalShots).toBe(2)
    expect(result.current.gameOverResult?.durationSec).toBe(142)
    expect(result.current.recentEvents).toHaveLength(2)
    expect(result.current.recentEvents[0].cell).toEqual({ x: 1, y: 1 })
  })

  it('transitions rematchStatus to cancelled on OpponentNotPresent error and hydrates rematchCancelReason on reconnect', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const roomStateHandler = messageHandlers.get('room.state')

    act(() => {
      roomStateHandler!({
        roomId: 'r_fin1',
        phase: 'finished',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        winnerPlayerId: 'p1',
        endReason: 'all_sunk',
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.rematchStatus).toBe('idle')

    act(() => {
      errorHandlers.forEach((h) =>
        h({ code: ErrorCode.OpponentNotPresent, message: 'opponent is not in the room or disconnected' }),
      )
    })

    expect(result.current.rematchStatus).toBe('cancelled')
    expect(result.current.rematchCancelReason).toBe('left')
    expect(result.current.lobbyError).toBe(
      'Opponent has already left the room. Rematch is unavailable.',
    )

    // Hydrate from restoredState after page reload
    act(() => {
      helloOKHandlers.forEach((h) =>
        h({
          playerId: 'p1',
          sessionToken: 'tok1',
          displayName: 'Admiral Nimitz',
          restoredState: {
            roomId: 'r_fin1',
            phase: 'finished',
            role: 'host',
            host: { id: 'p1', name: 'Admiral Nimitz' },
            guest: { id: 'p2', name: 'Commander Spock' },
            winnerPlayerId: 'p1',
            endReason: 'all_sunk',
            rematchCancelReason: 'disconnected',
            createdAt: '2026-11-10T12:00:00Z',
          },
        }),
      )
    })

    expect(result.current.rematchStatus).toBe('cancelled')
    expect(result.current.rematchCancelReason).toBe('disconnected')
  })

  it('sends lobby.createAI and resets isCreatingAI on room.state or error', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    expect(result.current.isCreatingAI).toBe(false)

    act(() => {
      result.current.createAIRoom()
    })

    expect(result.current.isCreatingAI).toBe(true)
    expect(mockClient.send).toHaveBeenCalledWith('lobby.createAI', {})

    const roomStateHandler = messageHandlers.get('room.state')!
    act(() => {
      roomStateHandler({
        roomId: 'r_ai_1',
        isAi: true,
        phase: 'placement',
        role: 'host',
        opponentName: 'AI Opponent',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'ai_opponent', name: 'AI Opponent' },
        opponentConfirmed: true,
        createdAt: '2026-11-19T12:00:00Z',
      })
    })

    expect(result.current.isCreatingAI).toBe(false)
    expect(result.current.activeRoom?.isAi).toBe(true)
    expect(result.current.isOpponentConfirmed).toBe(true)

    act(() => {
      result.current.createAIRoom()
    })
    expect(result.current.isCreatingAI).toBe(true)

    act(() => {
      errorHandlers.forEach((h) =>
        h({ code: ErrorCode.RoomCapReached, message: 'maximum room capacity reached' }),
      )
    })
    expect(result.current.isCreatingAI).toBe(false)
  })

  it('sends room.return and clears post-game state when returning to ready-up or waiting', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const roomStateHandler = messageHandlers.get('room.state')!
    const gameOverHandler = messageHandlers.get('game.over')!
    const shotHandler = messageHandlers.get('battle.shotResult')!
    const readyStateHandler = messageHandlers.get('room.readyState')!

    act(() => {
      roomStateHandler({
        roomId: 'r_ret1',
        phase: 'finished',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        winnerPlayerId: 'p1',
        endReason: 'all_sunk',
        createdAt: '2026-11-10T12:00:00Z',
      })
      gameOverHandler({
        winnerPlayerId: 'p1',
        reason: 'all_sunk',
        totalShots: 17,
      })
      shotHandler({
        by: 'p1',
        cell: { x: 0, y: 0 },
        result: 'sunk',
        sunkShip: { type: 'destroyer', cells: [{ x: 0, y: 0 }, { x: 1, y: 0 }] },
      })
    })

    expect(result.current.gameOverResult).not.toBeNull()
    expect(result.current.opponentSunkShips).toHaveLength(1)
    expect(result.current.recentEvents).toHaveLength(1)

    act(() => {
      result.current.returnToRoom()
    })

    expect(mockClient.send).toHaveBeenCalledWith('room.return', {})
    expect(result.current.isReturningToRoom).toBe(true)

    // Returning to ready-up clears battle/gameOver/rematch state
    act(() => {
      readyStateHandler({ roomId: 'r_ret1', hostReady: false, guestReady: false })
      roomStateHandler({
        roomId: 'r_ret1',
        phase: 'ready-up',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        hostReady: false,
        guestReady: false,
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.isReturningToRoom).toBe(false)
    expect(result.current.activeRoom?.phase).toBe('ready-up')
    expect(result.current.gameOverResult).toBeNull()
    expect(result.current.opponentSunkShips).toEqual([])
    expect(result.current.recentEvents).toEqual([])
    expect(result.current.readyState).toEqual({ hostReady: false, guestReady: false })

    // Returning to waiting also clears readyState
    act(() => {
      roomStateHandler({
        roomId: 'r_ret1',
        phase: 'waiting',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        createdAt: '2026-11-10T12:05:00Z',
      })
    })

    expect(result.current.activeRoom?.phase).toBe('waiting')
    expect(result.current.readyState).toBeNull()
  })

  it('tracks room.returnRequested, room.returnCancelled, and hydrates hostWaiting/guestWaiting on room.readyState', () => {
    const { result } = renderHook(() => useLobby(), { wrapper })

    const roomStateHandler = messageHandlers.get('room.state')!
    const readyStateHandler = messageHandlers.get('room.readyState')!
    const returnRequestedHandler = messageHandlers.get('room.returnRequested')!
    const returnCancelledHandler = messageHandlers.get('room.returnCancelled')!

    act(() => {
      roomStateHandler({
        roomId: 'r_ret2',
        phase: 'finished',
        role: 'host',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        winnerPlayerId: 'p1',
        endReason: 'all_sunk',
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    act(() => {
      returnRequestedHandler({ by: 'p2' })
    })
    expect(result.current.returnToRoomStatus).toBe('requested_by_opponent')

    act(() => {
      returnCancelledHandler({ reason: 'left' })
    })
    expect(result.current.returnToRoomStatus).toBe('cancelled')
    expect(result.current.returnToRoomCancelReason).toBe('left')

    act(() => {
      readyStateHandler({
        roomId: 'r_ret2',
        hostReady: false,
        guestReady: false,
        hostWaiting: true,
      })
      roomStateHandler({
        roomId: 'r_ret2',
        phase: 'ready-up',
        role: 'guest',
        host: { id: 'p1', name: 'Admiral Nimitz' },
        guest: { id: 'p2', name: 'Commander Spock' },
        hostReady: false,
        guestReady: false,
        hostWaiting: true,
        createdAt: '2026-11-10T12:00:00Z',
      })
    })

    expect(result.current.readyState).toEqual({
      hostReady: false,
      guestReady: false,
      hostWaiting: true,
    })
  })
})

