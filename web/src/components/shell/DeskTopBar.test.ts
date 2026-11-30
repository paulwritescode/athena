// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick, type Component } from 'vue'
import { TooltipProvider } from 'reka-ui'
import DeskTopBar from './DeskTopBar.vue'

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
    themeLabel: 'Light',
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
describe('Build and View switch', () => {
  it('is hidden from everyone without the build permission', async () => {
    const text = await mountBar(false)
    expect(text).not.toContain('Build')
    expect(text).not.toContain('View')
  })
  it('shows for people who hold it', async () => {
    const text = await mountBar(true)
    expect(text).toContain('Build')
    expect(text).toContain('View')
  })
})
