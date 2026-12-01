// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import DonutChart from './DonutChart.vue'
import { topWithOther } from './chartPicker'
const roots: { unmount: () => void; el: HTMLElement }[] = []
afterEach(() => {
  for (const root of roots.splice(0)) { root.unmount(); root.el.remove() }
})
async function mountDonut(values: number[], text?: (value: number) => string): Promise<HTMLElement> {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const items = values.map((value, index) => ({ key: `k${index}`, label: `Item ${index}`, value, text: text?.(value) }))
  const app = createApp({ render: () => h(DonutChart, { slices: topWithOther(items, 5), centerText: 'KSh 99' }) })
  app.mount(el)
  roots.push({ unmount: () => app.unmount(), el })
  await nextTick()
  return el
}
describe('DonutChart', () => {
  it('draws one slice per row, top five plus Other', async () => {
    const el = await mountDonut([9, 8, 7, 6, 5, 4, 3, 2])
    expect(el.querySelectorAll('[data-donut-slice]')).toHaveLength(6)
    expect(el.querySelectorAll('[data-donut-row]')).toHaveLength(6)
  })
  it('gives each slice a distinct colour and Other the muted grey', async () => {
    const el = await mountDonut([9, 8, 7, 6, 5, 4, 3, 2])
    const strokes = [...el.querySelectorAll('[data-donut-slice]')].map((node) => node.getAttribute('stroke'))
    expect(new Set(strokes).size).toBe(6)
    expect(strokes[5]).toBe('var(--muted-foreground)')
  })
  it('names every slice with its value and never truncates an amount', async () => {
    const el = await mountDonut([10400, 500], (value) => `KSh ${value.toLocaleString('en-US')}`)
    const slice = el.querySelector('[data-donut-slice]')!
    expect(slice.getAttribute('aria-label')).toContain('KSh 10,400')
    const amounts = [...el.querySelectorAll('[data-donut-amount]')]
    expect(amounts.map((node) => node.textContent)).toEqual(['KSh 10,400', 'KSh 500'])
    for (const node of amounts) {
      expect(node.className).not.toContain('truncate')
      expect(node.className).toContain('whitespace-nowrap')
    }
  })
  it('puts the hairline gap in the card colour between slices', async () => {
    const el = await mountDonut([3, 1])
    expect(el.querySelectorAll('circle[stroke="var(--card)"]')).toHaveLength(2)
  })
})
