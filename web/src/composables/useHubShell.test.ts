// @vitest-environment jsdom
import { describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, nextTick, ref } from 'vue'
import { domains } from '@/components/hub/fixtures'
import { useHubShell } from './useHubShell'
// The shell wiring of a record hub, on both domains: the primary sidebar
// collapses and comes back, and no type sits in both sidebars.
function shell(domain: (typeof domains)[number], over: { override?: boolean | null; lists?: { id: string; name: string; recordTypeKey: string }[] } = {}) {
  const route = {
    mode: ref('view'),
    page: ref('overview'),
    selectedRecordType: ref(domain.scope),
    recordRoute: ref(''),
    relatedRoute: ref(''),
    openRecordType: vi.fn((name: string) => { route.selectedRecordType.value = name; route.recordRoute.value = '' }),
  }
  const viewScope = { scopeTypeKey: ref(domain.scope), loaded: ref(true), hubMove: ref<string | null>(null), enterHub: vi.fn(), leaveHub: vi.fn() }
  const sidebarOverride = ref<boolean | null>(over.override ?? null)
  const lists = ref((over.lists ?? []) as never[])
  const requestList = vi.fn()
  let api!: ReturnType<typeof useHubShell>
  const app = createApp(defineComponent({
    setup() {
      api = useHubShell({ route, viewScope, types: ref(domain.types), lists, requestList, sidebarOverride, isDesktop: ref(true), isTablet: ref(false) })
      return () => null
    },
  }))
  app.mount(document.createElement('div'))
  return { route, viewScope, sidebarOverride, requestList, api }
}
describe.each(domains)('hub shell on the $name', (domain) => {
  it('collapses the primary sidebar on open and restores what it was on leave', async () => {
    for (const before of [null, true] as const) {
      const { route, sidebarOverride } = shell(domain, { override: before })
      route.recordRoute.value = 'r1'
      await nextTick()
      expect(sidebarOverride.value).toBe(false)
      route.openRecordType(domain.scope)
      await nextTick()
      expect(sidebarOverride.value).toBe(before)
    }
  })
  it('makes the record the view scope while open and gives the pick back on leave', async () => {
    const { route, viewScope } = shell(domain)
    route.recordRoute.value = 'r1'
    await nextTick()
    expect(viewScope.enterHub).toHaveBeenCalledWith('r1')
    route.openRecordType(domain.scope)
    await nextTick()
    expect(viewScope.leaveHub).toHaveBeenCalled()
  })
  it('lists a type in one sidebar only: shared and scope types stay in the primary one', async () => {
    const { route, api } = shell(domain)
    expect(api.primaryViewTypes.value).toHaveLength(domain.types.length)
    route.recordRoute.value = 'r1'
    await nextTick()
    const primary = api.primaryViewTypes.value.map((type) => type.name)
    const hub = api.hubSections.value.flatMap((section) => section.items.map((item) => item.typeName))
    expect(primary).toEqual([domain.scope, domain.shared])
    expect(hub).toEqual(domain.sidebar)
    expect(primary.filter((name) => hub.includes(name))).toEqual([])
    expect(api.hubBarTypes.value.map((type) => type.name).sort()).toEqual([...domain.sidebar].sort())
  })
  it('moves saved lists of hub types to the hub sidebar and opens them inside the hub', async () => {
    const lists = [
      { id: 'in', name: 'Open', recordTypeKey: domain.billed },
      { id: 'out', name: 'Mine', recordTypeKey: domain.shared },
    ]
    const { route, api, requestList } = shell(domain, { lists })
    expect(api.primaryLists.value.map((list) => list.id)).toEqual(['in', 'out'])
    route.recordRoute.value = 'r1'
    await nextTick()
    expect(api.primaryLists.value.map((list) => list.id)).toEqual(['out'])
    expect(api.hubSections.value.flatMap((section) => section.items).filter((item) => item.list).map((item) => item.list!.id)).toEqual(['in'])
    api.openHubList(lists[0]!)
    expect(requestList).toHaveBeenCalledWith('in')
    expect(route.relatedRoute.value).toBe(domain.billed)
  })
  it('does not open a hub for a type that is not the scope type or for a new record', async () => {
    const { route, viewScope } = shell(domain)
    route.recordRoute.value = 'new'
    await nextTick()
    route.selectedRecordType.value = domain.linked
    route.recordRoute.value = 'r1'
    await nextTick()
    expect(viewScope.enterHub).not.toHaveBeenCalled()
  })
  it('moves the hub when another record is picked in the switcher, and leaves it for All', async () => {
    const { route, viewScope } = shell(domain)
    route.recordRoute.value = 'r1'
    await nextTick()
    viewScope.hubMove.value = 'r2'
    await nextTick()
    expect(route.recordRoute.value).toBe('r2')
    viewScope.hubMove.value = ''
    await nextTick()
    expect(route.openRecordType).toHaveBeenCalledWith(domain.scope)
  })
})
