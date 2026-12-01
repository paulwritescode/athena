import { describe, expect, it } from 'vitest'
import { ACTIVITY_LIMIT, clip, collapse, tidyActivity, type ActivityInput, type ActivityWords } from './activityText'
const words: ActivityWords = {
  labelOf: (field) => ({ notes: 'Notes', name: 'Name', city: 'City' })[field] ?? field,
  valueOf: (_field, value) => value,
  verbs: { created: 'created this record', submitted: 'submitted this record' },
}
const edit = (at: string, field: string, from: string, to: string, actor = 'Amina'): ActivityInput => ({ action: 'updated', actor, at, changedFields: [field], changes: [{ field, oldValue: from, newValue: to, masked: false }] })
describe('clip and collapse', () => {
  it('collapses whitespace and cuts with an ellipsis', () => {
    expect(collapse('  a \n\n b\t c ')).toBe('a b c')
    expect(clip('short')).toBe('short')
    const out = clip('x'.repeat(100))
    expect(out.length).toBeLessThanOrEqual(40)
    expect(out.endsWith('…')).toBe(true)
  })
})
describe('tidyActivity', () => {
  it('names short values and never prints a long one', () => {
    const long = 'Welcome all'.repeat(25)
    const [short, big] = tidyActivity([edit('2026-01-01T10:00:00Z', 'name', 'Acme', 'Acme Ltd'), edit('2026-01-01T09:00:00Z', 'notes', 'Welcome all', long)], words)
    expect(short!.text).toBe('changed Name from Acme to Acme Ltd')
    expect(big!.text).toBe('edited Notes')
    expect(big!.clipped).toBe(true)
    expect(big!.full[0]).toContain(long)
    expect(big!.text.length).toBeLessThan(40)
  })
  it('clips each side and flattens line breaks', () => {
    const [line] = tidyActivity([edit('2026-01-01T10:00:00Z', 'city', 'Nairobi\n\nWest', 'Mombasa')], words)
    expect(line!.text).toBe('changed City from Nairobi West to Mombasa')
  })
  it('merges same-person edits of one field within 60 seconds', () => {
    const lines = tidyActivity([
      edit('2026-01-01T10:00:50Z', 'name', 'Acme B', 'Acme C'),
      edit('2026-01-01T10:00:20Z', 'name', 'Acme A', 'Acme B'),
      edit('2026-01-01T10:00:00Z', 'name', 'Acme', 'Acme A'),
    ], words)
    expect(lines).toHaveLength(1)
    expect(lines[0]!.text).toBe('changed Name from Acme to Acme C')
    expect(lines[0]!.at).toBe('2026-01-01T10:00:50Z')
  })
  it('keeps edits apart when the person, the field or the gap differs', () => {
    expect(tidyActivity([edit('2026-01-01T10:00:30Z', 'name', 'b', 'c', 'Zed'), edit('2026-01-01T10:00:00Z', 'name', 'a', 'b')], words)).toHaveLength(2)
    expect(tidyActivity([edit('2026-01-01T10:00:30Z', 'city', 'b', 'c'), edit('2026-01-01T10:00:00Z', 'name', 'a', 'b')], words)).toHaveLength(2)
    expect(tidyActivity([edit('2026-01-01T10:02:00Z', 'name', 'b', 'c'), edit('2026-01-01T10:00:00Z', 'name', 'a', 'b')], words)).toHaveLength(2)
  })
  it('uses plain verbs for other actions', () => {
    const [created] = tidyActivity([{ action: 'created', actor: 'Amina', at: '2026-01-01T10:00:00Z', changes: [], changedFields: [] }], words)
    expect(created!.text).toBe('created this record')
    expect(created!.kind).toBe('created')
  })
  it('limits the list to five lines', () => {
    expect(ACTIVITY_LIMIT).toBe(5)
  })
})
