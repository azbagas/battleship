import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { PlacementScreen } from './PlacementScreen'
import { LobbyContext, LobbyContextValue } from '../../context/LobbyContext'
import { SessionContext, SessionContextValue } from '../../context/SessionContext'
import { WebSocketClient } from '../../services/wsClient'
import { RoomStatePayload } from '../../types/protocol'

describe('PlacementScreen', () => {
  const baseSession: SessionContextValue = {
    connectionStatus: 'connected',
    player: {
      playerId: 'p_host',
      sessionToken: 'tok_host',
      displayName: 'Admiral Alpha',
      restoredState: null,
    },
    savedDisplayName: 'Admiral Alpha',
    errorMessage: null,
    isSessionConflict: false,
    isRestored: false,
    login: vi.fn(),
    logout: vi.fn(),
    retry: vi.fn(),
    clearConflictAndReset: vi.fn(),
    client: {} as WebSocketClient,
  }

  const baseRoom: RoomStatePayload = {
    roomId: 'r_alpha_sector_123456',
    phase: 'placement',
    role: 'host',
    host: { id: 'p_host', name: 'Admiral Alpha' },
    guest: { id: 'p_guest', name: 'Captain Bravo' },
    opponentName: 'Captain Bravo',
    placementDeadline: new Date(Date.now() + 60000).toISOString(),
    createdAt: new Date().toISOString(),
  }

  const createMockLobby = (overrides?: Partial<LobbyContextValue>): LobbyContextValue => ({
    rooms: [],
    totalRooms: 1,
    maxRooms: 10,
    onlinePlayers: 2,
    activeRoom: baseRoom,
    isCreating: false,
    isCreatingAI: false,
    joiningRoomId: null,
    isCancelling: false,
    lobbyError: null,
    isRoomCapReached: false,
    createRoom: vi.fn(),
    createAIRoom: vi.fn(),
    joinRoom: vi.fn(),
    cancelRoom: vi.fn(),
    clearLobbyError: vi.fn(),
    readyState: { hostReady: true, guestReady: true },
    isTogglingReady: false,
    isLeavingRoom: false,
    toggleReady: vi.fn(),
    leaveRoom: vi.fn(),
    isFleetConfirmed: false,
    isOpponentConfirmed: false,
    ownFleet: [],
    placementDeadline: baseRoom.placementDeadline || null,
    submitFleet: vi.fn(),
    turnPlayerId: null,
    turnDeadline: null,
    isMyTurn: false,
    targetShots: new Map(),
    ownShots: new Map(),
    opponentSunkShips: [],
    ownSunkShips: [],
    recentEvents: [],
    gameOverResult: null,
    fireShot: vi.fn(),
    opponentDisconnectDeadline: null,
    serverRestartNotice: null,
    clearServerRestartNotice: vi.fn(),
    forfeitGame: vi.fn(),
    rematchStatus: 'idle',
    rematchCancelReason: null,
    acceptRematch: vi.fn(),
    declineRematch: vi.fn(),
    isReturningToRoom: false,
    returnToRoom: vi.fn(),
    returnToRoomStatus: 'idle',
    returnToRoomCancelReason: null,
    ...overrides,
  })

  const renderComponent = (lobbyValue: LobbyContextValue, sessionValue = baseSession) => {
    return render(
      <SessionContext.Provider value={sessionValue}>
        <LobbyContext.Provider value={lobbyValue}>
          <PlacementScreen />
        </LobbyContext.Provider>
      </SessionContext.Provider>,
    )
  }

  it('renders tactical 10×10 grid with headers and fleet dock', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    // Verify grid title and sector
    expect(screen.getByText('Battleship Combat')).toBeDefined()
    expect(screen.getByText(/Sector 123456/i)).toBeDefined()

    // Verify column headers A through J
    ;['A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I', 'J'].forEach((col) => {
      expect(screen.getAllByText(col).length).toBeGreaterThan(0)
    })

    // Verify all 5 ships in the fleet dock
    expect(screen.getByText('Carrier')).toBeDefined()
    expect(screen.getByText('Battleship')).toBeDefined()
    expect(screen.getByText('Cruiser')).toBeDefined()
    expect(screen.getByText('Submarine')).toBeDefined()
    expect(screen.getByText('Destroyer')).toBeDefined()

    // Confirm fleet button is initially disabled
    const confirmBtn = screen.getByRole('button', { name: /Place All Ships/i })
    expect(confirmBtn).toBeDefined()
    expect(confirmBtn.hasAttribute('disabled')).toBe(true)
  })

  it('allows selecting a ship and placing it on the grid via click', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    // Click Destroyer (2 cells) in dock
    const destroyerItem = screen.getByText('Destroyer')
    fireEvent.click(destroyerItem)

    // Cell B2 is column B (x=1), row 2 (y=1) -> button aria-label="Cell B2"
    const cellB2 = screen.getByRole('button', { name: 'Cell B2' })
    fireEvent.click(cellB2)

    // Cell B2 and C2 should now show 'D'
    expect(screen.getByRole('button', { name: /Cell B2, destroyer/i })).toBeDefined()
    expect(screen.getByRole('button', { name: /Cell C2, destroyer/i })).toBeDefined()

    // Ship count should update to 1/5
    expect(screen.getByText('1/5 Ships Deployed')).toBeDefined()
  })

  it('supports rotating orientation via button and R keyboard shortcut', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    const rotateBtn = screen.getByRole('button', { name: /Rotate/i })
    expect(rotateBtn.textContent).toContain('Rotate (R)')

    // Click rotate button -> toggles to Vertical, so Destroyer places at A1..A2
    fireEvent.click(rotateBtn)
    fireEvent.click(screen.getByText('Destroyer'))
    fireEvent.click(screen.getByRole('button', { name: 'Cell A1' }))
    expect(screen.getByRole('button', { name: /Cell A1, destroyer/i })).toBeDefined()
    expect(screen.getByRole('button', { name: /Cell A2, destroyer/i })).toBeDefined()

    // Press 'r' key -> toggles back to Horizontal, so Cruiser places at C1..E1
    fireEvent.keyDown(window, { key: 'r' })
    fireEvent.click(screen.getByText('Cruiser'))
    fireEvent.click(screen.getByRole('button', { name: 'Cell C1' }))
    expect(screen.getByRole('button', { name: /Cell C1, cruiser/i })).toBeDefined()
    expect(screen.getByRole('button', { name: /Cell D1, cruiser/i })).toBeDefined()
    expect(screen.getByRole('button', { name: /Cell E1, cruiser/i })).toBeDefined()
  })

  it('places all 5 ships on Randomize and enables Confirm Fleet', () => {
    const submitFleetMock = vi.fn()
    const lobby = createMockLobby({ submitFleet: submitFleetMock })
    renderComponent(lobby)

    // Click Randomize
    const randomizeBtn = screen.getByRole('button', { name: /Randomize/i })
    fireEvent.click(randomizeBtn)

    // All 5 ships placed
    expect(screen.getByText('5/5 Ships Deployed')).toBeDefined()

    // Confirm fleet button should now be enabled
    const confirmBtn = screen.getByRole('button', { name: /Confirm Fleet/i })
    expect(confirmBtn.hasAttribute('disabled')).toBe(false)

    // Click Confirm Fleet
    fireEvent.click(confirmBtn)
    expect(submitFleetMock).toHaveBeenCalledTimes(1)
    expect(submitFleetMock.mock.calls[0][0]).toHaveLength(5)
  })

  it('displays opponent confirmed status when opponent confirms', () => {
    const lobby = createMockLobby({ isOpponentConfirmed: true })
    renderComponent(lobby)

    expect(screen.getByText('Fleet Confirmed')).toBeDefined()
  })

  it('locks controls when self fleet is confirmed', () => {
    const lobby = createMockLobby({ isFleetConfirmed: true })
    renderComponent(lobby)

    // Confirm button shows confirmed state and is disabled
    const confirmedBadge = screen.getByRole('button', { name: /Fleet Confirmed/i })
    expect(confirmedBadge.hasAttribute('disabled')).toBe(true)

    // Rotate and randomize buttons are disabled
    const rotateBtn = screen.getByRole('button', { name: /Rotate/i })
    expect(rotateBtn.hasAttribute('disabled')).toBe(true)

    const randomizeBtn = screen.getByRole('button', { name: /Randomize/i })
    expect(randomizeBtn.hasAttribute('disabled')).toBe(true)
  })

  it('allows player to forfeit match via Leave Game confirmation modal', () => {
    const forfeitGameMock = vi.fn()
    const lobby = createMockLobby({ forfeitGame: forfeitGameMock })
    renderComponent(lobby)

    const leaveBtn = screen.getByRole('button', { name: /Leave Game/i })
    fireEvent.click(leaveBtn)

    expect(screen.getByText(/Leave Game \/ Forfeit Match\?/i)).toBeDefined()
    expect(screen.getByText(/Leaving during fleet deployment forfeits the match/i)).toBeDefined()

    const confirmBtn = screen.getByRole('button', { name: /Confirm Forfeit/i })
    fireEvent.click(confirmBtn)

    expect(forfeitGameMock).toHaveBeenCalledTimes(1)
  })

  it('renders opponent disconnect banner when opponent has disconnected', () => {
    const deadline = new Date(Date.now() + 50000).toISOString()
    const lobby = createMockLobby({ opponentDisconnectDeadline: deadline })
    renderComponent(lobby)

    expect(screen.getByText(/CONNECTION DROPPED/i)).toBeDefined()
    expect(screen.getByText(/Captain Bravo is offline/i)).toBeDefined()
  })

  it('supports selecting ship via number key, moving reticle via Arrow keys, and placing via Enter', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    // Select Destroyer via '5' key
    fireEvent.keyDown(window, { key: '5' })

    // Move reticle to B2 {x: 1, y: 1}
    fireEvent.keyDown(window, { key: 'ArrowRight' })
    fireEvent.keyDown(window, { key: 'ArrowDown' })

    // Place ship at B2 using Enter
    fireEvent.keyDown(window, { key: 'Enter' })

    // Verify cell B2 shows Destroyer placed
    const cellB2 = screen.getByLabelText(/Cell B2, destroyer/i)
    expect(cellB2).toBeDefined()
  })

  it('supports confirming fleet via C keyboard shortcut when fleet is complete', () => {
    const submitFleetMock = vi.fn()
    const lobby = createMockLobby({ submitFleet: submitFleetMock })
    renderComponent(lobby)

    // Randomize fleet first so all 5 ships are placed
    const randomizeBtn = screen.getByRole('button', { name: /Randomize/i })
    fireEvent.click(randomizeBtn)

    // Press 'C' key to confirm
    fireEvent.keyDown(window, { key: 'c' })

    expect(submitFleetMock).toHaveBeenCalledTimes(1)
  })

  it('places a selected ship when clicking on the grid gap area', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    fireEvent.click(screen.getByText('Destroyer'))

    const cellA1 = screen.getByRole('button', { name: 'Cell A1' })
    const matrix = cellA1.parentElement as HTMLElement
    vi.spyOn(matrix, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      right: 400,
      bottom: 400,
      width: 400,
      height: 400,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    })

    // Click directly on the matrix gap around C5 (x=2 -> [80..120), y=4 -> [160..200))
    fireEvent.mouseMove(matrix, { clientX: 98, clientY: 198 })
    fireEvent.click(matrix, { clientX: 98, clientY: 198 })

    expect(screen.getByRole('button', { name: /Cell C5, destroyer/i })).toBeDefined()
    expect(screen.getByRole('button', { name: /Cell D5, destroyer/i })).toBeDefined()
    expect(screen.getByText('1/5 Ships Deployed')).toBeDefined()
  })

  const dispatchPointer = (
    target: Window | Element,
    type: 'pointerdown' | 'pointermove' | 'pointerup' | 'pointercancel',
    props: {
      clientX: number
      clientY: number
      pointerId?: number
      button?: number
      pointerType?: string
    },
  ) => {
    const event = new MouseEvent(type, {
      bubbles: true,
      cancelable: true,
      clientX: props.clientX,
      clientY: props.clientY,
      button: props.button ?? 0,
    })
    Object.assign(event, {
      pointerId: props.pointerId ?? 1,
      pointerType: props.pointerType ?? 'mouse',
    })
    fireEvent(target, event)
  }

  it('supports pointer dragging and dropping on the grid gap area', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    const carrierDockItem = screen.getByText('Carrier').closest('[class*="rounded-xl"]') as HTMLElement

    const cellA1 = screen.getByRole('button', { name: 'Cell A1' })
    const matrix = cellA1.parentElement as HTMLElement
    vi.spyOn(matrix, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      right: 400,
      bottom: 400,
      width: 400,
      height: 400,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    })

    // Start pointer drag from Carrier in dock, move across threshold onto the gap at B3 (x=1, y=2)
    dispatchPointer(carrierDockItem, 'pointerdown', { clientX: 500, clientY: 200 })
    dispatchPointer(window, 'pointermove', { clientX: 60, clientY: 118 })
    dispatchPointer(window, 'pointerup', { clientX: 60, clientY: 118 })

    expect(screen.getByRole('button', { name: /Cell B3, carrier/i })).toBeDefined()
    expect(screen.getByRole('button', { name: /Cell F3, carrier/i })).toBeDefined()
    expect(screen.getByText('1/5 Ships Deployed')).toBeDefined()
  })

  it('ignores gap clicks when the fleet is already confirmed', () => {
    const lobby = createMockLobby({
      isFleetConfirmed: true,
      ownFleet: [
        { type: 'carrier', origin: { x: 0, y: 0 }, orientation: 'horizontal' },
        { type: 'battleship', origin: { x: 0, y: 1 }, orientation: 'horizontal' },
        { type: 'cruiser', origin: { x: 0, y: 2 }, orientation: 'horizontal' },
        { type: 'submarine', origin: { x: 0, y: 3 }, orientation: 'horizontal' },
        { type: 'destroyer', origin: { x: 0, y: 4 }, orientation: 'horizontal' },
      ],
    })
    renderComponent(lobby)

    const cellA1 = screen.getByRole('button', { name: /Cell A1, carrier/i })
    const matrix = cellA1.parentElement as HTMLElement
    const getRectSpy = vi.spyOn(matrix, 'getBoundingClientRect')

    fireEvent.click(matrix, { clientX: 100, clientY: 100 })
    expect(getRectSpy).not.toHaveBeenCalled()
  })

  it('allows dragging an already-placed ship directly from the grid and rotating with R mid-drag', () => {
    const lobby = createMockLobby()
    renderComponent(lobby)

    // Place Destroyer (2 cells) at B2..C2
    fireEvent.click(screen.getByText('Destroyer'))
    fireEvent.click(screen.getByRole('button', { name: 'Cell B2' }))

    const cellA1 = screen.getByRole('button', { name: 'Cell A1' })
    const matrix = cellA1.parentElement as HTMLElement
    vi.spyOn(matrix, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      right: 400,
      bottom: 400,
      width: 400,
      height: 400,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    })

    const cellC2 = screen.getByRole('button', { name: /Cell C2, destroyer/i })

    // Grab the second segment (C2, offset x=1 -> after R rotation offset becomes y=1)
    dispatchPointer(cellC2, 'pointerdown', { clientX: 100, clientY: 60 })
    // Move to E4 (x=4 -> [160..200), y=3 -> [120..160))
    dispatchPointer(window, 'pointermove', { clientX: 180, clientY: 140 })

    // Press R while dragging to rotate horizontal -> vertical
    fireEvent.keyDown(window, { key: 'r' })

    // Drop on E4: origin pivots to (4, 3 - 1) = (4, 2) vertical -> E3..E4
    dispatchPointer(window, 'pointerup', { clientX: 180, clientY: 140 })

    // Browsers emit a trailing click at the lowest common ancestor (matrix) after pointerup across cells;
    // ensure it is suppressed so the placed ship is not immediately re-selected in yellow.
    fireEvent.click(matrix, { clientX: 180, clientY: 140 })

    const cellE3 = screen.getByRole('button', { name: /Cell E3, destroyer/i })
    expect(cellE3).toBeDefined()
    expect(cellE3.className).not.toContain('border-amber-400/70')
    expect(screen.queryByText(/Selected:/i)).toBeNull()
    expect(screen.getByRole('button', { name: /Cell E4, destroyer/i })).toBeDefined()
    expect(screen.getByRole('button', { name: 'Cell B2' })).toBeDefined()
    expect(screen.getByText('1/5 Ships Deployed')).toBeDefined()
  })
})
