import { ref } from 'vue'
import { ApiError, gql, type Fetcher } from '../utils/graphql'

export interface Named {
  id: string
  code: string
  name: string
}

export interface FoundAsset {
  id: string
  title: string
}

/** Most there are; a picker of more would need a search. */
const MAX = 500

/** What a grant can be on: programs, the projects of one, and an asset found by id. */
export function useGrantTargets(fetcher?: Fetcher) {
  const programs = ref<Named[]>([])
  const projects = ref<Named[]>([])

  async function loadPrograms() {
    const data = await gql<{ programs: { nodes: Named[] } }>(
      `query GrantPrograms($first: Int) { programs(first: $first) { nodes { id code name } } }`,
      { first: MAX },
      fetcher,
    )
    programs.value = data.programs.nodes
  }

  async function loadProjects(programId: string) {
    projects.value = []
    const data = await gql<{ projects: { nodes: Named[] } }>(
      `query GrantProjects($p: ID, $first: Int) { projects(programId: $p, first: $first) { nodes { id code name } } }`,
      { p: programId, first: MAX },
      fetcher,
    )
    projects.value = data.projects.nodes
  }

  /** An asset by its id (AS-…) or a legacy id (VX-…); null when there is none. */
  async function findAsset(text: string): Promise<FoundAsset | null> {
    const key = text.trim()
    if (/^AS-/i.test(key)) {
      try {
        const data = await gql<{ asset: FoundAsset | null }>(`query GrantAsset($id: ID!) { asset(id: $id) { id title } }`, { id: key.toUpperCase() }, fetcher)
        return data.asset
      } catch (e) {
        // A malformed id is no asset either.
        if (e instanceof ApiError && e.code === 'INVALID_INPUT') return null
        throw e
      }
    }
    const data = await gql<{ assets: { nodes: FoundAsset[] } }>(
      `query GrantAssetByLegacyId($l: String) { assets(filter: { legacyId: $l }, first: 1) { nodes { id title } } }`,
      { l: key },
      fetcher,
    )
    return data.assets.nodes[0] ?? null
  }

  return { programs, projects, loadPrograms, loadProjects, findAsset }
}
