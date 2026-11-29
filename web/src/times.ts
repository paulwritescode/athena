// One clock for the desk: point-in-time facts read "Today 1:36 PM",
// "Yesterday" or "21 Nov 2026". Audit logs keep full stamps; facts carry the
// full stamp with seconds in a tooltip.
export function formatWhen(iso: string, now: Date = new Date()): string {
  if (!iso) return ''
  const at = new Date(iso)
  if (Number.isNaN(at.getTime())) return ''
  const day = (value: Date): number => new Date(value.getFullYear(), value.getMonth(), value.getDate()).getTime()
  const diffDays = Math.round((day(now) - day(at)) / 86400000)
  if (diffDays === 0) return `Today ${at.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })}`
  if (diffDays === 1) return 'Yesterday'
  return `${at.getDate()} ${at.toLocaleDateString(undefined, { month: 'short' })} ${at.getFullYear()}`
}

export function formatWhenFull(iso: string): string {
  if (!iso) return ''
  const at = new Date(iso)
  if (Number.isNaN(at.getTime())) return ''
  return at.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'medium' })
}
// The short "how long ago" the activity lines use: "just now", "5m ago",
// "3h ago", "18d ago" (up to a month), "7w ago" (the second month), "3mo ago", "1y ago". The full stamp rides in a
// tooltip (formatWhenFull). A time in the future reads "just now".
export function relativeTime(iso: string, now: Date = new Date()): string {
  if (!iso) return ''
  const at = new Date(iso)
  if (Number.isNaN(at.getTime())) return ''
  const seconds = Math.max(0, Math.round((now.getTime() - at.getTime()) / 1000))
  if (seconds < 45) return 'just now'
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes}m ago`
  const hours = Math.round(seconds / 3600)
  if (hours < 24) return `${hours}h ago`
  const days = Math.round(seconds / 86400)
  if (days < 31) return `${days}d ago`
  if (days < 60) return `${Math.round(days / 7)}w ago`
  if (days < 365) return `${Math.round(days / 30)}mo ago`
  return `${Math.round(days / 365)}y ago`
}
// Activity reads newest first. The order the server returns is not relied on:
// sort by time, then by revision for events in the same instant.
export function newestFirst<T extends { at: string; revision: bigint | number }>(events: readonly T[]): T[] {
  return [...events].sort((a, b) => {
    const byTime = new Date(b.at).getTime() - new Date(a.at).getTime()
    return byTime !== 0 ? byTime : Number(b.revision) - Number(a.revision)
  })
}
