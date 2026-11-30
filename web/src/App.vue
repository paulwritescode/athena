// App.vue keeps only the desk shell and its mode: the sign-in page until the
// server reports a session, then the sidebar, top bar, page switch and phone
// navigation. Route, session, Record Types and theme each live in a
// composable; the page registry drives nav and the page switch.
<script setup lang="ts">
import { computed, onMounted, provide, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { toast } from 'vue-sonner'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import ChangePasswordDialog from './components/ChangePasswordDialog.vue'
import IdleWarningDialog from './components/IdleWarningDialog.vue'
import MigrationDialog from './components/MigrationDialog.vue'
import StepUpDialog from './components/StepUpDialog.vue'
import PageSwitch from './components/PageSwitch.vue'
import AppSidebar from './components/shell/AppSidebar.vue'
import BottomNav from './components/shell/BottomNav.vue'
import CommandPalette from './components/shell/CommandPalette.vue'
import ContextColumn from './components/shell/ContextColumn.vue'
import type { Crumb } from './components/shell/Crumbs.vue'
import DeskTopBar from './components/shell/DeskTopBar.vue'
import HubSidebar from './components/shell/HubSidebar.vue'
import { hubTypeNames, relatedTypes } from './components/hub/hubModel'
import { useDeskRoute } from './composables/useDeskRoute'
import { useOnlineStatus } from './composables/useOnlineStatus'
import { usePreview } from './composables/usePreview'
import { useRecordTypes } from './composables/useRecordTypes'
import { useSavedLists } from './composables/useSavedLists'
import { useSession } from './composables/useSession'
import { useSwipeNav } from './composables/useSwipeNav'
import { useTheme } from './composables/useTheme'
import { useViewScope } from './composables/useViewScope'
import OfflinePage from './pages/OfflinePage.vue'
import SignInPage from './pages/SignInPage.vue'
import type { NotificationTarget } from './notifications'
import { sheetDepth } from './components/overlayPresence'
import { pageEntry, recordTypeIconFor, recordTypeTint, visibleBuildEntries } from './pages/registry'
import type { Page } from './types'
import { House } from './icons'

const route = useDeskRoute()
const { online } = useOnlineStatus()
const library = useRecordTypes(route)
const session = useSession(route, library)
// Role preview ("Preview as") needs the full type universe (build) and the
// Role list (access:roles); without either the control stays disabled with
// the reason. Preview lives in Build mode only: leaving Build exits it.
const preview = usePreview()
const canListRoles = computed(() => session.user.value?.systemPermissions.includes('access:roles') ?? false)
const previewAllowed = computed(() => session.canBuild.value && canListRoles.value)
const previewDeniedReason = computed(() => {
  if (!session.canBuild.value && !canListRoles.value) return 'Needs the build and access:roles permissions.'
  if (!session.canBuild.value) return 'Needs the build permission.'
  return 'Needs the access:roles permission.'
})
watch(() => session.user.value, (user) => {
  if (user?.systemPermissions.includes('access:roles')) void preview.load()
  else preview.unload()
})
watch(() => route.mode.value, (mode) => {
  if (mode !== 'build') preview.exit()
})
watch(online, (up) => { if (up) void session.recheck() })
const sidebarLists = useSavedLists()
// The View sidebar groups saved lists with the Record Types; load them once
// signed in, and again each time View opens so a new list shows up.
watch([() => session.authState.value, () => route.mode.value], ([auth, mode]) => {
  if (auth === 'signed-in' && mode === 'view') void sidebarLists.load()
}, { immediate: true })
function openSavedList(list: { id: string; recordTypeKey: string }) {
  sidebarLists.request(list.id)
  route.openRecordType(list.recordTypeKey)
}
const theme = useTheme()
// The view scope loads once signed in. A change reloads the Record Type
// counts here and remounts the page below, so every list, tile and report
// asks again with the new pick.
const viewScope = useViewScope()
watch(() => session.user.value?.username, (name) => {
  if (name) void viewScope.load(name)
  else viewScope.clear()
}, { immediate: true })
watch(viewScope.epoch, () => { if (session.authState.value === 'signed-in') void library.load() })

// A record hub is the page of one Record of the scope type (/view/<scope type>/<id>).
// While it is open that Record is the view scope, the primary sidebar is the
// icon rail, and the secondary sidebar lists what the Record reaches.
const hubRecordId = computed(() => {
  const id = route.recordRoute.value
  const scopeType = viewScope.scopeTypeKey.value
  const inRecords = route.mode.value === 'view' && route.page.value === 'overview'
  return inRecords && scopeType !== '' && route.selectedRecordType.value === scopeType && id !== '' && id !== 'new' ? id : ''
})
const hubShown = computed(() => hubRecordId.value !== '')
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
const hubSections = computed(() => (hubShown.value ? relatedTypes(library.viewRecordTypes.value) : []))
// The primary sidebar leaves out whatever the hub sidebar lists.
const hubNames = computed(() => (hubShown.value ? hubTypeNames(library.viewRecordTypes.value) : new Set<string>()))
const primaryViewTypes = computed(() => (hubShown.value ? library.viewRecordTypes.value.filter((type) => !hubNames.value.has(type.name)) : library.viewRecordTypes.value))
const primaryLists = computed(() => (hubShown.value ? sidebarLists.lists.value.filter((list) => !hubNames.value.has(list.recordTypeKey)) : sidebarLists.lists.value))
const hubBarTypes = computed(() => (hubShown.value ? library.viewRecordTypes.value.filter((type) => hubNames.value.has(type.name)) : []))
const scopeTypeLabel = computed(() => library.viewRecordTypes.value.find((type) => type.name === viewScope.scopeTypeKey.value)?.label ?? 'records')
function openHubType(name: string) {
  route.relatedRoute.value = name
}
// The Appearance page offers the theme beside the Workspace choices.
provide('athena-theme', theme)
// Record hover cards read the library for type names and icons, and Open does
// what the context column's Open does: select the type, then the record.
provide('athena-record-types', library.recordTypes)
provide('openRecordKey', (typeKey: string, id: string) => {
  route.openRecordType(typeKey)
  route.recordRoute.value = id
})
useSwipeNav()
// Phones toast top-center below the header (§17); larger screens toast
// bottom-right, or beside an open sheet through the body class in style.css.
// Below 1024 px the lane beside a sheet is narrower than a toast, so a
// sheet open there toasts top-center over everything instead.
const isPhone = useMediaQuery('(max-width: 639px)')
const belowWide = useMediaQuery('(max-width: 1023px)')
const toastTop = computed(() => isPhone.value || (belowWide.value && sheetDepth.value > 0))

// The sidebar is full at >=1024 and an icon rail from 640 to 1023. The
// footer toggle overrides that until the viewport crosses the breakpoint.
const isDesktop = useMediaQuery('(min-width: 1024px)')
const isTablet = useMediaQuery('(min-width: 640px) and (max-width: 1023px)')
const sidebarOverride = ref<boolean | null>(null)
const sidebarOpen = computed(() => sidebarOverride.value ?? isDesktop.value)
// On tablet an expanded rail overlays content instead of pushing it.
const sidebarOverlay = computed(() => isTablet.value && sidebarOpen.value)
watch(isDesktop, () => { sidebarOverride.value = null })

function toggleSidebar() {
  sidebarOverride.value = !(sidebarOverride.value ?? isDesktop.value)
}

// Opening a hub collapses the primary sidebar to the rail; leaving restores
// what it was. The hub sidebar sits beside the page on desktop and overlays it
// on tablet.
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

const paletteOpen = ref(false)

const buildEntries = computed(() => visibleBuildEntries(session.canBuild.value, session.user.value?.systemPermissions ?? []))
// The selected Record Type while View shows Records, else null.
const activeRecordType = computed(() => (route.mode.value === 'view' && route.page.value !== 'queue' && route.page.value !== 'count' && route.page.value !== 'home' ? route.selectedRecordType.value : null))
// The top bar always says where you are: Build > page, or Records > Record
// Type (> the open Record).
const crumbs = computed<Crumb[]>(() => {
  if (route.mode.value === 'build') {
    const entry = pageEntry(route.page.value)
    // Only builders are told they are in Build; everyone else sees plain places.
    return [session.canBuild.value ? { label: 'Build' } : { label: 'Records', onClick: goHome }, ...(entry ? [{ label: entry.title, icon: entry.icon }] : [])]
  }
  if (route.page.value === 'home') return [{ label: 'Home', icon: House }]
  const stub = route.page.value === 'queue' || route.page.value === 'count' || route.page.value === 'reports' ? pageEntry(route.page.value) : undefined
  if (stub) return [{ label: 'Home', onClick: goHome }, { label: stub.title, icon: stub.icon }]
  const type = library.viewRecordType.value
  if (!type || library.unknownSelectedType.value) return [{ label: 'Records' }]
  const id = route.recordRoute.value
  const list: Crumb = { label: type.label, icon: recordTypeIconFor(type), tint: recordTypeTint(type) }
  if (!id) return [{ label: 'Home', onClick: goHome }, list]
  return [
    { label: 'Home', onClick: goHome },
    { ...list, onClick: () => { route.recordRoute.value = '' } },
    { label: id === 'new' ? 'New record' : id.length > 12 ? `${id.slice(0, 8)}…` : id },
  ]
})

function go(key: Page) {
  if (key === 'queue' || key === 'count' || key === 'home') route.openViewStub(key)
  else route.openBuildPage(key)
}

function goNotification(target: NotificationTarget) {
  if (target.kind === 'record') {
    route.openRecordType(target.recordType)
    route.recordRoute.value = target.recordId
  } else {
    route.openBuildPage(target.page)
  }
}

// Home follows the mode: the Build overview, or the first Record Type list
// in View.
function goHome() {
  // Someone without the build permission has one home, with their figures.
  if (route.mode.value === 'build' && !session.canBuild.value) route.setMode('view')
  if (route.mode.value === 'view') {
    route.openViewStub('home')
  } else {
    route.openBuildPage('overview')
  }
}

// The offline page replaces the desk while the browser has no connection;
// desk state lives in this setup scope, so it survives the swap. Coming
// back refreshes the desk, in case the server is down too.
function retryOnline() {
  if (!navigator.onLine) {
    toast.info('Still offline. Check your connection, then try again.')
    return
  }
  void session.recheck()
}

onMounted(async () => {
  theme.init()
  await session.startDesk()
})
</script>

<template>
  <OfflinePage v-if="!online" @retry="retryOnline" />
  <SignInPage
    v-else-if="session.authState.value === 'signed-out'"
    :has-users="session.hasUsers.value"
    :page-state="session.pageState.value"
    :note="session.signInNote.value"
    :checking="session.rechecking.value"
    @signed-in="session.signedIn"
    @recheck="session.recheck"
  />
  <SidebarProvider v-else-if="session.authState.value === 'signed-in'" :open="sidebarOpen" :class="sidebarOverlay ? 'sidebar-tablet-overlay' : undefined" @update:open="toggleSidebar">
    <AppSidebar
      :expanded="sidebarOpen"
      :overlay="sidebarOverlay"
      :mode="route.mode.value"
      :active-page="route.page.value"
      :can-build="session.canBuild.value"
      :permissions="session.user.value?.systemPermissions ?? []"
      :record-types="library.recordTypes.value"
      :view-record-types="primaryViewTypes"
      :active-record-type="activeRecordType"
      :workspace-name="session.workspaceName.value"
      :username="session.user.value?.username ?? ''"
      :preview="preview"
      :preview-allowed="previewAllowed"
      :preview-denied-reason="previewDeniedReason"
      :saved-lists="primaryLists"
      @saved-list="openSavedList"
      @home="goHome"
      @navigate="go"
      @set-mode="route.setMode"
      @record-type="route.openRecordType"
      @toggle="toggleSidebar"
      @open-palette="paletteOpen = true"
      @preview-select="preview.enter"
      @preview-exit="preview.exit"
      @preview-retry="preview.load"
    />
    <SidebarInset class="min-w-0">
      <DeskTopBar
        :sidebar-open="sidebarOpen"
        :crumbs="crumbs"
        :mode="route.mode.value"
        :can-build-desk="session.canBuild.value"
        :user="session.user.value"
        :is-dark="theme.isDark.value"
        :theme-mode="theme.mode.value"
        :workspace-name="session.workspaceName.value"
        :preview="preview"
        :preview-allowed="previewAllowed"
        :preview-denied-reason="previewDeniedReason"
        @toggle-sidebar="toggleSidebar"
        @set-mode="route.setMode"
        @open-palette="paletteOpen = true"
        @set-theme="theme.setMode"
        @navigate="go"
        @navigate-notification="goNotification"
        @change-password="session.changingPassword.value = true"
        @sign-out="session.signOut"
        @preview-select="preview.enter"
        @preview-exit="preview.exit"
        @preview-retry="preview.load"
      />
      <div class="flex min-h-0 min-w-0 flex-1">
        <HubSidebar
          v-if="hubShown && (isDesktop || isTablet)"
          :sections="hubSections"
          :record-type-key="viewScope.scopeTypeKey.value"
          :record-id="hubRecordId"
          :active="route.relatedRoute.value"
          :expanded="hubSidebarOpen"
          :overlay="hubSidebarOverlay"
          :back-label="`All ${scopeTypeLabel.toLowerCase()}`"
          @pick="openHubType"
          @toggle="toggleHubSidebar"
          @back="route.openRecordType(viewScope.scopeTypeKey.value)"
        />
        <PageSwitch :key="viewScope.epoch.value" :route="route" :session="session" :library="library" :preview="preview" />
        <ContextColumn />
      </div>
    </SidebarInset>
    <BottomNav
      :mode="route.mode.value"
      :build-entries="buildEntries"
      :view-record-types="primaryViewTypes"
      :hub-types="hubBarTypes"
      :hub-active-type="route.relatedRoute.value"
      :active-page="route.page.value"
      :active-record-type="activeRecordType"
      @navigate="go"
      @record-type="route.openRecordType"
      @hub-type="openHubType"
    />
    <CommandPalette
      v-model:open="paletteOpen"
      :build-entries="buildEntries"
      :record-types="library.viewRecordTypes.value"
      :is-dark="theme.isDark.value"
      :mode="route.mode.value"
      @navigate="go"
      @record-type="route.openRecordType"
      @toggle-theme="theme.toggle"
      @sign-out="session.signOut"
    />
    <MigrationDialog
      :record-type="library.pendingSave.value?.recordType ?? library.currentRecordType.value"
      :plan="library.pendingSave.value?.plan ?? null"
      @confirm="library.confirmPendingSave"
      @cancel="library.cancelPendingSave"
    />
    <ChangePasswordDialog v-model:open="session.changingPassword.value" />
    <StepUpDialog />
    <IdleWarningDialog />
  </SidebarProvider>
  <Toaster
    :position="toastTop ? 'top-center' : 'bottom-right'"
    :offset="toastTop ? { top: 'calc(var(--space-16) + var(--space-2))' } : undefined"
    :mobile-offset="isPhone ? { top: 'calc(var(--space-16) + var(--space-2))' } : undefined"
    :theme="theme.isDark.value ? 'dark' : 'light'"
  />
</template>
