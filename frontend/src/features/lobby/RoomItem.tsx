import React from 'react'
import { useElapsedTime } from '../../hooks/useElapsedTime'
import { RoomPhase, WaitingRoomView } from '../../types/protocol'

export interface RoomItemProps {
  room: WaitingRoomView
  onJoin: (roomId: string) => void
  isJoining: boolean
  isAnyJoining: boolean
}

const PHASE_BADGE: Record<RoomPhase, { label: string; className: string; dot?: boolean }> = {
  waiting: {
    label: 'OPEN',
    className: 'bg-emerald-950/60 border-emerald-700/50 text-emerald-300',
    dot: true,
  },
  'ready-up': {
    label: 'READY UP',
    className: 'bg-amber-950/60 border-amber-700/50 text-amber-300',
  },
  placement: {
    label: 'IN GAME',
    className: 'bg-indigo-950/60 border-indigo-700/50 text-indigo-300',
  },
  battle: {
    label: 'IN GAME',
    className: 'bg-indigo-950/60 border-indigo-700/50 text-indigo-300',
  },
  finished: {
    label: 'FINISHED',
    className: 'bg-slate-800/80 border-slate-700/70 text-slate-300',
  },
}

/** Single PvP room row in the public lobby list (interactive when open, disabled when occupied). */
export const RoomItem: React.FC<RoomItemProps> = ({
  room,
  onJoin,
  isJoining,
  isAnyJoining,
}) => {
  const phase: RoomPhase = room.phase ?? 'waiting'
  const isOpen = phase === 'waiting'
  const badge = PHASE_BADGE[phase] ?? PHASE_BADGE.waiting
  const { formatted: waitDuration } = useElapsedTime(room.createdAt)

  const displayLabel = isOpen
    ? room.hostName
    : `${room.hostName} vs ${room.guestName || 'Opponent'}`

  return (
    <div
      data-testid={`room-item-${room.id}`}
      aria-disabled={!isOpen || undefined}
      className={`p-4 rounded-xl border transition flex items-center justify-between gap-4 ${
        isOpen
          ? 'bg-slate-950/70 border-slate-800/90 hover:border-slate-700'
          : 'bg-slate-950/40 border-slate-800/60 opacity-75'
      }`}
    >
      <div className="flex items-center gap-3.5 min-w-0">
        <div
          className={`w-10 h-10 rounded-lg border flex items-center justify-center shrink-0 ${
            isOpen
              ? 'bg-cyan-500/10 border-cyan-500/20 text-cyan-400'
              : 'bg-slate-800/70 border-slate-700/50 text-slate-400'
          }`}
        >
          {/* Ship / Commander Icon */}
          <svg
            className="w-5 h-5"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
          >
            <path d="M2 21c.6.5 1.2 1 2.5 1 2.5 0 2.5-2 5-2 1.3 0 1.9.5 2.5 1 .6.5 1.2 1 2.5 1 2.5 0 2.5-2 5-2 1.3 0 1.9.5 2.5 1" />
            <path d="M19.38 20A11.6 11.6 0 0 0 21 14l-9-4-9 4c0 2.9.94 5.34 2.81 7.07" />
            <path d="M12 10V4" />
            <path d="M8 8h8" />
          </svg>
        </div>
        <div className="min-w-0">
          <div className="flex items-center gap-2 min-w-0">
            <span
              className={`font-bold text-sm truncate ${isOpen ? 'text-white' : 'text-slate-300'}`}
              title={displayLabel}
            >
              {displayLabel}
            </span>
            <span
              data-testid={`room-badge-${room.id}`}
              className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-mono border shrink-0 ${badge.className}`}
            >
              {badge.dot && (
                <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
              )}
              {badge.label}
            </span>
          </div>
          <div className="flex items-center gap-2 mt-0.5 text-xs text-slate-400">
            {isOpen ? (
              <>
                <span>Wait time:</span>
                <span
                  data-testid={`wait-duration-${room.id}`}
                  className="font-mono text-cyan-400 font-medium"
                >
                  {waitDuration}
                </span>
              </>
            ) : (
              <span>2/2 players</span>
            )}
          </div>
        </div>
      </div>

      {isOpen ? (
        <button
          type="button"
          onClick={() => onJoin(room.id)}
          disabled={isAnyJoining}
          className="px-4 py-2 rounded-xl bg-cyan-600 hover:bg-cyan-500 active:bg-cyan-700 disabled:opacity-50 text-white font-medium text-xs tracking-wide transition shadow-md shadow-cyan-950/40 cursor-pointer shrink-0 flex items-center gap-1.5"
        >
          {isJoining ? (
            <>
              <svg
                className="animate-spin -ml-0.5 mr-1 h-3.5 w-3.5 text-white"
                xmlns="http://www.w3.org/2000/svg"
                fill="none"
                viewBox="0 0 24 24"
              >
                <circle
                  className="opacity-25"
                  cx="12"
                  cy="12"
                  r="10"
                  stroke="currentColor"
                  strokeWidth="4"
                />
                <path
                  className="opacity-75"
                  fill="currentColor"
                  d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                />
              </svg>
              Joining...
            </>
          ) : (
            'Join'
          )}
        </button>
      ) : (
        <button
          type="button"
          disabled
          aria-label="Full"
          className="px-4 py-2 rounded-xl bg-slate-800/80 border border-slate-700/60 text-slate-400 font-medium text-xs tracking-wide cursor-not-allowed shrink-0"
        >
          Full
        </button>
      )}
    </div>
  )
}
