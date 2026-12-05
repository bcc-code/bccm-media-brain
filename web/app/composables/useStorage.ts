import { ref } from 'vue'
import { gql, type ApiError, type Fetcher } from '../utils/graphql'

export const LOCATION_KINDS = ['NAS', 'LTO', 'S3', 'LOCAL'] as const
export type LocationKind = (typeof LOCATION_KINDS)[number]

export interface LocationInput {
  name: string
  kind: LocationKind
  /** file:///mnt/…/ for storage this server reads (previews, scrub sheets). */
  baseUri: string
  online: boolean
}

export interface StorageLocation extends LocationInput {
  id: string
  revision: number
  createdAt: string
}

const FIELDS = 'id revision name kind baseUri online createdAt'

const byName = (a: StorageLocation, b: StorageLocation) => a.name.localeCompare(b.name)

/** Storage locations: where file copies are. Administrators only, as the API decides. */
export function useStorage(fetcher?: Fetcher) {
  const locations = ref<StorageLocation[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<ApiError | null>(null)

  async function load() {
    loading.value = true
    error.value = null
    try {
      const data = await gql<{ storageLocations: StorageLocation[] }>(`query StorageLocations { storageLocations { ${FIELDS} } }`, {}, fetcher)
      locations.value = data.storageLocations
      loaded.value = true
    } catch (e) {
      error.value = e as ApiError
    } finally {
      loading.value = false
    }
  }

  /** Rejects with the ApiError, for the form to show beside its field. */
  async function create(input: LocationInput): Promise<StorageLocation> {
    const data = await gql<{ createStorageLocation: StorageLocation }>(
      `mutation CreateStorageLocation($in: StorageLocationInput!) { createStorageLocation(input: $in) { ${FIELDS} } }`,
      { in: input },
      fetcher,
    )
    locations.value = [...locations.value, data.createStorageLocation].sort(byName)
    return data.createStorageLocation
  }

  /** Sends the revision it was edited from: a change made meanwhile by someone else is a conflict, not lost. */
  async function update(id: string, input: LocationInput): Promise<StorageLocation> {
    const current = locations.value.find((l) => l.id === id)
    const data = await gql<{ updateStorageLocation: StorageLocation }>(
      `mutation UpdateStorageLocation($id: ID!, $in: StorageLocationInput!, $rev: Int) {
        updateStorageLocation(id: $id, input: $in, expectedRevision: $rev) { ${FIELDS} }
      }`,
      { id, in: input, rev: current?.revision ?? null },
      fetcher,
    )
    const updated = data.updateStorageLocation
    locations.value = locations.value.map((l) => (l.id === id ? updated : l)).sort(byName)
    return updated
  }

  /** Refused while copies are registered on the location. */
  async function remove(id: string): Promise<void> {
    await gql(`mutation DeleteStorageLocation($id: ID!) { deleteStorageLocation(id: $id) }`, { id }, fetcher)
    locations.value = locations.value.filter((l) => l.id !== id)
  }

  return { locations, loading, loaded, error, load, create, update, remove }
}
