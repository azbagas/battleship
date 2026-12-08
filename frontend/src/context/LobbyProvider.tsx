import React, { useState, useEffect, useCallback, useMemo } from 'react'
import {
  BattleShotResultPayload,
  BattleStartPayload,
  BattleTurnPayload,
  Coord,
  ErrorCode,
  ErrorPayload,
  GameOverPayload,
  HelloOKPayload,
  LobbySnapshotPayload,
  LobbyUpdatePayload,
  OpponentDisconnectedPayload,
  PlacedShip,
  PlacementConfirmedPayload,
  PlacementOpponentReadyPayload,
  RematchCancelledPayload,
  RematchOfferedPayload,
  RoomReadyStatePayload,
  RoomReturnCancelledPayload,
  RoomReturnRequestedPayload,
  RoomStatePayload,
  ShotResult,
  SunkShipInfo,
  WaitingRoomView,
} from '../types/protocol'
import { wsClient, WebSocketClient } from '../services/wsClient'
import { useSession } from './SessionContext'
import { LobbyContext, ReadyState } from './LobbyContext'
import { lobbyErrorMessage } from './lobbyErrorMessages'
import { shotLogToEvents, shotsToMap } from './roomStateMappers'

export interface LobbyProviderProps {
  children: React.ReactNode
  client?: WebSocketClient
}

function sortLobbyRooms(rooms: WaitingRoomView[]): WaitingRoomView[] {
  return [...rooms].sort((a, b) => {
    const aOpen = (a.phase ?? 'waiting') === 'waiting'
    const bOpen = (b.phase ?? 'waiting') === 'waiting'
    if (aOpen !== bOpen) {
      return aOpen ? -1 : 1
    }
    return new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime()
  })
}

export const LobbyProvider: React.FC<LobbyProviderProps> = ({
  children,
  client: propClient,
}) => {
  const session = useSession()
  const client = propClient || session.client || wsClient

  const [rooms, setRooms] = useState<WaitingRoomView[]>([])
  const [totalRooms, setTotalRooms] = useState<number>(0)
  const [maxRooms, setMaxRooms] = useState<number>(10)
  const [onlinePlayers, setOnlinePlayers] = useState<number>(0)
  const [activeRoom, setActiveRoom] = useState<RoomStatePayload | null>(null)
  const [isCreating, setIsCreating] = useState<boolean>(false)
  const [isCreatingAI, setIsCreatingAI] = useState<boolean>(false)
  const [joiningRoomId, setJoiningRoomId] = useState<string | null>(null)
  const [isCancelling, setIsCancelling] = useState<boolean>(false)
  const [lobbyError, setLobbyError] = useState<string | null>(null)

  // Ready-up states
  const [readyState, setReadyState] = useState<ReadyState | null>(null)
  const [isTogglingReady, setIsTogglingReady] = useState<boolean>(false)
  const [isLeavingRoom, setIsLeavingRoom] = useState<boolean>(false)
  const [isReturningToRoom, setIsReturningToRoom] = useState<boolean>(false)

  // Placement phase states
  const [isFleetConfirmed, setIsFleetConfirmed] = useState<boolean>(false)
  const [isOpponentConfirmed, setIsOpponentConfirmed] = useState<boolean>(false)
  const [ownFleet, setOwnFleet] = useState<PlacedShip[]>([])
  const [placementDeadline, setPlacementDeadline] = useState<string | null>(null)

  // Battle phase states
  const [turnPlayerId, setTurnPlayerId] = useState<string | null>(null)
  const [turnDeadline, setTurnDeadline] = useState<string | null>(null)
  const [targetShots, setTargetShots] = useState<Map<string, ShotResult>>(new Map())
  const [ownShots, setOwnShots] = useState<Map<string, ShotResult>>(new Map())
  const [opponentSunkShips, setOpponentSunkShips] = useState<SunkShipInfo[]>([])
  const [ownSunkShips, setOwnSunkShips] = useState<SunkShipInfo[]>([])
  const [recentEvents, setRecentEvents] = useState<BattleShotResultPayload[]>([])
  const [gameOverResult, setGameOverResult] = useState<GameOverPayload | null>(null)

  // Disconnect & recovery states
  const [opponentDisconnectDeadline, setOpponentDisconnectDeadline] = useState<string | null>(null)
  const [serverRestartNotice, setServerRestartNotice] = useState<string | null>(null)

  // Rematch states
  const [rematchStatus, setRematchStatus] = useState<
    'idle' | 'offered_by_me' | 'offered_by_opponent' | 'cancelled'
  >('idle')
  const [rematchCancelReason, setRematchCancelReason] = useState<string | null>(null)

  const resetRematchState = useCallback(() => {
    setRematchStatus('idle')
    setRematchCancelReason(null)
  }, [])

  // Post-game return-to-room states
  const [returnToRoomStatus, setReturnToRoomStatus] = useState<
    'idle' | 'requested_by_me' | 'requested_by_opponent' | 'cancelled'
  >('idle')
  const [returnToRoomCancelReason, setReturnToRoomCancelReason] = useState<string | null>(null)

  const resetReturnToRoomState = useCallback(() => {
    setReturnToRoomStatus('idle')
    setReturnToRoomCancelReason(null)
  }, [])

  const isMyTurn = Boolean(
    session.player &&
      turnPlayerId &&
      session.player.playerId === turnPlayerId &&
      !gameOverResult,
  )

  const resetBattleState = useCallback(() => {
    setTurnPlayerId(null)
    setTurnDeadline(null)
    setTargetShots(new Map())
    setOwnShots(new Map())
    setOpponentSunkShips([])
    setOwnSunkShips([])
    setRecentEvents([])
    setGameOverResult(null)
  }, [])

  const resetPlacementState = useCallback(() => {
    setIsFleetConfirmed(false)
    setIsOpponentConfirmed(false)
    setOwnFleet([])
    setPlacementDeadline(null)
  }, [])

  const hydrateFromRoomState = useCallback(
    (state: Partial<RoomStatePayload>, currentPlayerId?: string) => {
      if (state.opponentDisconnected && state.opponentGraceDeadline) {
        setOpponentDisconnectDeadline(state.opponentGraceDeadline)
      } else {
        setOpponentDisconnectDeadline(null)
      }
      if (typeof state.hostReady === 'boolean' && typeof state.guestReady === 'boolean') {
        setReadyState({
          hostReady: state.hostReady,
          guestReady: state.guestReady,
          ...(state.hostWaiting ? { hostWaiting: true } : {}),
          ...(state.guestWaiting ? { guestWaiting: true } : {}),
        })
      }
      if (state.placementDeadline) {
        setPlacementDeadline(state.placementDeadline)
      }
      if (typeof state.fleetConfirmed === 'boolean') {
        setIsFleetConfirmed(state.fleetConfirmed)
      }
      if (typeof state.opponentConfirmed === 'boolean') {
        setIsOpponentConfirmed(state.opponentConfirmed)
      }
      if (Array.isArray(state.ownFleet)) {
        setOwnFleet(state.ownFleet)
      }
      if (state.turnPlayerId) {
        setTurnPlayerId(state.turnPlayerId)
      }
      if (state.turnDeadline) {
        setTurnDeadline(state.turnDeadline)
      }
      if (state.winnerPlayerId) {
        const shotCount = Array.isArray(state.shotLog) ? state.shotLog.length : 0
        setGameOverResult((prev) => ({
          winnerPlayerId: state.winnerPlayerId!,
          reason: state.endReason || 'all_sunk',
          totalShots: shotCount > 0 ? shotCount : (prev?.totalShots ?? 0),
          durationSec:
            typeof state.durationSec === 'number' ? state.durationSec : prev?.durationSec,
        }))
      }
      if (Array.isArray(state.shotLog) && state.shotLog.length > 0) {
        setRecentEvents(shotLogToEvents(state.shotLog))
      }
      if (state.battleView) {
        if (Array.isArray(state.battleView.targetBoard?.shots)) {
          setTargetShots(shotsToMap(state.battleView.targetBoard.shots))
        }
        if (Array.isArray(state.battleView.ownBoard?.shots)) {
          setOwnShots(shotsToMap(state.battleView.ownBoard.shots))
        }
        if (Array.isArray(state.battleView.targetBoard?.sunkShips)) {
          setOpponentSunkShips(state.battleView.targetBoard.sunkShips)
        }
        if (Array.isArray(state.battleView.ownBoard?.sunkShips)) {
          setOwnSunkShips(state.battleView.ownBoard.sunkShips)
        }
      }
      if (state.phase === 'finished') {
        if (state.rematchCancelReason) {
          setRematchStatus('cancelled')
          setRematchCancelReason(state.rematchCancelReason)
        } else if (state.rematchOfferedBy) {
          setRematchStatus(
            state.rematchOfferedBy === currentPlayerId
              ? 'offered_by_me'
              : 'offered_by_opponent',
          )
        }
        if (state.returnToRoomRequestedBy) {
          setReturnToRoomStatus(
            state.returnToRoomRequestedBy === currentPlayerId
              ? 'requested_by_me'
              : 'requested_by_opponent',
          )
        }
      }
    },
    [],
  )

  // Reset lobby state if session logs out or resets
  useEffect(() => {
    if (!session.player) {
      setRooms([])
      setTotalRooms(0)
      setOnlinePlayers(0)
      setActiveRoom(null)
      setIsCreating(false)
      setJoiningRoomId(null)
      setIsCancelling(false)
      setLobbyError(null)
      setReadyState(null)
      setIsTogglingReady(false)
      setIsLeavingRoom(false)
      setIsReturningToRoom(false)
      resetPlacementState()
      resetBattleState()
      resetRematchState()
      resetReturnToRoomState()
    }
  }, [
    session.player,
    resetPlacementState,
    resetBattleState,
    resetRematchState,
    resetReturnToRoomState,
  ])

  // Wire WebSocket message listeners
  useEffect(() => {
    const unsubHelloOK = client.onHelloOK((payload: HelloOKPayload) => {
      setLobbyError(null)
      if (payload.restoredState && typeof payload.restoredState === 'object') {
        const state = payload.restoredState as Partial<RoomStatePayload>
        if (state.roomId && state.phase) {
          setActiveRoom(payload.restoredState as RoomStatePayload)
          hydrateFromRoomState(state, payload.playerId)
        }
      } else {
        // If the player previously had an active room and restoredState is null/empty,
        // the server restarted and cleared live matches.
        setActiveRoom((prev) => {
          if (prev && prev.roomId) {
            setServerRestartNotice('Your in-progress game was lost because the server restarted.')
          }
          return null
        })
        setReadyState(null)
        resetPlacementState()
        setOpponentDisconnectDeadline(null)
        resetBattleState()
      }
    })

    const unsubSnapshot = client.onMessage<LobbySnapshotPayload>('lobby.snapshot', (payload) => {
      if (!payload) return
      const rawRooms = Array.isArray(payload.rooms) ? payload.rooms : []
      setRooms(sortLobbyRooms(rawRooms))
      setTotalRooms(payload.totalRooms ?? rawRooms.length)
      if (typeof payload.maxRooms === 'number') {
        setMaxRooms(payload.maxRooms)
      }
      if (typeof payload.onlinePlayers === 'number') {
        setOnlinePlayers(payload.onlinePlayers)
      }

      // If in lobby snapshot, player is browsing the public lobby
      setActiveRoom(null)
      setReadyState(null)
      setIsCancelling(false)
      setIsLeavingRoom(false)
      setIsReturningToRoom(false)
      setIsTogglingReady(false)
      resetPlacementState()
      setOpponentDisconnectDeadline(null)
      resetBattleState()
      resetRematchState()
      resetReturnToRoomState()
    })

    const unsubUpdate = client.onMessage<LobbyUpdatePayload>('lobby.update', (payload) => {
      if (!payload) return

      if (payload.action === 'upsert' && payload.room) {
        setRooms((prev) => {
          const idx = prev.findIndex((r) => r.id === payload.room!.id)
          const next = idx >= 0 ? [...prev] : [...prev, payload.room!]
          if (idx >= 0) {
            next[idx] = payload.room!
          }
          return sortLobbyRooms(next)
        })
      } else if (payload.action === 'remove' && payload.roomId) {
        setRooms((prev) => prev.filter((r) => r.id !== payload.roomId))
      }

      if (typeof payload.totalRooms === 'number') {
        setTotalRooms(payload.totalRooms)
      }
      if (typeof payload.maxRooms === 'number') {
        setMaxRooms(payload.maxRooms)
      }
      if (typeof payload.onlinePlayers === 'number') {
        setOnlinePlayers(payload.onlinePlayers)
      }
    })

    const unsubRoomState = client.onMessage<RoomStatePayload>('room.state', (payload) => {
      if (!payload || !payload.roomId) return
      setActiveRoom(payload)
      if (
        payload.phase === 'waiting' ||
        payload.phase === 'ready-up' ||
        payload.phase === 'placement'
      ) {
        if (payload.phase === 'waiting') {
          setReadyState(null)
        }
        setIsTogglingReady(false)
        resetPlacementState()
        resetBattleState()
        resetRematchState()
        resetReturnToRoomState()
      }
      hydrateFromRoomState(payload, session.player?.playerId)
      setIsCreating(false)
      setIsCreatingAI(false)
      setJoiningRoomId(null)
      setIsLeavingRoom(false)
      setIsReturningToRoom(false)
      setLobbyError(null)
    })

    const unsubReadyState = client.onMessage<RoomReadyStatePayload>('room.readyState', (payload) => {
      if (!payload || !payload.roomId) return
      setReadyState({
        hostReady: payload.hostReady,
        guestReady: payload.guestReady,
        ...(payload.hostWaiting ? { hostWaiting: true } : {}),
        ...(payload.guestWaiting ? { guestWaiting: true } : {}),
      })
      setIsTogglingReady(false)
    })

    const unsubPlacementConfirmed = client.onMessage<PlacementConfirmedPayload>(
      'placement.confirmed',
      (payload) => {
        if (!payload) return
        setIsFleetConfirmed(true)
        if (Array.isArray(payload.ships)) {
          setOwnFleet(payload.ships)
        }
      },
    )

    const unsubOpponentReady = client.onMessage<PlacementOpponentReadyPayload>(
      'placement.opponentReady',
      () => {
        setIsOpponentConfirmed(true)
      },
    )

    const unsubBattleStart = client.onMessage<BattleStartPayload>(
      'battle.start',
      (payload) => {
        if (!payload) return
        setTurnPlayerId(payload.firstPlayerId)
      },
    )

    const unsubBattleTurn = client.onMessage<BattleTurnPayload>(
      'battle.turn',
      (payload) => {
        if (!payload) return
        setTurnPlayerId(payload.turnPlayerId)
        setTurnDeadline(payload.deadline)
      },
    )

    const unsubBattleShotResult = client.onMessage<BattleShotResultPayload>(
      'battle.shotResult',
      (payload) => {
        if (!payload) return

        const isMyShot = session.player?.playerId === payload.by
        const key = `${payload.cell.x},${payload.cell.y}`

        if (isMyShot) {
          setTargetShots((prev) => {
            const next = new Map(prev)
            next.set(key, payload.result)
            return next
          })
          if (payload.sunkShip) {
            setOpponentSunkShips((prev) => [...prev, payload.sunkShip!])
          }
        } else {
          setOwnShots((prev) => {
            const next = new Map(prev)
            next.set(key, payload.result)
            return next
          })
          if (payload.sunkShip) {
            setOwnSunkShips((prev) => [...prev, payload.sunkShip!])
          }
        }

        setRecentEvents((prev) => [payload, ...prev.slice(0, 19)])
      },
    )

    const unsubGameOver = client.onMessage<GameOverPayload>(
      'game.over',
      (payload) => {
        if (!payload) return
        setGameOverResult(payload)
        setOpponentDisconnectDeadline(null)
      },
    )

    const unsubOpponentDisconnected = client.onMessage<OpponentDisconnectedPayload>(
      'opponent.disconnected',
      (payload) => {
        if (payload?.graceDeadline) {
          setOpponentDisconnectDeadline(payload.graceDeadline)
        }
      },
    )

    const unsubOpponentReconnected = client.onMessage(
      'opponent.reconnected',
      () => {
        setOpponentDisconnectDeadline(null)
      },
    )

    const unsubRematchOffered = client.onMessage<RematchOfferedPayload>(
      'rematch.offered',
      (payload) => {
        if (!payload) return
        if (payload.by === session.player?.playerId) {
          setRematchStatus('offered_by_me')
        } else {
          setRematchStatus('offered_by_opponent')
        }
      },
    )

    const unsubRematchCancelled = client.onMessage<RematchCancelledPayload>(
      'rematch.cancelled',
      (payload) => {
        setRematchStatus('cancelled')
        setRematchCancelReason(payload?.reason || 'cancelled')
      },
    )

    const unsubRoomReturnRequested = client.onMessage<RoomReturnRequestedPayload>(
      'room.returnRequested',
      (payload) => {
        if (!payload) return
        setIsReturningToRoom(false)
        setReturnToRoomCancelReason(null)
        if (payload.by === session.player?.playerId) {
          setReturnToRoomStatus('requested_by_me')
        } else {
          setReturnToRoomStatus('requested_by_opponent')
        }
      },
    )

    const unsubRoomReturnCancelled = client.onMessage<RoomReturnCancelledPayload>(
      'room.returnCancelled',
      (payload) => {
        setIsReturningToRoom(false)
        setReturnToRoomStatus('cancelled')
        setReturnToRoomCancelReason(payload?.reason || 'left')
      },
    )

    const unsubError = client.onError((err: ErrorPayload) => {
      setIsCreating(false)
      setIsCreatingAI(false)
      setJoiningRoomId(null)
      setIsCancelling(false)
      setIsTogglingReady(false)
      setIsLeavingRoom(false)
      setIsReturningToRoom(false)
      if (
        err.code === ErrorCode.SessionAlreadyActive ||
        err.code === ErrorCode.SessionNotResumable ||
        err.code === ErrorCode.SessionIdleTimeout ||
        err.code === ErrorCode.InvalidHandshake ||
        err.code === ErrorCode.InvalidName
      ) {
        return
      }
      if (err.code === ErrorCode.OpponentNotPresent) {
        setRematchStatus('cancelled')
        setRematchCancelReason((prev) => prev || 'left')
      }
      setLobbyError(lobbyErrorMessage(err))
    })

    return () => {
      unsubHelloOK()
      unsubSnapshot()
      unsubUpdate()
      unsubRoomState()
      unsubReadyState()
      unsubPlacementConfirmed()
      unsubOpponentReady()
      unsubBattleStart()
      unsubBattleTurn()
      unsubBattleShotResult()
      unsubGameOver()
      unsubOpponentDisconnected()
      unsubOpponentReconnected()
      unsubRematchOffered()
      unsubRematchCancelled()
      unsubRoomReturnRequested()
      unsubRoomReturnCancelled()
      unsubError()
    }
  }, [
    client,
    session.player,
    hydrateFromRoomState,
    resetPlacementState,
    resetBattleState,
    resetRematchState,
    resetReturnToRoomState,
  ])

  const isRoomCapReached = totalRooms >= maxRooms

  const createRoom = useCallback(() => {
    setIsCreating(true)
    setLobbyError(null)
    client.send('lobby.create', {})
  }, [client])

  const createAIRoom = useCallback(() => {
    setIsCreatingAI(true)
    setLobbyError(null)
    client.send('lobby.createAI', {})
  }, [client])

  const joinRoom = useCallback(
    (roomId: string) => {
      setJoiningRoomId(roomId)
      setLobbyError(null)
      client.send('lobby.join', { roomId })
    },
    [client],
  )

  const cancelRoom = useCallback(() => {
    setIsCancelling(true)
    setLobbyError(null)
    client.send('lobby.cancel', {})
  }, [client])

  const clearLobbyError = useCallback(() => {
    setLobbyError(null)
  }, [])

  const toggleReady = useCallback(() => {
    if (!activeRoom || activeRoom.phase !== 'ready-up') return
    setIsTogglingReady(true)
    const amHost = activeRoom.role === 'host'
    const currentlyReady = amHost ? readyState?.hostReady : readyState?.guestReady

    if (currentlyReady) {
      client.send('room.unready', {})
    } else {
      client.send('room.ready', {})
    }
  }, [activeRoom, readyState, client])

  const clearServerRestartNotice = useCallback(() => {
    setServerRestartNotice(null)
  }, [])

  const forfeitGame = useCallback(() => {
    setIsLeavingRoom(true)
    setLobbyError(null)
    client.send('game.leave', {})
  }, [client])

  const leaveRoom = useCallback(() => {
    setIsLeavingRoom(true)
    setLobbyError(null)
    if (activeRoom && (activeRoom.phase === 'placement' || activeRoom.phase === 'battle')) {
      client.send('game.leave', {})
    } else {
      client.send('room.leave', {})
    }
  }, [activeRoom, client])

  const returnToRoom = useCallback(() => {
    setIsReturningToRoom(true)
    setLobbyError(null)
    client.send('room.return', {})
  }, [client])

  const submitFleet = useCallback(
    (ships: PlacedShip[]) => {
      if (!activeRoom || activeRoom.phase !== 'placement') return
      client.send('placement.submit', { ships })
    },
    [activeRoom, client],
  )

  const syncDraftFleet = useCallback(
    (ships: PlacedShip[]) => {
      if (!activeRoom || activeRoom.phase !== 'placement' || isFleetConfirmed) return
      client.send('placement.submit', { ships, draft: true })
    },
    [activeRoom, isFleetConfirmed, client],
  )

  const fireShot = useCallback(
    (cell: Coord) => {
      if (!isMyTurn || gameOverResult) return
      const key = `${cell.x},${cell.y}`
      if (targetShots.has(key)) return
      client.send('battle.fire', { cell })
    },
    [isMyTurn, gameOverResult, targetShots, client],
  )

  const acceptRematch = useCallback(() => {
    client.send('rematch.accept', {})
  }, [client])

  const declineRematch = useCallback(() => {
    client.send('rematch.decline', {})
    setRematchStatus('cancelled')
    setRematchCancelReason('declined')
  }, [client])

  const value = useMemo(
    () => ({
      rooms,
      totalRooms,
      maxRooms,
      onlinePlayers,
      activeRoom,
      isCreating,
      isCreatingAI,
      joiningRoomId,
      isCancelling,
      lobbyError,
      isRoomCapReached,
      createRoom,
      createAIRoom,
      joinRoom,
      cancelRoom,
      clearLobbyError,
      readyState,
      isTogglingReady,
      isLeavingRoom,
      isReturningToRoom,
      toggleReady,
      leaveRoom,
      returnToRoom,
      isFleetConfirmed,
      isOpponentConfirmed,
      ownFleet,
      placementDeadline,
      submitFleet,
      syncDraftFleet,
      turnPlayerId,
      turnDeadline,
      isMyTurn,
      targetShots,
      ownShots,
      opponentSunkShips,
      ownSunkShips,
      recentEvents,
      gameOverResult,
      fireShot,
      opponentDisconnectDeadline,
      serverRestartNotice,
      clearServerRestartNotice,
      forfeitGame,
      rematchStatus,
      rematchCancelReason,
      acceptRematch,
      declineRematch,
      returnToRoomStatus,
      returnToRoomCancelReason,
    }),
    [
      rooms,
      totalRooms,
      maxRooms,
      onlinePlayers,
      activeRoom,
      isCreating,
      isCreatingAI,
      joiningRoomId,
      isCancelling,
      lobbyError,
      isRoomCapReached,
      createRoom,
      createAIRoom,
      joinRoom,
      cancelRoom,
      clearLobbyError,
      readyState,
      isTogglingReady,
      isLeavingRoom,
      isReturningToRoom,
      toggleReady,
      leaveRoom,
      returnToRoom,
      isFleetConfirmed,
      isOpponentConfirmed,
      ownFleet,
      placementDeadline,
      submitFleet,
      syncDraftFleet,
      turnPlayerId,
      turnDeadline,
      isMyTurn,
      targetShots,
      ownShots,
      opponentSunkShips,
      ownSunkShips,
      recentEvents,
      gameOverResult,
      fireShot,
      opponentDisconnectDeadline,
      serverRestartNotice,
      clearServerRestartNotice,
      forfeitGame,
      rematchStatus,
      rematchCancelReason,
      acceptRematch,
      declineRematch,
      returnToRoomStatus,
      returnToRoomCancelReason,
    ],
  )

  return <LobbyContext.Provider value={value}>{children}</LobbyContext.Provider>
}
