<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import Icon from '../components/Icon.vue'
import HistoryList from '../components/HistoryList.vue'
import { api } from '../lib/api'
import { play, store } from '../store'

const route = useRoute()
const q = ref('')
const focusId = ref(typeof route.query.id === 'string' ? route.query.id : '')

// Deep link from the MCP App player ("Open in playground"): /#/history?id=h_…
onMounted(async () => {
  if (!focusId.value) return
  try {
    play(await api.historyItem(focusId.value), false)
  } catch {
    focusId.value = ''
  }
})
</script>

<template>
  <div class="page matte card">
    <header class="head">
      <div>
        <h1 class="page-title">History</h1>
        <p class="muted sub">
          Every take from the playground and from MCP clients, with the seed and settings that made it.
          <span class="tabular">{{ store.status?.readiness.history_count ?? 0 }} items.</span>
        </p>
      </div>
      <div class="search">
        <Icon name="search" :size="16" />
        <input v-model="q" placeholder="Search text or voice…" />
      </div>
    </header>
    <div class="body scroll">
      <HistoryList :search="q" :highlight-id="focusId" />
    </div>
  </div>
</template>

<style scoped>
.page {
  height: 100%;
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-xl);
  min-height: 0;
}
.head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 26px 28px 16px;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 38px;
  padding: 0 14px;
  border-radius: 999px;
  border: 1px solid var(--line-strong);
  background: var(--surface-2);
  width: min(320px, 100%);
  color: var(--ink-3);
}
.search input {
  flex: 1;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 13.5px;
  color: var(--ink);
}
.body {
  flex: 1;
  min-height: 0;
  padding: 0 18px 24px;
}
</style>
