import { describe, expect, it } from 'vitest'
import { pageCount, pageQuery, toQuery, useAssets } from '../app/composables/useAssets'
import { assetPage, assetRow, fakeFetch } from './helpers'

describe('useAssets', () => {
  it('loads a numbered page and the total', async () => {
    const { fetcher, sent } = fakeFetch(assetPage([assetRow()], 120))
    const s = useAssets(fetcher)
    await s.load(3, 25)
    expect(sent[0]?.variables).toEqual({ first: 25, offset: 50 })
    expect(sent[0]?.query).toContain('totalCount')
    expect(s.assets.value.map((a) => a.id)).toEqual(['AS-1'])
    expect(s.total.value).toBe(120)
    expect(s.loaded.value).toBe(true)
  })

  it('keeps the newest load when an older answer comes late, also when it fails', async () => {
    let release: (r: Response) => void = () => {}
    const slow = new Promise<Response>((r) => (release = r))
    let calls = 0
    const fetcher = (async () => (++calls === 1 ? slow : assetPage([assetRow({ id: 'AS-2' })], 1))) as unknown as typeof fetch
    const s = useAssets(fetcher)
    const older = s.load(1, 50)
    await s.load(2, 50)
    release(assetPage([assetRow({ id: 'AS-old' })], 9))
    await older
    expect(s.assets.value.map((a) => a.id)).toEqual(['AS-2'])
    expect(s.total.value).toBe(1)

    const { fetcher: failing } = fakeFetch(new Error('offline'))
    const f = useAssets(failing)
    await f.load(1, 50)
    expect(f.error.value?.code).toBe('NETWORK')
    expect(f.loading.value).toBe(false)
  })

  it('drops the error of an older load', async () => {
    let fail: (e: Error) => void = () => {}
    const slow = new Promise<Response>((_, r) => (fail = r))
    let calls = 0
    const fetcher = (async () => (++calls === 1 ? slow : assetPage([]))) as unknown as typeof fetch
    const s = useAssets(fetcher)
    const older = s.load(1, 50)
    await s.load(1, 25)
    fail(new Error('late'))
    await older
    expect(s.error.value).toBeNull()
  })
})

describe('page query', () => {
  it('reads page and size, with defaults for anything else', () => {
    expect(pageQuery({})).toEqual({ page: 1, size: 50 })
    expect(pageQuery({ page: '4', size: '25' })).toEqual({ page: 4, size: 25 })
    expect(pageQuery({ page: '0', size: '30' })).toEqual({ page: 1, size: 50 })
    expect(pageQuery({ page: '2.5', size: ['100'] })).toEqual({ page: 1, size: 50 })
  })

  it('writes only what is not the default', () => {
    expect(toQuery({ page: 1, size: 50 })).toEqual({})
    expect(toQuery({ page: 3, size: 100 })).toEqual({ page: '3', size: '100' })
  })

  it('counts pages up to the furthest offset the API allows', () => {
    expect(pageCount(0, 50)).toBe(1)
    expect(pageCount(101, 50)).toBe(3)
    expect(pageCount(1_000_000, 50)).toBe(2001)
    expect(pageCount(1_000_000, 100)).toBe(1001)
  })
})
