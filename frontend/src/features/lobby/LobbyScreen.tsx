import React from 'react'
import { Bot, CircleHelp, Users } from 'lucide-react'
import { useLobby } from '../../context/LobbyContext'
import { useSession } from '../../context/SessionContext'
import { ConnectionBadge } from '../../components/ConnectionBadge'
import { BrandLogo } from '../../components/BrandLogo'
import { RoomItem } from './RoomItem'

export const LobbyScreen: React.FC = () => {
  const {
    rooms,
    totalRooms,
    maxRooms,
    onlinePlayers,
    isRoomCapReached,
    createRoom,
    createAIRoom,
    joinRoom,
    isCreating,
    isCreatingAI,
    joiningRoomId,
    lobbyError,
    clearLobbyError,
    serverRestartNotice,
    clearServerRestartNotice,
  } = useLobby()

  const { player, connectionStatus, isSessionConflict, logout } = useSession()

  return (
    <div className="w-full max-w-2xl mx-auto">
      {/* Centered Brand & Title Header Outside Card */}
      <header
        data-testid="lobby-title-header"
        className="flex items-center justify-center gap-3 mb-5 sm:mb-6"
      >
        <BrandLogo size="md" />
        <h1 className="text-xl sm:text-2xl font-bold tracking-tight text-white">Battleship</h1>
      </header>

      <div
        data-testid="lobby-card"
        className="bg-slate-900/90 backdrop-blur-md rounded-2xl p-6 md:p-8 shadow-2xl border border-slate-800 text-slate-100"
      >
        {/* Top Session & Status Bar */}
        <div className="flex flex-wrap items-center justify-between pb-5 border-b border-slate-800/80 mb-6 gap-3">
          <div className="flex flex-col items-start text-left">
            <span className="text-sm font-semibold text-white truncate max-w-[180px] sm:max-w-[240px]">
              {player?.displayName || 'Commander'}
            </span>
            <button
              type="button"
              onClick={logout}
              className="text-[11px] text-slate-400 hover:text-cyan-300 transition underline cursor-pointer"
            >
              Change Name
            </button>
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2">
            <div
              data-testid="online-player-count"
              aria-live="polite"
              title={`${onlinePlayers} ${onlinePlayers === 1 ? 'player' : 'players'} online`}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-slate-800/80 border border-slate-700/70 text-slate-200 text-xs font-medium"
            >
              <Users className="w-3.5 h-3.5 text-cyan-400 shrink-0" aria-hidden="true" />
              <span className="font-mono font-semibold text-white">{onlinePlayers}</span>
              <span className="text-slate-400">online</span>
            </div>
            <ConnectionBadge status={connectionStatus} isConflict={isSessionConflict} />
          </div>
        </div>

        {/* Server Restart / Lost Game Notice */}
        {serverRestartNotice && (
          <div
            role="alert"
            data-testid="server-restart-notice"
            className="mb-6 p-4 rounded-xl bg-amber-500/10 border border-amber-500/40 text-amber-200 text-xs flex items-start justify-between gap-3 shadow-lg shadow-amber-950/20"
          >
            <div className="flex items-start gap-2.5">
              <span className="text-amber-400 font-bold text-sm shrink-0 mt-0.5">⚠️</span>
              <div className="space-y-1">
                <span className="font-semibold text-amber-300 block">Previous Match Terminated</span>
                <span>{serverRestartNotice}</span>
              </div>
            </div>
            <button
              type="button"
              onClick={clearServerRestartNotice}
              aria-label="Dismiss server restart notification"
              className="text-amber-400 hover:text-amber-200 p-1 text-sm shrink-0 transition cursor-pointer"
            >
              ✕
            </button>
          </div>
        )}

        {/* 10-Room Cap Notice */}
        {isRoomCapReached && (
          <div
            role="alert"
            className="mb-6 p-3 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-300 text-xs flex items-start gap-2"
          >
            <svg
              className="w-4 h-4 text-amber-400 mt-0.5 shrink-0"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
            >
              <circle cx="12" cy="12" r="10" />
              <line x1="12" y1="8" x2="12" y2="12" />
              <line x1="12" y1="16" x2="12.01" y2="16" />
            </svg>
            <span>
              Maximum capacity reached (10 rooms). New public rooms cannot be created until an active game completes. You may still join an available waiting room below or play vs AI.
            </span>
          </div>
        )}

        {/* In-Lobby Error Alert */}
        {lobbyError && (
          <div
            role="alert"
            className="mb-6 p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs flex items-center justify-between gap-3"
          >
            <div className="flex items-center gap-2">
              <svg
                className="w-4 h-4 text-rose-400 shrink-0"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
              >
                <circle cx="12" cy="12" r="10" />
                <line x1="15" y1="9" x2="9" y2="15" />
                <line x1="9" y1="9" x2="15" y2="15" />
              </svg>
              <span>{lobbyError}</span>
            </div>
            <button
              type="button"
              onClick={clearLobbyError}
              className="text-rose-400 hover:text-rose-200 text-xs font-semibold px-2 py-0.5 rounded cursor-pointer"
            >
              Dismiss
            </button>
          </div>
        )}

        {/* Section Header & Primary Actions */}
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold text-white tracking-wide uppercase">
              Game Rooms
            </h2>
            <span
              data-testid="capacity-count"
              className={`px-2 py-0.5 rounded-full text-[11px] font-mono font-semibold border ${
                isRoomCapReached
                  ? 'bg-amber-500/15 border-amber-500/40 text-amber-300'
                  : 'bg-slate-800 border-slate-700/70 text-cyan-300'
              }`}
            >
              {totalRooms} / {maxRooms}
            </span>
            <div className="relative inline-flex items-center group">
              <button
                type="button"
                data-testid="capacity-help-trigger"
                aria-label="Room capacity information"
                aria-describedby="room-capacity-tooltip"
                className="inline-flex items-center justify-center text-slate-400 hover:text-cyan-300 focus:text-cyan-300 transition cursor-help focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400 rounded-full"
              >
                <CircleHelp className="w-3.5 h-3.5" aria-hidden="true" />
              </button>
              <div
                id="room-capacity-tooltip"
                role="tooltip"
                className="pointer-events-none invisible opacity-0 group-hover:visible group-hover:opacity-100 group-focus-within:visible group-focus-within:opacity-100 transition-opacity duration-150 absolute bottom-full left-1/2 -translate-x-1/2 mb-2 z-20 w-max max-w-[220px] sm:max-w-xs px-2.5 py-1.5 rounded-lg bg-slate-950 border border-slate-700 text-[11px] leading-snug text-slate-200 shadow-xl text-center"
              >
                {`${totalRooms} ${totalRooms === 1 ? 'room' : 'rooms'} of ${maxRooms} maximum rooms currently active`}
              </div>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={createAIRoom}
              disabled={isCreating || isCreatingAI}
              title="Start a single-player match against the AI"
              className="px-4 py-2.5 rounded-xl bg-emerald-600 hover:bg-emerald-500 active:bg-emerald-700 disabled:opacity-50 disabled:hover:bg-emerald-600 disabled:cursor-not-allowed text-white font-medium text-xs transition shadow-lg shadow-emerald-950/40 flex items-center gap-2 cursor-pointer focus:outline-none focus:ring-2 focus:ring-emerald-400"
            >
              {isCreatingAI ? (
                <>
                  <svg
                    className="animate-spin -ml-1 mr-1 h-3.5 w-3.5 text-white"
                    xmlns="http://www.w3.org/2000/svg"
                    fill="none"
                    viewBox="0 0 24 24"
                    aria-hidden="true"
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
                  Starting AI Match...
                </>
              ) : (
                <>
                  <Bot className="w-4 h-4 text-white" aria-hidden="true" />
                  Play vs AI
                </>
              )}
            </button>

            <button
              type="button"
              onClick={createRoom}
              disabled={isCreating || isCreatingAI || isRoomCapReached}
              title={
                isRoomCapReached
                  ? 'Maximum room capacity reached (10 rooms)'
                  : 'Host a new public room'
              }
              className="px-4 py-2.5 rounded-xl bg-cyan-600 hover:bg-cyan-500 active:bg-cyan-700 disabled:opacity-50 disabled:hover:bg-cyan-600 disabled:cursor-not-allowed text-white font-medium text-xs transition shadow-lg shadow-cyan-950/40 flex items-center gap-2 cursor-pointer focus:outline-none focus:ring-2 focus:ring-cyan-400"
            >
              {isCreating ? (
                <>
                  <svg
                    className="animate-spin -ml-1 mr-1 h-3.5 w-3.5 text-white"
                    xmlns="http://www.w3.org/2000/svg"
                    fill="none"
                    viewBox="0 0 24 24"
                    aria-hidden="true"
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
                  Creating Sector...
                </>
              ) : (
                <>
                  <svg
                    className="w-4 h-4 text-white"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    aria-hidden="true"
                  >
                    <line x1="12" y1="5" x2="12" y2="19" />
                    <line x1="5" y1="12" x2="19" y2="12" />
                  </svg>
                  Create Game
                </>
              )}
            </button>
          </div>
        </div>

        {/* Room List or Empty State */}
        {rooms.length === 0 ? (
          <div
            data-testid="lobby-empty-state"
            className="p-8 rounded-2xl bg-slate-950/40 border border-dashed border-slate-800 text-center flex flex-col items-center justify-center my-2"
          >
            <div className="w-14 h-14 rounded-2xl bg-slate-900 border border-slate-800 flex items-center justify-center text-slate-500 mb-3">
              <svg
                className="w-7 h-7 text-slate-500"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
                strokeLinejoin="round"
                aria-hidden="true"
              >
                <circle cx="12" cy="12" r="10" />
                <line x1="22" y1="12" x2="18" y2="12" />
                <line x1="6" y1="12" x2="2" y2="12" />
                <line x1="12" y1="6" x2="12" y2="2" />
                <line x1="12" y1="22" x2="12" y2="18" />
              </svg>
            </div>
            <h3 className="text-base font-semibold text-white mb-1">
              No Active Rooms
            </h3>
            <p className="text-xs text-slate-400 max-w-sm mb-4 leading-relaxed">
              All sectors are currently quiet. Launch an instant solo match against the AI or open a waiting room for another commander.
            </p>
            <div className="flex flex-wrap items-center justify-center gap-3">
              <button
                type="button"
                onClick={createAIRoom}
                disabled={isCreating || isCreatingAI}
                className="px-4 py-2 rounded-xl bg-emerald-600/90 hover:bg-emerald-500 text-white text-xs font-medium transition cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed focus:outline-none focus:ring-2 focus:ring-emerald-400"
              >
                {isCreatingAI ? 'Starting AI Match...' : 'Start Solo Match vs AI'}
              </button>
              <button
                type="button"
                onClick={createRoom}
                disabled={isCreating || isCreatingAI || isRoomCapReached}
                className="px-4 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 text-cyan-400 border border-slate-700 text-xs font-medium transition cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed focus:outline-none focus:ring-2 focus:ring-cyan-400"
              >
                Create Waiting Room
              </button>
            </div>
          </div>
        ) : (
          <div className="space-y-3">
            {rooms.map((room) => (
              <RoomItem
                key={room.id}
                room={room}
                onJoin={joinRoom}
                isJoining={joiningRoomId === room.id}
                isAnyJoining={joiningRoomId !== null}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

