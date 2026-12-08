import React from 'react'
import { describe, it, expect, beforeAll, beforeEach, afterEach, vi } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { AppRoutes } from '../../App'
import { AnalyticsReport, GameListPage } from './adminApi'

vi.mock('recharts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('recharts')>()
  return {
    ...actual,
    ResponsiveContainer: ({ children }: { children: React.ReactNode }) => (
      <div style={{ width: 640, height: 260 }}>
        {React.isValidElement(children)
          ? React.cloneElement(children as React.ReactElement<{ width?: number; height?: number }>, {
              width: 640,
              height: 260,
            })
          : children}
      </div>
    ),
  }
})

const sampleReport: AnalyticsReport = {
  range: '7d',
  mode: 'all',
  granularity: 'day',
  summary: {
    totalGames: 12,
    pvpGames: 7,
    aiGames: 5,
    completedGames: 9,
    completionRate: 75.0,
    avgDurationSec: 245.0,
    avgShots: 42.5,
  },
  timeline: [
    { bucket: '2026-11-22', pvp: 4, ai: 2, total: 6 },
    { bucket: '2026-11-23', pvp: 3, ai: 3, total: 6 },
  ],
  endReasons: [
    { reason: 'all_sunk', count: 9, percentage: 75.0 },
    { reason: 'forfeit', count: 2, percentage: 16.7 },
    { reason: 'disconnect_timeout', count: 1, percentage: 8.3 },
    { reason: 'abandoned', count: 0, percentage: 0.0 },
  ],
}

const sampleMatches: GameListPage = {
  games: [
    {
      id: 'g-1',
      startedAt: '2026-11-23T10:00:00Z',
      endedAt: '2026-11-23T10:04:05Z',
      durationSec: 245,
      player1Name: 'Admiral Yi',
      player2Name: 'Captain Nemo',
      winnerSlot: 1,
      endReason: 'all_sunk',
      totalShots: 48,
      isAi: false,
    },
    {
      id: 'g-2',
      startedAt: '2026-11-23T09:00:00Z',
      endedAt: '2026-11-23T09:03:00Z',
      durationSec: 180,
      player1Name: 'Solo Hero',
      player2Name: 'AI Opponent',
      winnerSlot: 2,
      endReason: 'forfeit',
      totalShots: 22,
      isAi: true,
    },
  ],
  total: 25,
  page: 1,
  pageSize: 10,
  totalPages: 3,
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('AdminPage (/admin)', () => {
  const originalWebSocket = globalThis.WebSocket
  const originalFetch = globalThis.fetch
  let wsConstructorCalls = 0

  beforeAll(async () => {
    await import('./AdminPage')
  })

  beforeEach(() => {
    wsConstructorCalls = 0
    // @ts-expect-error - spy WebSocket constructor
    globalThis.WebSocket = function MockWS() {
      wsConstructorCalls += 1
    }
  })

  afterEach(() => {
    globalThis.WebSocket = originalWebSocket
    globalThis.fetch = originalFetch
    vi.restoreAllMocks()
  })

  it('renders login form on /admin without opening a WebSocket and surfaces invalid credentials', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/api/admin/me') {
        return jsonResponse({ code: 'UNAUTHORIZED', message: 'Admin authentication required' }, 401)
      }
      if (url === '/api/admin/login') {
        return jsonResponse({ code: 'INVALID_CREDENTIALS', message: 'Incorrect admin password' }, 401)
      }
      return jsonResponse({}, 404)
    })
    globalThis.fetch = fetchMock as typeof fetch

    render(
      <MemoryRouter initialEntries={['/admin']}>
        <AppRoutes />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByLabelText(/Admin password/i)).toBeInTheDocument()
    })
    expect(wsConstructorCalls).toBe(0)

    fireEvent.change(screen.getByLabelText(/Admin password/i), { target: { value: 'bad-pass' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign in to Analytics/i }))

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Incorrect admin password')
    })
  })

  it('shows unconfigured notice when ADMIN_PASSWORD is not set (503)', async () => {
    globalThis.fetch = vi.fn(async () =>
      jsonResponse({ code: 'ADMIN_NOT_CONFIGURED', message: 'Admin dashboard is not configured' }, 503),
    ) as typeof fetch

    render(
      <MemoryRouter initialEntries={['/admin']}>
        <AppRoutes />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(/ADMIN_PASSWORD/i)
    })
    expect(screen.getByRole('button', { name: /Sign in to Analytics/i })).toBeDisabled()
  })

  it('signs in, loads KPIs, charts, matches, and supports filtering, pagination, and sign out', async () => {
    let authenticated = false
    const requestedUrls: string[] = []

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      requestedUrls.push(url)

      if (url === '/api/admin/me') {
        return authenticated
          ? jsonResponse({ authenticated: true }, 200)
          : jsonResponse({ code: 'UNAUTHORIZED', message: 'Admin authentication required' }, 401)
      }
      if (url === '/api/admin/login') {
        authenticated = true
        return jsonResponse({ authenticated: true }, 200)
      }
      if (url === '/api/admin/logout') {
        authenticated = false
        return jsonResponse({ authenticated: false }, 200)
      }
      if (url.startsWith('/api/admin/analytics')) {
        return jsonResponse(sampleReport, 200)
      }
      if (url.startsWith('/api/admin/matches')) {
        return jsonResponse(sampleMatches, 200)
      }
      return jsonResponse({}, 404)
    }) as typeof fetch

    render(
      <MemoryRouter initialEntries={['/admin']}>
        <AppRoutes />
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByLabelText(/Admin password/i)).toBeInTheDocument()
    })

    fireEvent.change(screen.getByLabelText(/Admin password/i), { target: { value: 'valid-secret' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign in to Analytics/i }))

    await waitFor(() => {
      expect(screen.getByText('Battleship Analytics')).toBeInTheDocument()
      expect(screen.getByTestId('kpi-total-games')).toHaveTextContent('12')
      expect(screen.getByTestId('kpi-completion-rate')).toHaveTextContent('75.0%')
      expect(screen.getByTestId('kpi-avg-duration')).toHaveTextContent('4m 05s')
      expect(screen.getByTestId('kpi-avg-shots')).toHaveTextContent('42.5')
      expect(screen.getByTestId('volume-chart')).toBeInTheDocument()
      expect(screen.getByTestId('outcome-chart')).toBeInTheDocument()
      expect(screen.getByText('Captain Nemo')).toBeInTheDocument()
      expect(screen.getByText('Solo Hero')).toBeInTheDocument()
    })

    // Verify footer summary and default pageSize=10
    expect(screen.getByTestId('matches-footer')).toHaveTextContent('Showing 1–10 of 25')
    expect(requestedUrls).toContain('/api/admin/matches?range=7d&mode=all&page=1&pageSize=10')

    // Filter by 24h and AI mode
    fireEvent.click(screen.getByRole('button', { name: '24h' }))
    fireEvent.click(screen.getByRole('button', { name: 'AI' }))

    await waitFor(() => {
      expect(requestedUrls).toContain('/api/admin/analytics?range=24h&mode=ai')
      expect(requestedUrls).toContain('/api/admin/matches?range=24h&mode=ai&page=1&pageSize=10')
    })

    // Paginate to next page via bottom footer Next button
    fireEvent.click(screen.getByRole('button', { name: /Next/i }))
    await waitFor(() => {
      expect(requestedUrls).toContain('/api/admin/matches?range=24h&mode=ai&page=2&pageSize=10')
    })

    // Change per-page size to 20 and 50 (resets page to 1)
    fireEvent.click(screen.getByRole('button', { name: '20' }))
    await waitFor(() => {
      expect(requestedUrls).toContain('/api/admin/matches?range=24h&mode=ai&page=1&pageSize=20')
    })
    fireEvent.click(screen.getByRole('button', { name: '50' }))
    await waitFor(() => {
      expect(requestedUrls).toContain('/api/admin/matches?range=24h&mode=ai&page=1&pageSize=50')
    })

    // Sign out returns to login form
    fireEvent.click(screen.getByRole('button', { name: /Sign out/i }))
    await waitFor(() => {
      expect(screen.getByLabelText(/Admin password/i)).toBeInTheDocument()
    })
    expect(wsConstructorCalls).toBe(0)
  })
})
