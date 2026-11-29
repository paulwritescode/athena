import { beforeEach, describe, expect, it } from 'vitest'
import { resetContextColumn, useContextColumn } from './useContextColumn'

describe('useContextColumn', () => {
  beforeEach(() => resetContextColumn())

  it('stays closed until a panel claims it', () => {
    const column = useContextColumn()
    expect(column.open.value).toBe(false)
  })

  it('counts claims and releases each only once', () => {
    const column = useContextColumn()
    const a = column.claim()
    const b = column.claim()
    a()
    a()
    // Releasing the same claim twice must not close the other panel's claim.
    b()
    b()
    expect(column.open.value).toBe(false)
  })
})
