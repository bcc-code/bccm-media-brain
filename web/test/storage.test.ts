import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Page from '../app/pages/storage.vue'
import { useStorage } from '../app/composables/useStorage'
import { apiError, fakeFetch, json, location } from './helpers'

afterEach(() => vi.unstubAllGlobals())

async function mountPage(...answers: (Response | Error)[]) {
  const { fetcher, sent } = fakeFetch(...answers)
  vi.stubGlobal('fetch', fetcher)
  const wrapper = mount(Page, { attachTo: document.body })
  await flushPromises()
  return { page: wrapper, sent }
}

const list = (...locations: ReturnType<typeof location>[]) => json({ data: { storageLocations: locations } })

describe('storage page', () => {
  it('lists the locations', async () => {
    const { page: p } = await mountPage(list(location(), location({ id: 'SL-2', name: 'tape', kind: 'LTO', baseUri: 'lto://x', online: false })))
    const rows = p.findAll('[data-test=location]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('isilon')
    expect(rows[0]!.text()).toContain('file:///mnt/isilon/')
    expect(rows[0]!.text()).toContain('Online')
    expect(rows[0]!.text()).toContain('2026-11-20')
    expect(rows[1]!.text()).toContain('Offline')
    p.unmount()
  })

  it('says when there are none, and shows a refusal with a way to reload', async () => {
    let { page: p } = await mountPage(list())
    expect(p.text()).toContain('No storage locations yet.')
    p.unmount()
    ;({ page: p } = await mountPage(apiError('forbidden', { code: 'FORBIDDEN' }), list(location())))
    expect(p.get('[role=alert]').text()).toContain('forbidden')
    await p.get('[role=alert] button').trigger('click')
    await flushPromises()
    expect(p.findAll('[data-test=location]')).toHaveLength(1)
    expect(p.find('[role=alert]').exists()).toBe(false)
    p.unmount()
  })

  it('creates a location, and shows a refusal beside the form', async () => {
    const made = location({ id: 'SL-0', name: 'scrub', baseUri: 'file:///mnt/isilon/mediabrain/scrub/' })
    const { page: p, sent } = await mountPage(
      list(location()),
      apiError('a location named scrub already exists', { code: 'CONFLICT', reason: 'ALREADY_EXISTS' }),
      json({ data: { createStorageLocation: made } }),
    )
    const form = p.get('[data-test=location-form]')
    expect(form.get('[data-test=submit]').attributes('disabled')).toBeDefined()
    await form.get('[data-test=name]').setValue('  scrub ')
    await form.get('[data-test=base-uri]').setValue('file:///mnt/isilon/mediabrain/scrub/')
    await form.get('[data-test=kind]').setValue('LOCAL')
    await form.get('[data-test=online]').setValue(false)
    await form.trigger('submit')
    await flushPromises()
    expect(sent[1]!.variables).toEqual({ in: { name: 'scrub', kind: 'LOCAL', baseUri: 'file:///mnt/isilon/mediabrain/scrub/', online: false } })
    expect(form.get('[data-test=form-error]').text()).toContain('already exists')
    expect(form.get('[data-test=name]').attributes('aria-invalid')).toBe('true')

    await form.trigger('submit')
    await flushPromises()
    // Sorted by name, and the form is empty again.
    expect(p.findAll('[data-test=location]').map((r) => r.text().split('SL-')[0])).toEqual(['isilon', 'scrub'])
    expect((form.get('[data-test=name]').element as HTMLInputElement).value).toBe('')
    expect(form.find('[data-test=form-error]').exists()).toBe(false)
    p.unmount()
  })

  it('edits a location from the revision it showed, and can cancel', async () => {
    const { page: p, sent } = await mountPage(
      list(location({ revision: 3 })),
      json({ data: { updateStorageLocation: location({ revision: 4, online: false }) } }),
    )
    await p.get('[data-test=edit]').trigger('click')
    let form = p.get('[data-test=editing] [data-test=location-form]')
    expect((form.get('[data-test=name]').element as HTMLInputElement).value).toBe('isilon')
    await form.get('[data-test=cancel]').trigger('click')
    expect(p.find('[data-test=editing]').exists()).toBe(false)

    await p.get('[data-test=edit]').trigger('click')
    form = p.get('[data-test=editing] [data-test=location-form]')
    await form.get('[data-test=online]').setValue(false)
    await form.trigger('submit')
    await flushPromises()
    expect(sent[1]!.variables).toEqual({ id: 'SL-1', in: { name: 'isilon', kind: 'NAS', baseUri: 'file:///mnt/isilon/', online: false }, rev: 3 })
    expect(p.find('[data-test=editing]').exists()).toBe(false)
    expect(p.get('[data-test=location]').text()).toContain('Offline')
    p.unmount()
  })

  it('deletes after a second click, and says why when it is refused', async () => {
    const { page: p, sent } = await mountPage(
      list(location(), location({ id: 'SL-2', name: 'tape' })),
      apiError('the location still holds copies', { code: 'CONFLICT' }),
      json({ data: { deleteStorageLocation: true } }),
    )
    await p.findAll('[data-test=delete]')[0]!.trigger('click')
    await p.get('[data-test=keep]').trigger('click')
    expect(sent).toHaveLength(1)

    await p.findAll('[data-test=delete]')[0]!.trigger('click')
    await p.get('[data-test=confirm-delete]').trigger('click')
    await flushPromises()
    expect(p.get('[role=alert]').text()).toContain('still holds copies')
    expect(p.findAll('[data-test=location]')).toHaveLength(2)

    await p.findAll('[data-test=delete]')[0]!.trigger('click')
    await p.get('[data-test=confirm-delete]').trigger('click')
    await flushPromises()
    expect(sent[2]!.variables).toEqual({ id: 'SL-1' })
    expect(p.findAll('[data-test=location]').map((r) => r.text())).toEqual([expect.stringContaining('tape')])
    expect(p.find('[role=alert]').exists()).toBe(false)
    p.unmount()
  })
})

describe('useStorage', () => {
  it('sends no revision for a location it does not know', async () => {
    const { fetcher, sent } = fakeFetch(json({ data: { updateStorageLocation: location() } }))
    const s = useStorage(fetcher)
    await s.update('SL-1', { name: 'isilon', kind: 'NAS', baseUri: 'file:///mnt/isilon/', online: true })
    expect(sent[0]!.variables.rev).toBeNull()
  })
})
