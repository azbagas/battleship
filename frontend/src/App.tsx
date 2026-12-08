import React, { Suspense, lazy } from 'react'
import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { SessionProvider } from './context/SessionProvider'
import { LobbyProvider } from './context/LobbyProvider'
import { useSession } from './context/SessionContext'
import { useLobby } from './context/LobbyContext'
import { HomeScreen } from './features/home/HomeScreen'
import { LobbyScreen } from './features/lobby/LobbyScreen'
import { WaitingRoomScreen } from './features/lobby/WaitingRoomScreen'
import { ReadyUpScreen } from './features/ready-up/ReadyUpScreen'
import { PlacementScreen } from './features/placement/PlacementScreen'
import { BattleScreen } from './features/battle/BattleScreen'
import { GameOverScreen } from './features/game-over/GameOverScreen'

const AdminPage = lazy(() =>
  import('./features/admin/AdminPage').then((mod) => ({ default: mod.AdminPage })),
)

export const AppContent: React.FC = () => {
  const { player, isSessionConflict } = useSession()
  const { activeRoom } = useLobby()

  // If not authenticated or in a multi-tab conflict, display HomeScreen
  if (!player || isSessionConflict) {
    return <HomeScreen />
  }

  // Active room phases
  if (activeRoom) {
    if (activeRoom.phase === 'waiting' && activeRoom.role === 'host') {
      return <WaitingRoomScreen />
    }
    if (activeRoom.phase === 'ready-up') {
      return <ReadyUpScreen />
    }
    if (activeRoom.phase === 'placement') {
      return <PlacementScreen />
    }
    if (activeRoom.phase === 'battle') {
      return <BattleScreen />
    }
    if (activeRoom.phase === 'finished') {
      return <GameOverScreen />
    }
  }

  // Public Lobby
  return <LobbyScreen />
}

const GameApp: React.FC = () => (
  <SessionProvider>
    <LobbyProvider>
      <div className="w-full flex flex-col items-center justify-center flex-1">
        <AppContent />
      </div>
    </LobbyProvider>
  </SessionProvider>
)

export const AppRoutes: React.FC = () => (
  <Routes>
    <Route
      path="/admin"
      element={
        <Suspense fallback={<div className="py-12 text-center text-xs text-slate-400">Loading analytics...</div>}>
          <AdminPage />
        </Suspense>
      }
    />
    <Route path="*" element={<GameApp />} />
  </Routes>
)

export const App: React.FC = () => {
  return (
    <BrowserRouter>
      <main className="min-h-screen bg-slate-950 bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-slate-900 via-slate-950 to-black text-slate-100 flex flex-col items-center justify-center p-2 sm:p-4 md:p-6 selection:bg-cyan-500/30 selection:text-cyan-200">
        <AppRoutes />
      </main>
    </BrowserRouter>
  )
}

export default App
