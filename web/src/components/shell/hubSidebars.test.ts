// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick, ref, type App, type Component } from 'vue'
import { TooltipProvider } from 'reka-ui'
import { domains, type Domain } from '@/components/hub/fixtures'
import { hubTypeNames } from '@/components/hub/hubModel'
import { SidebarProvider } from '@/components/ui/sidebar'
import AppSidebar from './AppSidebar.vue'
import BottomNav from './BottomNav.vue'
Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: () => ({ matches: false, media: '', addEventListener: () => {}, removeEventListener: () => {}, addListener: () => {}, removeListener: () => {}, dispatchEvent: () => false, onchange: null }),
})
const mounted: { app: App; el: HTMLElement }[] = []
afterEach(() => { mounted.splice(0).forEach((m) => { m.app.unmount(); m.el.remove() }) })
async function mountIt(node: () => ReturnType<typeof h>) {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const app = createApp({ render: () => h(TooltipProvider as Component, null, () => node()) })
  app.mount(el)
  mounted.push({ app, el })
  await nextTick(); await nextTick()
  return el
}
const preview = { roles: ref([]), rolesState: ref('ready'), previewName: ref(''), previewing: ref(false), role: ref(null) }
function sidebar(domain: Domain, viewRecordTypes: Domain['types'], savedLists: unknown[] = []) {
  return h(SidebarProvider as Component, { open: false }, () => h(AppSidebar as Component, {
    expanded: false, overlay: false, mode: 'view', activePage: 'overview', canBuild: false, permissions: [], recordTypes: domain.types, viewRecordTypes,
    activeRecordType: domain.scope, workspaceName: 'Work', username: 'pat', preview, previewAllowed: false, previewDeniedReason: '', savedLists,
  }))
}
describe.each(domains)('both sidebars on the $name', (domain) => {
  const hubNames = hubTypeNames(domain.types)
  const primaryTypes = domain.types.filter((type) => !hubNames.has(type.name))
  it('renders every type in the primary sidebar outside a hub', async () => {
    const el = await mountIt(() => sidebar(domain, domain.types))
    for (const type of domain.types) expect(el.innerHTML, type.label).toContain(type.label)
  })
  it('draws sidebar icons without a tint', async () => {
    const el = await mountIt(() => sidebar(domain, domain.types))
    expect(el.innerHTML).not.toMatch(/tint-|icon-tint/)
  })
  it('renders in the primary sidebar only what the hub sidebar does not list', async () => {
    const el = await mountIt(() => sidebar(domain, primaryTypes))
    for (const name of domain.sidebar) {
      const label = domain.types.find((type) => type.name === name)!.label
      expect(el.innerHTML.includes(`>${label}<`), label).toBe(false)
    }
    for (const type of primaryTypes) expect(el.innerHTML, type.label).toContain(type.label)
  })
  it('gives the phone bar the hub groups once beside the primary group', async () => {
    const hubTypes = domain.types.filter((type) => hubNames.has(type.name))
    const el = await mountIt(() => h(BottomNav as Component, { mode: 'view', buildEntries: [], viewRecordTypes: primaryTypes, hubTypes, hubActiveType: '', activePage: 'overview', activeRecordType: domain.scope }))
    const text = el.textContent ?? ''
    for (const label of domain.labels) expect(text).toContain(label)
    // The scope and shared types (no label) are the one group the primary list still has.
    expect(text).toContain('Records')
    expect(text.split('Money').length - 1).toBe(1)
  })
})
