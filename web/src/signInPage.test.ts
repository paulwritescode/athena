// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import SignInPage from './pages/SignInPage.vue'
import { authClient } from './api'

vi.mock('./api', () => ({
  authClient: { login: vi.fn(), completeChallenge: vi.fn() },
}))
vi.mock('vue-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('@/art/ArtFigure.vue', () => ({ default: { render: () => null } }))

const cleanups: (() => void)[] = []
afterEach(() => {
  for (const cleanup of cleanups.splice(0)) cleanup()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

async function mountPage() {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const app = createApp({ setup: () => () => h(SignInPage, { hasUsers: true, pageState: null, note: '', checking: false }) })
  app.mount(el)
  cleanups.push(() => app.unmount())
  await nextTick()
}

function type(id: string, value: string) {
  const input = document.getElementById(id) as HTMLInputElement
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
}

describe('SignInPage', () => {
  it('signs in when the form is submitted, as Enter does', async () => {
    vi.mocked(authClient.login).mockResolvedValue({ session: undefined } as never)
    await mountPage()
    type('sign-in-username', 'paul')
    type('sign-in-password', 'a-long-password')
    await nextTick()
    document.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await nextTick()
    expect(authClient.login).toHaveBeenCalledWith({ username: 'paul', password: 'a-long-password', rememberDevice: false })
  })

  it('shows a failed sign-in under the form as well as in a toast', async () => {
    vi.mocked(authClient.login).mockRejectedValue(new Error('boom'))
    await mountPage()
    type('sign-in-username', 'paul')
    type('sign-in-password', 'a-long-password')
    await nextTick()
    document.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await new Promise((r) => setTimeout(r, 0))
    await nextTick()
    expect(document.querySelector('.sign-in-message')?.textContent).toBeTruthy()
  })
  it('has a submit button and no card around the form', async () => {
    await mountPage()
    expect(document.querySelector('form button[type="submit"]')).not.toBeNull()
    expect(document.querySelector('[data-slot="card"]')).toBeNull()
  })
})
