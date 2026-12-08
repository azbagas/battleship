import React from 'react'
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { EndReasonCount, TimelineBucket } from './adminApi'
import { getEndReasonMeta } from './formatters'

interface AnalyticsChartsProps {
  timeline: TimelineBucket[]
  granularity: 'hour' | 'day'
  endReasons: EndReasonCount[]
}

function formatBucketTick(bucket: string, granularity: 'hour' | 'day'): string {
  if (granularity === 'hour') {
    const parsed = new Date(bucket)
    if (!Number.isNaN(parsed.getTime())) {
      return `${String(parsed.getUTCHours()).padStart(2, '0')}:00`
    }
  }
  const parts = bucket.split('-')
  if (parts.length === 3) {
    return `${parts[1]}/${parts[2]}`
  }
  return bucket
}

interface VolumeTooltipProps {
  active?: boolean
  payload?: Array<{ name?: string; value?: number; color?: string }>
  label?: string
  granularity: 'hour' | 'day'
}

const VolumeTooltip: React.FC<VolumeTooltipProps> = ({ active, payload, label, granularity }) => {
  if (!active || !payload || payload.length === 0) {
    return null
  }
  const total = payload.reduce((sum, item) => sum + (item.value ?? 0), 0)
  const heading =
    granularity === 'hour' && label ? `${label.replace('T', ' ').replace(':00Z', '')} UTC` : `${label ?? ''} UTC`

  return (
    <div className="rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-xs text-slate-100">
      <p className="font-medium text-slate-300 mb-1.5">{heading}</p>
      {payload.map((entry) => (
        <div key={entry.name} className="flex items-center justify-between gap-4 tabular-nums">
          <span className="flex items-center gap-1.5 text-slate-300">
            <span className="w-2 h-2 rounded-full" style={{ backgroundColor: entry.color }} />
            {entry.name}
          </span>
          <span className="font-semibold text-white">{entry.value ?? 0}</span>
        </div>
      ))}
      <div className="mt-1.5 pt-1 border-t border-slate-800 flex items-center justify-between gap-4 tabular-nums">
        <span className="text-slate-400">Total</span>
        <span className="font-semibold text-white">{total}</span>
      </div>
    </div>
  )
}

export const AnalyticsCharts: React.FC<AnalyticsChartsProps> = ({
  timeline,
  granularity,
  endReasons,
}) => {
  const reasonData = endReasons.map((item) => {
    const meta = getEndReasonMeta(item.reason)
    return {
      ...item,
      label: meta.label,
      color: meta.color,
    }
  })

  const hasVolume = timeline.some((b) => b.total > 0)

  return (
    <section aria-label="Match analytics charts" className="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <div className="lg:col-span-2 bg-slate-900/90 border border-slate-800 rounded-xl p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
          <div>
            <h2 className="text-sm font-semibold text-white">Match volume over time</h2>
            <p className="text-xs text-slate-400">
              {granularity === 'hour' ? 'Hourly buckets (UTC)' : 'Daily buckets (UTC)'}
            </p>
          </div>
          <div className="flex items-center gap-4 text-xs text-slate-300">
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2.5 h-2.5 rounded-sm bg-cyan-400" aria-hidden="true" />
              PvP
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2.5 h-2.5 rounded-sm bg-violet-400" aria-hidden="true" />
              AI
            </span>
          </div>
        </div>

        {!hasVolume ? (
          <div className="h-[260px] flex items-center justify-center rounded-lg border border-dashed border-slate-800 text-xs text-slate-500">
            No completed matches recorded in this window.
          </div>
        ) : (
          <div className="h-[260px] w-full" data-testid="volume-chart">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={timeline} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" vertical={false} />
                <XAxis
                  dataKey="bucket"
                  tickFormatter={(val: string) => formatBucketTick(val, granularity)}
                  stroke="#64748b"
                  tick={{ fill: '#94a3b8', fontSize: 11 }}
                  tickLine={false}
                  minTickGap={16}
                />
                <YAxis
                  allowDecimals={false}
                  stroke="#64748b"
                  tick={{ fill: '#94a3b8', fontSize: 11 }}
                  tickLine={false}
                  axisLine={false}
                />
                <Tooltip
                  cursor={{ fill: 'rgba(148, 163, 184, 0.08)' }}
                  content={<VolumeTooltip granularity={granularity} />}
                />
                <Bar dataKey="pvp" name="PvP" stackId="matches" fill="#22d3ee" radius={[0, 0, 0, 0]} />
                <Bar dataKey="ai" name="AI" stackId="matches" fill="#a78bfa" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        )}
      </div>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4 sm:p-5 flex flex-col">
        <div className="mb-4">
          <h2 className="text-sm font-semibold text-white">Outcome breakdown</h2>
          <p className="text-xs text-slate-400">How matches concluded</p>
        </div>

        <div className="h-[155px] w-full" data-testid="outcome-chart">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={reasonData} layout="vertical" margin={{ top: 0, right: 12, left: 10, bottom: 0 }}>
              <XAxis type="number" hide allowDecimals={false} />
              <YAxis
                type="category"
                dataKey="label"
                width={76}
                tick={{ fill: '#cbd5e1', fontSize: 11 }}
                tickLine={false}
                axisLine={false}
              />
              <Bar dataKey="count" radius={[0, 4, 4, 0]} barSize={16}>
                {reasonData.map((entry) => (
                  <Cell key={entry.reason} fill={entry.color} />
                ))}
              </Bar>
            </BarChart>
          </ResponsiveContainer>
        </div>

        <ul className="mt-3 pt-3 border-t border-slate-800/80 space-y-2 text-xs">
          {reasonData.map((item) => (
            <li key={item.reason} className="flex items-center justify-between tabular-nums">
              <span className="flex items-center gap-2 text-slate-300">
                <span className="w-2 h-2 rounded-full shrink-0" style={{ backgroundColor: item.color }} />
                {item.label}
              </span>
              <span className="text-slate-200 font-medium">
                {item.count.toLocaleString()}{' '}
                <span className="text-slate-400 font-normal">({item.percentage.toFixed(1)}%)</span>
              </span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}
