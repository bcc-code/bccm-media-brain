<script setup lang="ts">
import { Pagination } from '@ark-ui/vue/pagination'
import { computed, watch } from 'vue'
import ScrubThumb from './ScrubThumb.vue'
import VidispineImport from './VidispineImport.vue'
import { PAGE_SIZES, pageCount, useAssets } from '../composables/useAssets'
import { coarse } from '../utils/scrub'

const props = defineProps<{ page: number; size: number }>()
/** Asks for another page; replace when the URL should not keep the page asked for (one past the end). */
const emit = defineEmits<{ navigate: [to: { page: number; size: number }, replace: boolean] }>()

const { assets, total, loading, loaded, error, load } = useAssets()

watch(
  () => [props.page, props.size] as const,
  ([page, size]) => load(page, size),
  { immediate: true },
)

const pages = computed(() => pageCount(total.value, props.size))

// A page past the end (an old link, or assets deleted since) moves to the last one.
watch([loaded, pages], () => {
  if (loaded.value && props.page > pages.value) emit('navigate', { page: pages.value, size: props.size }, true)
})

const first = computed(() => (props.page - 1) * props.size + 1)
const last = computed(() => Math.min(total.value, props.page * props.size))
const count = (n: number) => n.toLocaleString('en-US')

/** A new page size keeps the first asset of this page on screen. */
function resize(e: Event) {
  const size = Number((e.target as HTMLSelectElement).value)
  emit('navigate', { page: Math.floor((first.value - 1) / size) + 1, size }, false)
}

/** An import is the newest asset, so it is on page 1. */
function imported() {
  if (props.page === 1) load(1, props.size)
  else emit('navigate', { page: 1, size: props.size }, false)
}

const th = 'px-4 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground'
const td = 'border-t border-border px-4 py-3 align-middle'
const pageButton =
  'inline-flex h-8 min-w-8 items-center justify-center rounded-control px-2 font-mono text-[13px] hover:bg-accent focus-visible:focus-ring disabled:pointer-events-none disabled:opacity-40 data-[selected]:bg-primary data-[selected]:text-primary-foreground'
</script>

<template>
  <main class="mx-auto flex max-w-[1200px] flex-col gap-6 p-8">
    <header class="flex flex-col gap-1.5">
      <h1 class="text-3xl font-semibold leading-tight tracking-tight">Assets</h1>
      <p class="text-[15px] text-muted-foreground">
        The assets you may see, newest first.<template v-if="loaded">
          <span data-test="total"> {{ count(total) }} {{ total === 1 ? 'asset' : 'assets' }}.</span></template
        >
      </p>
    </header>

    <VidispineImport @changed="imported" />

    <div
      v-if="error"
      role="alert"
      class="flex flex-wrap items-center justify-between gap-3 rounded-control border border-destructive/40 bg-destructive/10 px-4 py-3"
    >
      <span>{{ error.message }}</span>
      <button
        type="button"
        class="h-8 rounded-control border border-border-strong px-3 font-medium hover:bg-accent focus-visible:focus-ring"
        @click="load(page, size)"
      >
        Try again
      </button>
    </div>

    <section class="flex flex-col gap-3" aria-label="Assets">
      <div class="overflow-hidden rounded-card border border-border bg-card">
        <div class="overflow-x-auto">
          <table :class="['w-full min-w-[640px] border-collapse transition-opacity', loading && loaded ? 'opacity-60' : '']" :aria-busy="loading">
            <thead>
              <tr>
                <th :class="[th, 'w-0']"><span class="sr-only">Preview</span></th>
                <th :class="th">Title</th>
                <th :class="th">Type</th>
                <th :class="th">Legacy ids</th>
                <th :class="th">Created</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in assets" :key="a.id" data-test="asset">
                <td :class="[td, 'py-2 pr-0']">
                  <NuxtLink :to="`/assets/${a.id}`" tabindex="-1" aria-hidden="true" class="block">
                    <ScrubThumb :sheet="coarse(a.scrubSheets)" />
                  </NuxtLink>
                </td>
                <td :class="td">
                  <div class="flex flex-col">
                    <NuxtLink
                      :to="`/assets/${a.id}`"
                      data-test="open"
                      class="font-medium underline decoration-border underline-offset-2 hover:decoration-current focus-visible:focus-ring"
                      >{{ a.title }}</NuxtLink
                    >
                    <span class="font-mono text-xs text-muted-foreground">{{ a.id }}</span>
                  </div>
                </td>
                <td :class="td">{{ a.type.name }}</td>
                <td :class="[td, 'font-mono text-[13px]']">{{ a.legacyIds.join(', ') || '—' }}</td>
                <td :class="[td, 'font-mono text-[13px]']">{{ a.createdAt.slice(0, 10) }}</td>
              </tr>
              <tr v-if="loaded && total === 0">
                <td :class="[td, 'text-muted-foreground']" colspan="5">No assets you can see.</td>
              </tr>
              <tr v-if="loading && !loaded">
                <td :class="[td, 'text-muted-foreground']" colspan="5">Loading…</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div v-if="loaded && total > 0" class="flex flex-wrap items-center justify-between gap-3" data-test="pager">
        <span class="text-[13px] text-muted-foreground" data-test="range">{{ count(first) }}–{{ count(last) }} of {{ count(total) }}</span>
        <Pagination.Root
          v-if="pages > 1"
          :count="Math.min(total, pages * size)"
          :page-size="size"
          :page="page"
          :sibling-count="1"
          class="flex items-center gap-1"
          aria-label="Pages"
          @page-change="(d) => emit('navigate', { page: d.page, size }, false)"
        >
          <Pagination.PrevTrigger :class="pageButton" aria-label="Previous page" data-test="prev">‹</Pagination.PrevTrigger>
          <Pagination.Context v-slot="pagination">
            <template v-for="(p, i) in pagination.pages" :key="i">
              <Pagination.Item v-if="p.type === 'page'" v-bind="p" :class="pageButton" data-test="page">{{ p.value }}</Pagination.Item>
              <Pagination.Ellipsis v-else :index="i" class="px-1 text-muted-foreground">…</Pagination.Ellipsis>
            </template>
          </Pagination.Context>
          <Pagination.NextTrigger :class="pageButton" aria-label="Next page" data-test="next">›</Pagination.NextTrigger>
        </Pagination.Root>
        <label class="flex items-center gap-2 text-[13px] text-muted-foreground">
          Per page
          <select
            :value="size"
            data-test="size"
            class="h-8 rounded-control border border-border bg-card px-2 text-foreground focus-visible:focus-ring"
            @change="resize"
          >
            <option v-for="n in PAGE_SIZES" :key="n" :value="n">{{ n }}</option>
          </select>
        </label>
      </div>
    </section>
  </main>
</template>
