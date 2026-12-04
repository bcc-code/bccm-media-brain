<script setup lang="ts">
import { onMounted } from 'vue'
import { useAccess } from '../composables/useAccess'

const { state, me, check } = useAccess()
onMounted(check)

function reload() {
  location.reload()
}

const who = () => [me.value?.name, me.value?.email && `(${me.value.email})`].filter(Boolean).join(' ')
</script>

<template>
  <slot v-if="state === 'ok'" />
  <main v-else-if="state !== 'loading'" class="mx-auto flex max-w-xl flex-col items-center gap-4 px-8 py-24 text-center" data-test="no-access">
    <svg aria-hidden="true" class="size-10 text-muted-foreground" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
      <rect width="18" height="11" x="3" y="11" rx="2" />
      <path d="M7 11V7a5 5 0 0 1 10 0v4" />
    </svg>
    <template v-if="state === 'none'">
      <h1 class="text-2xl font-semibold tracking-tight">Nothing shared with you yet</h1>
      <p class="text-[15px] text-muted-foreground">
        You are signed in<template v-if="who()"> as <span class="text-foreground">{{ who() }}</span></template>, but no program, project
        or asset has been shared with you. Ask a MediaBrain administrator for access, then reload this page.
      </p>
    </template>
    <template v-else>
      <h1 class="text-2xl font-semibold tracking-tight">MediaBrain is not available to your account</h1>
      <p class="text-[15px] text-muted-foreground">
        Your account is not allowed to use MediaBrain, or it has been switched off. Ask a MediaBrain administrator to let you in,
        then reload this page.
      </p>
    </template>
    <button
      type="button"
      data-test="reload"
      class="h-9 rounded-control border border-border-strong px-4 font-medium hover:bg-accent focus-visible:focus-ring"
      @click="reload"
    >
      Reload
    </button>
  </main>
</template>
