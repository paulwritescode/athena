import { beforeEach, describe, expect, it, vi } from 'vitest'

const getRecordSummary = vi.fn()
vi.mock('./api', () => ({ recordClient: { getRecordSummary: (...args: unknown[]) => getRecordSummary(...args), lookupRecords: vi.fn() } }))

import { forgetLabels, forgetSummaries, getRecordSummary as summaryOf, peekRecordSummary } from './lookup'

const reply = { record: { id: 'a' }, related: [] }

describe('record summary store', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    getRecordSummary.mockReset()
    getRecordSummary.mockResolvedValue(reply)
    forgetLabels('thing')
  })

  it('answers a second ask for the same record without a request', async () => {
    await summaryOf('thing', 'a')
    expect(await summaryOf('thing', 'a')).toBe(reply)
    expect(getRecordSummary).toHaveBeenCalledTimes(1)
    expect(peekRecordSummary('thing', 'a')).toBe(reply)
  })

  it('shares one request between concurrent asks', async () => {
    await Promise.all([summaryOf('thing', 'a'), summaryOf('thing', 'a')])
    expect(getRecordSummary).toHaveBeenCalledTimes(1)
  })

  it('asks again after the time to live', async () => {
    await summaryOf('thing', 'a')
    vi.advanceTimersByTime(30_001)
    expect(peekRecordSummary('thing', 'a')).toBeUndefined()
    await summaryOf('thing', 'a')
    expect(getRecordSummary).toHaveBeenCalledTimes(2)
  })

  it('aborts the request when the only caller leaves', () => {
    getRecordSummary.mockReturnValue(new Promise(() => {}))
    const caller = new AbortController()
    void summaryOf('thing', 'b', caller.signal)
    const sent = getRecordSummary.mock.calls[0]![1].signal as AbortSignal
    caller.abort()
    expect(sent.aborted).toBe(true)
  })

  it('keeps the request while another caller waits', () => {
    getRecordSummary.mockReturnValue(new Promise(() => {}))
    const first = new AbortController()
    void summaryOf('thing', 'c', first.signal)
    void summaryOf('thing', 'c')
    first.abort()
    expect((getRecordSummary.mock.calls[0]![1].signal as AbortSignal).aborted).toBe(false)
  })

  it('forgets the summaries of a type after a write', async () => {
    await summaryOf('thing', 'a')
    forgetLabels('thing')
    expect(peekRecordSummary('thing', 'a')).toBeUndefined()
  })
})
describe('forgetSummaries', () => {
  it('drops every kept summary, whatever its type', async () => {
    getRecordSummary.mockResolvedValue({ recordTypeKey: 'order', id: '1' })
    await summaryOf('order', '1')
    await summaryOf('item', '2')
    expect(peekRecordSummary('order', '1')).toBeDefined()
    forgetSummaries()
    expect(peekRecordSummary('order', '1')).toBeUndefined()
    expect(peekRecordSummary('item', '2')).toBeUndefined()
  })
})
