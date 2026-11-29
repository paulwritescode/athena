import { computed, ref } from 'vue'
import { ledgerClient } from '@/api'

// The Workspace's companies, loaded once. Forms that name a company pick it
// for you: with one company it is chosen and shown, with several the first is
// chosen and the rest are in a list. When the person may not read the list the
// forms fall back to typing.
export type CompanyOption = { value: string; label: string }
const companies = ref<CompanyOption[]>([])
const state = ref<'idle' | 'loading' | 'ready' | 'denied'>('idle')
let pending: Promise<void> | null = null

export function useCompanies() {
  function load(): Promise<void> {
    if (state.value === 'ready') return Promise.resolve()
    pending ??= ledgerClient.listCompanies({}).then((res) => {
      companies.value = res.companies.filter((company) => !company.disabled).map((company) => ({ value: company.name, label: company.label || company.name }))
      state.value = 'ready'
    }).catch(() => {
      state.value = 'denied'
    }).finally(() => { pending = null })
    state.value = state.value === 'idle' ? 'loading' : state.value
    return pending
  }
  return {
    companies,
    state,
    load,
    // The company a blank form starts with: the first one.
    defaultName: computed(() => companies.value[0]?.value ?? ''),
    labelOf: (name: string) => companies.value.find((company) => company.value === name)?.label ?? name,
  }
}
