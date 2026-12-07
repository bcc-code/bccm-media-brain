import { RouterLinkStub, flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import AssetList from '../app/components/AssetList.vue'
import { assetPage, assetRow, fakeFetch, json, onScreen, sheet } from './helpers'

afterEach(() => vi.unstubAllGlobals())

const notAdmin = () => json({ data: { me: { isAdmin: false } } })

// The list asks first, then the import panel asks who the caller is; here not an administrator.
async function mountList(props: { page?: number; size?: number }, list: Response | Error, ...more: (Response | Error)[]) {
  const { fetcher, sent } = fakeFetch(list, notAdmin(), ...more)
  vi.stubGlobal('fetch', fetcher)
  const wrapper = mount(AssetList, { props: { page: 1, size: 50, ...props }, attachTo: document.body })
  await flushPromises()
  return { list: wrapper, sent }
}

const rows = (n: number, from = 1) => Array.from({ length: n }, (_, i) => assetRow({ id: `AS-${from + i}`, title: `Asset ${from + i}` }))

describe('asset list', () => {
  it('lists one page of assets with the total', async () => {
    const { list, sent } = await mountList({}, assetPage([assetRow(), assetRow({ id: 'AS-2', title: 'Interview', legacyIds: [] })]))
    expect(sent[0]?.variables).toEqual({ first: 50, offset: 0 })
    expect(list.find('[aria-label="Import from Vidispine"]').exists()).toBe(false)
    const r = list.findAll('[data-test=asset]')
    expect(r[0]!.text()).toContain('Opening')
    expect(r[0]!.findAllComponents(RouterLinkStub)[1]!.props('to')).toBe('/assets/AS-1')
    expect(r[0]!.text()).toContain('AS-1')
    expect(r[0]!.text()).toContain('Clip')
    expect(r[0]!.text()).toContain('VX-1')
    expect(r[0]!.text()).toContain('2026-11-12')
    expect(r[1]!.text()).toContain('—')
    expect(list.get('[data-test=total]').text()).toBe('2 assets.')
    expect(list.get('[data-test=range]').text()).toBe('1–2 of 2')
    // One page: no page buttons.
    expect(list.find('[data-test=next]').exists()).toBe(false)
    list.unmount()
  })

  it('numbers the pages and asks for another', async () => {
    const { list, sent } = await mountList({ page: 3, size: 25 }, assetPage(rows(25, 51), 1234))
    expect(sent[0]?.variables).toEqual({ first: 25, offset: 50 })
    expect(list.get('[data-test=total]').text()).toBe('1,234 assets.')
    expect(list.get('[data-test=range]').text()).toBe('51–75 of 1,234')
    const pages = list.findAll('[data-test=page]')
    expect(pages.map((p) => p.text())).toEqual(['1', '2', '3', '4', '5', '50'])
    expect(pages[2]!.attributes('aria-current')).toBe('page')
    expect(list.text()).toContain('…')

    await list.get('[data-test=next]').trigger('click')
    await pages[5]!.trigger('click')
    await list.get('[data-test=prev]').trigger('click')
    expect(list.emitted('navigate')).toEqual([
      [{ page: 4, size: 25 }, false],
      [{ page: 50, size: 25 }, false],
      [{ page: 2, size: 25 }, false],
    ])

    // The parent changes the props: the next page loads in place.
    const { fetcher } = fakeFetch(assetPage(rows(25, 76), 1234))
    vi.stubGlobal('fetch', fetcher)
    await list.setProps({ page: 4 })
    await flushPromises()
    expect(list.findAll('[data-test=asset]')[0]!.text()).toContain('Asset 76')
    list.unmount()
  })

  it('keeps the first asset on screen when the page size changes', async () => {
    const { list } = await mountList({ page: 3, size: 25 }, assetPage(rows(25, 51), 1234))
    await list.get('[data-test=size]').setValue('100')
    expect(list.emitted('navigate')).toEqual([[{ page: 1, size: 100 }, false]])
    list.unmount()
  })

  it('moves to the last page when asked for one past the end', async () => {
    const { list } = await mountList({ page: 9 }, assetPage([], 120))
    expect(list.emitted('navigate')).toEqual([[{ page: 3, size: 50 }, true]])
    list.unmount()
  })

  it('says so when there are none', async () => {
    const { list } = await mountList({}, assetPage([]))
    expect(list.text()).toContain('No assets you can see.')
    expect(list.get('[data-test=total]').text()).toBe('0 assets.')
    expect(list.find('[data-test=pager]').exists()).toBe(false)
    list.unmount()
  })

  it('says 1 asset', async () => {
    const { list } = await mountList({}, assetPage([assetRow()]))
    expect(list.get('[data-test=total]').text()).toBe('1 asset.')
    list.unmount()
  })

  it('tries the page again after a failed load', async () => {
    const { list, sent } = await mountList({ page: 2 }, new Error('offline'), assetPage(rows(1, 51), 51))
    expect(list.get('[role=alert]').text()).toContain('cannot be reached')
    await list.get('[role=alert] button').trigger('click')
    await flushPromises()
    expect(sent[2]?.variables).toEqual({ first: 50, offset: 50 })
    expect(list.find('[role=alert]').exists()).toBe(false)
    expect(list.findAll('[data-test=asset]')).toHaveLength(1)
    list.unmount()
  })

  it('shows a scrub thumbnail from the coarse sheet, linked to the asset', async () => {
    onScreen()
    const fine = sheet({ id: 'SC-f', url: '/media/scrub/SC-f', intervalMs: 1000 })
    const { list, sent } = await mountList({}, assetPage([assetRow({ scrubSheets: [fine, sheet()] }), assetRow({ id: 'AS-2' })]))
    expect(sent[0]?.query).toContain('scrubSheets {')
    const [first, second] = list.findAll('[data-test=asset]')
    expect(first!.get('[data-test=thumb-tile]').attributes('style')).toContain('/media/scrub/SC-c')
    expect(first!.findAllComponents(RouterLinkStub)[0]!.attributes('tabindex')).toBe('-1')
    expect(second!.find('[data-test=thumb-empty]').exists()).toBe(true)
    list.unmount()
  })

  describe('after an import', () => {
    async function importOne(page: number) {
      const { fetcher, sent } = fakeFetch(
        assetPage(rows(1, 51), 51),
        json({ data: { me: { isAdmin: true } } }),
        json({ data: { assetTypes: [{ id: 1, name: 'Clip' }], projects: { nodes: [] } } }),
        json({ data: { assets: { nodes: [] } } }),
        json({ data: { importFromVidispine: { id: 'AS-9', title: 'New' } } }),
        assetPage([assetRow({ id: 'AS-9', title: 'New' })], 52),
      )
      vi.stubGlobal('fetch', fetcher)
      const list = mount(AssetList, { props: { page, size: 50 }, attachTo: document.body })
      await flushPromises()
      await list.get('input[aria-label="Vidispine item id"]').setValue('VX-9')
      await list.get('form').trigger('submit')
      await flushPromises()
      await list.get('[data-test=new]').trigger('submit')
      await flushPromises()
      return { list, sent }
    }

    it('reloads page 1', async () => {
      const { list, sent } = await importOne(1)
      expect(sent).toHaveLength(6)
      expect(sent[5]?.variables).toEqual({ first: 50, offset: 0 })
      expect(list.get('[data-test=asset]').text()).toContain('New')
      list.unmount()
    })

    it('goes to page 1 from another', async () => {
      const { list } = await importOne(2)
      expect(list.emitted('navigate')).toEqual([[{ page: 1, size: 50 }, false]])
      list.unmount()
    })
  })
})
