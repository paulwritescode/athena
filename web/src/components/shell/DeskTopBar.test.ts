// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick, type Component } from 'vue'
import { TooltipProvider } from 'reka-ui'
import DeskTopBar from './DeskTopBar.vue'
import { useViewScope } from '@/composables/useViewScope'

Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: () => ({ matches: true, media: '', addEventListener: () => {}, removeEventListener: () => {}, addListener: () => {}, removeListener: () => {}, dispatchEvent: () => false, onchange: null }),
})
const roots: { unmount: () => void; el: HTMLElement }[] = []
afterEach(() => {
  for (const root of roots.splice(0)) { root.unmount(); root.el.remove() }
})
async function mountBar(canBuildDesk: boolean): Promise<string> {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const props = {
    sidebarOpen: true,
    crumbs: [{ label: 'Records' }],
    mode: 'view',
    canBuildDesk,
    user: { username: 'pat', displayName: 'Pat', owner: false, systemPermissions: [] },
    isDark: false,
    themeMode: 'light',
    workspaceName: 'Gravitus',
    preview: { roles: { value: [] }, rolesState: { value: 'ready' }, previewName: { value: '' }, previewing: { value: false }, role: { value: null } },
    previewAllowed: false,
    previewDeniedReason: '',
  }
  // The sidebar provider supplies the tooltip context in the app.
  const app = createApp({ render: () => h(TooltipProvider as Component, null, () => h(DeskTopBar as Component, props)) })
  app.mount(el)
  roots.push({ unmount: () => app.unmount(), el })
  await nextTick()
  return el.textContent ?? ''
}
describe('top bar', () => {
  it('carries no Build and View switch or theme toggle for anyone', async () => {
    for (const canBuild of [false, true]) {
      const el = await mountBar(canBuild)
      expect(el).not.toContain('Build')
      expect(el).not.toContain('View')
      expect(document.querySelector('[aria-label^="Theme"]')).toBeNull()
    }
  })
})
describe('scope chip', () => {
  it('reads "{Label}: All" in the header, names the pick, and never says Scope', async () => {
    const scope = useViewScope()
    scope.scopeTypeKey.value = 'event'
    scope.typeLabel.value = 'Event'
    scope.choices.value = [{ id: 'e1', label: 'Wedding' }]
    try {
      expect(await mountBar(false)).toContain('Event: All')
      scope.selectedId.value = 'e1'
      const text = await mountBar(false)
      expect(text).toContain('Event: Wedding')
      expect(text).not.toContain('Scope')
      const chip = document.querySelector('[data-scope-chip]')
      expect(chip?.getAttribute('aria-label')).toContain('Event: Wedding')
    } finally {
      scope.clear()
    }
  })
  it('renders nothing when the Workspace has no scope type', async () => {
    await mountBar(false)
    expect(document.querySelector('[data-scope-chip]')).toBeNull()
  })
})
