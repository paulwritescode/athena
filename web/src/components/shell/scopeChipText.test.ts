import { describe, expect, it } from 'vitest'
import { chipPhrases, filterChipText } from './scopeChipText'
describe('scope chip words', () => {
  it('says the type name and All, never Scope', () => {
    const p = chipPhrases('Event', '', false)
    expect(`${p.type}: ${p.value}`).toBe('Event: All')
    expect(p.all).toBe('All events')
    expect(chipPhrases('Company', '', false).viewing).toBe('Viewing companies')
    expect(JSON.stringify(p)).not.toMatch(/scope/i)
  })
  it('names the lock in a hub', () => {
    expect(chipPhrases('Event', 'Wedding', true).aria).toContain('You are on the page of Wedding')
  })
  it('says whether a page is narrowed', () => {
    expect(filterChipText('Event', '', true, 5)).toBe('')
    expect(filterChipText('Event', 'Wedding', true, 1200)).toBe('Not narrowed by Wedding: showing all 1,200')
    expect(filterChipText('Event', 'Wedding', false, 3)).toBe('Showing Wedding only')
  })
})
