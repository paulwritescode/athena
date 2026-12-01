import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const theme = readFileSync(new URL('./theme.css', import.meta.url), 'utf8')
const style = readFileSync(new URL('./style.css', import.meta.url), 'utf8')

function block(selector: string, css = theme): string {
  const start = css.indexOf(`\n${selector} {`)
  if (start < 0) throw new Error(`no block ${selector}`)
  return css.slice(start, css.indexOf('\n}', start))
}
function prop(body: string, name: string): string {
  const m = body.match(new RegExp(`${name}:\\s*([^;]+);`))
  if (!m) throw new Error(`no ${name}`)
  return m[1].trim()
}
const root = block(':root')
const dark = block('.dark')

const channel = (v: number) => {
  const c = v / 255
  return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
}
function lum(hex: string): number {
  const n = parseInt(hex.slice(1), 16)
  return 0.2126 * channel((n >> 16) & 255) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255)
}
function ratio(a: string, b: string): number {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}
const hexOf = (name: string) => prop(root, name)

const TOKENS: Record<string, string> = {
  '--bg-canvas': '#f8f8f5', '--surface-primary': '#ffffff', '--surface-subtle': '#f9f9f8',
  '--surface-active': '#f2f2ee', '--surface-hover': '#f4f4f1',
  '--border-hairline': '#e6e6e2', '--border-subtle': '#ededea', '--border-strong': '#d4d4ce',
  '--ink-primary': '#1e1e1d', '--ink-secondary': '#4a4a46', '--ink-muted': '#6e6e6a',
  '--ink-faint': '#8f8f8a', '--ink-on-dark': '#ffffff',
  '--squircle-n': '4', '--squircle-smoothness': '0.72', '--squircle-stroke-width': '1px',
  '--radius-card': '18px', '--radius-control': '11px', '--radius-pill': '999px',
  '--radius-badge': '8px', '--radius-checkbox': '6px',
  '--shadow-none': 'none', '--shadow-popover': '0 6px 20px rgba(30, 30, 29, 0.05)',
}
const SURFACES = ['--bg-canvas', '--surface-primary', '--surface-subtle', '--surface-active', '--surface-hover']

describe('low-glare tokens', () => {
  it('declares every token with its exact value', () => {
    for (const [name, value] of Object.entries(TOKENS)) expect(prop(root, name), name).toBe(value)
  })

  it('uses k = log2(n) for the CSS superellipse', () => {
    expect(2 ** Number(prop(root, '--squircle-k'))).toBe(Number(prop(root, '--squircle-n')))
    expect(style).toContain('superellipse(var(--squircle-k))')
  })

  it('keeps the Tailwind theme literals in step with theme.css', () => {
    for (const name of ['--radius-card', '--radius-control', '--radius-pill', '--radius-badge', '--radius-checkbox']) {
      expect(style, name).toContain(`${name}: ${TOKENS[name]};`)
    }
    // The shadow utility reads the theme.css token itself, so no colour literal sits in style.css.
    expect(style).toContain('@utility shadow-popover')
    expect(style).toContain('box-shadow: var(--shadow-popover);')
    expect(style).toContain('--radius-*: initial;')
    expect(style).toContain('--shadow-*: initial;')
  })

  it('maps the light semantic tokens to the new tokens', () => {
    const map: Record<string, string> = {
      '--background': 'var(--bg-canvas)', '--sidebar': 'var(--bg-canvas)',
      '--card': 'var(--surface-primary)', '--popover': 'var(--surface-primary)',
      '--muted': 'var(--surface-subtle)', '--secondary': 'var(--surface-subtle)',
      '--accent': 'var(--surface-active)', '--sidebar-accent': 'var(--surface-active)',
      '--border': 'var(--border-hairline)', '--input': 'var(--border-hairline)', '--sidebar-border': 'var(--border-hairline)',
      '--app-border-subtle': 'var(--border-subtle)', '--app-border-strong': 'var(--border-strong)',
      '--foreground': 'var(--ink-primary)', '--muted-foreground': 'var(--ink-muted)',
      '--secondary-foreground': 'var(--ink-secondary)',
      '--primary': 'var(--ink-primary)', '--primary-foreground': 'var(--ink-on-dark)',
      '--context-card-shadow': 'var(--shadow-none)',
    }
    for (const [name, value] of Object.entries(map)) expect(prop(root, name), name).toBe(value)
    expect(prop(block('[data-accent="ink"]'), '--primary')).toBe('var(--ink-primary)')
    expect(prop(dark, '--context-card-shadow')).toBe('var(--shadow-none)')
  })

  it('leaves the dark surfaces as they were', () => {
    expect(prop(dark, '--background')).toBe('oklch(0.125 0 0)')
    expect(prop(dark, '--card')).toBe('oklch(0.16 0 0)')
    expect(prop(dark, '--sidebar')).toBe('oklch(0.085 0 0)')
  })

  it('passes WCAG 4.5:1 for ink-primary, secondary and muted on all five surfaces', () => {
    for (const ink of ['--ink-primary', '--ink-secondary', '--ink-muted']) {
      for (const surface of SURFACES) {
        expect(ratio(hexOf(ink), hexOf(surface)), `${ink} on ${surface}`).toBeGreaterThanOrEqual(4.5)
      }
    }
    expect(ratio(hexOf('--ink-on-dark'), hexOf('--ink-primary'))).toBeGreaterThanOrEqual(4.5)
  })

  // Known failures, recorded for the sponsor list (plan.md contrast report). If a
  // token moves, update the number and the decision log together.
  it('records the known contrast failures with measured ratios', () => {
    const faint = SURFACES.map((s) => ratio(hexOf('--ink-faint'), hexOf(s)))
    expect(faint.every((r) => r < 4.5)).toBe(true)
    expect(faint.map((r) => r.toFixed(2))).toEqual(['3.05', '3.25', '3.08', '2.89', '2.95'])
    expect(ratio(hexOf('--border-hairline'), hexOf('--surface-primary')).toFixed(2)).toBe('1.25')
    expect(ratio(hexOf('--border-strong'), hexOf('--surface-primary')).toFixed(2)).toBe('1.49')
    expect(ratio(hexOf('--border-strong'), hexOf('--bg-canvas'))).toBeLessThan(3)
  })

  it('keeps a 3:1 focus ring on every light preset and a Custom sample', () => {
    // Presets in the light theme paint the ring with --primary (oklch), so
    // approximate each with its sRGB hex; values measured from the oklch.
    const ring: Record<string, string> = {
      ink: '#1e1e1d', slate: '#4b5a6b', blue: '#2563eb', sky: '#0e6a9c', green: '#16833f',
      amber: '#a1500b', orange: '#c2410c', brown: '#6b4a32', red: '#dc2626', custom: '#6d28d9',
    }
    const presets = readFileSync(new URL('./theme.css', import.meta.url), 'utf8')
    expect(prop(root, '--ring')).toBe('var(--primary)')
    for (const key of Object.keys(ring).filter((k) => k !== 'custom' && k !== 'ink')) {
      expect(presets).toContain(`[data-accent="${key}"]`)
    }
    for (const [key, hex] of Object.entries(ring)) {
      for (const surface of ['--surface-primary', '--bg-canvas', '--surface-active']) {
        expect(ratio(hex, hexOf(surface)), `${key} on ${surface}`).toBeGreaterThanOrEqual(3)
      }
    }
  })

  it('keeps the dark icon colour at 3:1 on the dark chrome', () => {
    // --muted-foreground dark is oklch(0.708 0 0) = about #9a9a9a on chrome 0.085 = about #0a0a0a.
    expect(prop(dark, '--muted-foreground')).toBe('oklch(0.708 0 0)')
    expect(ratio('#9a9a9a', '#0a0a0a')).toBeGreaterThanOrEqual(3)
    expect(ratio('#9a9a9a', '#1f1f1f')).toBeGreaterThanOrEqual(3)
  })
})
