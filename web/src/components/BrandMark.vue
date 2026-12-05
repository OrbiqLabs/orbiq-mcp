<script setup lang="ts">
import markUrl from '../assets/orbiq-mark.png'

withDefaults(defineProps<{ size?: number; alt?: string }>(), { size: 24, alt: 'Orbiq' })
</script>

<template>
  <img class="brand-mark" :src="markUrl" :alt="alt" :style="{ height: size + 'px' }" draggable="false" />
</template>

<style scoped>
.brand-mark {
  display: block;
  width: auto;
  flex: none;
  user-select: none;
  object-fit: contain;
}
</style>
