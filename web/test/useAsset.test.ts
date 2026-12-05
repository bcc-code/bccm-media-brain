import { describe, expect, it, vi } from 'vitest'
import { SCRUB_POLL_MS, cuesAt, layerTag, useAsset, type Layer, type ScrubStatus } from '../app/composables/useAsset'
import { apiError, assetDetail, cue, cuePage, fakeFetch, history, json, loaded, revision, said, sheet } from './helpers'

/** A layer as "<tag>: <text>", with changed words in brackets. */
const shown = (layers: Layer[]) =>
  layers.map((l) => `${layerTag(l.revision)}: ${l.text.map((s) => (s.changed ? `[${s.text}]` : s.text)).join('')}`)

describe('useAsset', () => {
  it('opens an asset with the newest revision of its original language on the preview', async () => {
    const { fetcher, sent } = fakeFetch(loaded(), cuePage(said['ST-3']!))
    const a = useAsset(fetcher)
    await a.load('AS-1')
    expect(sent[0]!.variables).toEqual({ id: 'AS-1' })
    expect(sent[0]!.query).toContain('subtitleTracks(assetId: $id, history: true)')
    expect(a.asset.value?.title).toBe('Autumn conference – opening')
    expect(a.tracks.value.map((t) => t.renditionId)).toEqual(['RE-en', 'RE-nb'])
    expect(a.selected.value).toEqual(['ST-3'])
    expect(sent[1]!.variables).toEqual({ id: 'ST-3', first: 5000, after: null })
    expect(a.preview.value).toEqual({ renditionId: 'RE-p', url: '/media/renditions/RE-p', durationMs: 60000 })
    expect(a.duration.value).toBe(3900)
    expect(a.loading.value).toBe(false)
  })

  it('starts with the first track when none is in the original language, and with none without subtitles', async () => {
    let { fetcher } = fakeFetch(loaded({ originalLanguage: 'de' }), cuePage(said['ST-5']!))
    let a = useAsset(fetcher)
    await a.load('AS-1')
    expect(a.selected.value).toEqual(['ST-5'])

    fetcher = fakeFetch(json({ data: { asset: assetDetail(), subtitleTracks: [] } })).fetcher
    a = useAsset(fetcher)
    await a.load('AS-1')
    expect(a.selected.value).toEqual([])
    expect(a.layers.value).toEqual([])
    expect(a.duration.value).toBe(0)
  })

  it('layers up to three revisions and marks the words that differ from the first', async () => {
    const { fetcher, sent } = fakeFetch(loaded(), cuePage(said['ST-3']!), cuePage(said['ST-2']!), cuePage(said['ST-1']!))
    const a = useAsset(fetcher)
    await a.load('AS-1')
    await a.toggle('ST-2')
    await a.toggle('ST-1')
    await a.toggle('ST-5') // a fourth is not added
    expect(a.selected.value).toEqual(['ST-3', 'ST-2', 'ST-1'])
    expect(sent).toHaveLength(4)

    a.time.value = 3100
    expect(shown(a.layers.value)[1]).toBe('nb r2 · whisper-large-v3: Kor øvelsen begynner nå')

    a.highlight.value = true
    a.time.value = 1200
    expect(shown(a.layers.value)).toEqual([
      'nb r3: Velkommen alle sammen',
      'nb r2 · whisper-large-v3: Velkommen alle sammen',
      'nb r1 · nb-whisper-large: Velkommen alle',
    ])
    // Overlapping cues are shown together. Words layer 1 lacks are marked, words it has more are not.
    a.time.value = 1600
    expect(shown(a.layers.value)[2]).toBe('nb r1 · nb-whisper-large: Velkommen alle\n[og hei]')
    a.time.value = 3100
    expect(shown(a.layers.value)).toEqual([
      'nb r3: Korøvelsen begynner nå',
      'nb r2 · whisper-large-v3: [Kor øvelsen] begynner nå',
      'nb r1 · nb-whisper-large: ',
    ])
    a.time.value = 2950
    expect(shown(a.layers.value)[1]).toBe('nb r2 · whisper-large-v3: ')


    // Taking a layer off moves the others down; its cues are kept for later.
    await a.toggle('ST-3')
    expect(a.layers.value.map((l) => [l.revision.id, l.slot])).toEqual([
      ['ST-2', 0],
      ['ST-1', 1],
    ])
    await a.toggle('ST-3')
    expect(sent).toHaveLength(4)
    await a.toggle('ST-404')
    expect(a.selected.value).toEqual(['ST-2', 'ST-1', 'ST-3'])
  })

  it('shows a cue repeated over the one before once', async () => {
    const twice = [cue(1, 'Det er ikke noe vanskelig'), cue(1, 'Det er ikke noe vanskelig', { startMs: 1200, endMs: 2500 })]
    const { fetcher } = fakeFetch(loaded(), cuePage(twice))
    const a = useAsset(fetcher)
    await a.load('AS-1')
    a.time.value = 1500
    expect(shown(a.layers.value)).toEqual(['nb r3: Det er ikke noe vanskelig'])
  })

  it('drops a revision whose cues cannot be read', async () => {
    const { fetcher } = fakeFetch(loaded(), cuePage(said['ST-3']!), json({ data: { subtitleTrack: null } }))
    const a = useAsset(fetcher)
    await a.load('AS-1')
    await a.toggle('ST-5')
    expect(a.selected.value).toEqual(['ST-3'])
    expect(a.error.value?.code).toBe('NOT_FOUND')
    expect(a.cuesLoading.value).toBe(false)
  })

  it('finds the newest preview with a video file', async () => {
    const versions = assetDetail().versions.nodes
    const noVideo = { ...versions[1]!, renditions: [{ ...versions[1]!.renditions[1]!, files: [] }] }
    const { fetcher } = fakeFetch(json({ data: { asset: assetDetail({ versions: { nodes: [versions[0]!, noVideo] } }), subtitleTracks: [] } }))
    const a = useAsset(fetcher)
    await a.load('AS-1')
    expect(a.preview.value).toBeNull()
  })

  it('tells a missing asset from a failure', async () => {
    for (const answer of [
      json({ data: { asset: null, subtitleTracks: [] } }),
      apiError('not found', { code: 'NOT_FOUND' }),
      apiError('bad id', { code: 'INVALID_INPUT' }),
    ]) {
      const a = useAsset(fakeFetch(answer).fetcher)
      await a.load('AS-404')
      expect(a.notFound.value).toBe(true)
      expect(a.asset.value).toBeNull()
      expect(a.error.value).toBeNull()
    }
    const a = useAsset(fakeFetch(apiError('boom', { code: 'INTERNAL' })).fetcher)
    await a.load('AS-1')
    expect(a.notFound.value).toBe(false)
    expect(a.error.value?.message).toBe('boom')
  })
})

describe('cuesAt and layerTag', () => {
  it('finds the cues at a time, end excluded', () => {
    const cues = [cue(1, 'a'), cue(2, 'b')]
    expect(cuesAt(cues, 999)).toEqual([])
    expect(cuesAt(cues, 1000).map((c) => c.text)).toEqual(['a'])
    expect(cuesAt(cues, 1900)).toEqual([])
  })

  it('names a revision by language, number and source', () => {
    expect(layerTag(revision({ language: null, revision: 2 }))).toBe('No language r2')
  })

  it('asks for scrub sheets in the background when the asset has none, and lives without them', async () => {
    const settle = () => new Promise((r) => setTimeout(r))
    const noTracks = (scrubStatus: ScrubStatus) => json({ data: { asset: assetDetail({ scrubStatus }), subtitleTracks: [] } })

    let { fetcher, sent } = fakeFetch(noTracks('NONE'), json({ data: { requestScrubSheets: 'PENDING' } }))
    let a = useAsset(fetcher)
    await a.load('AS-1')
    await settle()
    expect(sent[1]!.query).toContain('requestScrubSheets(assetId: $id)')
    expect(sent[1]!.variables).toEqual({ id: 'AS-1' })
    expect(a.asset.value?.scrubStatus).toBe('PENDING')

    // A failed request leaves the page as it was.
    ;({ fetcher, sent } = fakeFetch(noTracks('NONE'), apiError('internal error', { code: 'INTERNAL' })))
    a = useAsset(fetcher)
    await a.load('AS-1')
    await settle()
    expect(a.asset.value?.scrubStatus).toBe('NONE')
    expect(a.error.value).toBeNull()

    // Sheets that are there, being made or impossible are not asked for.
    for (const status of ['READY', 'PENDING', 'NO_PREVIEW'] as const) {
      ;({ fetcher, sent } = fakeFetch(noTracks(status)))
      a = useAsset(fetcher)
      await a.load('AS-1')
      await settle()
      expect(sent).toHaveLength(1)
    }
  })

  it('checks every few seconds while the sheets are made, until they are there', async () => {
    vi.useFakeTimers()
    try {
      const noTracks = (scrubStatus: ScrubStatus) => json({ data: { asset: assetDetail({ scrubStatus }), subtitleTracks: [] } })
      const state = (scrubStatus: ScrubStatus, scrubSheets = [] as ReturnType<typeof sheet>[]) => json({ data: { asset: { scrubStatus, scrubSheets } } })
      const { fetcher, sent } = fakeFetch(
        noTracks('NONE'),
        json({ data: { requestScrubSheets: 'PENDING' } }),
        state('PENDING'),
        apiError('down', { code: 'INTERNAL' }),
        state('READY', [sheet()]),
      )
      const a = useAsset(fetcher)
      await a.load('AS-1')
      await vi.advanceTimersByTimeAsync(0)
      expect(a.asset.value?.scrubStatus).toBe('PENDING')
      await vi.advanceTimersByTimeAsync(SCRUB_POLL_MS)
      expect(sent[2]!.query).toContain('ScrubState')
      await vi.advanceTimersByTimeAsync(SCRUB_POLL_MS) // a failure: asked again
      await vi.advanceTimersByTimeAsync(SCRUB_POLL_MS)
      expect(a.asset.value?.scrubStatus).toBe('READY')
      expect(a.asset.value?.scrubSheets).toHaveLength(1)
      await vi.advanceTimersByTimeAsync(SCRUB_POLL_MS * 3)
      expect(sent).toHaveLength(5) // done: no more asking
    } finally {
      vi.useRealTimers()
    }
  })

  it('stops checking when the page closes or another asset opens', async () => {
    vi.useFakeTimers()
    try {
      const pending = () => json({ data: { asset: assetDetail({ scrubStatus: 'PENDING' }), subtitleTracks: [] } })
      let { fetcher, sent } = fakeFetch(pending())
      let a = useAsset(fetcher)
      await a.load('AS-1')
      a.dispose()
      await vi.advanceTimersByTimeAsync(SCRUB_POLL_MS * 2)
      expect(sent).toHaveLength(1)

      // An answer for the asset that was left is dropped.
      ;({ fetcher, sent } = fakeFetch(pending(), json({ data: { asset: assetDetail({ id: 'AS-2', scrubStatus: 'READY' }), subtitleTracks: [] } })))
      a = useAsset(fetcher)
      await a.load('AS-1')
      await a.load('AS-2')
      await vi.advanceTimersByTimeAsync(SCRUB_POLL_MS * 2)
      expect(sent).toHaveLength(2)
    } finally {
      vi.useRealTimers()
    }
  })
})
