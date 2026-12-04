<script setup lang="ts">
import { onMounted } from 'vue'
import Sidebar from './components/Sidebar.vue'
import PlayerBar from './components/PlayerBar.vue'
import Toasts from './components/Toasts.vue'
import { startLive } from './store'

onMounted(startLive)
</script>

<template>
  <div class="backdrop" aria-hidden="true"></div>
  <div class="shell">
    <Sidebar />
    <div class="main-col">
      <main class="main">
        <RouterView v-slot="{ Component }">
          <Transition name="fade" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </main>
      <PlayerBar />
    </div>
  </div>
  <Toasts />
</template>

<style scoped>
.shell {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: 244px minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  height: 100%;
}
.main-col {
  min-height: 0;
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  min-width: 0;
  padding: 10px 10px 10px 0;
  gap: 10px;
}
.main {
  min-height: 0;
  position: relative;
}
@media (max-width: 860px) {
  .shell {
    grid-template-columns: 64px minmax(0, 1fr);
  }
}
</style>
