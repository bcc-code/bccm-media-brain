<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { timecode } from '../composables/useSubtitles'
import { coarseFrameAt, sheetsDuration, tileStyle, type ScrubSheet } from '../utils/scrub'

const props = defineProps<{ sheet: ScrubSheet | null }>()

const box = ref<HTMLElement | null>(null)
/** Set once the box is on screen, so a page of rows does not fetch every sheet at once. */
const visible = ref(false)
/** Where the pointer is, as a fraction of the box's width, or null when it is not over it. */
const at = ref<number | null>(null)

let observer: IntersectionObserver | null = null
onMounted(() => {
  if (typeof IntersectionObserver === 'undefined') {
    visible.value = true
    return
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((e) => e.isIntersecting)) return
      visible.value = true
      observer?.disconnect()
    },
    { rootMargin: '200px' },
  )
  observer.observe(box.value!)
})
onBeforeUnmount(() => observer?.disconnect())

const duration = computed(() => (props.sheet ? sheetsDuration([props.sheet]) : 0))

/** The hovered frame, or a third of the way in: the first frame is often black. */
const frame = computed(() => {
  const s = props.sheet
  if (!s || !visible.value) return null
  return coarseFrameAt(s, (at.value ?? 1 / 3) * duration.value)
})

function move(e: PointerEvent) {
  if (!props.sheet) return
  const r = box.value!.getBoundingClientRect()
  at.value = r.width > 0 ? Math.min(1, Math.max(0, (e.clientX - r.left) / r.width)) : 0
}
</script>

<template>
  <div
    ref="box"
    data-test="thumb"
    class="relative w-32 overflow-hidden rounded-[6px] border border-border bg-raised"
    :style="{ aspectRatio: sheet ? `${sheet.tileWidth} / ${sheet.tileHeight}` : '16 / 9' }"
    @pointermove="move"
    @pointerleave="at = null"
  >
    <div v-if="frame" class="absolute inset-0" :style="tileStyle(frame)" data-test="thumb-tile" />
    <svg
      v-else-if="!sheet"
      data-test="thumb-empty"
      class="absolute inset-0 m-auto size-5 text-muted-foreground/60"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <rect x="3" y="5" width="18" height="14" rx="2" />
      <path d="M7 5v14M17 5v14M3 9.5h4M3 14.5h4M17 9.5h4M17 14.5h4" />
    </svg>
    <template v-if="frame && at !== null">
      <div class="absolute inset-x-0 bottom-0 h-0.5 bg-black/50">
        <div class="h-full bg-foreground" :style="{ width: `${at * 100}%` }" data-test="thumb-progress" />
      </div>
      <span class="absolute bottom-1 right-1 rounded bg-black/75 px-1 font-mono text-[10px] leading-4 text-white" data-test="thumb-time">{{
        timecode(frame.timeMs).slice(0, 8)
      }}</span>
    </template>
  </div>
</template>
