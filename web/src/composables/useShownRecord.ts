import { computed, ref, watch, type Ref } from 'vue'
// The record the right context column shows. Picking another row changes this
// value, never the column: the last record stays shown until the next one
// resolves, so the column does not empty or remount between rows. A selected
// id that is not on the loaded page (a reload, another page of results) is
// fetched once with `fetchOne`; a row that no longer exists clears the choice.
export function useShownRecord<T extends { id: string }>(selectedId: Ref<string>, pageRows: Ref<T[]>, fetchOne: (id: string) => Promise<T | null>) {
  const fetched = ref<T | null>(null) as Ref<T | null>
  const shown = ref<T | null>(null) as Ref<T | null>
  let request = 0
  const resolved = computed(() => {
    const id = selectedId.value
    if (!id) return null
    return pageRows.value.find((row) => row.id === id) ?? (fetched.value?.id === id ? fetched.value : null)
  })
  watch(resolved, (row) => { if (row) shown.value = row }, { immediate: true })
  watch([selectedId, pageRows], async ([id]) => {
    if (!id) {
      request += 1
      shown.value = null
      fetched.value = null
      return
    }
    if (resolved.value || shown.value?.id === id) return
    const mine = ++request
    try {
      const row = await fetchOne(id)
      if (mine !== request || selectedId.value !== id) return
      if (row) fetched.value = row
      else selectedId.value = ''
    } catch {
      if (mine === request && selectedId.value === id) selectedId.value = ''
    }
  }, { immediate: true })
  return { record: computed(() => (selectedId.value ? shown.value : null)) }
}
