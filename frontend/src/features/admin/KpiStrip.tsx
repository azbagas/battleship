import React from 'react'
import { AnalyticsSummary } from './adminApi'
import { formatMatchDuration } from '../../utils/formatDuration'

interface KpiStripProps {
  summary: AnalyticsSummary
}

export const KpiStrip: React.FC<KpiStripProps> = ({ summary }) => {
  const pvpShare = summary.totalGames > 0 ? Math.round((summary.pvpGames / summary.totalGames) * 100) : 0
  const aiShare = summary.totalGames > 0 ? 100 - pvpShare : 0
  const meetsPrdTarget = summary.totalGames > 0 && summary.completionRate >= 70

  return (
    <section aria-label="Key performance metrics" className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
        <p className="text-xs text-slate-400">Total matches</p>
        <p data-testid="kpi-total-games" className="mt-1.5 text-2xl font-semibold text-white tabular-nums">
          {summary.totalGames.toLocaleString()}
        </p>
        <p className="mt-1 text-xs text-slate-400 tabular-nums">
          {summary.completedGames.toLocaleString()} finished normally
        </p>
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
        <p className="text-xs text-slate-400">PvP vs AI split</p>
        <p data-testid="kpi-mode-split" className="mt-1.5 text-2xl font-semibold text-white tabular-nums">
          <span className="text-cyan-400">{summary.pvpGames}</span>
          <span className="text-slate-600 mx-1.5">/</span>
          <span className="text-violet-400">{summary.aiGames}</span>
        </p>
        <div className="mt-2 flex items-center gap-2">
          <div className="flex-1 h-1.5 rounded-full bg-slate-800 overflow-hidden flex">
            <div className="bg-cyan-400 h-full" style={{ width: `${pvpShare}%` }} />
            <div className="bg-violet-400 h-full" style={{ width: `${aiShare}%` }} />
          </div>
          <span className="text-[11px] text-slate-400 tabular-nums">{pvpShare}% PvP</span>
        </div>
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
        <p className="text-xs text-slate-400">Completion rate</p>
        <p
          data-testid="kpi-completion-rate"
          className={`mt-1.5 text-2xl font-semibold tabular-nums ${
            summary.totalGames === 0
              ? 'text-slate-300'
              : meetsPrdTarget
                ? 'text-emerald-400'
                : 'text-amber-400'
          }`}
        >
          {summary.completionRate.toFixed(1)}%
        </p>
        <p className="mt-1 text-xs text-slate-400">Target ≥ 70% all sunk</p>
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
        <p className="text-xs text-slate-400">Avg match duration</p>
        <p data-testid="kpi-avg-duration" className="mt-1.5 text-2xl font-semibold text-white tabular-nums">
          {formatMatchDuration(summary.avgDurationSec)}
        </p>
        <p className="mt-1 text-xs text-slate-400">Placement through game over</p>
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4 col-span-2 sm:col-span-1">
        <p className="text-xs text-slate-400">Avg shots / match</p>
        <p data-testid="kpi-avg-shots" className="mt-1.5 text-2xl font-semibold text-white tabular-nums">
          {summary.avgShots.toFixed(1)}
        </p>
        <p className="mt-1 text-xs text-slate-400">Combined shots both fleets</p>
      </div>
    </section>
  )
}
