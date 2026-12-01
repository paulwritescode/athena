// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import LongTextField from './LongTextField.vue'
// The activity line once printed "Welcome all" twice in a row. The form must
// hand back exactly the text it was given and the text typed, with no joining.
describe('LongTextField round trip', () => {
  it('emits exactly what was typed and shows exactly what it was given', async () => {
    const el = document.createElement('div')
    document.body.appendChild(el)
    const model = ref('Welcome all')
    const emitted: string[] = []
    const app = createApp({ render: () => h(LongTextField, { id: 'notes', label: 'Notes', modelValue: model.value, 'onUpdate:modelValue': (value: string) => { emitted.push(value); model.value = value } }) })
    app.mount(el)
    await nextTick()
    const area = el.querySelector('textarea')!
    expect(area.value).toBe('Welcome all')
    area.value = 'Welcome all and thanks'
    area.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(emitted).toEqual(['Welcome all and thanks'])
    expect(area.value).toBe('Welcome all and thanks')
    app.unmount()
  })
})
