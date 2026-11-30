// The shared table search box (F2): one input whose placeholder derives from
// the rows it searches ("Diet concern" becomes "Find diet concerns…") and
// whose keystrokes settle before the table searches, so one burst of typing
// filters once. F4's Advanced filter builds on this block.
import { gloss } from '@/copy/glossary'

/** Keystrokes settle this long before the table searches. */
export const SEARCH_DEBOUNCE_MS = 150

/**
 * Lowercase English plural of a scope label: "Diet concern" becomes
 * "diet concerns", "Branch" becomes "branches", "Company" becomes
 * "companies". The desk is English-only, so no locale rules apply.
 */
export function pluralScope(label: string): string {
  const words = label.trim().toLowerCase()
  if (words === '') return words
  if (words.endsWith('y') && !/[aeiou]y$/.test(words)) return `${words.slice(0, -1)}ies`
  if (/(s|x|z|ch|sh)$/.test(words)) return `${words}es`
  return `${words}s`
}

/** "Find diet concerns…" from a Record Type label. */
export function searchPlaceholderFor(label: string): string {
  return `${gloss('find').label} ${pluralScope(label)}…`
}

/** Most suggestions the search box shows. */
export const MAX_SUGGESTIONS = 8
/**
 * Suggestions for what the user has typed, from the values on screen:
 * distinct (ignoring case), values that start with the text first, then
 * values that contain it, at most eight. A value equal to the text is left
 * out because there is nothing left to complete.
 */
export function suggestValues(values: string[], query: string, max = MAX_SUGGESTIONS): string[] {
  const needle = query.trim().toLowerCase()
  if (needle === '') return []
  const seen = new Set<string>()
  const prefix: string[] = []
  const inside: string[] = []
  for (const raw of values) {
    const value = raw.trim()
    const lower = value.toLowerCase()
    if (value === '' || lower === needle || seen.has(lower)) continue
    seen.add(lower)
    if (lower.startsWith(needle)) prefix.push(value)
    else if (lower.includes(needle)) inside.push(value)
  }
  return [...prefix, ...inside].slice(0, max)
}
