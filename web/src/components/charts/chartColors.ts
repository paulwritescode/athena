// Chart colours come from the chart tokens only (--chart-1 to --chart-5), so a
// chart follows the Workspace's accent and chart palette. A sixth slice, and
// anything past it, takes the muted grey.
export function sliceColor(index: number): string {
  return index < 5 ? `var(--chart-${index + 1})` : 'var(--muted-foreground)'
}

export type Slice = { key: string; label: string; value: number; text?: string }

/** Percent of the whole, rounded, "0%" for an empty chart. */
export function percent(value: number, total: number): string {
  return total <= 0 ? '0%' : `${Math.round((value / total) * 100)}%`
}

/**
 * Donut arcs as stroke dash lengths over a circle of circumference `c`. Zero
 * slices take no arc; the pieces add up to the circle.
 */
export function donutArcs(slices: Slice[], c: number): { key: string; length: number; offset: number }[] {
  const total = slices.reduce((sum, slice) => sum + Math.max(0, slice.value), 0)
  if (total <= 0) return []
  let offset = 0
  return slices.map((slice) => {
    const length = (Math.max(0, slice.value) / total) * c
    const arc = { key: slice.key, length, offset }
    offset += length
    return arc
  })
}

/** Key of the folded "everything else" slice made by topWithOther. */
export const OTHER_KEY = '__other'
/** One colour per slice: named slices take --chart-1 to --chart-5 in order, Other takes the muted grey. */
export function sliceColors(slices: Slice[]): string[] {
  let next = 0
  return slices.map((slice) => (slice.key === OTHER_KEY ? 'var(--muted-foreground)' : sliceColor(next++)))
}
