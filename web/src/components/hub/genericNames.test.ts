// @vitest-environment node
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
// The hub and the hover card read Record Type attributes, never names. These
// files may not name an industry type: the platform serves any Workspace.
const root = resolve(__dirname, '../../../..')
const files = [
  'web/src/components/hub/hubModel.ts',
  'web/src/components/shell/HubSidebar.vue',
  'web/src/pages/RecordHubPage.vue',
  'web/src/components/records/RecordHoverCard.vue',
  'web/src/components/records/RecordCardBody.vue',
  'web/src/components/records/recordSummary.ts',
  'web/src/components/hub/HubOverview.vue',
  'web/src/components/shell/BottomNav.vue',
  'web/src/components/PageSwitch.vue',
  'web/src/App.vue',
  'web/src/composables/useViewScope.ts',
  'web/src/composables/useHubShell.ts',
  'internal/server/record_summary.go',
]
const words = /\b(client|clients|invoice|invoices|payment|payments|supplier|suppliers|customer|customers|job|jobs|bill|bills|part|parts)\b/i
function code(source: string): string {
  return source.replace(/<!--[\s\S]*?-->/g, '').replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '').replace(/\s\/\/ .*$/gm, '')
}
describe('platform hub and hover code', () => {
  it.each(files)('%s names no industry type', (file) => {
    const hits = code(readFileSync(resolve(root, file), 'utf8')).split('\n').filter((line) => words.test(line))
    expect(hits).toEqual([])
  })
})
