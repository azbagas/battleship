const REASON_META: Record<string, { label: string; color: string }> = {
  all_sunk: { label: 'All sunk', color: '#34d399' },
  forfeit: { label: 'Forfeit', color: '#fbbf24' },
  disconnect_timeout: { label: 'Disconnect', color: '#fb923c' },
  abandoned: { label: 'Abandoned', color: '#fb7185' },
}

export function getEndReasonMeta(reason: string): { label: string; color: string } {
  return REASON_META[reason] ?? { label: reason, color: '#94a3b8' }
}

export function formatEndReasonLabel(reason: string): string {
  return getEndReasonMeta(reason).label
}

export function formatDuration(seconds: number): string {
  const rounded = Math.max(0, Math.round(seconds))
  const mins = Math.floor(rounded / 60)
  const secs = rounded % 60
  if (mins === 0) {
    return `${secs}s`
  }
  return `${mins}m ${String(secs).padStart(2, '0')}s`
}
