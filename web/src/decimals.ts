// Exact addition of ledger decimal strings (scale 0 to 6) with BigInt, so
// summed amounts never drift through floating point. Returns a trimmed
// plain string: "90" instead of "90.000000".
export function addDecimalStrings(a: string, b: string): string {
  const scale = 6
  const parse = (value: string): bigint => {
    const negative = value.startsWith('-')
    const unsigned = negative ? value.slice(1) : value
    const [whole, fraction = ''] = unsigned.split('.')
    const digits = (whole === '' ? '0' : whole) + (fraction + '000000').slice(0, scale)
    const parsed = BigInt(digits)
    return negative ? -parsed : parsed
  }
  const total = parse(a) + parse(b)
  const negative = total < BigInt(0)
  const digits = (negative ? -total : total).toString().padStart(scale + 1, '0')
  const whole = digits.slice(0, digits.length - scale)
  const fraction = digits.slice(digits.length - scale).replace(/0+$/, '')
  return (negative ? '-' : '') + whole + (fraction === '' ? '' : `.${fraction}`)
}
