/** One scrub sheet as the API gives it: a JPEG of frames in a grid. */
export interface ScrubSheet {
  id: string
  url: string
  startMs: number
  intervalMs: number
  frames: number
  columns: number
  rows: number
  tileWidth: number
  tileHeight: number
}

export const SHEET_FIELDS = 'id url startMs intervalMs frames columns rows tileWidth tileHeight'

/** The tile of one sheet that shows a time. */
export interface Frame {
  sheet: ScrubSheet
  index: number
  /** Time of the frame the tile shows, at or before the time asked for. */
  timeMs: number
}

/** The coarse sheet: the one with the largest interval, which covers the whole asset. */
export function coarse(sheets: ScrubSheet[]): ScrubSheet | null {
  let best: ScrubSheet | null = null
  for (const s of sheets) if (!best || s.intervalMs > best.intervalMs) best = s
  return best
}

/** The tile for ms on the given sheets, or null when none covers it. */
function on(sheets: ScrubSheet[], ms: number): Frame | null {
  for (const s of sheets) {
    const index = Math.floor((ms - s.startMs) / s.intervalMs)
    if (ms >= s.startMs && index < s.frames) return { sheet: s, index, timeMs: s.startMs + index * s.intervalMs }
  }
  return null
}

/** The finest tile that shows ms (as the API's Asset.scrubFrame picks it), or null. */
export function frameAt(sheets: ScrubSheet[], ms: number): Frame | null {
  const finest = [...new Set(sheets.map((s) => s.intervalMs))].sort((a, b) => a - b)
  for (const interval of finest) {
    const f = on(
      sheets.filter((s) => s.intervalMs === interval),
      ms,
    )
    if (f) return f
  }
  return null
}

/** The coarse sheet's tile for ms, clamped to its first and last frame: the strip always has a picture. */
export function coarseFrameAt(sheet: ScrubSheet, ms: number): Frame {
  const index = Math.min(sheet.frames - 1, Math.max(0, Math.floor((ms - sheet.startMs) / sheet.intervalMs)))
  return { sheet, index, timeMs: sheet.startMs + index * sheet.intervalMs }
}

/**
 * CSS that shows one tile of a sheet in a box of any size with the tile's aspect ratio: the
 * sheet is scaled so one tile fills the box, then moved to the tile, in percentages.
 */
export function tileStyle(f: Frame): Record<string, string> {
  const { sheet, index } = f
  const col = index % sheet.columns
  const row = Math.floor(index / sheet.columns)
  const pos = (i: number, n: number) => (n > 1 ? `${(i / (n - 1)) * 100}%` : '0%')
  return {
    backgroundImage: `url("${sheet.url}")`,
    backgroundSize: `${sheet.columns * 100}% ${sheet.rows * 100}%`,
    backgroundPosition: `${pos(col, sheet.columns)} ${pos(row, sheet.rows)}`,
    backgroundRepeat: 'no-repeat',
  }
}

/** How long the sheets run: where the last tile of the coarse sheet ends. */
export function sheetsDuration(sheets: ScrubSheet[]): number {
  const c = coarse(sheets)
  return c ? c.startMs + c.frames * c.intervalMs : 0
}
