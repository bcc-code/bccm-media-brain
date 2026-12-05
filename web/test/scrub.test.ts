import { describe, expect, it } from 'vitest'
import { coarse, coarseFrameAt, frameAt, sheetsDuration, tileStyle } from '../app/utils/scrub'
import { sheet } from './helpers'

// 250 s: a coarse sheet of one frame every 2.5 s, and 100 + 100 + 50 frames at one a second.
const sheets = [
  sheet(),
  sheet({ id: 'SC-0', url: '/media/scrub/SC-0', intervalMs: 1000 }),
  sheet({ id: 'SC-1', url: '/media/scrub/SC-1', intervalMs: 1000, startMs: 100_000 }),
  sheet({ id: 'SC-2', url: '/media/scrub/SC-2', intervalMs: 1000, startMs: 200_000, frames: 30 }),
]

describe('scrub sheets', () => {
  it('finds the coarse sheet and how long they run', () => {
    expect(coarse(sheets)?.id).toBe('SC-c')
    expect(coarse([])).toBeNull()
    expect(sheetsDuration(sheets)).toBe(250_000)
    expect(sheetsDuration([])).toBe(0)
  })

  it('picks the finest tile that shows a time', () => {
    expect(frameAt(sheets, 12_345)).toMatchObject({ sheet: { id: 'SC-0' }, index: 12, timeMs: 12_000 })
    expect(frameAt(sheets, 100_000)).toMatchObject({ sheet: { id: 'SC-1' }, index: 0 })
    // Past the last fine sheet, the coarse one still covers it.
    expect(frameAt(sheets, 240_000)).toMatchObject({ sheet: { id: 'SC-c' }, index: 96, timeMs: 240_000 })
    expect(frameAt(sheets, 250_000)).toBeNull()
    expect(frameAt(sheets, -1)).toBeNull()
  })

  it('clamps the coarse tile to the sheet, so the strip always has a picture', () => {
    expect(coarseFrameAt(sheets[0]!, -5).index).toBe(0)
    expect(coarseFrameAt(sheets[0]!, 1_000_000).index).toBe(99)
    expect(coarseFrameAt(sheets[0]!, 5_000)).toMatchObject({ index: 2, timeMs: 5_000 })
  })

  it('places a tile by percentages, so it fills a box of any size', () => {
    expect(tileStyle({ sheet: sheets[0]!, index: 23, timeMs: 0 })).toEqual({
      backgroundImage: 'url("/media/scrub/SC-c")',
      backgroundSize: '1000% 1000%',
      backgroundPosition: '33.33333333333333% 22.22222222222222%',
      backgroundRepeat: 'no-repeat',
    })
    const single = sheet({ columns: 1, rows: 1, frames: 1 })
    expect(tileStyle({ sheet: single, index: 0, timeMs: 0 }).backgroundPosition).toBe('0% 0%')
  })
})
