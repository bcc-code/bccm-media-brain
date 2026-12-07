import { ref, type Ref } from 'vue'
import { gql, type ApiError, type Fetcher } from '../utils/graphql'
import { SHEET_FIELDS, type ScrubSheet } from '../utils/scrub'

export interface AssetRow {
  id: string
  title: string
  legacyIds: string[]
  createdAt: string
  type: { name: string }
  /** Coarse first; the thumbnail uses only that one. */
  scrubSheets: ScrubSheet[]
}

export const PAGE_SIZES = [25, 50, 100] as const
export const DEFAULT_PAGE_SIZE = 50
/** The API refuses an offset past this (asset.MaxOffset); later pages are not offered. */
export const MAX_OFFSET = 100_000

/** Page and page size from the URL's query, falling back to page 1 and the default size. */
export function pageQuery(query: Record<string, unknown>): { page: number; size: number } {
  const int = (v: unknown) => (typeof v === 'string' && /^\d+$/.test(v) ? Number(v) : NaN)
  const size = int(query.size)
  const page = int(query.page)
  return {
    page: page >= 1 ? page : 1,
    size: (PAGE_SIZES as readonly number[]).includes(size) ? size : DEFAULT_PAGE_SIZE,
  }
}

/** The URL query for a page, leaving out what is the default. */
export function toQuery(p: { page: number; size: number }): Record<string, string> {
  const q: Record<string, string> = {}
  if (p.page > 1) q.page = String(p.page)
  if (p.size !== DEFAULT_PAGE_SIZE) q.size = String(p.size)
  return q
}

/** How many pages of size there are for total, at least one and no further than MAX_OFFSET. */
export function pageCount(total: number, size: number): number {
  return Math.max(1, Math.min(Math.ceil(total / size), Math.floor(MAX_OFFSET / size) + 1))
}

/** One numbered page of the assets the caller may see, newest first, and how many there are. */
export function useAssets(fetcher?: Fetcher) {
  const assets = ref([]) as Ref<AssetRow[]>
  const total = ref(0)
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<ApiError | null>(null)
  // A newer load wins: the answer to an older one is dropped.
  let generation = 0

  async function load(page: number, size: number) {
    const mine = ++generation
    loading.value = true
    error.value = null
    try {
      const data = await gql<{ assets: { nodes: AssetRow[]; totalCount: number } }>(
        `query Assets($first: Int, $offset: Int) {
          assets(first: $first, offset: $offset) {
            nodes { id title legacyIds createdAt type { name } scrubSheets { ${SHEET_FIELDS} } }
            totalCount
          }
        }`,
        { first: size, offset: (page - 1) * size },
        fetcher,
      )
      if (mine !== generation) return
      assets.value = data.assets.nodes
      total.value = data.assets.totalCount
      loaded.value = true
    } catch (e) {
      if (mine === generation) error.value = e as ApiError
    } finally {
      if (mine === generation) loading.value = false
    }
  }

  return { assets, total, loading, loaded, error, load }
}
