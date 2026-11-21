import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Coord, ShipType } from '../../types/protocol'
import { resolveGridCoordIfInside } from '../../utils/placement'

export interface PointerPosition {
  x: number
  y: number
}

export interface UseShipPointerDragOptions {
  enabled: boolean
  matrixRef: React.RefObject<HTMLDivElement | null>
  draggedShipType: ShipType | null
  onStartDrag: (type: ShipType, grabCoord?: Coord) => void
  onHoverGrid: (coord: Coord | null) => void
  onDropGrid: (coord: Coord | null) => void
  onCancelDrag: () => void
  onPointerDragActivate?: () => void
}

interface PendingDrag {
  type: ShipType
  grabCoord?: Coord
  startX: number
  startY: number
  pointerId: number
  active: boolean
}

const DRAG_ACTIVATION_THRESHOLD_PX = 5

/**
 * Pointer-based ship drag controller so keyboard shortcuts (like pressing R to rotate)
 * continue firing mid-drag without being blocked by native HTML5 OS drag loops.
 */
export function useShipPointerDrag({
  enabled,
  matrixRef,
  draggedShipType,
  onStartDrag,
  onHoverGrid,
  onDropGrid,
  onCancelDrag,
  onPointerDragActivate,
}: UseShipPointerDragOptions) {
  const [dragPointerPos, setDragPointerPos] = useState<PointerPosition | null>(null)
  const pendingRef = useRef<PendingDrag | null>(null)
  const suppressClickRef = useRef(false)

  const suppressTimerRef = useRef<number | null>(null)

  const latestRef = useRef({
    matrixRef,
    onStartDrag,
    onHoverGrid,
    onDropGrid,
    onCancelDrag,
    onPointerDragActivate,
  })

  useLayoutEffect(() => {
    latestRef.current = {
      matrixRef,
      onStartDrag,
      onHoverGrid,
      onDropGrid,
      onCancelDrag,
      onPointerDragActivate,
    }
  })

  const clearSuppressTimer = useCallback(() => {
    if (suppressTimerRef.current !== null) {
      window.clearTimeout(suppressTimerRef.current)
      suppressTimerRef.current = null
    }
  }, [])

  useEffect(() => {
    if (!enabled || (pendingRef.current?.active && !draggedShipType)) {
      pendingRef.current = null
      setDragPointerPos(null)
    }
  }, [enabled, draggedShipType])

  useEffect(() => {
    if (!enabled) return

    const resolveCoord = (clientX: number, clientY: number): Coord | null => {
      const rect = latestRef.current.matrixRef.current?.getBoundingClientRect()
      return rect ? resolveGridCoordIfInside(clientX, clientY, rect) : null
    }

    const handlePointerMove = (e: PointerEvent) => {
      const pending = pendingRef.current
      if (!pending || e.pointerId !== pending.pointerId) return

      if (!pending.active) {
        if (Math.hypot(e.clientX - pending.startX, e.clientY - pending.startY) < DRAG_ACTIVATION_THRESHOLD_PX) {
          return
        }
        pending.active = true
        latestRef.current.onPointerDragActivate?.()
        latestRef.current.onStartDrag(pending.type, pending.grabCoord)
      }

      setDragPointerPos({ x: e.clientX, y: e.clientY })
      latestRef.current.onHoverGrid(resolveCoord(e.clientX, e.clientY))
    }

    const handlePointerUp = (e: PointerEvent) => {
      const pending = pendingRef.current
      if (!pending || e.pointerId !== pending.pointerId) return

      const wasActive = pending.active
      pendingRef.current = null
      setDragPointerPos(null)

      if (wasActive) {
        // Suppress the trailing click emitted at the source or LCA element after pointerup.
        // Microtasks run before the browser's click task, so intercept in capture phase with a macrotask fallback.
        suppressClickRef.current = true
        clearSuppressTimer()
        suppressTimerRef.current = window.setTimeout(() => {
          suppressClickRef.current = false
          suppressTimerRef.current = null
        }, 0)
        latestRef.current.onDropGrid(resolveCoord(e.clientX, e.clientY))
      }
    }

    const handleClickCapture = (e: MouseEvent) => {
      if (!suppressClickRef.current) return
      suppressClickRef.current = false
      clearSuppressTimer()
      e.preventDefault()
      e.stopPropagation()
    }

    const handlePointerCancel = (e: PointerEvent) => {
      const pending = pendingRef.current
      if (!pending || e.pointerId !== pending.pointerId) return

      const wasActive = pending.active
      pendingRef.current = null
      setDragPointerPos(null)
      if (wasActive) {
        latestRef.current.onCancelDrag()
      }
    }

    window.addEventListener('pointermove', handlePointerMove)
    window.addEventListener('pointerup', handlePointerUp)
    window.addEventListener('pointercancel', handlePointerCancel)
    window.addEventListener('click', handleClickCapture, true)
    return () => {
      clearSuppressTimer()
      window.removeEventListener('pointermove', handlePointerMove)
      window.removeEventListener('pointerup', handlePointerUp)
      window.removeEventListener('pointercancel', handlePointerCancel)
      window.removeEventListener('click', handleClickCapture, true)
    }
  }, [enabled, clearSuppressTimer])

  const beginPointerTrack = useCallback(
    (type: ShipType, e: React.PointerEvent, grabCoord?: Coord) => {
      if (!enabled) return
      if (e.pointerType === 'mouse' && e.button !== 0) return
      suppressClickRef.current = false
      clearSuppressTimer()
      pendingRef.current = {
        type,
        grabCoord,
        startX: e.clientX,
        startY: e.clientY,
        pointerId: e.pointerId,
        active: false,
      }
    },
    [enabled, clearSuppressTimer],
  )

  const consumeSuppressedClick = useCallback(() => {
    if (!suppressClickRef.current) return false
    suppressClickRef.current = false
    return true
  }, [])

  return {
    dragPointerPos,
    beginPointerTrack,
    consumeSuppressedClick,
  }
}
