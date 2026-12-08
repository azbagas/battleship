import React, { useCallback, useEffect, useState } from 'react'
import {
  AdminApiError,
  AnalyticsReport,
  checkAdminSession,
  DateRangeFilter,
  fetchAnalytics,
  fetchMatches,
  GameListPage,
  loginAdmin,
  logoutAdmin,
  ModeFilter,
  PageSizeOption,
} from './adminApi'
import { AdminLoginScreen } from './AdminLoginScreen'
import { AdminDashboard } from './AdminDashboard'

type AuthState = 'checking' | 'unauthenticated' | 'authenticated'

export const AdminPage: React.FC = () => {
  const [authState, setAuthState] = useState<AuthState>('checking')
  const [authError, setAuthError] = useState<string | null>(null)
  const [isUnconfigured, setIsUnconfigured] = useState(false)

  const [range, setRange] = useState<DateRangeFilter>('7d')
  const [mode, setMode] = useState<ModeFilter>('all')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState<PageSizeOption>(10)

  const [analytics, setAnalytics] = useState<AnalyticsReport | null>(null)
  const [matches, setMatches] = useState<GameListPage | null>(null)
  const [loadingData, setLoadingData] = useState(false)
  const [dataError, setDataError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    checkAdminSession()
      .then((ok) => {
        if (cancelled) return
        setAuthState(ok ? 'authenticated' : 'unauthenticated')
      })
      .catch((err: unknown) => {
        if (cancelled) return
        if (err instanceof AdminApiError && err.status === 503) {
          setIsUnconfigured(true)
        } else {
          setAuthError(err instanceof Error ? err.message : 'Unable to check admin session')
        }
        setAuthState('unauthenticated')
      })
    return () => {
      cancelled = true
    }
  }, [])

  const loadDashboardData = useCallback(async () => {
    setLoadingData(true)
    setDataError(null)
    try {
      const [report, matchPage] = await Promise.all([
        fetchAnalytics(range, mode),
        fetchMatches(range, mode, page, pageSize),
      ])
      setAnalytics(report)
      setMatches(matchPage)
    } catch (err) {
      if (err instanceof AdminApiError && err.status === 401) {
        setAuthState('unauthenticated')
        setAuthError('Your session expired. Sign in again.')
        return
      }
      setDataError(err instanceof Error ? err.message : 'Failed to load dashboard data')
    } finally {
      setLoadingData(false)
    }
  }, [range, mode, page, pageSize])

  useEffect(() => {
    if (authState === 'authenticated') {
      void loadDashboardData()
    }
  }, [authState, loadDashboardData])

  const handleLogin = async (password: string) => {
    await loginAdmin(password)
    setAuthError(null)
    setAuthState('authenticated')
  }

  const handleLogout = async () => {
    try {
      await logoutAdmin()
    } finally {
      setAnalytics(null)
      setMatches(null)
      setAuthState('unauthenticated')
    }
  }

  const handleRangeChange = (next: DateRangeFilter) => {
    setRange(next)
    setPage(1)
  }

  const handleModeChange = (next: ModeFilter) => {
    setMode(next)
    setPage(1)
  }

  const handlePageSizeChange = (next: PageSizeOption) => {
    setPageSize(next)
    setPage(1)
  }

  if (authState === 'checking') {
    return (
      <div className="py-12 text-center text-xs text-slate-400">
        Verifying admin session...
      </div>
    )
  }

  if (authState === 'unauthenticated') {
    return (
      <AdminLoginScreen
        onLogin={handleLogin}
        initialError={authError}
        isUnconfigured={isUnconfigured}
      />
    )
  }

  return (
    <AdminDashboard
      range={range}
      mode={mode}
      pageSize={pageSize}
      onRangeChange={handleRangeChange}
      onModeChange={handleModeChange}
      onPageChange={setPage}
      onPageSizeChange={handlePageSizeChange}
      onRefresh={() => void loadDashboardData()}
      onLogout={() => void handleLogout()}
      analytics={analytics}
      matches={matches}
      loading={loadingData}
      error={dataError}
    />
  )
}
