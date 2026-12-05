<script setup lang="ts">
import { computed, ref } from 'vue'
import { LOCATION_KINDS, type LocationInput } from '../composables/useStorage'
import { ApiError } from '../utils/graphql'

const props = defineProps<{
  /** The location being edited; a new one starts empty. */
  initial?: LocationInput
  submitLabel: string
  /** Rejects with an ApiError when the server refuses. */
  save: (input: LocationInput) => Promise<unknown>
}>()
const emit = defineEmits<{ saved: []; cancel: [] }>()

const blank: LocationInput = { name: '', kind: 'NAS', baseUri: '', online: true }
const form = ref<LocationInput>({ ...(props.initial ?? blank) })
const busy = ref(false)
const failure = ref<ApiError | null>(null)

const ready = computed(() => form.value.name.trim() !== '' && form.value.baseUri.trim() !== '')
// A name that is taken comes back as a conflict without a field.
const failedField = computed(() => failure.value?.field ?? (failure.value?.reason === 'ALREADY_EXISTS' ? 'name' : null))

async function submit() {
  if (busy.value || !ready.value) return
  busy.value = true
  failure.value = null
  try {
    await props.save({ ...form.value, name: form.value.name.trim(), baseUri: form.value.baseUri.trim() })
    if (!props.initial) form.value = { ...blank }
    emit('saved')
  } catch (e) {
    failure.value = e instanceof ApiError ? e : new ApiError('Something went wrong.', 'INTERNAL')
  } finally {
    busy.value = false
  }
}

const input =
  'h-9 w-full rounded-control border border-border bg-background px-3 text-foreground placeholder:text-muted-foreground/60 focus-visible:focus-ring aria-[invalid=true]:border-destructive'
const label = 'flex flex-col gap-1.5 font-medium'
</script>

<template>
  <form class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_140px_minmax(0,2fr)]" novalidate data-test="location-form" @submit.prevent="submit">
    <label :class="label">
      Name
      <input v-model="form.name" data-test="name" :class="input" placeholder="isilon-scrub" autocomplete="off" spellcheck="false" :aria-invalid="failedField === 'name'" />
    </label>
    <label :class="label">
      Kind
      <select v-model="form.kind" data-test="kind" :class="input">
        <option v-for="k in LOCATION_KINDS" :key="k" :value="k">{{ k }}</option>
      </select>
    </label>
    <label :class="label">
      Base URI
      <input
        v-model="form.baseUri"
        data-test="base-uri"
        :class="[input, 'font-mono']"
        placeholder="file:///mnt/isilon/mediabrain/scrub/"
        autocomplete="off"
        spellcheck="false"
        :aria-invalid="failedField === 'baseUri'"
      />
    </label>
    <div class="flex flex-wrap items-center gap-4 sm:col-span-3">
      <label class="flex items-center gap-2 font-medium">
        <input v-model="form.online" data-test="online" type="checkbox" class="size-4 accent-primary" />
        Online
      </label>
      <span class="text-xs text-muted-foreground">
        Media Brain reads previews and scrub sheets only from online <span class="font-mono">file://</span> locations mounted at that path.
      </span>
      <span class="flex-1" />
      <button
        v-if="initial"
        type="button"
        data-test="cancel"
        class="h-9 rounded-control border border-border px-4 font-medium hover:bg-accent focus-visible:focus-ring"
        @click="emit('cancel')"
      >
        Cancel
      </button>
      <button
        type="submit"
        data-test="submit"
        class="h-9 rounded-control bg-primary px-4 font-medium text-primary-foreground hover:bg-primary/90 focus-visible:focus-ring disabled:pointer-events-none disabled:opacity-50"
        :disabled="busy || !ready"
      >
        {{ busy ? 'Saving…' : submitLabel }}
      </button>
    </div>
    <p v-if="failure" role="alert" data-test="form-error" class="text-xs text-destructive sm:col-span-3">{{ failure.message }}</p>
  </form>
</template>
