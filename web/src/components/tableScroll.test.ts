import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
// Tables grow to their rows: the page is the only vertical scroller.
const sources = ['components/DataTable.vue', 'components/records/ChildRecords.vue', 'components/records/RecordContext.vue', 'pages/LabelsPage.vue', 'components/hub/HubOverview.vue']
describe('table scrolling', () => {
  for (const file of sources) {
    it(`${file} has no inner vertical scroller`, () => {
      const source = readFileSync(new URL(`../${file}`, import.meta.url), 'utf8')
      expect(source).not.toMatch(/overflow-y-(auto|scroll)|\bmax-h-|overflow-auto/)
    })
  }
  it('the datatable frame has no max-height', () => {
    const css = readFileSync(new URL('../style.css', import.meta.url), 'utf8')
    expect(css).not.toMatch(/\.datatable-frame\{max-height/)
  })
})
