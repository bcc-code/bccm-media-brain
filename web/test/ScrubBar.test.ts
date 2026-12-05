import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ScrubBar from '../app/components/ScrubBar.vue'
import type { ScrubStatus } from '../app/composables/useAsset'
import type { ScrubSheet } from '../app/utils/scrub'
import { sheet } from './helpers'

const sheets = [sheet(), sheet({ id: 'SC-0', url: '/media/scrub/SC-0', intervalMs: 1000 })]

/** Images the bar asked for; load() finishes one. */
let images: { src: string; onload: (() => void) | null }[] = []
class FakeImage {
  onload: (() => void) | null = null
  set src(v: string) {
    images.push(this as never)
    ;(this as unknown as { url: string }).url = v
  }
}
const load = (url: string) => {
  const img = images.find((i) => (i as unknown as { url: string }).url === url)!
  img.onload!()
}

beforeEach(() => {
  images = []
  vi.stubGlobal('Image', FakeImage)
})
afterEach(() => vi.unstubAllGlobals())

function mountBar(props: { status?: ScrubStatus; sheets?: ScrubSheet[]; duration?: number; time?: number } = {}) {
  const w = mount(ScrubBar, {
    props: { status: 'READY', sheets, duration: 100_000, time: 0, ...props },
    attachTo: document.body,
  })
  // The bar is 1000 px wide from x = 0.
  const bar = w.get('[data-test=scrub-bar]')
  bar.element.getBoundingClientRect = () => ({ left: 0, width: 1000, top: 0, height: 48, right: 1000, bottom: 48, x: 0, y: 0, toJSON: () => ({}) })
  return { w, bar }
}

describe('ScrubBar', () => {
  it('shows a strip of frames from the coarse sheet and loads it', () => {
    const { w } = mountBar()
    expect(w.findAll('[data-test=strip] > div')).toHaveLength(12)
    expect(w.find('[data-test=scrub-placeholder]').exists()).toBe(false)
    expect(images.map((i) => (i as unknown as { url: string }).url)).toEqual(['/media/scrub/SC-c'])
    w.unmount()
  })

  it('fits as many frames as the width holds', async () => {
    let report: ((entries: { contentRect: { width: number } }[]) => void) | null = null
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: typeof report) {
          report = cb
        }
        observe() {}
        disconnect() {}
      },
    )
    const { w } = mountBar()
    // 48 px high tiles of 240x136 are about 85 px wide.
    report!([{ contentRect: { width: 850 } }])
    await flushPromises()
    expect(w.findAll('[data-test=strip] > div')).toHaveLength(10)
    w.unmount()
  })

  it('shows the frame under the pointer, sharper once its sheet is in', async () => {
    const { w, bar } = mountBar()
    await bar.trigger('pointermove', { clientX: 123 })
    expect(w.get('[data-test=scrub-time]').text()).toBe('00:00:12.300')
    expect(w.get('[data-test=coarse-tile]').attributes('style')).toContain('/media/scrub/SC-c')
    expect(w.find('[data-test=fine-tile]').exists()).toBe(false)
    load('/media/scrub/SC-0')
    await flushPromises()
    expect(w.get('[data-test=fine-tile]').attributes('style')).toContain('/media/scrub/SC-0')
    // Asked for once.
    await bar.trigger('pointermove', { clientX: 150 })
    expect(images.filter((i) => (i as unknown as { url: string }).url === '/media/scrub/SC-0')).toHaveLength(1)
    await bar.trigger('pointerleave')
    expect(w.find('[data-test=scrub-preview]').exists()).toBe(false)
    w.unmount()
  })

  it('seeks on a click and while dragging, and keeps the preview while dragging out', async () => {
    const { w, bar } = mountBar()
    await bar.trigger('pointerdown', { clientX: 500, pointerId: 1 })
    await bar.trigger('pointermove', { clientX: 600 })
    await bar.trigger('pointerleave')
    expect(w.find('[data-test=scrub-preview]').exists()).toBe(true)
    await bar.trigger('pointermove', { clientX: 2000 }) // past the end: the end
    await bar.trigger('pointerup')
    await bar.trigger('pointermove', { clientX: 100 }) // not dragging: no seek
    expect(w.emitted('seek')).toEqual([[50_000], [60_000], [100_000]])
    w.unmount()
  })

  it('moves with the keyboard', async () => {
    const { w, bar } = mountBar({ time: 3_000 })
    for (const [key, shiftKey] of [
      ['ArrowRight', false],
      ['ArrowLeft', false],
      ['ArrowRight', true],
      ['End', false],
      ['Home', false],
      ['a', false],
    ] as const)
      await bar.trigger('keydown', { key, shiftKey })
    expect(w.emitted('seek')).toEqual([[8_000], [0], [4_000], [100_000], [0]])
    expect(bar.attributes('aria-valuetext')).toBe('00:00:03.000')
    w.unmount()
  })

  it('does nothing before the length is known', async () => {
    const { w, bar } = mountBar({ duration: 0 })
    await bar.trigger('pointerdown', { clientX: 500 })
    await bar.trigger('pointermove', { clientX: 500 })
    await bar.trigger('keydown', { key: 'End' })
    expect(w.emitted('seek')).toBeUndefined()
    expect(w.find('[data-test=playhead]').exists()).toBe(false)
    expect(bar.attributes('aria-disabled')).toBe('true')
    w.unmount()
  })

  it('shows a placeholder while the sheets are made, and when there are none, and still seeks', async () => {
    const cases: [ScrubStatus, ScrubSheet[], string][] = [
      ['PENDING', [], 'Making the scrub preview…'],
      ['NONE', [], 'No scrub preview yet'],
      ['UNAVAILABLE', [], 'No scrub preview'],
      ['NO_PREVIEW', [], 'No scrub preview yet'],
      ['READY', [], 'No scrub preview yet'],
    ]
    for (const [status, s, title] of cases) {
      const { w, bar } = mountBar({ status, sheets: s })
      expect(w.get('[data-test=scrub-placeholder]').text()).toContain(title)
      expect(w.find('[data-test=strip]').exists()).toBe(false)
      expect(w.find('.animate-shimmer, [class*=animate-shimmer]').exists()).toBe(status === 'PENDING')
      await bar.trigger('pointermove', { clientX: 250 })
      // The time, without a picture.
      expect(w.get('[data-test=scrub-time]').text()).toBe('00:00:25.000')
      expect(w.find('[data-test=coarse-tile]').exists()).toBe(false)
      w.unmount()
    }
  })
})
