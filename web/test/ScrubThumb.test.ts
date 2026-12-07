import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import ScrubThumb from '../app/components/ScrubThumb.vue'
import { onScreen, sheet } from './helpers'

afterEach(() => vi.unstubAllGlobals())

/** The thumb's box is 100 px wide from x = 0, so clientX is the percentage. */
async function mountThumb(s = sheet()) {
  onScreen()
  const w = mount(ScrubThumb, { props: { sheet: s } })
  w.get('[data-test=thumb]').element.getBoundingClientRect = () => ({ left: 0, width: 100 }) as DOMRect
  await w.vm.$nextTick()
  return w
}

const position = (w: ReturnType<typeof mount>) => (w.get('[data-test=thumb-tile]').element as HTMLElement).style.backgroundPosition

describe('ScrubThumb', () => {
  it('shows a placeholder without a sheet and ignores the pointer', async () => {
    const w = mount(ScrubThumb, { props: { sheet: null } })
    expect(w.find('[data-test=thumb-empty]').exists()).toBe(true)
    expect(w.get('[data-test=thumb]').attributes('style')).toContain('16 / 9')
    await w.get('[data-test=thumb]').trigger('pointermove', { clientX: 50 })
    expect(w.find('[data-test=thumb-time]').exists()).toBe(false)
  })

  it('shows a frame a third in, follows the pointer and goes back on leave', async () => {
    const w = await mountThumb()
    expect(w.get('[data-test=thumb]').attributes('style')).toContain('240 / 136')
    // 250 s; a third in is 83.3 s, tile 33: column 3, row 3.
    const poster = position(w)
    expect(poster).toBe('33.33333333333333% 33.33333333333333%')
    expect(w.find('[data-test=thumb-time]').exists()).toBe(false)

    await w.get('[data-test=thumb]').trigger('pointermove', { clientX: 90 })
    // 225 s: tile 90, column 0, row 9.
    expect(position(w)).toBe('0% 100%')
    expect(w.get('[data-test=thumb-time]').text()).toBe('00:03:45')
    expect(w.get('[data-test=thumb-progress]').attributes('style')).toContain('width: 90%')

    await w.get('[data-test=thumb]').trigger('pointermove', { clientX: 200 })
    expect(position(w)).toBe('100% 100%')

    await w.get('[data-test=thumb]').trigger('pointerleave')
    expect(position(w)).toBe(poster)
    expect(w.find('[data-test=thumb-time]').exists()).toBe(false)
  })

  it('handles a box without width, and shows the sheet at once without IntersectionObserver', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const w = mount(ScrubThumb, { props: { sheet: sheet() } })
    w.get('[data-test=thumb]').element.getBoundingClientRect = () => ({ left: 0, width: 0 }) as DOMRect
    await w.get('[data-test=thumb]').trigger('pointermove', { clientX: 10 })
    expect(position(w)).toBe('0% 0%')
  })

  it('loads the sheet only once the box is on screen', async () => {
    let seen: (entries: { isIntersecting: boolean }[]) => void = () => {}
    const disconnect = vi.fn()
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(cb: typeof seen) {
          seen = cb
        }
        observe() {}
        disconnect = disconnect
      },
    )
    const w = mount(ScrubThumb, { props: { sheet: sheet() } })
    expect(w.find('[data-test=thumb-tile]').exists()).toBe(false)
    seen([{ isIntersecting: false }])
    await w.vm.$nextTick()
    expect(w.find('[data-test=thumb-tile]').exists()).toBe(false)
    seen([{ isIntersecting: true }])
    await w.vm.$nextTick()
    expect(w.find('[data-test=thumb-tile]').exists()).toBe(true)
    expect(disconnect).toHaveBeenCalled()
    w.unmount()
  })
})
