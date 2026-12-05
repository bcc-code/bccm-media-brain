<script setup lang="ts">
import { onMounted, ref } from 'vue'
import LocationForm from '../components/LocationForm.vue'
import { useStorage } from '../composables/useStorage'
import { ApiError } from '../utils/graphql'

const { locations, loading, loaded, error, load, create, update, remove } = useStorage()
onMounted(load)

/** The location being edited, shown as a form in its row. */
const editing = ref<string | null>(null)
/** The location whose delete waits for a second click. */
const confirming = ref<string | null>(null)
const deleteError = ref<ApiError | null>(null)

async function confirmDelete(id: string) {
  deleteError.value = null
  try {
    await remove(id)
  } catch (e) {
    deleteError.value = e as ApiError
  } finally {
    confirming.value = null
  }
}

const th = 'px-4 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground'
const td = 'border-t border-border px-4 py-3 align-middle'
const small = 'h-8 rounded-control border border-border px-3 text-[13px] font-medium hover:bg-accent focus-visible:focus-ring'
</script>

<template>
  <main class="mx-auto flex max-w-[1200px] flex-col gap-6 p-8">
    <header class="flex flex-col gap-1.5">
      <h1 class="text-3xl font-semibold leading-tight tracking-tight">Storage</h1>
      <p class="text-[15px] text-muted-foreground">
        Where file copies are kept. A copy's path is relative to its location's base URI. Administrators only.
      </p>
    </header>

    <div
      v-if="error || deleteError"
      role="alert"
      class="flex flex-wrap items-center justify-between gap-3 rounded-control border border-destructive/40 bg-destructive/10 px-4 py-3"
    >
      <span>{{ (error ?? deleteError)!.message }}</span>
      <button v-if="error" type="button" :class="small" @click="load">Reload</button>
    </div>

    <section class="flex flex-col gap-4 rounded-card border border-border bg-card p-6" aria-label="New location">
      <h2 class="text-lg font-medium leading-snug">New location</h2>
      <LocationForm submit-label="Create location" :save="create" />
    </section>

    <section class="overflow-hidden rounded-card border border-border bg-card" aria-label="Locations">
      <div class="overflow-x-auto">
        <table class="w-full min-w-[820px] border-collapse">
          <thead>
            <tr>
              <th :class="th">Name</th>
              <th :class="th">Kind</th>
              <th :class="th">Base URI</th>
              <th :class="th">Online</th>
              <th :class="th">Created</th>
              <th :class="th"><span class="sr-only">Actions</span></th>
            </tr>
          </thead>
          <tbody>
            <template v-for="l in locations" :key="l.id">
              <tr v-if="editing === l.id" data-test="editing">
                <td :class="td" colspan="6">
                  <LocationForm
                    :initial="{ name: l.name, kind: l.kind, baseUri: l.baseUri, online: l.online }"
                    submit-label="Save"
                    :save="(input) => update(l.id, input)"
                    @saved="editing = null"
                    @cancel="editing = null"
                  />
                </td>
              </tr>
              <tr v-else data-test="location">
                <td :class="td">
                  <div class="flex flex-col">
                    <span class="font-medium">{{ l.name }}</span>
                    <span class="font-mono text-xs text-muted-foreground">{{ l.id }}</span>
                  </div>
                </td>
                <td :class="[td, 'font-mono text-[13px]']">{{ l.kind }}</td>
                <td :class="[td, 'break-all font-mono text-[13px]']">{{ l.baseUri }}</td>
                <td :class="td">
                  <span :class="l.online ? 'font-medium' : 'text-muted-foreground'">{{ l.online ? 'Online' : 'Offline' }}</span>
                </td>
                <td :class="[td, 'font-mono text-[13px]']">{{ l.createdAt.slice(0, 10) }}</td>
                <td :class="[td, 'whitespace-nowrap text-right']">
                  <div v-if="confirming === l.id" class="flex items-center justify-end gap-2">
                    <span class="text-[13px] text-muted-foreground">Delete?</span>
                    <button type="button" data-test="confirm-delete" :class="[small, 'border-destructive/50 text-destructive']" @click="confirmDelete(l.id)">
                      Delete
                    </button>
                    <button type="button" data-test="keep" :class="small" @click="confirming = null">Keep</button>
                  </div>
                  <div v-else class="flex items-center justify-end gap-2">
                    <button type="button" data-test="edit" :class="small" @click="editing = l.id">Edit</button>
                    <button type="button" data-test="delete" :class="small" @click="confirming = l.id">Delete</button>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="loaded && locations.length === 0">
              <td :class="[td, 'text-muted-foreground']" colspan="6">No storage locations yet.</td>
            </tr>
            <tr v-if="loading && !loaded">
              <td :class="[td, 'text-muted-foreground']" colspan="6">Loading…</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <p class="text-xs text-muted-foreground">A location with copies registered on it cannot be deleted.</p>
  </main>
</template>
