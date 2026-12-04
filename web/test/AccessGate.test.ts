import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import AccessGate from '../app/components/AccessGate.vue'
import { apiError, fakeFetch, json } from './helpers'

afterEach(() => vi.unstubAllGlobals())

async function gate(answer: Response | Error) {
  const { fetcher, sent } = fakeFetch(answer)
  vi.stubGlobal('fetch', fetcher)
  const view = mount(AccessGate, { slots: { default: '<p data-test="page">the page</p>' } })
  expect(view.find('[data-test=page]').exists()).toBe(false)
  await flushPromises()
  return { view, sent }
}

describe('access gate', () => {
  it('shows the page to someone with access', async () => {
    const { view, sent } = await gate(json({ data: { me: { name: 'Ann', email: 'ann@example.test' }, hasAccess: true } }))
    expect(sent[0]!.query).toContain('hasAccess')
    expect(view.find('[data-test=page]').exists()).toBe(true)
    expect(view.find('[data-test=no-access]').exists()).toBe(false)
  })

  it('tells someone without grants who they are and what to do', async () => {
    const { view } = await gate(json({ data: { me: { name: 'Ann', email: 'ann@example.test' }, hasAccess: false } }))
    const text = view.get('[data-test=no-access]').text()
    expect(text).toContain('Nothing shared with you yet')
    expect(text).toContain('Ann (ann@example.test)')
    expect(view.find('[data-test=page]').exists()).toBe(false)

    const reload = vi.fn()
    vi.stubGlobal('location', { reload })
    await view.get('[data-test=reload]').trigger('click')
    expect(reload).toHaveBeenCalled()
  })

  it('leaves out a name it does not have', async () => {
    const { view } = await gate(json({ data: { me: { name: null, email: null }, hasAccess: false } }))
    expect(view.get('[data-test=no-access]').text()).toContain('You are signed in, but no program')
  })

  it('explains a refused account', async () => {
    for (const answer of [apiError('forbidden', { code: 'FORBIDDEN' }), new Response('forbidden', { status: 403 })]) {
      const { view } = await gate(answer)
      expect(view.get('[data-test=no-access]').text()).toContain('not available to your account')
    }
  })

  it('lets the page report any other failure itself', async () => {
    const { view } = await gate(new Error('offline'))
    expect(view.find('[data-test=page]').exists()).toBe(true)
  })
})
