// The Record Types a person opened last, newest first, remembered per user in
// localStorage so the sidebar can offer them under "Recent". The storage is
// injectable so the logic is unit-testable without a DOM.
const LIMIT = 4

export function recentTypesKey(username: string): string {
  return `athena-recent-types:${username}`
}

type Store = Pick<Storage, 'getItem' | 'setItem'>

function defaultStore(): Store | undefined {
  return typeof globalThis.localStorage === 'undefined' ? undefined : globalThis.localStorage
}

export function loadRecentTypes(username: string, storage?: Pick<Storage, 'getItem'>): string[] {
  const store = storage ?? defaultStore()
  if (!username || !store) return []
  try {
    const parsed: unknown = JSON.parse(store.getItem(recentTypesKey(username)) ?? '[]')
    if (!Array.isArray(parsed)) return []
    return parsed.filter((name): name is string => typeof name === 'string').slice(0, LIMIT)
  } catch {
    return []
  }
}

/** Puts `name` first, drops repeats and keeps the newest few. */
export function pushRecentType(current: string[], name: string): string[] {
  if (!name) return current
  return [name, ...current.filter((item) => item !== name)].slice(0, LIMIT)
}

export function saveRecentTypes(username: string, names: string[], storage?: Pick<Storage, 'setItem'>): void {
  const store = storage ?? defaultStore()
  if (!username || !store) return
  try {
    store.setItem(recentTypesKey(username), JSON.stringify(names.slice(0, LIMIT)))
  } catch {
    // Storage can be full or blocked; Recent simply does not persist.
  }
}
