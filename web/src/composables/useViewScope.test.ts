// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { loadStoredScope, saveStoredScope, scopePrefill, viewScopeKey } from './useViewScope'

function memory(): Storage {
  const data = new Map<string, string>()
  return {
    get length() { return data.size },
    clear: () => data.clear(),
    getItem: (key) => data.get(key) ?? null,
    key: (index) => [...data.keys()][index] ?? null,
    removeItem: (key) => { data.delete(key) },
    setItem: (key, value) => { data.set(key, value) },
  }
}

describe('view scope storage', () => {
  it('keeps one pick per origin and person', () => {
    const storage = memory()
    saveStoredScope('localhost:3000', 'ana', 'c1', storage)
    saveStoredScope('localhost:3000', 'bo', 'c2', storage)
    expect(loadStoredScope('localhost:3000', 'ana', storage)).toBe('c1')
    expect(loadStoredScope('localhost:3000', 'bo', storage)).toBe('c2')
    expect(loadStoredScope('localhost:3001', 'ana', storage)).toBe('')
    expect(viewScopeKey('h', '')).toBe('athena-scope:h:shared')
  })

  it('forgets the pick when All is chosen', () => {
    const storage = memory()
    saveStoredScope('h', 'ana', 'c1', storage)
    saveStoredScope('h', 'ana', '', storage)
    expect(loadStoredScope('h', 'ana', storage)).toBe('')
  })
})

describe('scopePrefill', () => {
  const type = {
    fields: [
      { name: 'client', label: 'Client', type: 'Link' as const, required: false, target_record_type: 'client' },
      { name: 'owner', label: 'Owner', type: 'Link' as const, required: false, target_record_type: 'person' },
      { name: 'name', label: 'Name', type: 'Text' as const, required: false },
    ],
  }

  it('fills only Link fields that point at the scope type', () => {
    expect(scopePrefill(type, 'client', 'c1')).toEqual({ client: 'c1' })
  })

  it('leaves a field that already has a value and does nothing under All', () => {
    expect(scopePrefill(type, 'client', 'c1', { client: 'c9' })).toEqual({})
    expect(scopePrefill(type, 'client', '')).toEqual({})
    expect(scopePrefill(type, '', 'c1')).toEqual({})
  })
})
