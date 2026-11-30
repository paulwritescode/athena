import { describe, expect, it } from 'vitest'
import { buildRoutePath, parseRoutePath } from './routePaths'
import type { Page } from './types'

describe('route paths', () => {
  it.each([
    ['/build/ledger', { kind: 'build', page: 'ledger' }],
    ['/build/gallery', { kind: 'build', page: 'gallery' }],
    ['/view/task', { kind: 'records', recordType: 'task', record: '', related: '' }],
    ['/view/task/new', { kind: 'records', recordType: 'task', record: 'new', related: '' }],
    ['/view/task/01a1fbb8-8153', { kind: 'records', recordType: 'task', record: '01a1fbb8-8153', related: '' }],
    ['/view/-/queue', { kind: 'stub', page: 'queue' }],
    ['/view/-/count', { kind: 'stub', page: 'count' }],
    ['/view', { kind: 'view' }],
    ['/view/', { kind: 'view' }],
    ['/view/-', { kind: 'view' }],
    ['/view/-/nope', { kind: 'view' }],
  ])('parses %s', (pathname, expected) => {
    expect(parseRoutePath(pathname)).toEqual(expected)
  })

  it.each([['/'], [''], ['/build/nope'], ['/other/deep']])('leaves %s to the query fallback', (pathname) => {
    expect(parseRoutePath(pathname)).toBeNull()
  })

  it.each([
    ['/build/record-types', { kind: 'build', page: 'record-types' }],
    ['/build/labels', { kind: 'build', page: 'labels' }],
    ['/build/record-types/new', { kind: 'build', page: 'record-types', recordType: 'new' }],
    ['/build/record-types/invoice', { kind: 'build', page: 'record-types', recordType: 'invoice' }],
    ['/build/ledger/extra', { kind: 'build', page: 'ledger' }],
  ])('parses editor %s', (pathname, expected) => {
    expect(parseRoutePath(pathname)).toEqual(expected)
  })

  it('routes a Record Type keyed like a stub to its own records', () => {
    expect(parseRoutePath('/view/queue')).toEqual({ kind: 'records', recordType: 'queue', record: '', related: '' })
    expect(parseRoutePath('/view/count')).toEqual({ kind: 'records', recordType: 'count', record: '', related: '' })
  })

  it.each([
    ['build', 'ledger', '', '', '/build/ledger'],
    ['build', 'gallery', '', '', '/build/gallery'],
    ['view', 'overview', 'task', '', '/view/task'],
    ['view', 'overview', 'task', 'new', '/view/task/new'],
    ['view', 'overview', 'task', '01a1fbb8-8153', '/view/task/01a1fbb8-8153'],
    ['view', 'queue', '', '', '/view/-/queue'],
    ['view', 'count', '', '', '/view/-/count'],
    ['view', 'overview', '', '', '/view'],
    ['view', 'home', '', '', '/view'],
    ['view', 'home', 'task', '', '/view'],
  ])('builds %s', (mode, page, selected, record, expected) => {
    expect(buildRoutePath(mode as 'build' | 'view', page as Page, selected as string, record as string)).toBe(expected)
  })

  it.each([
    ['record-types', '', '/build/record-types'],
    ['labels', '', '/build/labels'],
    ['record-types', 'new', '/build/record-types/new'],
    ['record-types', 'invoice', '/build/record-types/invoice'],
    ['ledger', 'invoice', '/build/ledger'],
  ])('builds editor %s', (page, editor, expected) => {
    expect(buildRoutePath('build', page as Page, '', '', editor)).toBe(expected)
  })
})
describe('record hub address', () => {
  it('reads the related segment after a record id', () => {
    expect(parseRoutePath('/view/party/abc/ticket')).toEqual({ kind: 'records', recordType: 'party', record: 'abc', related: 'ticket' })
  })
  it('gives the new form no related segment', () => {
    expect(parseRoutePath('/view/party/new/ticket')).toEqual({ kind: 'records', recordType: 'party', record: 'new', related: '' })
  })
  it('round trips the related segment', () => {
    const path = buildRoutePath('view', 'overview', 'party', 'abc', '', 'ticket')
    expect(path).toBe('/view/party/abc/ticket')
    expect(parseRoutePath(path)).toMatchObject({ record: 'abc', related: 'ticket' })
  })
  it('drops a related segment with no record or on the new form', () => {
    expect(buildRoutePath('view', 'overview', 'party', '', '', 'ticket')).toBe('/view/party')
    expect(buildRoutePath('view', 'overview', 'party', 'new', '', 'ticket')).toBe('/view/party/new')
  })
})
