// The arithmetic behind the line chart, kept apart from drawing so the suite
// pins it: nice axis ticks, a smooth monotone curve that never overshoots the
// data, and the nearest point to a pointer.

/** About `count` round tick values covering [min, max], starting at zero when the data does. */
export function niceTicks(min: number, max: number, count = 4): number[] {
  if (!Number.isFinite(min) || !Number.isFinite(max)) return [0]
  if (min === max) return min === 0 ? [0, 1] : [Math.min(0, min), Math.max(0, max) || 1]
  const span = max - min
  const rough = span / Math.max(1, count)
  const pow = 10 ** Math.floor(Math.log10(rough))
  const step = [1, 2, 2.5, 5, 10].map((m) => m * pow).find((candidate) => candidate >= rough) ?? 10 * pow
  const first = Math.floor(min / step) * step
  const last = Math.ceil(max / step) * step
  const ticks: number[] = []
  for (let value = first; value <= last + step / 2; value += step) ticks.push(Math.round(value / step) * step)
  return ticks
}

/**
 * A smooth path through the points (Fritsch–Carlson monotone cubic), so a
 * rising series never dips between two points. Points are [x, y] in pixels,
 * ascending in x.
 */
export function monotonePath(points: [number, number][]): string {
  const n = points.length
  if (n === 0) return ''
  if (n === 1) return `M${points[0]![0]},${points[0]![1]}`
  const dx: number[] = []
  const slope: number[] = []
  for (let i = 0; i < n - 1; i++) {
    const width = points[i + 1]![0] - points[i]![0]
    dx.push(width)
    slope.push(width === 0 ? 0 : (points[i + 1]![1] - points[i]![1]) / width)
  }
  const tangent: number[] = new Array<number>(n).fill(0)
  tangent[0] = slope[0]!
  tangent[n - 1] = slope[n - 2]!
  for (let i = 1; i < n - 1; i++) {
    tangent[i] = slope[i - 1]! * slope[i]! <= 0 ? 0 : (slope[i - 1]! + slope[i]!) / 2
  }
  for (let i = 0; i < n - 1; i++) {
    if (slope[i] === 0) { tangent[i] = 0; tangent[i + 1] = 0; continue }
    const a = tangent[i]! / slope[i]!
    const b = tangent[i + 1]! / slope[i]!
    const h = Math.hypot(a, b)
    if (h > 3) {
      tangent[i] = (3 * a * slope[i]!) / h
      tangent[i + 1] = (3 * b * slope[i]!) / h
    }
  }
  let d = `M${points[0]![0]},${points[0]![1]}`
  for (let i = 0; i < n - 1; i++) {
    const [x0, y0] = points[i]!
    const [x1, y1] = points[i + 1]!
    const w = dx[i]! / 3
    d += ` C${x0 + w},${y0 + tangent[i]! * w} ${x1 - w},${y1 - tangent[i + 1]! * w} ${x1},${y1}`
  }
  return d
}

/** The index of the point whose x is nearest `x`. */
export function nearestIndex(xs: number[], x: number): number {
  let best = 0
  for (let i = 1; i < xs.length; i++) if (Math.abs(xs[i]! - x) < Math.abs(xs[best]! - x)) best = i
  return best
}
