import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import UserGrants from '../app/components/UserGrants.vue'
import { useGrantTargets } from '../app/composables/useGrantTargets'
import type { NewGrant } from '../app/composables/useUsers'
import { ApiError } from '../app/utils/graphql'
import { apiError, fakeFetch, json, page, person, userGrant } from './helpers'

afterEach(() => vi.unstubAllGlobals())

const programs = () =>
  page('programs', [
  { id: 'PG-1', code: 'AC', name: 'Autumn conference' },
  { id: 'PG-2', code: 'BX', name: 'Bible Explorer' },
])

function mountGrants(user = person(), answers: (Response | Error)[] = [programs()], add = vi.fn(), revoke = vi.fn()) {
  const { fetcher, sent } = fakeFetch(...answers)
  vi.stubGlobal('fetch', fetcher)
  const wrapper = mount(UserGrants, { props: { user, add, revoke }, attachTo: document.body })
  return { wrapper, sent, add, revoke }
}

describe('UserGrants', () => {
  it('lists own grants with a revoke and a group\'s with where it comes from', async () => {
    const user = person({
      groups: [{ id: 'UG-1', name: 'crew' }],
      grants: [
        userGrant(),
        userGrant({ id: 'GR-2', scope: 'PROJECT', scopeId: 'PJ-1', level: 'EDIT', groupId: 'UG-1', program: null, project: { id: 'PJ-1', code: 'AC26', name: 'Main hall' } }),
        userGrant({ id: 'GR-3', scope: 'ASSET', scopeId: 'AS-1', level: 'DOWNLOAD_ORIGINAL', program: null, asset: { id: 'AS-1', title: 'Opening' }, expiresAt: '2027-01-01T00:00:00Z' }),
        userGrant({ id: 'GR-4', scope: 'ASSET', scopeId: 'AS-9', groupId: 'UG-gone', program: null }),
      ],
    })
    const { wrapper: w, revoke } = mountGrants(user)
    await flushPromises()
    const rows = w.findAll('[data-test=grant]')
    expect(rows[0]!.text()).toContain('AC · Autumn conference')
    expect(rows[0]!.text()).toContain('View')
    expect(rows[1]!.text()).toContain('AC26 · Main hall')
    expect(rows[1]!.get('[data-test=via-group]').text()).toBe('through crew')
    expect(rows[1]!.find('[data-test=revoke]').exists()).toBe(false)
    expect(rows[2]!.text()).toContain('Opening')
    expect(rows[2]!.text()).toContain('Download original')
    expect(rows[2]!.text()).toContain('until 2027-01-01')
    // An object the caller cannot see is shown by its id; a group not loaded, by its id.
    expect(rows[3]!.text()).toContain('AS-9')
    expect(rows[3]!.get('[data-test=via-group]').text()).toBe('through UG-gone')

    await rows[0]!.get('[data-test=revoke]').trigger('click')
    await flushPromises()
    expect(revoke).toHaveBeenCalledWith('GR-1')
    w.unmount()
  })

  it('says when there are none', async () => {
    let { wrapper: w } = mountGrants()
    await flushPromises()
    expect(w.get('[data-test=no-grants]').text()).toBe('No grants: this user sees nothing.')
    w.unmount()
    ;({ wrapper: w } = mountGrants(person({ isAdmin: true })))
    await flushPromises()
    expect(w.get('[data-test=no-grants]').text()).toContain('administrators see everything')
    w.unmount()
  })

  it('grants a program, with an end date', async () => {
    const { wrapper: w, add } = mountGrants()
    await flushPromises()
    const form = w.get('[data-test=add-grant]')
    expect(form.get('[data-test=grant-submit]').attributes('disabled')).toBeDefined()
    await form.get('[data-test=program]').setValue('PG-2')
    await form.get('[data-test=level]').setValue('EDIT')
    await form.get('[data-test=expires]').setValue('2027-03-01')
    await form.trigger('submit')
    await flushPromises()
    expect(add).toHaveBeenCalledWith({ scope: 'PROGRAM', scopeId: 'PG-2', level: 'EDIT', expiresAt: '2027-03-01T00:00:00Z' } satisfies NewGrant)
    expect((form.get('[data-test=expires]').element as HTMLInputElement).value).toBe('')
    w.unmount()
  })

  it('grants a project of the chosen program', async () => {
    const projects = page('projects', [{ id: 'PJ-1', code: 'AC26', name: 'Main hall' }])
    const { wrapper: w, add, sent } = mountGrants(person(), [programs(), projects, page('projects', [])])
    await flushPromises()
    const form = w.get('[data-test=add-grant]')
    await form.get('[data-test=program]').setValue('PG-1')
    await form.get('[data-test=scope]').setValue('PROJECT')
    await flushPromises()
    expect(sent[1]!.variables).toEqual({ p: 'PG-1', first: 500 })
    await form.get('[data-test=project]').setValue('PJ-1')
    await form.trigger('submit')
    await flushPromises()
    expect(add).toHaveBeenCalledWith({ scope: 'PROJECT', scopeId: 'PJ-1', level: 'VIEW', expiresAt: null })
    // Another program: its projects are loaded, and it has none.
    await form.get('[data-test=program]').setValue('PG-2')
    await flushPromises()
    expect(form.get('[data-test=project]').text()).toContain('No projects')
    w.unmount()
  })

  it('finds an asset by id or legacy id before granting it', async () => {
    const { wrapper: w, add, sent } = mountGrants(person(), [
      programs(),
      page('assets', [{ id: 'AS-7', title: 'Josiah' }]),
      page('assets', []),
      json({ data: { asset: { id: 'AS-8', title: 'Opening' } } }),
    ])
    await flushPromises()
    const form = w.get('[data-test=add-grant]')
    await form.get('[data-test=scope]').setValue('ASSET')
    await form.get('[data-test=find]').trigger('click') // nothing typed: nothing asked
    await form.get('[data-test=asset]').setValue('VX-471046')
    await form.get('[data-test=asset]').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(sent[1]!.variables).toEqual({ l: 'VX-471046' })
    expect(form.get('[data-test=found]').text()).toBe('Josiah')

    await form.get('[data-test=asset]').setValue('VX-0')
    expect(form.find('[data-test=found]').exists()).toBe(false)
    await form.get('[data-test=find]').trigger('click')
    await flushPromises()
    expect(form.get('[data-test=missing]').text()).toBe('No such asset.')
    expect(form.get('[data-test=grant-submit]').attributes('disabled')).toBeDefined()

    await form.get('[data-test=asset]').setValue('as-8')
    await form.get('[data-test=find]').trigger('click')
    await flushPromises()
    expect(sent[3]!.variables).toEqual({ id: 'AS-8' })
    await form.trigger('submit')
    await flushPromises()
    expect(add).toHaveBeenCalledWith({ scope: 'ASSET', scopeId: 'AS-8', level: 'VIEW', expiresAt: null })
    w.unmount()
  })

  it('shows what the server refuses', async () => {
    const add = vi.fn().mockRejectedValueOnce(new ApiError('needs ADMIN on the object', 'FORBIDDEN')).mockRejectedValueOnce(new Error('boom'))
    const revoke = vi.fn().mockRejectedValue(new ApiError('not found', 'NOT_FOUND'))
    const { wrapper: w } = mountGrants(person({ grants: [userGrant()] }), [programs()], add, revoke)
    await flushPromises()
    const form = w.get('[data-test=add-grant]')
    await form.get('[data-test=program]').setValue('PG-1')
    await form.trigger('submit')
    await flushPromises()
    expect(w.get('[data-test=grant-error]').text()).toBe('needs ADMIN on the object')
    await form.trigger('submit')
    await flushPromises()
    expect(w.get('[data-test=grant-error]').text()).toBe('Something went wrong.')
    await w.get('[data-test=revoke]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test=grant-error]').text()).toBe('not found')
    w.unmount()
  })

  it('shows a failure to load programs, projects or an asset', async () => {
    const down = () => apiError('database down', { code: 'INTERNAL' })
    let { wrapper: w } = mountGrants(person(), [down()])
    await flushPromises()
    expect(w.get('[data-test=grant-error]').text()).toBe('database down')
    w.unmount()

    ;({ wrapper: w } = mountGrants(person(), [programs(), down(), down()]))
    await flushPromises()
    const form = w.get('[data-test=add-grant]')
    await form.get('[data-test=scope]').setValue('PROJECT')
    await form.get('[data-test=program]').setValue('PG-1')
    await flushPromises()
    expect(w.get('[data-test=grant-error]').text()).toBe('database down')
    await form.get('[data-test=scope]').setValue('ASSET')
    await form.get('[data-test=asset]').setValue('VX-1')
    await form.get('[data-test=find]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test=grant-error]').text()).toBe('database down')
    w.unmount()
  })
})

describe('useGrantTargets', () => {
  it('takes a malformed asset id for no asset, and passes other failures on', async () => {
    const { fetcher } = fakeFetch(apiError('bad id', { code: 'INVALID_INPUT' }), apiError('down', { code: 'INTERNAL' }))
    const t = useGrantTargets(fetcher)
    expect(await t.findAsset('AS-x')).toBeNull()
    await expect(t.findAsset('AS-y')).rejects.toThrow('down')
  })
})
