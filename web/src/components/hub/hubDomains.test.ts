// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { groupTypesByLabel } from '@/components/record-types/groupLabels'
import { paymentPlan } from '@/components/records/paymentFacts'
import { summaryFooter } from '@/components/records/recordSummary'
import { create } from '@bufbuild/protobuf'
import { AggregatePointSchema, RelatedSummarySchema, StatusCountSchema } from '@/gen/athena/v1/records_pb'
import { domains } from './fixtures'
import { creatableLinks, effectSentence, hubTypeNames, linkFilter, planType, relatedTypes, scopeCandidates, summaryStrip, tabTypes } from './hubModel'
// The same hub, sidebar, strip and hover facts hold for every domain.
describe.each(domains)('hub model on the $name', (domain) => {
  const { types } = domain
  it('lists the scoped types by label and kind, in the primary sidebar order', () => {
    const sections = relatedTypes(types)
    expect(sections.map((s) => s.label)).toEqual(domain.labels)
    expect(sections.flatMap((s) => s.items.map((i) => i.typeName))).toEqual(domain.sidebar)
    const primaryOrder = groupTypesByLabel(types.filter((type) => type.scope_reach === 'scoped')).groups.map((group) => group.label)
    expect(sections.map((s) => s.label)).toEqual(primaryOrder)
  })
  it('leaves no type in both sidebars and keeps the scope and shared types in the primary one', () => {
    const inHub = hubTypeNames(types)
    const primary = types.filter((type) => !inHub.has(type.name)).map((type) => type.name)
    expect(primary).toEqual([domain.scope, domain.shared])
    expect(primary.filter((name) => domain.sidebar.includes(name))).toEqual([])
  })
  it('offers the scope type and finds the one-hop tabs and the links a new record can take', () => {
    expect(scopeCandidates(types, '').map((x) => x.name)).toContain(domain.scope)
    expect(tabTypes(types, domain.scope).map((x) => x.typeName)).toContain(domain.linked)
    expect(tabTypes(types, domain.billed).map((x) => x.typeName)).toContain(domain.payment)
    const linked = types.find((type) => type.name === domain.linked)!
    expect(creatableLinks(linked, domain.scope).map((x) => x.target_record_type)).toEqual([domain.scope])
    expect(creatableLinks(types.find((type) => type.name === domain.shared)!, domain.scope)).toEqual([])
    expect(linkFilter(domain.scope, 'abc-123')).toBe(`doc.${domain.scope} == "abc-123"`)
  })
  it('builds the strip and the effect sentence from the rollup alone', () => {
    const found = planType(types)
    expect(found?.type.name).toBe(domain.billed)
    const plan = paymentPlan(found!.type)!
    expect(plan.sourceType).toBe(domain.payment)
    const strip = summaryStrip(plan, { total: '100', paid: '40' }, 1)
    expect(strip.map((x) => x.text)).toEqual(['$100', '$40', '$60', '1'])
    expect(effectSentence(plan, { paid: '0' }, { total: '100', paid: '40' })).toBe('Paid $40. Total less paid $60.')
  })
  it('words the hover footer from the library label of the related type', () => {
    const related = types.find((type) => type.name === domain.linked)!
    const item = create(RelatedSummarySchema, {
      recordTypeKey: related.name, linkField: domain.scope, count: 2n, lastDate: '2026-11-25',
      byStatus: [create(StatusCountSchema, { status: 'A', count: 1n }), create(StatusCountSchema, { status: 'B', count: 1n })],
      series: ['2026-09-01', '2026-10-01', '2026-11-01'].map((bucket, i) => create(AggregatePointSchema, { bucket, value: String(i + 1) })),
    })
    const footer = summaryFooter([item], types)
    expect(footer?.text).toBe(`2 ${related.label.toLowerCase()}, last on 25 Nov 2026`)
    expect(footer?.chart?.choice.kind).toBe('donut')
  })
})
