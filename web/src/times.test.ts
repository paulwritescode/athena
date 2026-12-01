import { describe, expect, it } from 'vitest'
import { formatWhen, formatWhenFull, newestFirst, relativeTime } from './times'

function iso(year: number, month: number, day: number, hour = 13, minute = 36): string {
  return new Date(year, month - 1, day, hour, minute).toISOString()
}

describe('formatWhen', () => {
  it('reads today with the time', () => {
    const now = new Date(2026, 10, 21, 18, 5)
    expect(formatWhen(new Date(2026, 10, 21, 13, 36).toISOString(), now)).toMatch(/^Today \d{1,2}:\d{2}/)
  })

  it('reads yesterday bare', () => {
    const now = new Date(2026, 10, 21, 18, 5)
    expect(formatWhen(iso(2026, 11, 20), now)).toBe('Yesterday')
  })

  it('reads older and future dates as day month year', () => {
    const now = new Date(2026, 10, 21, 18, 5)
    const past = formatWhen(iso(2026, 10, 5), now)
    expect(past).toMatch(/^5 \S+ 2026$/)
    const future = formatWhen(iso(2026, 11, 28), now)
    expect(future).toMatch(/^28 \S+ 2026$/)
  })

  it('returns empty for empty or invalid input', () => {
    expect(formatWhen('')).toBe('')
    expect(formatWhen('not-a-date')).toBe('')
    expect(formatWhenFull('')).toBe('')
  })
})

describe('formatWhenFull', () => {
  it('carries seconds', () => {
    const full = formatWhenFull(iso(2026, 11, 21))
    expect(full).toMatch(/\d{1,2}:\d{2}:\d{2}/)
  })
})
describe('relativeTime', () => {
  const now = new Date('2026-11-30T12:00:00Z')
  const ago = (ms: number) => new Date(now.getTime() - ms).toISOString()
  const MIN = 60_000, HOUR = 60 * MIN, DAY = 24 * HOUR
  it('reads as the short form the activity lines use', () => {
    expect(relativeTime(ago(10_000), now)).toBe('just now')
    expect(relativeTime(ago(5 * MIN), now)).toBe('5m ago')
    expect(relativeTime(ago(3 * HOUR), now)).toBe('3h ago')
    expect(relativeTime(ago(18 * DAY), now)).toBe('18d ago')
    expect(relativeTime(ago(4 * DAY), now)).toBe('4d ago')
    expect(relativeTime(ago(49 * DAY), now)).toBe('7w ago')
    expect(relativeTime(ago(75 * DAY), now)).toBe('3mo ago')
    expect(relativeTime(ago(800 * DAY), now)).toBe('2y ago')
  })
  it('treats the future and bad input quietly', () => {
    expect(relativeTime(new Date(now.getTime() + HOUR).toISOString(), now)).toBe('just now')
    expect(relativeTime('', now)).toBe('')
    expect(relativeTime('nope', now)).toBe('')
  })
})
describe('newestFirst', () => {
  const event = (at: string, revision: number) => ({ at, revision })
  it('puts the latest event at the top whatever order they arrive in', () => {
    const early = event('2026-11-30T08:00:00Z', 1)
    const late = event('2026-11-30T13:00:00Z', 2)
    expect(newestFirst([early, late])).toEqual([late, early])
    expect(newestFirst([late, early])).toEqual([late, early])
  })
  it('breaks a tie by revision and leaves the input alone', () => {
    const a = event('2026-11-30T08:00:00Z', 1)
    const b = event('2026-11-30T08:00:00Z', 2)
    const input = [a, b]
    expect(newestFirst(input)).toEqual([b, a])
    expect(input).toEqual([a, b])
  })
})
