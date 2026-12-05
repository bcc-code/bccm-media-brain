<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { ScrubStatus } from '../composables/useAsset'
import { timecode } from '../composables/useSubtitles'
import { coarse, coarseFrameAt, frameAt, tileStyle, type ScrubSheet } from '../utils/scrub'

const props = defineProps<{
  status: ScrubStatus
  sheets: ScrubSheet[]
  /** Of the preview, in milliseconds; 0 while unknown. */
  duration: number
  /** Where the preview is, in milliseconds. */
  time: number
}>()
const emit = defineEmits<{ seek: [ms: number] }>()

/** How far one arrow key moves, in milliseconds; with Shift, one second. */
const STEP_MS = 5000
/** The strip's tiles are this tall; how many fit follows from the bar's width. */
const STRIP_HEIGHT = 48

const bar = ref<HTMLElement | null>(null)
const width = ref(0)
/** Where the pointer is over the bar, in milliseconds, or null when it is not. */
const hover = ref<number | null>(null)
const dragging = ref(false)
/** Sheet URLs the browser has loaded; a fine tile is shown only once its sheet is there. */
const loaded = ref(new Set<string>())
const loading = new Set<string>()

const ready = computed(() => props.status === 'READY' && props.sheets.length > 0)
const coarseSheet = computed(() => coarse(props.sheets))

function preload(url: string) {
  if (loaded.value.has(url) || loading.has(url)) return
  loading.add(url)
  const img = new Image()
  img.onload = () => (loaded.value = new Set(loaded.value).add(url))
  img.src = url
}
watch(coarseSheet, (c) => c && preload(c.url), { immediate: true })

let observer: ResizeObserver | null = null
onMounted(() => {
  if (!bar.value || typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(([entry]) => (width.value = entry!.contentRect.width))
  observer.observe(bar.value)
})
onBeforeUnmount(() => observer?.disconnect())

/** A frame for each slot of the strip, from the coarse sheet, each from the middle of its slot. */
const strip = computed(() => {
  const c = coarseSheet.value
  if (!ready.value || !c || props.duration <= 0) return []
  const n = width.value > 0 ? Math.max(1, Math.round(width.value / ((STRIP_HEIGHT * c.tileWidth) / c.tileHeight))) : 12
  return Array.from({ length: n }, (_, i) => coarseFrameAt(c, ((i + 0.5) / n) * props.duration))
})

/** The finest tile for the time under the pointer; its sheet is loaded the first time it is needed. */
const fine = computed(() => (hover.value === null || !ready.value ? null : frameAt(props.sheets, hover.value)))
watch(fine, (f) => f && preload(f.sheet.url))

/** What the thumbnail over the pointer shows: the coarse tile at once, the fine one when loaded. */
const preview = computed(() => {
  const c = coarseSheet.value
  if (hover.value === null || !ready.value || !c) return null
  const sharp = fine.value && loaded.value.has(fine.value.sheet.url) ? fine.value : null
  return { base: coarseFrameAt(c, hover.value), sharp, aspect: `${c.tileWidth} / ${c.tileHeight}` }
})

const pct = (ms: number) => `${props.duration > 0 ? Math.min(100, Math.max(0, (ms / props.duration) * 100)) : 0}%`

function at(e: PointerEvent): number {
  const r = bar.value!.getBoundingClientRect()
  const f = r.width > 0 ? Math.min(1, Math.max(0, (e.clientX - r.left) / r.width)) : 0
  return Math.round(f * props.duration)
}

function move(e: PointerEvent) {
  if (props.duration <= 0) return
  hover.value = at(e)
  if (dragging.value) emit('seek', hover.value)
}
function down(e: PointerEvent) {
  if (props.duration <= 0) return
  dragging.value = true
  ;(e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId)
  hover.value = at(e)
  emit('seek', hover.value)
}
function up() {
  dragging.value = false
}
function leave() {
  if (!dragging.value) hover.value = null
}
function key(e: KeyboardEvent) {
  if (props.duration <= 0) return
  const step = e.shiftKey ? 1000 : STEP_MS
  const to: Record<string, number> = {
    ArrowLeft: props.time - step,
    ArrowRight: props.time + step,
    Home: 0,
    End: props.duration,
  }
  if (!(e.key in to)) return
  e.preventDefault()
  emit('seek', Math.min(props.duration, Math.max(0, to[e.key]!)))
}

const placeholder = computed(() => {
  switch (props.status) {
    case 'READY':
      return props.sheets.length ? null : { title: 'No scrub preview yet', text: 'It is made when the asset is opened.' }
    case 'PENDING':
      return { title: 'Making the scrub preview…', text: 'Frames appear here when it is ready; the page checks every few seconds.' }
    case 'UNAVAILABLE':
      return { title: 'No scrub preview', text: 'It cannot be made on this server right now. Opening the asset later tries again.' }
    default:
      return { title: 'No scrub preview yet', text: 'It is made when the asset is opened.' }
  }
})
</script>

<template>
  <div class="relative border-t border-border px-4 py-3" data-test="scrub">
    <div
      ref="bar"
      role="slider"
      tabindex="0"
      aria-label="Scrub through the preview"
      aria-valuemin="0"
      :aria-valuemax="duration"
      :aria-valuenow="time"
      :aria-valuetext="timecode(time)"
      :aria-disabled="duration <= 0"
      data-test="scrub-bar"
      :class="[
        'relative touch-none select-none overflow-hidden rounded-control border border-border bg-raised focus-visible:focus-ring',
        duration > 0 ? 'cursor-pointer' : 'cursor-default',
      ]"
      :style="{ height: `${STRIP_HEIGHT}px` }"
      @pointermove="move"
      @pointerdown="down"
      @pointerup="up"
      @pointercancel="up"
      @pointerleave="leave"
      @keydown="key"
    >
      <div v-if="strip.length" class="absolute inset-0 flex" data-test="strip">
        <div v-for="(f, i) in strip" :key="i" class="h-full min-w-0 flex-1 border-r border-black/40 last:border-r-0" :style="tileStyle(f)" />
      </div>
      <div v-else class="absolute inset-0 flex gap-px" aria-hidden="true">
        <div
          v-for="i in 12"
          :key="i"
          :class="[
            'h-full flex-1',
            status === 'PENDING'
              ? 'bg-[linear-gradient(110deg,var(--color-raised)_30%,var(--color-border-strong)_50%,var(--color-raised)_70%)] bg-[length:200%_100%] motion-safe:animate-shimmer'
              : 'bg-card',
          ]"
          :style="status === 'PENDING' ? { animationDelay: `${i * 60}ms` } : undefined"
        />
      </div>
      <div
        v-if="placeholder"
        data-test="scrub-placeholder"
        class="pointer-events-none absolute inset-0 flex items-center justify-center gap-2 px-3 text-center"
      >
        <svg
          v-if="status === 'PENDING'"
          aria-hidden="true"
          class="size-4 shrink-0 text-muted-foreground motion-safe:animate-spin"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
        >
          <path d="M21 12a9 9 0 1 1-6.22-8.56" />
        </svg>
        <span class="text-[13px] font-medium">{{ placeholder.title }}</span>
        <span class="hidden truncate text-xs text-muted-foreground sm:inline">{{ placeholder.text }}</span>
      </div>

      <div v-if="duration > 0" class="pointer-events-none absolute inset-y-0 w-0.5 -translate-x-1/2 bg-foreground shadow-[0_0_0_1px_rgba(0,0,0,0.6)]" :style="{ left: pct(time) }" data-test="playhead" />
      <div v-if="hover !== null" class="pointer-events-none absolute inset-y-0 w-px -translate-x-1/2 bg-foreground/60" :style="{ left: pct(hover) }" />
    </div>

    <div
      v-if="hover !== null"
      data-test="scrub-preview"
      class="pointer-events-none absolute bottom-full z-10 mb-2 flex -translate-x-1/2 flex-col items-center gap-1"
      :style="{ left: `clamp(7rem, calc(1rem + (100% - 2rem) * ${duration > 0 ? hover / duration : 0}), calc(100% - 7rem))` }"
    >
      <div
        v-if="preview"
        class="relative w-52 overflow-hidden rounded-[6px] border border-border-strong bg-black shadow-lg"
        :style="{ aspectRatio: preview.aspect }"
      >
        <div class="absolute inset-0" :style="tileStyle(preview.base)" data-test="coarse-tile" />
        <div v-if="preview.sharp" class="absolute inset-0" :style="tileStyle(preview.sharp)" data-test="fine-tile" />
      </div>
      <span class="rounded bg-black/80 px-1.5 py-0.5 font-mono text-xs" data-test="scrub-time">{{ timecode(hover) }}</span>
    </div>
  </div>
</template>
