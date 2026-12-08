import { createContext, useContext } from 'react'
import {
  BattleShotResultPayload,
  Coord,
  GameOverPayload,
  PlacedShip,
  RoomStatePayload,
  ShotResult,
  SunkShipInfo,
  WaitingRoomView,
} from '../types/protocol'

export interface ReadyState {
  hostReady: boolean
  guestReady: boolean
  hostWaiting?: boolean
  guestWaiting?: boolean
}

export interface LobbyContextValue {
  rooms: WaitingRoomView[]
  totalRooms: number
  maxRooms: number
  onlinePlayers: number
  activeRoom: RoomStatePayload | null
  isCreating: boolean
  isCreatingAI: boolean
  joiningRoomId: string | null
  isCancelling: boolean
  lobbyError: string | null
  isRoomCapReached: boolean
  createRoom: () => void
  createAIRoom: () => void
  joinRoom: (roomId: string) => void
  cancelRoom: () => void
  clearLobbyError: () => void

  // Ready-up controls
  readyState: ReadyState | null
  isTogglingReady: boolean
  isLeavingRoom: boolean
  isReturningToRoom: boolean
  toggleReady: () => void
  leaveRoom: () => void
  returnToRoom: () => void

  // Placement phase controls
  isFleetConfirmed: boolean
  isOpponentConfirmed: boolean
  ownFleet: PlacedShip[]
  placementDeadline: string | null
  submitFleet: (ships: PlacedShip[]) => void
  syncDraftFleet?: (ships: PlacedShip[]) => void

  // Battle phase controls & state
  turnPlayerId: string | null
  turnDeadline: string | null
  isMyTurn: boolean
  targetShots: Map<string, ShotResult>
  ownShots: Map<string, ShotResult>
  opponentSunkShips: SunkShipInfo[]
  ownSunkShips: SunkShipInfo[]
  recentEvents: BattleShotResultPayload[]
  gameOverResult: GameOverPayload | null
  fireShot: (cell: Coord) => void

  // Disconnect, Reconnect & Forfeit controls
  opponentDisconnectDeadline: string | null
  serverRestartNotice: string | null
  clearServerRestartNotice: () => void
  forfeitGame: () => void

  // Rematch controls & state
  rematchStatus: 'idle' | 'offered_by_me' | 'offered_by_opponent' | 'cancelled'
  rematchCancelReason: string | null
  acceptRematch: () => void
  declineRematch: () => void

  // Post-game return-to-room state
  returnToRoomStatus: 'idle' | 'requested_by_me' | 'requested_by_opponent' | 'cancelled'
  returnToRoomCancelReason: string | null
}

export const LobbyContext = createContext<LobbyContextValue | undefined>(undefined)

export function useLobby(): LobbyContextValue {
  const context = useContext(LobbyContext)
  if (!context) {
    throw new Error('useLobby must be used within a LobbyProvider')
  }
  return context
}

