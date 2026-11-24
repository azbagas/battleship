import React from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import {
  GameListPage,
  GameSummary,
  PAGE_SIZE_OPTIONS,
  PageSizeOption,
} from './adminApi'
import { formatEndReasonLabel } from './formatters'
import { formatMatchDuration } from '../../utils/formatDuration'

interface RecentMatchesTableProps {
  data: GameListPage
  pageSize: PageSizeOption
  onPageChange: (nextPage: number) => void
  onPageSizeChange: (nextSize: PageSizeOption) => void
  loading?: boolean
}

const REASON_BADGE_CLASSES: Record<string, string> = {
  all_sunk: 'bg-emerald-500/10 text-emerald-300 border-emerald-500/30',
  forfeit: 'bg-amber-500/10 text-amber-300 border-amber-500/30',
  disconnect_timeout: 'bg-orange-500/10 text-orange-300 border-orange-500/30',
  abandoned: 'bg-rose-500/10 text-rose-300 border-rose-500/30',
}

function formatEndedTimestamp(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return iso
  }
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function renderWinner(game: GameSummary): string {
  if (game.winnerSlot === 1) return game.player1Name
  if (game.winnerSlot === 2) return game.player2Name
  return 'None'
}

export const RecentMatchesTable: React.FC<RecentMatchesTableProps> = ({
  data,
  pageSize,
  onPageChange,
  onPageSizeChange,
  loading = false,
}) => {
  const startRow = data.total === 0 ? 0 : (data.page - 1) * data.pageSize + 1
  const endRow = Math.min(data.page * data.pageSize, data.total)

  return (
    <section
      aria-label="Recent completed matches"
      className="bg-slate-900/90 border border-slate-800 rounded-xl overflow-hidden"
    >
      <div className="px-4 sm:px-5 py-3.5 border-b border-slate-800 flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-semibold text-white">Recent matches</h2>

        <div className="flex items-center gap-2 text-xs">
          <span className="text-slate-400">Per page</span>
          <div
            role="group"
            aria-label="Rows per page"
            className="inline-flex rounded-lg bg-slate-950 border border-slate-800 p-0.5"
          >
            {PAGE_SIZE_OPTIONS.map((size) => (
              <button
                key={size}
                type="button"
                aria-pressed={pageSize === size}
                disabled={loading}
                onClick={() => onPageSizeChange(size)}
                className={`px-2.5 py-1 rounded-md text-xs font-medium tabular-nums transition cursor-pointer disabled:cursor-not-allowed ${
                  pageSize === size
                    ? 'bg-slate-700 text-white'
                    : 'text-slate-400 hover:text-white'
                }`}
              >
                {size}
              </button>
            ))}
          </div>
        </div>
      </div>

      {data.games.length === 0 ? (
        <div className="p-8 text-center text-xs text-slate-500">
          Completed PvP and AI games will appear here as players finish matches.
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-800 bg-slate-950/50 text-slate-400 font-medium">
                <th className="py-2.5 px-4 whitespace-nowrap">Ended</th>
                <th className="py-2.5 px-3 whitespace-nowrap">Mode</th>
                <th className="py-2.5 px-3 whitespace-nowrap">Matchup</th>
                <th className="py-2.5 px-3 whitespace-nowrap">Winner</th>
                <th className="py-2.5 px-3 whitespace-nowrap">Outcome</th>
                <th className="py-2.5 px-3 text-right whitespace-nowrap">Duration</th>
                <th className="py-2.5 px-4 text-right whitespace-nowrap">Shots</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {data.games.map((game) => {
                const badgeClass =
                  REASON_BADGE_CLASSES[game.endReason] ??
                  'bg-slate-800 text-slate-300 border-slate-700'

                return (
                  <tr key={game.id} className="hover:bg-slate-800/30 transition-colors">
                    <td className="py-2.5 px-4 text-slate-300 whitespace-nowrap tabular-nums">
                      {formatEndedTimestamp(game.endedAt)}
                    </td>
                    <td className="py-2.5 px-3 whitespace-nowrap">
                      <span
                        className={`inline-flex items-center px-2 py-0.5 rounded text-[11px] font-medium border ${
                          game.isAi
                            ? 'bg-violet-500/10 text-violet-300 border-violet-500/30'
                            : 'bg-cyan-500/10 text-cyan-300 border-cyan-500/30'
                        }`}
                      >
                        {game.isAi ? 'AI' : 'PvP'}
                      </span>
                    </td>
                    <td className="py-2.5 px-3 text-slate-200 max-w-[260px] truncate">
                      <span className={game.winnerSlot === 1 ? 'font-semibold text-white' : ''}>
                        {game.player1Name}
                      </span>
                      <span className="text-slate-500 mx-1.5">vs</span>
                      <span className={game.winnerSlot === 2 ? 'font-semibold text-white' : ''}>
                        {game.player2Name}
                      </span>
                    </td>
                    <td className="py-2.5 px-3 text-slate-200 whitespace-nowrap">
                      {renderWinner(game)}
                    </td>
                    <td className="py-2.5 px-3 whitespace-nowrap">
                      <span
                        className={`inline-flex items-center px-2 py-0.5 rounded text-[11px] font-medium border ${badgeClass}`}
                      >
                        {formatEndReasonLabel(game.endReason)}
                      </span>
                    </td>
                    <td className="py-2.5 px-3 text-right text-slate-300 whitespace-nowrap tabular-nums">
                      {formatMatchDuration(game.durationSec)}
                    </td>
                    <td className="py-2.5 px-4 text-right text-slate-200 font-medium whitespace-nowrap tabular-nums">
                      {game.totalShots}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      <div
        data-testid="matches-footer"
        className="px-4 sm:px-5 py-3 border-t border-slate-800 bg-slate-950/30 flex flex-wrap items-center justify-between gap-3 text-xs"
      >
        <p className="text-slate-400 tabular-nums">
          {data.total === 0
            ? 'No matches match the current filters'
            : `Showing ${startRow}–${endRow} of ${data.total.toLocaleString()}`}
        </p>

        {data.total > 0 && (
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={loading || data.page <= 1}
              onClick={() => onPageChange(data.page - 1)}
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-slate-950 border border-slate-800 text-slate-200 hover:border-slate-700 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
            >
              <ChevronLeft className="w-3.5 h-3.5" aria-hidden="true" />
              Prev
            </button>
            <span className="text-slate-400 tabular-nums px-1">
              Page {data.page} / {Math.max(1, data.totalPages)}
            </span>
            <button
              type="button"
              disabled={loading || data.page >= data.totalPages}
              onClick={() => onPageChange(data.page + 1)}
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-slate-950 border border-slate-800 text-slate-200 hover:border-slate-700 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
            >
              Next
              <ChevronRight className="w-3.5 h-3.5" aria-hidden="true" />
            </button>
          </div>
        )}
      </div>
    </section>
  )
}
