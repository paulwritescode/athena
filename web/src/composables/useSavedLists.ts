import { ref } from 'vue'
import { listClient } from '@/api'
import type { SavedList } from '@/gen/athena/v1/lists_pb'
import { parseConditionTree } from '@/conditions'

// Every saved list the person may read, across Record Types, for the View
// sidebar's "Saved lists" group. A failure leaves the group out; the lists
// still work on each Record Type page.
const lists = ref<SavedList[]>([])
// A list picked in the sidebar waits here until the Records page for its
// Record Type has loaded and can apply it.
const requestedListId = ref('')

export function useSavedLists() {
  async function load() {
    try {
      const res = await listClient.listLists({ recordTypeKey: '', pageSize: 100 })
      lists.value = res.lists.filter((list) => parseConditionTree(list.conditionTree) !== null)
    } catch {
      lists.value = []
    }
  }
  return {
    lists,
    load,
    requestedListId,
    request(id: string) { requestedListId.value = id },
    clearRequest() { requestedListId.value = '' },
  }
}
