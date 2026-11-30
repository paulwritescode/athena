// Reading numbers: thousands grouped with a no-break space (10 000), decimals
// kept as written. Works on decimal strings, so money never goes through
// floating point.
const NBSP = '\u00a0'
const glyphs: Record<string, string> = { USD: '$', EUR: '\u20ac', GBP: '\u00a3', KES: 'KSh' }

/** Groups a decimal string: "-10000.5" becomes "-10 000.5". Empty stays empty. */
export function formatNumber(value: string | number | null | undefined): string {
  const text = String(value ?? '').trim()
  const match = /^([+-]?)(\d*)(?:\.(\d*))?$/.exec(text)
  if (text === '' || !match || (match[2] === '' && !match[3])) return text
  const [, sign, whole, fraction] = match
  const grouped = (whole === '' ? '0' : whole!).replace(/\B(?=(\d{3})+(?!\d))/g, NBSP)
  return `${sign === '-' ? '-' : ''}${grouped}${fraction !== undefined ? `.${fraction}` : ''}`
}

/** The glyph for a currency code: $ for USD, KSh for KES, else the code itself. */
export function currencyGlyph(currency: string): string {
  const code = currency.trim().toUpperCase()
  return glyphs[code] ?? code
}

/** An amount with its currency glyph kept apart, so the caller can place it. */
export function formatMoney(value: string | number | null | undefined, currency: string | undefined): { glyph: string; text: string } {
  return { glyph: currency ? currencyGlyph(currency) : '', text: formatNumber(value) }
}

/** A quantity with its unit of measure after it ("1 200 kg"). */
export function formatQuantity(value: string | number | null | undefined, uom?: string): string {
  const text = formatNumber(value)
  return text !== '' && uom ? `${text}${NBSP}${uom}` : text
}
