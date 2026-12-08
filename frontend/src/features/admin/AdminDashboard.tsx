import React from 'react'
import { Link } from 'react-router-dom'
import { LogOut, RefreshCw, ArrowLeft } from 'lucide-react'
import { BrandLogo } from '../../components/BrandLogo'
import {
  AnalyticsReport,
  DateRangeFilter,
  GameListPage,
  ModeFilter,
  PageSizeOption,
} from './adminApi'
import { KpiStrip } from './KpiStrip'
import { AnalyticsCharts } from './AnalyticsCharts'
import { RecentMatchesTable } from './RecentMatchesTable'

interface AdminDashboardProps {
  range: DateRangeFilter
  mode: ModeFilter
  pageSize: PageSizeOption
  onRangeChange: (next: DateRangeFilter) => void
  onModeChange: (next: ModeFilter) => void
  onPageChange: (nextPage: number) => void
  onPageSizeChange: (nextSize: PageSizeOption) => void
  onRefresh: () => void
  onLogout: () => void
  analytics: AnalyticsReport | null
  matches: GameListPage | null
  loading: boolean
  error: string | null
}

const RANGE_OPTIONS: Array<{ value: DateRangeFilter; label: string }> = [
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
  { value: '30d', label: '30d' },
  { value: 'all', label: 'All time' },
]

const MODE_OPTIONS: Array<{ value: ModeFilter; label: string }> = [
  { value: 'all', label: 'All modes' },
  { value: 'pvp', label: 'PvP' },
  { value: 'ai', label: 'AI' },
]

export const AdminDashboard: React.FC<AdminDashboardProps> = ({
  range,
  mode,
  pageSize,
  onRangeChange,
  onModeChange,
  onPageChange,
  onPageSizeChange,
  onRefresh,
  onLogout,
  analytics,
  matches,
  loading,
  error,
}) => {
  return (
    <div className="w-full max-w-6xl mx-auto py-4 sm:py-6 px-1 sm:px-2 space-y-5 text-slate-100">
      <header className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-4 border-b border-slate-800">
        <div className="flex items-center gap-3">
          <BrandLogo size="sm" />
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-white">Battleship Analytics</h1>
            <p className="text-xs text-slate-400">Historical SQLite match telemetry</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Link
            to="/"
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-900 border border-slate-800 hover:border-slate-700 text-xs text-slate-300 hover:text-white transition"
          >
            <ArrowLeft className="w-3.5 h-3.5" aria-hidden="true" />
            Game
          </Link>
          <button
            type="button"
            onClick={onRefresh}
            disabled={loading}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-900 border border-slate-800 hover:border-slate-700 text-xs text-slate-200 disabled:opacity-50 transition cursor-pointer"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} aria-hidden="true" />
            Refresh
          </button>
          <button
            type="button"
            onClick={onLogout}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-900 border border-slate-800 hover:border-rose-500/40 text-xs text-slate-300 hover:text-rose-200 transition cursor-pointer"
          >
            <LogOut className="w-3.5 h-3.5" aria-hidden="true" />
            Sign out
          </button>
        </div>
      </header>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div role="group" aria-label="Date range filter" className="inline-flex rounded-lg bg-slate-900 border border-slate-800 p-1">
          {RANGE_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              aria-pressed={range === opt.value}
              onClick={() => onRangeChange(opt.value)}
              className={`px-3 py-1 rounded-md text-xs font-medium transition cursor-pointer ${
                range === opt.value
                  ? 'bg-cyan-500 text-slate-950'
                  : 'text-slate-300 hover:text-white'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div role="group" aria-label="Game mode filter" className="inline-flex rounded-lg bg-slate-900 border border-slate-800 p-1">
          {MODE_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              aria-pressed={mode === opt.value}
              onClick={() => onModeChange(opt.value)}
              className={`px-3 py-1 rounded-md text-xs font-medium transition cursor-pointer ${
                mode === opt.value
                  ? 'bg-slate-700 text-white'
                  : 'text-slate-300 hover:text-white'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      {error && (
        <div
          role="alert"
          className="p-3.5 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-200 text-xs"
        >
          {error}
        </div>
      )}

      {analytics ? (
        <>
          <KpiStrip summary={analytics.summary} />
          <AnalyticsCharts
            timeline={analytics.timeline}
            granularity={analytics.granularity}
            endReasons={analytics.endReasons}
          />
        </>
      ) : (
        <div className="h-48 flex items-center justify-center rounded-xl bg-slate-900/60 border border-slate-800 text-xs text-slate-400">
          Loading analytics...
        </div>
      )}

      {matches && (
        <RecentMatchesTable
          data={matches}
          pageSize={pageSize}
          onPageChange={onPageChange}
          onPageSizeChange={onPageSizeChange}
          loading={loading}
        />
      )}
    </div>
  )
}
