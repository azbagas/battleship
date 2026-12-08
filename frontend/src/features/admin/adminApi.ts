export type DateRangeFilter = '24h' | '7d' | '30d' | 'all'
export type ModeFilter = 'all' | 'pvp' | 'ai'
export const PAGE_SIZE_OPTIONS = [10, 20, 50] as const
export type PageSizeOption = (typeof PAGE_SIZE_OPTIONS)[number]

export interface AnalyticsSummary {
  totalGames: number
  pvpGames: number
  aiGames: number
  completedGames: number
  completionRate: number
  avgDurationSec: number
  avgShots: number
}

export interface TimelineBucket {
  bucket: string
  pvp: number
  ai: number
  total: number
}

export interface EndReasonCount {
  reason: string
  count: number
  percentage: number
}

export interface AnalyticsReport {
  range: DateRangeFilter
  mode: ModeFilter
  granularity: 'hour' | 'day'
  summary: AnalyticsSummary
  timeline: TimelineBucket[]
  endReasons: EndReasonCount[]
}

export interface GameSummary {
  id: string
  startedAt: string
  endedAt: string
  durationSec: number
  player1Name: string
  player2Name: string
  winnerSlot?: number
  endReason: string
  totalShots: number
  isAi: boolean
}

export interface GameListPage {
  games: GameSummary[]
  total: number
  page: number
  pageSize: number
  totalPages: number
}

export class AdminApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'AdminApiError'
    this.status = status
    this.code = code
  }
}

async function parseError(res: Response): Promise<AdminApiError> {
  try {
    const body = (await res.json()) as { code?: string; message?: string }
    return new AdminApiError(
      res.status,
      body.code || 'REQUEST_FAILED',
      body.message || `Request failed with status ${res.status}`,
    )
  } catch {
    return new AdminApiError(res.status, 'REQUEST_FAILED', `Request failed with status ${res.status}`)
  }
}

async function requestJson<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'include',
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  })

  if (!res.ok) {
    throw await parseError(res)
  }
  return (await res.json()) as T
}

export async function checkAdminSession(): Promise<boolean> {
  try {
    const res = await requestJson<{ authenticated: boolean }>('/api/admin/me')
    return res.authenticated
  } catch (err) {
    if (err instanceof AdminApiError && err.status === 401) {
      return false
    }
    throw err
  }
}

export async function loginAdmin(password: string): Promise<void> {
  await requestJson<{ authenticated: boolean }>('/api/admin/login', {
    method: 'POST',
    body: JSON.stringify({ password }),
  })
}

export async function logoutAdmin(): Promise<void> {
  await requestJson<{ authenticated: boolean }>('/api/admin/logout', {
    method: 'POST',
  })
}

export async function fetchAnalytics(range: DateRangeFilter, mode: ModeFilter): Promise<AnalyticsReport> {
  const params = new URLSearchParams({ range, mode })
  return requestJson<AnalyticsReport>(`/api/admin/analytics?${params.toString()}`)
}

export async function fetchMatches(
  range: DateRangeFilter,
  mode: ModeFilter,
  page: number,
  pageSize: PageSizeOption = 10,
): Promise<GameListPage> {
  const params = new URLSearchParams({
    range,
    mode,
    page: String(page),
    pageSize: String(pageSize),
  })
  return requestJson<GameListPage>(`/api/admin/matches?${params.toString()}`)
}
