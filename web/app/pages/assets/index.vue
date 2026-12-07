<script setup lang="ts">
import { computed } from 'vue'
import AssetList from '../../components/AssetList.vue'
import { pageQuery, toQuery } from '../../composables/useAssets'

const route = useRoute()
const at = computed(() => pageQuery(route.query))

function navigate(to: { page: number; size: number }, replace: boolean) {
  navigateTo({ query: toQuery(to) }, { replace })
}
</script>

<template>
  <AssetList :page="at.page" :size="at.size" @navigate="navigate" />
</template>
