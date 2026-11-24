import { describe, it, expect } from 'vitest'
import { formatMatchDuration } from './formatDuration'

describe('formatMatchDuration', () => {
  it('formats seconds-only durations', () => {
    expect(formatMatchDuration(0)).toBe('0s')
    expect(formatMatchDuration(45)).toBe('45s')
  })

  it('formats minute and second durations with padded seconds', () => {
    expect(formatMatchDuration(60)).toBe('1m 00s')
    expect(formatMatchDuration(185)).toBe('3m 05s')
    expect(formatMatchDuration(245)).toBe('4m 05s')
  })

  it('formats hour durations with padded minutes and seconds', () => {
    expect(formatMatchDuration(3725)).toBe('1h 02m 05s')
  })

  it('rounds fractional seconds and clamps negative values to 0s', () => {
    expect(formatMatchDuration(12.6)).toBe('13s')
    expect(formatMatchDuration(-10)).toBe('0s')
  })
})
