<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { Code, ConnectError } from '@connectrpc/connect'
import { toast } from 'vue-sonner'
import { stockClient } from '../api'
import type { AccountCheck, IntegrityLogRow } from '../gen/athena/v1/stock_pb'
import ActionButton from '@/components/ActionButton.vue'
import DataTable, { type TableFilter } from '@/components/DataTable.vue'
import DetailSheet from '@/components/DetailSheet.vue'
import FormSection from '@/components/FormSection.vue'
import PageHeader from '@/components/PageHeader.vue'
import PrimaryCell from '@/components/PrimaryCell.vue'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { useCompanies } from '@/composables/useCompanies'
import { formatWhen } from '../times'
import { ClipboardCheck } from '@/icons'

// The Stock check page compares stock value to the books (ADR-0032,
// Proposed): it runs the per-account comparison at a cutoff, shows which
// accounts match, and lists past differences with their owners.

const props = defineProps<{ permissions: string[]; username: string }>()

const canRun = computed(() => props.permissions.includes('stock:write'))

function describe(err: unknown, action: string): string {
  if (!(err instanceof ConnectError)) return `Could not ${action}.`
  if (err.code === Code.PermissionDenied) return `You do not have permission to ${action}.`
  return `Could not ${action}: ${err.rawMessage}`
}

function short(id: string): string {
  return id.length > 8 ? `${id.slice(0, 8)}…` : id
}

function pretty(raw: string): string {
  if (!raw) return '—'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

function today(): string {
  return new Date().toISOString().slice(0, 10)
}

const company = ref('')
// The company is picked for you: the Workspace's own, shown by name.
const companyList = useCompanies()
onMounted(async () => {
  await companyList.load()
  if (!company.value) company.value = companyList.defaultName.value
})
const book = ref('main')
const cutoff = ref(today())
const owner = ref('')

const running = ref(false)
const runError = ref<string | null>(null)
const matched = ref<boolean | null>(null)
const accounts = ref<AccountCheck[]>([])
const runCutoff = ref('')

async function runCheck() {
  if (!company.value.trim() || !cutoff.value) {
    runError.value = 'Enter a company and a cutoff date.'
    return
  }
  running.value = true
  runError.value = null
  try {
    const res = await stockClient.runStockCheck({
      company: company.value.trim(),
      book: book.value.trim() || 'main',
      cutoff: cutoff.value,
      owner: owner.value.trim(),
    })
    matched.value = res.matched
    accounts.value = res.accounts
    runCutoff.value = cutoff.value
    if (res.matched) {
      toast.success(`Stock equals the books at ${cutoff.value}.`)
    } else {
      const n = res.accounts.filter((account) => !account.match).length
      toast.error(`${n === 1 ? 'One account differs' : `${n} accounts differ`} — logged with its owner.`)
    }
    void loadHistory(true)
  } catch (err) {
    runError.value = describe(err, 'run the check')
  } finally {
    running.value = false
  }
}

type Tone = 'secondary' | 'outline' | 'destructive'

function matchTone(match: boolean): Tone {
  return match ? 'secondary' : 'destructive'
}

function statusTone(status: string): Tone {
  if (status === 'open') return 'destructive'
  if (status === 'resolved') return 'secondary'
  return 'outline'
}

const accountColumns = [
  {
    id: 'account', header: 'Account', accessorFn: (row: AccountCheck) => row.controlAccount, meta: { label: 'Account' },
    cell: ({ row }: { row: { original: AccountCheck } }) => h(PrimaryCell, { title: row.original.controlAccount }),
  },
  {
    id: 'books', header: 'On the books', accessorFn: (row: AccountCheck) => row.expected, meta: { label: 'On the books', numeric: true },
  },
  {
    id: 'stock', header: 'In stock', accessorFn: (row: AccountCheck) => row.observed, meta: { label: 'In stock', numeric: true },
  },
  {
    id: 'difference', header: 'Difference', accessorFn: (row: AccountCheck) => row.difference, meta: { label: 'Difference', numeric: true },
  },
  {
    id: 'result', header: 'Result', accessorFn: (row: AccountCheck) => row.match,
    cell: ({ row }: { row: { original: AccountCheck } }) => h(Badge, { variant: matchTone(row.original.match) }, () => (row.original.match ? 'Match' : 'Differs')),
  },
]

const history = ref<IntegrityLogRow[]>([])
const historyLoading = ref(false)
const historyError = ref<string | null>(null)
const historyPage = ref(1)
const historyHasNext = ref(false)
const historyTokens = ref<string[]>([''])
const historyPageSize = ref(25)
const historyStatusSelected = ref<string[]>([])
let historyRequest = 0

const historyPaging = computed(() => ({ page: historyPage.value, total: null as number | null, hasNext: historyHasNext.value }))
const historyFilters = computed<TableFilter[]>(() => [
  {
    id: 'status', label: 'Status',
    options: ['open', 'acknowledged', 'resolved'].map((status) => ({ value: status, label: status })),
    selected: historyStatusSelected.value,
  },
])

async function loadHistory(reset = true) {
  if (reset) {
    historyPage.value = 1
    historyTokens.value = ['']
  }
  const request = ++historyRequest
  historyLoading.value = true
  historyError.value = null
  try {
    const res = await stockClient.listIntegrityLog({
      company: company.value.trim(),
      book: book.value.trim() || 'main',
      status: historyStatusSelected.value[0] ?? '',
      pageSize: historyPageSize.value,
      pageToken: historyTokens.value[historyPage.value - 1] ?? '',
    })
    if (request !== historyRequest) return
    history.value = res.rows
    historyHasNext.value = res.nextPageToken !== ''
    if (res.nextPageToken && historyPage.value === historyTokens.value.length) historyTokens.value.push(res.nextPageToken)
  } catch (err) {
    if (request !== historyRequest) return
    historyError.value = describe(err, 'load past checks')
  } finally {
    if (request === historyRequest) historyLoading.value = false
  }
}

function historyPrevPage() {
  if (historyPage.value <= 1) return
  historyPage.value -= 1
  void loadHistory(false)
}

function historyNextPage() {
  if (!historyHasNext.value) return
  historyPage.value += 1
  void loadHistory(false)
}

function onHistoryFiltersChanged(next: TableFilter[]) {
  const selected = next.find((filter) => filter.id === 'status')?.selected ?? []
  historyStatusSelected.value = selected.length > 1 ? selected.slice(-1) : selected
  void loadHistory(true)
}

const historyColumns = [
  {
    id: 'cutoff', header: 'Cutoff', accessorFn: (row: IntegrityLogRow) => row.cutoffDate, meta: { label: 'Cutoff' },
    cell: ({ row }: { row: { original: IntegrityLogRow } }) => h(PrimaryCell, { title: row.original.cutoffDate, subtitle: short(row.original.id) }),
  },
  {
    id: 'account', header: 'Account', accessorFn: (row: IntegrityLogRow) => row.controlAccount, meta: { label: 'Account' },
  },
  {
    id: 'books', header: 'On the books', accessorFn: (row: IntegrityLogRow) => row.expected, meta: { label: 'On the books', numeric: true },
  },
  {
    id: 'stock', header: 'In stock', accessorFn: (row: IntegrityLogRow) => row.observed, meta: { label: 'In stock', numeric: true },
  },
  {
    id: 'owner', header: 'Owner', accessorFn: (row: IntegrityLogRow) => row.owner, meta: { label: 'Owner' },
  },
  {
    id: 'status', header: 'Status', accessorFn: (row: IntegrityLogRow) => row.status,
    cell: ({ row }: { row: { original: IntegrityLogRow } }) => h(Badge, { variant: statusTone(row.original.status) }, () => row.original.status),
  },
  {
    id: 'logged', header: 'Logged', accessorFn: (row: IntegrityLogRow) => row.createdAt, meta: { label: 'Logged' },
    cell: ({ row }: { row: { original: IntegrityLogRow } }) => formatWhen(row.original.createdAt),
  },
]

const openRow = ref<IntegrityLogRow | null>(null)

onMounted(() => {
  void loadHistory(true)
})
</script>

<template>
  <div class="space-y-6">
    <PageHeader
      title="Stock check"
      description="Compare stock value to the books at a cutoff. Differences are logged with their owner."
    />

    <FormSection title="Run the check" description="Covers every item account at the cutoff.">
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div class="settings-field">
          <Label for="stock-check-company">Company</Label>
          <NativeSelect v-if="companyList.companies.value.length > 0" id="stock-check-company" v-model="company" :disabled="running" aria-label="Company">
            <NativeSelectOption v-for="option in companyList.companies.value" :key="option.value" :value="option.value">{{ option.label }}</NativeSelectOption>
          </NativeSelect>
          <Input v-else id="stock-check-company" v-model="company" autocomplete="off" spellcheck="false" :disabled="running" />
        </div>
        <div class="settings-field">
          <Label for="stock-check-book">Book</Label>
          <Input id="stock-check-book" v-model="book" autocomplete="off" spellcheck="false" :disabled="running" />
        </div>
        <div class="settings-field">
          <Label for="stock-check-cutoff">Cutoff</Label>
          <Input id="stock-check-cutoff" v-model="cutoff" type="date" :disabled="running" />
        </div>
        <div class="settings-field">
          <Label for="stock-check-owner">Owner (optional)</Label>
          <Input id="stock-check-owner" v-model="owner" :placeholder="username" autocomplete="off" :disabled="running" />
        </div>
      </div>
      <div class="mt-3">
        <ActionButton
          kind="primary"
          label="Run the check"
          :busy="running"
          :disabled-reason="canRun ? null : 'You do not have permission to run the check.'"
          @click="runCheck"
        />
      </div>
      <p v-if="runError" class="text-destructive text-caption mt-2" role="alert">{{ runError }}</p>

      <div v-if="matched !== null" class="mt-4">
        <p v-if="matched" class="text-caption text-muted-foreground">Stock equals the books at {{ runCutoff }}.</p>
        <DataTable
          v-else
          :columns="accountColumns"
          :data="accounts.filter((account) => !account.match)"
          table-id="stock-check-results"
          :get-row-id="(account) => account.controlAccount"
          :loading="running"
          :empty-icon="ClipboardCheck"
          empty-title="Everything matches"
          empty-body="Every account agrees with the books at this cutoff."
        />
        <DataTable
          v-if="matched"
          :columns="accountColumns"
          :data="accounts"
          table-id="stock-check-results"
          :get-row-id="(account) => account.controlAccount"
          :loading="running"
          :empty-icon="ClipboardCheck"
          empty-title="No accounts"
          empty-body="No stock accounts posted yet."
        />
      </div>
    </FormSection>

    <FormSection title="Past checks" description="Newest differences first.">
      <DataTable
        :columns="historyColumns"
        :data="history"
        table-id="stock-check-history"
        :get-row-id="(row) => row.id"
        :filters="historyFilters"
        :server-paging="historyPaging"
        :loading="historyLoading"
        :error="historyError"
        clickable
        :empty-icon="ClipboardCheck"
        empty-title="No differences yet"
        empty-body="Logged differences will appear here with their owners."
        @row-click="(row) => { openRow = row }"
        @update:filters="onHistoryFiltersChanged"
        @prev-page="historyPrevPage"
        @next-page="historyNextPage"
        @update:page-size="(size) => { historyPageSize = size; void loadHistory(true) }"
        @retry="loadHistory(false)"
      />
    </FormSection>

    <DetailSheet
      v-if="openRow"
      :open="true"
      :title="`Check at ${openRow.cutoffDate}`"
      @update:open="(value: boolean) => { if (!value) openRow = null }"
    >
      <template #status>
        <Badge :variant="statusTone(openRow.status)">{{ openRow.status }}</Badge>
      </template>
      <div class="sheet-section">
        <pre class="text-caption whitespace-pre-wrap">{{ pretty(openRow.detail) }}</pre>
      </div>
    </DetailSheet>
  </div>
</template>
