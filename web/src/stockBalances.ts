import { addDecimalStrings } from './decimals'

export interface StockBalance { onHand: string; available: string; bins: number }

interface BinPage { bins: { itemId?: string; onHand: string; available: string }[]; nextPageToken: string }
type ListBins = (req: { itemIds: string[]; pageSize: number; pageToken: string }) => Promise<BinPage>

const batchSize = 200

// createStockBalances totals each item's bins across companies and
// locations. One ListBins call (paged) serves a whole page of Records. load
// resolves null when the lookup failed or a newer load started meanwhile, so
// a slow answer for an earlier page never overwrites the current one.
export function createStockBalances(listBins: ListBins) {
  let latest = 0
  return async function load(ids: string[]): Promise<Record<string, StockBalance> | null> {
    const request = ++latest
    try {
      const totals: Record<string, StockBalance> = {}
      for (const id of ids) totals[id] = { onHand: '0', available: '0', bins: 0 }
      for (let start = 0; start < ids.length; start += batchSize) {
        let token = ''
        do {
          const res = await listBins({ itemIds: ids.slice(start, start + batchSize), pageSize: 200, pageToken: token })
          for (const bin of res.bins) {
            const total = bin.itemId ? totals[bin.itemId] : undefined
            if (!total) continue
            total.bins += 1
            total.onHand = addDecimalStrings(total.onHand, bin.onHand)
            total.available = addDecimalStrings(total.available, bin.available)
          }
          token = res.nextPageToken
        } while (token)
      }
      return request === latest ? totals : null
    } catch {
      return null
    }
  }
}
