import { useCallback, useEffect, useMemo, useState } from 'react'
import { Coord, Orientation, PlacedShip, ShipType } from '../../types/protocol'
import {
  SHIP_SIZES,
  generateRandomFleet,
  getShipCells,
  isShipInBounds,
  isValidPlacement,
  validateCompleteFleet,
} from '../../utils/placement'

export interface HoverPreview {
  cells: Coord[]
  valid: boolean
  inBounds: boolean
  ship: PlacedShip
}

export interface UsePlacementFleetOptions {
  isFleetConfirmed: boolean
  /** Fleet echoed by the server (auto-confirm or reconnect); replaces local ships when non-empty. */
  serverFleet: PlacedShip[]
  submitFleet: (ships: PlacedShip[]) => void
  syncDraftFleet?: (ships: PlacedShip[]) => void
  /** Cell used for the placement preview while navigating by keyboard, else null. */
  keyboardCoord: Coord | null
}

/** Local fleet-placement state machine: selection, rotation, drag/drop, preview and draft sync. */
export function usePlacementFleet({
  isFleetConfirmed,
  serverFleet,
  submitFleet,
  syncDraftFleet,
  keyboardCoord,
}: UsePlacementFleetOptions) {
  const [ships, setShips] = useState<PlacedShip[]>([])
  const [selectedShipType, setSelectedShipType] = useState<ShipType | null>(null)
  const [currentOrientation, setCurrentOrientation] = useState<Orientation>('horizontal')
  const [draggedShipType, setDraggedShipType] = useState<ShipType | null>(null)
  const [dragOffset, setDragOffset] = useState<Coord>({ x: 0, y: 0 })
  const [hoveredCoord, setHoveredCoordState] = useState<Coord | null>(null)

  const setHoveredCoord = useCallback((coord: Coord | null) => {
    setHoveredCoordState((prev) => {
      if (prev === null && coord === null) return prev
      if (prev && coord && prev.x === coord.x && prev.y === coord.y) return prev
      return coord
    })
  }, [])

  useEffect(() => {
    if (serverFleet && serverFleet.length > 0) {
      setShips(serverFleet)
    }
  }, [serverFleet])

  const occupiedCellMap = useMemo(() => {
    const map = new Map<string, { ship: PlacedShip; index: number }>()
    ships.forEach((s) => {
      getShipCells(s.origin, SHIP_SIZES[s.type], s.orientation).forEach((c, idx) => {
        map.set(`${c.x},${c.y}`, { ship: s, index: idx })
      })
    })
    return map
  }, [ships])

  const placedShipTypes = useMemo(() => new Set(ships.map((s) => s.type)), [ships])
  const isFleetComplete = useMemo(() => validateCompleteFleet(ships).valid, [ships])

  const activeShipTypeForPreview = draggedShipType || selectedShipType
  const activePreviewCoord = hoveredCoord || (selectedShipType && keyboardCoord ? keyboardCoord : null)
  const hoverPreview = useMemo<HoverPreview | null>(() => {
    if (!activePreviewCoord || !activeShipTypeForPreview || isFleetConfirmed) {
      return null
    }
    const origin: Coord = draggedShipType
      ? {
          x: activePreviewCoord.x - dragOffset.x,
          y: activePreviewCoord.y - dragOffset.y,
        }
      : activePreviewCoord
    const size = SHIP_SIZES[activeShipTypeForPreview]
    const inBounds = isShipInBounds(origin, size, currentOrientation)
    const ship: PlacedShip = {
      type: activeShipTypeForPreview,
      origin,
      orientation: currentOrientation,
    }
    return {
      cells: inBounds ? getShipCells(origin, size, currentOrientation) : [],
      valid: isValidPlacement(ship, ships),
      inBounds,
      ship,
    }
  }, [
    activePreviewCoord,
    activeShipTypeForPreview,
    currentOrientation,
    dragOffset,
    draggedShipType,
    isFleetConfirmed,
    ships,
  ])

  const previewCellMap = useMemo(() => {
    const map = new Map<string, boolean>()
    hoverPreview?.cells.forEach((c) => map.set(`${c.x},${c.y}`, hoverPreview.valid))
    return map
  }, [hoverPreview])

  /** Applies a new fleet locally and mirrors it to the server as a draft. */
  const commitShips = useCallback(
    (next: PlacedShip[]) => {
      setShips(next)
      syncDraftFleet?.(next)
    },
    [syncDraftFleet],
  )

  const handleRotate = useCallback(() => {
    if (isFleetConfirmed) return

    const nextOrientation: Orientation =
      currentOrientation === 'horizontal' ? 'vertical' : 'horizontal'
    setCurrentOrientation(nextOrientation)

    if (draggedShipType) {
      // Pivot the grabbed cell offset around the ship's origin instead of mutating its prior slot mid-drag.
      setDragOffset((prev) => ({ x: prev.y, y: prev.x }))
      return
    }

    // A placed ship that is selected rotates in place when the result is still valid.
    if (selectedShipType && placedShipTypes.has(selectedShipType)) {
      const existing = ships.find((s) => s.type === selectedShipType)
      if (existing) {
        const candidate: PlacedShip = { ...existing, orientation: nextOrientation }
        if (isValidPlacement(candidate, ships)) {
          commitShips(ships.map((s) => (s.type === selectedShipType ? candidate : s)))
        }
      }
    }
  }, [
    isFleetConfirmed,
    currentOrientation,
    draggedShipType,
    selectedShipType,
    placedShipTypes,
    ships,
    commitShips,
  ])

  const placeShipAt = useCallback(
    (type: ShipType, coord: Coord, orientation: Orientation) => {
      if (isFleetConfirmed) return false
      const candidate: PlacedShip = { type, origin: coord, orientation }
      if (!isValidPlacement(candidate, ships)) {
        return false
      }
      commitShips([...ships.filter((s) => s.type !== type), candidate])
      setSelectedShipType(null)
      setDraggedShipType(null)
      return true
    },
    [isFleetConfirmed, ships, commitShips],
  )

  /** Tap-to-place with a selected ship, otherwise select the ship under the cell. */
  const handleCellClick = useCallback(
    (x: number, y: number) => {
      if (isFleetConfirmed) return
      const occupied = occupiedCellMap.get(`${x},${y}`)

      if (selectedShipType) {
        if (placeShipAt(selectedShipType, { x, y }, currentOrientation)) return
      }

      if (occupied) {
        setSelectedShipType(occupied.ship.type)
        setCurrentOrientation(occupied.ship.orientation)
      } else {
        setSelectedShipType(null)
      }
    },
    [isFleetConfirmed, occupiedCellMap, selectedShipType, placeShipAt, currentOrientation],
  )

  const handleConfirm = useCallback(() => {
    if (isFleetConfirmed || !isFleetComplete) return
    submitFleet(ships)
  }, [isFleetConfirmed, isFleetComplete, submitFleet, ships])

  const handleRemoveShip = (type: ShipType) => {
    if (isFleetConfirmed) return
    commitShips(ships.filter((s) => s.type !== type))
    if (selectedShipType === type) {
      setSelectedShipType(null)
    }
  }

  const handleRandomize = () => {
    if (isFleetConfirmed) return
    commitShips(generateRandomFleet())
    setSelectedShipType(null)
  }

  const handleReset = () => {
    if (isFleetConfirmed) return
    commitShips([])
    setSelectedShipType(null)
  }

  /** Dock entry click: toggle selection, adopting the orientation of an already placed ship. */
  const handleDockClick = (type: ShipType) => {
    if (isFleetConfirmed) return
    const placed = ships.find((s) => s.type === type)
    setSelectedShipType(selectedShipType === type ? null : type)
    if (placed) {
      setCurrentOrientation(placed.orientation)
    }
  }

  const startShipDrag = useCallback(
    (type: ShipType, grabCoord?: Coord) => {
      if (isFleetConfirmed) return
      const placed = ships.find((s) => s.type === type)
      if (placed) {
        setCurrentOrientation(placed.orientation)
      }
      setDraggedShipType(type)
      setSelectedShipType(type)
      setDragOffset(
        placed && grabCoord
          ? { x: grabCoord.x - placed.origin.x, y: grabCoord.y - placed.origin.y }
          : { x: 0, y: 0 },
      )
    },
    [isFleetConfirmed, ships],
  )

  const cancelShipDrag = useCallback(() => {
    setDraggedShipType(null)
    setDragOffset({ x: 0, y: 0 })
    setHoveredCoord(null)
  }, [setHoveredCoord])

  const finishShipDrag = useCallback(
    (dropCoord: Coord | null) => {
      if (draggedShipType && dropCoord) {
        placeShipAt(
          draggedShipType,
          { x: dropCoord.x - dragOffset.x, y: dropCoord.y - dragOffset.y },
          currentOrientation,
        )
      }
      setDraggedShipType(null)
      setDragOffset({ x: 0, y: 0 })
      setHoveredCoord(null)
    },
    [draggedShipType, dragOffset, currentOrientation, placeShipAt, setHoveredCoord],
  )

  return {
    ships,
    selectedShipType,
    setSelectedShipType,
    currentOrientation,
    draggedShipType,
    dragOffset,
    setHoveredCoord,
    occupiedCellMap,
    isFleetComplete,
    hoverPreview,
    previewCellMap,
    handleRotate,
    handleCellClick,
    handleConfirm,
    handleRemoveShip,
    handleRandomize,
    handleReset,
    handleDockClick,
    startShipDrag,
    finishShipDrag,
    cancelShipDrag,
  }
}
