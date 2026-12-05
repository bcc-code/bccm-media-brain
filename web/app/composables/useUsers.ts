import { ref } from 'vue'
import { gql, type ApiError, type Fetcher } from '../utils/graphql'
import { usePaged, type Page } from './usePaged'

export type GrantScope = 'PROGRAM' | 'PROJECT' | 'ASSET'
export const LEVELS = ['VIEW', 'DOWNLOAD_ORIGINAL', 'EDIT', 'DELETE', 'ADMIN'] as const
export type Level = (typeof LEVELS)[number]

/** A grant of the user's own, or of one of their groups (groupId set). */
export interface UserGrant {
  id: string
  scope: GrantScope
  scopeId: string
  level: Level
  groupId: string | null
  expiresAt: string | null
  program: { id: string; code: string; name: string } | null
  project: { id: string; code: string; name: string } | null
  asset: { id: string; title: string } | null
}

export interface NewGrant {
  scope: GrantScope
  scopeId: string
  level: Level
  /** ISO time, or null for no end. */
  expiresAt: string | null
}

export interface Person {
  id: string
  email: string | null
  name: string | null
  active: boolean
  isAdmin: boolean
  createdAt: string
  groups: { id: string; name: string }[]
  grants: UserGrant[]
}

export const USER_PAGE = 50

const GRANT = 'id scope scopeId level groupId expiresAt program { id code name } project { id code name } asset { id title }'

const FIELDS = `id email name active isAdmin createdAt groups { id name } grants { ${GRANT} }`

/** People (not service accounts), searched by name or email. */
export function useUsers(fetcher?: Fetcher) {
  const search = ref('')
  /** The caller, whose own row cannot be switched off or demoted from here. */
  const meId = ref<string | null>(null)
  /** Ids of the users with a change waiting for the server. */
  const saving = ref<Set<string>>(new Set())
  const changeError = ref<ApiError | null>(null)

  const list = usePaged<Person>(async (after) => {
    const text = search.value.trim()
    const data = await gql<{ me: { id: string }; users: Page<Person> }>(
      `query Users($filter: UserFilter, $first: Int, $after: String) {
        me { id }
        users(filter: $filter, first: $first, after: $after) {
          nodes { ${FIELDS} }
          pageInfo { hasNextPage endCursor }
        }
      }`,
      { filter: { kind: 'PERSON', search: text || null }, first: USER_PAGE, after },
      fetcher,
    )
    meId.value = data.me.id
    return data.users
  })

  /** Sends a mutation that answers the changed user and puts the answer in the list. */
  async function change(id: string, mutation: string, variables: Record<string, unknown>) {
    changeError.value = null
    saving.value = new Set(saving.value).add(id)
    try {
      const data = await gql<Record<string, Person>>(mutation, variables, fetcher)
      const updated = Object.values(data)[0]!
      list.items.value = list.items.value.map((u) => (u.id === updated.id ? updated : u))
    } catch (e) {
      changeError.value = e as ApiError
    } finally {
      const next = new Set(saving.value)
      next.delete(id)
      saving.value = next
    }
  }

  function setAdmin(id: string, admin: boolean) {
    return change(
      id,
      `mutation SetUserAdmin($user: String!, $admin: Boolean!) {
        setUserAdmin(user: $user, admin: $admin) { ${FIELDS} }
      }`,
      { user: id, admin },
    )
  }

  function setActive(id: string, active: boolean) {
    return change(
      id,
      `mutation SetUserActive($user: String!, $active: Boolean!) {
        setUserActive(user: $user, active: $active) { ${FIELDS} }
      }`,
      { user: id, active },
    )
  }

  function withGrants(userId: string, change: (grants: UserGrant[]) => UserGrant[]) {
    list.items.value = list.items.value.map((u) => (u.id === userId ? { ...u, grants: change(u.grants) } : u))
  }

  /** Grants the user access to one object. Rejects with the ApiError, for the form to show. */
  async function addGrant(userId: string, input: NewGrant) {
    const data = await gql<{ grantAccess: UserGrant }>(
      `mutation GrantAccess($in: GrantInput!) { grantAccess(input: $in) { ${GRANT} } }`,
      { in: { ...input, userId } },
      fetcher,
    )
    withGrants(userId, (grants) => [...grants, data.grantAccess])
  }

  /** Takes one of the user's own grants away; a group's is changed on the group. */
  async function revokeGrant(userId: string, grantId: string) {
    await gql(`mutation RevokeAccess($id: ID!) { revokeAccess(id: $id) }`, { id: grantId }, fetcher)
    withGrants(userId, (grants) => grants.filter((g) => g.id !== grantId))
  }

  return { users: list.items, search, meId, saving, changeError, setAdmin, setActive, addGrant, revokeGrant, ...list }
}
