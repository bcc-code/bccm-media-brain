import { ref } from 'vue'
import { gql, type ApiError, type Fetcher } from '../utils/graphql'

/**
 * - `ok`: the caller may see something, or the check failed and the page should say why itself.
 * - `none`: signed in, but granted nothing yet.
 * - `refused`: the account may not use MediaBrain at all (not in its group, or switched off).
 */
export type AccessState = 'loading' | 'ok' | 'none' | 'refused'

export function useAccess(fetcher?: Fetcher) {
  const state = ref<AccessState>('loading')
  const me = ref<{ name: string | null; email: string | null } | null>(null)

  async function check() {
    state.value = 'loading'
    try {
      const data = await gql<{ me: { name: string | null; email: string | null }; hasAccess: boolean }>(
        `query Access { me { name email } hasAccess }`,
        {},
        fetcher,
      )
      me.value = data.me
      state.value = data.hasAccess ? 'ok' : 'none'
    } catch (e) {
      const code = (e as ApiError).code
      state.value = code === 'FORBIDDEN' || code === 'HTTP_403' ? 'refused' : 'ok'
    }
  }

  return { state, me, check }
}
