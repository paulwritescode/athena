// The shell side of a record hub: which Record is the hub, what the primary
// and the secondary sidebar each list (never the same type twice), and the
// primary sidebar collapsing to the rail while a hub is open and coming back
// as it was when the hub closes. The hub is the page of one Record of the
// scope type (/view/<scope type>/<id>).
import { computed, provide, ref, watch, type Ref } from 'vue'
import { hubTypeNames, relatedTypes } from '@/components/hub/hubModel'
import type { SavedList } from '@/gen/athena/v1/lists_pb'
import type { RecordType } from '@/types'
type HubRoute = {
  mode: Ref<string>
  page: Ref<string>
  selectedRecordType: Ref<string>
  recordRoute: Ref<string>
  relatedRoute: Ref<string>
  openRecordType: (name: string) => void
}
type HubScope = {
  scopeTypeKey: Ref<string>
  loaded: Ref<boolean>
  hubMove: Ref<string | null>
  enterHub: (id: string) => void
  leaveHub: () => void
}
type HubInput = {
  route: HubRoute
  viewScope: HubScope
  types: Ref<RecordType[]>
  lists: Ref<SavedList[]>
  requestList: (id: string) => void
  sidebarOverride: Ref<boolean | null>
  isDesktop: Ref<boolean>
  isTablet: Ref<boolean>
}
export function useHubShell({ route, viewScope, types, lists, requestList, sidebarOverride, isDesktop, isTablet }: HubInput) {
  const hubRecordId = computed(() => {
    const id = route.recordRoute.value
    const scopeType = viewScope.scopeTypeKey.value
    const inRecords = route.mode.value === 'view' && route.page.value === 'overview'
    return inRecords && scopeType !== '' && route.selectedRecordType.value === scopeType && id !== '' && id !== 'new' ? id : ''
  })
  const hubShown = computed(() => hubRecordId.value !== '')
  // While the hub is open its Record is the view scope; leaving restores the pick.
  watch([hubRecordId, viewScope.loaded], ([id, ready]) => {
    if (!ready) return
    if (id) viewScope.enterHub(id)
    else viewScope.leaveHub()
  }, { immediate: true })
  // A pick in the sidebar switcher while a hub is open moves the hub (or leaves it for All).
  watch(viewScope.hubMove, (move) => {
    if (move === null) return
    viewScope.hubMove.value = null
    if (move) route.recordRoute.value = move
    else route.openRecordType(viewScope.scopeTypeKey.value)
  })
  const hubSections = computed(() => (hubShown.value ? relatedTypes(types.value, lists.value) : []))
  // The primary sidebar leaves out whatever the hub sidebar lists.
  const hubNames = computed(() => (hubShown.value ? hubTypeNames(types.value) : new Set<string>()))
  const primaryViewTypes = computed(() => (hubShown.value ? types.value.filter((type) => !hubNames.value.has(type.name)) : types.value))
  const primaryLists = computed(() => (hubShown.value ? lists.value.filter((list) => !hubNames.value.has(list.recordTypeKey)) : lists.value))
  const hubBarTypes = computed(() => (hubShown.value ? types.value.filter((type) => hubNames.value.has(type.name)) : []))
  const scopeTypeLabel = computed(() => types.value.find((type) => type.name === viewScope.scopeTypeKey.value)?.label ?? 'records')
  function openHubType(name: string) {
    route.relatedRoute.value = name
  }
  // A saved list of a type the hub reaches opens inside the hub, so the scope stays.
  function openHubList(list: { id: string; recordTypeKey: string }) {
    requestList(list.id)
    route.relatedRoute.value = list.recordTypeKey
  }
  // Opening a hub collapses the primary sidebar to the rail; leaving restores
  // what it was. The hub sidebar sits beside the page on desktop and overlays
  // it on tablet.
  let overrideBeforeHub: boolean | null | undefined
  watch(hubShown, (shown) => {
    if (shown) {
      overrideBeforeHub = sidebarOverride.value
      sidebarOverride.value = false
    } else if (overrideBeforeHub !== undefined) {
      sidebarOverride.value = overrideBeforeHub
      overrideBeforeHub = undefined
    }
  }, { immediate: true })
  const hubDesktopOpen = ref(true)
  const hubOverlayOpen = ref(false)
  const hubSidebarOpen = computed(() => (isDesktop.value ? hubDesktopOpen.value : hubOverlayOpen.value))
  const hubSidebarOverlay = computed(() => isTablet.value)
  function toggleHubSidebar() {
    if (isDesktop.value) hubDesktopOpen.value = !hubDesktopOpen.value
    else hubOverlayOpen.value = !hubOverlayOpen.value
  }
  // The hub page offers the toggle below 1024 px, where the sidebar is hidden.
  provide('toggleHubSidebar', toggleHubSidebar)
  watch(hubRecordId, () => { hubOverlayOpen.value = false })
  return { hubRecordId, hubShown, hubSections, primaryViewTypes, primaryLists, hubBarTypes, scopeTypeLabel, openHubType, openHubList, hubSidebarOpen, hubSidebarOverlay, toggleHubSidebar }
}
