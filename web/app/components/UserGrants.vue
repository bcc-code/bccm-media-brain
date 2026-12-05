<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useGrantTargets, type FoundAsset } from '../composables/useGrantTargets'
import { LEVELS, type GrantScope, type Level, type NewGrant, type Person, type UserGrant } from '../composables/useUsers'
import { ApiError } from '../utils/graphql'

const props = defineProps<{
  user: Person
  /** Reject with an ApiError when the server refuses. */
  add: (input: NewGrant) => Promise<unknown>
  revoke: (grantId: string) => Promise<unknown>
}>()

const { programs, projects, loadPrograms, loadProjects, findAsset } = useGrantTargets()

const scope = ref<GrantScope>('PROGRAM')
const programId = ref('')
const projectId = ref('')
const assetText = ref('')
const asset = ref<FoundAsset | null>(null)
const assetMissing = ref(false)
const level = ref<Level>('VIEW')
/** yyyy-mm-dd, or empty for no end. */
const expires = ref('')
const busy = ref(false)
const failure = ref<ApiError | null>(null)
const revoking = ref<string | null>(null)

onMounted(() => loadPrograms().catch((e) => (failure.value = e as ApiError)))
watch(programId, (id) => {
  projectId.value = ''
  if (scope.value === 'PROJECT' && id) loadProjects(id).catch((e) => (failure.value = e as ApiError))
})
watch(scope, (s) => {
  if (s === 'PROJECT' && programId.value) loadProjects(programId.value).catch((e) => (failure.value = e as ApiError))
})
watch(assetText, () => {
  asset.value = null
  assetMissing.value = false
})

const groupName = computed(() => new Map(props.user.groups.map((g) => [g.id, g.name])))

const target = computed(() =>
  scope.value === 'PROGRAM' ? programId.value : scope.value === 'PROJECT' ? projectId.value : (asset.value?.id ?? ''),
)

async function lookUp() {
  if (!assetText.value.trim()) return
  failure.value = null
  try {
    asset.value = await findAsset(assetText.value)
    assetMissing.value = asset.value === null
  } catch (e) {
    failure.value = e as ApiError
  }
}

async function submit() {
  if (busy.value || !target.value) return
  busy.value = true
  failure.value = null
  try {
    await props.add({
      scope: scope.value,
      scopeId: target.value,
      level: level.value,
      // The grant ends at the start of that day, UTC.
      expiresAt: expires.value ? `${expires.value}T00:00:00Z` : null,
    })
    expires.value = ''
  } catch (e) {
    failure.value = e instanceof ApiError ? e : new ApiError('Something went wrong.', 'INTERNAL')
  } finally {
    busy.value = false
  }
}

async function revokeOne(id: string) {
  revoking.value = id
  failure.value = null
  try {
    await props.revoke(id)
  } catch (e) {
    failure.value = e as ApiError
  } finally {
    revoking.value = null
  }
}

function on(g: UserGrant): string {
  if (g.program) return `${g.program.code} · ${g.program.name}`
  if (g.project) return `${g.project.code} · ${g.project.name}`
  if (g.asset) return g.asset.title
  return g.scopeId
}

function sentence(s: string): string {
  return s.charAt(0) + s.slice(1).toLowerCase().replaceAll('_', ' ')
}

const input =
  'h-9 rounded-control border border-border bg-background px-3 text-foreground placeholder:text-muted-foreground/60 focus-visible:focus-ring'
const small = 'h-8 rounded-control border border-border px-3 text-[13px] font-medium hover:bg-accent focus-visible:focus-ring disabled:opacity-50'
const badge = 'inline-flex items-center rounded-md border border-border px-2 py-0.5 text-xs font-medium'
</script>

<template>
  <div class="flex flex-col gap-4" data-test="grants">
    <ul v-if="user.grants.length" class="flex flex-col divide-y divide-border rounded-control border border-border">
      <li v-for="g in user.grants" :key="g.id" class="flex flex-wrap items-center gap-3 px-3 py-2" data-test="grant">
        <span :class="badge">{{ sentence(g.scope) }}</span>
        <span class="min-w-0 flex-1 truncate">
          {{ on(g) }}
          <span class="ml-1 font-mono text-xs text-muted-foreground">{{ g.scopeId }}</span>
        </span>
        <span class="font-medium">{{ sentence(g.level) }}</span>
        <span v-if="g.expiresAt" class="font-mono text-xs text-muted-foreground">until {{ g.expiresAt.slice(0, 10) }}</span>
        <span v-if="g.groupId" class="text-xs text-muted-foreground" data-test="via-group">
          through {{ groupName.get(g.groupId) ?? g.groupId }}
        </span>
        <button
          v-else
          type="button"
          data-test="revoke"
          :class="small"
          :disabled="revoking === g.id"
          @click="revokeOne(g.id)"
        >
          {{ revoking === g.id ? 'Revoking…' : 'Revoke' }}
        </button>
      </li>
    </ul>
    <p v-else class="text-muted-foreground" data-test="no-grants">No grants: this user sees nothing{{ user.isAdmin ? ' through grants (administrators see everything)' : '' }}.</p>

    <form class="flex flex-wrap items-end gap-3" novalidate data-test="add-grant" @submit.prevent="submit">
      <label class="flex flex-col gap-1 text-[13px] font-medium">
        On
        <select v-model="scope" data-test="scope" :class="input">
          <option value="PROGRAM">Program</option>
          <option value="PROJECT">Project</option>
          <option value="ASSET">Asset</option>
        </select>
      </label>
      <label v-if="scope !== 'ASSET'" class="flex flex-col gap-1 text-[13px] font-medium">
        Program
        <select v-model="programId" data-test="program" :class="[input, 'min-w-[220px]']">
          <option value="" disabled>Choose…</option>
          <option v-for="p in programs" :key="p.id" :value="p.id">{{ p.code }} · {{ p.name }}</option>
        </select>
      </label>
      <label v-if="scope === 'PROJECT'" class="flex flex-col gap-1 text-[13px] font-medium">
        Project
        <select v-model="projectId" data-test="project" :class="[input, 'min-w-[220px]']" :disabled="!programId">
          <option value="" disabled>{{ programId && projects.length === 0 ? 'No projects' : 'Choose…' }}</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.code }} · {{ p.name }}</option>
        </select>
      </label>
      <div v-if="scope === 'ASSET'" class="flex flex-col gap-1 text-[13px] font-medium">
        <label for="grant-asset">Asset</label>
        <div class="flex gap-2">
          <input
            id="grant-asset"
            v-model="assetText"
            data-test="asset"
            :class="[input, 'w-[260px] font-mono']"
            placeholder="AS-… or VX-…"
            autocomplete="off"
            spellcheck="false"
            @keydown.enter.prevent="lookUp"
          />
          <button type="button" data-test="find" :class="[small, 'h-9']" @click="lookUp">Find</button>
        </div>
        <span v-if="asset" class="font-normal text-muted-foreground" data-test="found">{{ asset.title }}</span>
        <span v-if="assetMissing" class="font-normal text-destructive" data-test="missing">No such asset.</span>
      </div>
      <label class="flex flex-col gap-1 text-[13px] font-medium">
        Level
        <select v-model="level" data-test="level" :class="input">
          <option v-for="l in LEVELS" :key="l" :value="l">{{ sentence(l) }}</option>
        </select>
      </label>
      <label class="flex flex-col gap-1 text-[13px] font-medium">
        Until
        <input v-model="expires" data-test="expires" type="date" :class="input" />
      </label>
      <button
        type="submit"
        data-test="grant-submit"
        class="h-9 rounded-control bg-primary px-4 font-medium text-primary-foreground hover:bg-primary/90 focus-visible:focus-ring disabled:pointer-events-none disabled:opacity-50"
        :disabled="busy || !target"
      >
        {{ busy ? 'Granting…' : 'Grant' }}
      </button>
    </form>
    <p v-if="failure" role="alert" class="text-xs text-destructive" data-test="grant-error">{{ failure.message }}</p>
  </div>
</template>
