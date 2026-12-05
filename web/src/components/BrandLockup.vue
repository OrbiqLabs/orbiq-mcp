<script setup lang="ts">
import logoLight from '../assets/orbiq-logo-light.png'
import logoDark from '../assets/orbiq-logo-dark.png'

withDefaults(defineProps<{ height?: number; alt?: string }>(), { height: 24, alt: 'Orbiq' })
</script>

<template>
  <span class="brand-lockup" :style="{ height: height + 'px' }">
    <img class="lockup-img light-only" :src="logoLight" :alt="alt" draggable="false" />
    <img class="lockup-img dark-only" :src="logoDark" :alt="alt" draggable="false" />
  </span>
</template>

<style scoped>
.brand-lockup {
  display: inline-flex;
  align-items: center;
  flex: none;
  user-select: none;
}
.lockup-img {
  display: block;
  height: 100%;
  width: auto;
  object-fit: contain;
}
.dark-only {
  display: none;
}
:root[data-theme='dark'] .light-only {
  display: none;
}
:root[data-theme='dark'] .dark-only {
  display: block;
}
</style>
