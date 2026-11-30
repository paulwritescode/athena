// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { loadStoredScope, saveStoredScope, scopePrefill, useViewScope, viewScopeKey } from './useViewScope'
const sent = vi.hoisted(() => ({ ids: [] as string[] }))
vi.mock('@/api', () => ({
  recordClient: { lookupRecords: async () => ({ items: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }] }) },
  workspaceClient: { getViewScope: async () => ({ recordTypeKey: 'party' }) },
  setViewScopeRecordId: (id: string) => { sent.ids.push(id) },
}))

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

describe('record hub scope', () => {
  const scope = useViewScope()
  beforeEach(async () => {
    scope.clear()
    localStorage.clear()
    sent.ids = []
    saveStoredScope('h', 'ana', 'a')
    await scope.load('ana', 'h')
  })
  it('loads the stored pick and says so', () => {
    expect(scope.loaded.value).toBe(true)
    expect(scope.selectedId.value).toBe('a')
  })
  it('scopes to the hub record without storing it and restores on leave', () => {
    scope.enterHub('b')
    expect(scope.hubActive.value).toBe(true)
    expect(scope.selectedId.value).toBe('b')
    expect(loadStoredScope('h', 'ana')).toBe('a')
    scope.leaveHub()
    expect(scope.hubActive.value).toBe(false)
    expect(scope.selectedId.value).toBe('a')
    expect(sent.ids.at(-1)).toBe('a')
  })
  it('keeps the first pick across hub to hub moves', () => {
    scope.enterHub('b')
    scope.enterHub('a')
    scope.leaveHub()
    expect(scope.selectedId.value).toBe('a')
    scope.enterHub('b')
    scope.enterHub('b')
    scope.leaveHub()
    expect(scope.selectedId.value).toBe('a')
  })
  it('does not bump the epoch when the hub record is already the pick', () => {
    const before = scope.epoch.value
    scope.enterHub('a')
    expect(scope.epoch.value).toBe(before)
    scope.leaveHub()
    expect(scope.epoch.value).toBe(before)
  })
  it('lets an explicit pick win over the restore and stores it', () => {
    scope.enterHub('b')
    scope.select('')
    expect(scope.hubActive.value).toBe(false)
    expect(scope.hubMove.value).toBe('')
    expect(loadStoredScope('h', 'ana')).toBe('')
    scope.leaveHub()
    expect(scope.selectedId.value).toBe('')
  })
  it('signals the hub move for a pick of another record', () => {
    scope.enterHub('a')
    scope.select('b')
    expect(scope.hubMove.value).toBe('b')
    expect(scope.selectedId.value).toBe('b')
  })
})
