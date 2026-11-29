// Shared settle helpers (G7.7 desk): an exact port of the server splitter
// (internal/types/allocate.go) so the panel shows the computed split before
// Apply, plus the decimal and error words the sheet renders. The server
// always allocates authoritatively; this module only previews.
const SCALE = 6

/** Parses a decimal string to integer minor units at scale, like the server's rescale-then-split. */
export function parseDecimalUnits(value: string, scale: number): bigint {
  const text = value.trim()
  const match = /^([+-]?)(\d+)(?:\.(\d+))?$/.exec(text)
  if (!match) throw new Error(`settle: ${JSON.stringify(value)} is not a decimal amount`)
  const [, sign, whole, fraction = ''] = match
  if (fraction.length > scale) throw new Error(`settle: ${JSON.stringify(value)} needs more than ${scale} decimal places`)
  const units = BigInt(whole + fraction.padEnd(scale, '0'))
  return sign === '-' ? -units : units
}

/** Formats minor units at scale as an exact decimal string. */
export function formatUnits(units: bigint, scale: number): string {
  const sign = units < 0n ? '-' : ''
  const digits = (units < 0n ? -units : units).toString().padStart(scale + 1, '0')
  return `${sign}${digits.slice(0, -scale)}.${digits.slice(-scale)}`
}

/** Trims an exact decimal for display and inputs ("100.000000" -> "100"). */
export function trimAmount(value: string): string {
  if (!value.includes('.')) return value
  return value.replace(/\.?0+$/, '') || '0'
}

/** True for empty and zero amounts, which render as a dash. */
export function isZeroAmount(value: string): boolean {
  const text = value.trim()
  return text === '' || /^-?0+(\.0+)?$/.test(text)
}

/**
 * Splits a total across weights largest-remainder, ties to the lowest
 * index — the exact behavior of types.AllocateUnits. Throws on empty,
 * all-zero or negative weights.
 */
export function allocateUnits(total: bigint, weights: bigint[]): bigint[] {
  if (weights.length === 0) throw new Error('settle: allocation needs at least one weight')
  const sum = weights.reduce((acc, weight) => acc + weight, 0n)
  if (weights.some((weight) => weight < 0n)) throw new Error('settle: allocation weights stay at zero or above')
  if (sum <= 0n) throw new Error('settle: allocation needs a positive weight')
  const shares = weights.map((weight) => (total * weight) / sum)
  const given = shares.reduce((acc, share) => acc + share, 0n)
  const remainders = weights.map((weight, index) => total * weight - shares[index] * sum)
  const order = weights.map((_, index) => index)
  order.sort((a, b) => {
    if (remainders[a] > remainders[b]) return -1
    if (remainders[a] < remainders[b]) return 1
    return a - b
  })
  let left = total - given
  if (left < 0n) left = -left
  const step = total === 0n ? 0n : total < 0n ? -1n : 1n
  for (let i = 0n; i < left; i++) shares[order[Number(i)]] += step
  return shares
}

/**
 * Splits a decimal amount across weights at ledger scale, like
 * Decimal.Allocate: exact-scale strings that sum exactly to the amount.
 */
export function allocateDecimal(amount: string, weights: bigint[]): string[] {
  const total = parseDecimalUnits(amount, SCALE)
  return allocateUnits(total, weights).map((units) => formatUnits(units, SCALE))
}

/** Sums decimal strings exactly at ledger scale. */
export function sumAmounts(values: string[]): string {
  return formatUnits(values.reduce((acc, value) => acc + parseDecimalUnits(value, SCALE), 0n), SCALE)
}

export type SettlementSide = 'debit' | 'credit'

/**
 * The settlement side from the voucher's control legs: the opposite of
 * their unanimous side (a receipt credits receivables to settle
 * debit-side items). Null when legs mix sides or carry nothing.
 */
export function deriveSettlementSide(legs: { debit: string; credit: string }[]): SettlementSide | null {
  let side: SettlementSide | null = null
  for (const leg of legs) {
    const legSide = !isZeroAmount(leg.debit) ? 'debit' : !isZeroAmount(leg.credit) ? 'credit' : null
    if (legSide === null) continue
    // The settlement applies against the balance: a credit leg on the
    // control account settles debit-side items, and the other way round.
    const itemSide: SettlementSide = legSide === 'credit' ? 'debit' : 'credit'
    if (side === null) side = itemSide
    else if (side !== itemSide) return null
  }
  return side
}

/**
 * The plain sentence a toast shows when settling fails for a settlement
 * reason, or null when the failure keeps its own error path. Detection is
 * by the server's settlement texts; anything else stays untouched.
 */
export function settleBlockedMessage(err: unknown): string | null {
  const text = err instanceof Error ? err.message : String(err)
  const markers = [
    'already settled',
    'is cancelled',
    'soft-closed',
    'hard-closed',
    'no FX config',
    'one settlement covers one currency',
    'no period covers',
    'not defined for company',
    'already applied',
    'already reversed',
    'names no item',
    'needs an amount above zero',
    'does not exist',
    'carries no control role',
  ]
  if (!markers.some((marker) => text.includes(marker))) return null
  // Connect errors prefix "code: message"; the sentence starts after it.
  const detail = text.includes(': ') ? text.slice(text.indexOf(': ') + 2) : text
  const sentence = detail.charAt(0).toUpperCase() + detail.slice(1)
  const stopped = /[.!?]$/.test(sentence) ? sentence : `${sentence}.`
  return `Could not settle: ${stopped.charAt(0).toLowerCase()}${stopped.slice(1)}`
}
