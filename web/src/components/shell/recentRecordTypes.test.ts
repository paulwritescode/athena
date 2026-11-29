import { describe, expect, it } from 'vitest'
import { loadRecentTypes, pushRecentType, recentTypesKey, saveRecentTypes } from './recentRecordTypes'

describe('recent record types', () => {
  it('puts the newest first, drops repeats and keeps four', () => {
    let list: string[] = []
    for (const name of ['a', 'b', 'c', 'd', 'e', 'c']) list = pushRecentType(list, name)
    expect(list).toEqual(['c', 'e', 'd', 'b'])
  })

  it('ignores an empty name', () => {
    expect(pushRecentType(['a'], '')).toEqual(['a'])
  })

  it('round-trips per user and survives bad data', () => {
    const data: Record<string, string> = {}
    const store = { getItem: (k: string) => data[k] ?? null, setItem: (k: string, v: string) => { data[k] = v } }
    saveRecentTypes('amina', ['x', 'y'], store)
    expect(loadRecentTypes('amina', store)).toEqual(['x', 'y'])
    expect(loadRecentTypes('other', store)).toEqual([])
    data[recentTypesKey('amina')] = '{not json'
    expect(loadRecentTypes('amina', store)).toEqual([])
    data[recentTypesKey('amina')] = '[1,"a"]'
    expect(loadRecentTypes('amina', store)).toEqual(['a'])
  })
})
