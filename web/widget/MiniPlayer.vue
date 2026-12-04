<script setup lang="ts">
// Compact play button + waveform for any audio source (voice references, takes, recordings).
// The source can be given directly or loaded lazily on first play.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import Waveform from '../src/components/Waveform.vue'
import Icon from '../src/components/Icon.vue'
import { fmtTime } from '../src/lib/format'
import { claimPlayback, type Audio } from './bridge'

const props = withDefaults(
  defineProps<{ src?: string; peaks?: number[]; duration?: number; load?: () => Promise<Audio>; height?: number; size?: number; autoplay?: boolean }>(),
  { src: '', peaks: () => [], duration: 0, height: 28, size: 32, autoplay: false },
)
const emit = defineEmits<{ playing: [boolean] }>()

const el = ref<HTMLAudioElement>()
const loaded = ref<Audio | null>(null)
const loading = ref(false)
const error = ref('')
const playing = ref(false)
const time = ref(0)
let raf = 0

const src = computed(() => props.src || loaded.value?.src || '')
const peaks = computed(() => (props.peaks.length ? props.peaks : (loaded.value?.peaks ?? [])))
const duration = computed(() => props.duration || loaded.value?.duration || el.value?.duration || 0)
const progress = computed(() => (duration.value ? time.value / duration.value : 0))

watch(
  () => props.src,
  () => {
    time.value = 0
    playing.value = false
  },
)

function tick() {
  if (el.value) time.value = el.value.currentTime
  raf = playing.value ? requestAnimationFrame(tick) : 0
}
function onPlay() {
  if (el.value) claimPlayback(el.value)
  playing.value = true
  emit('playing', true)
  if (!raf) raf = requestAnimationFrame(tick)
}
function onStop() {
  playing.value = false
  emit('playing', false)
}

async function toggle() {
  if (!src.value && props.load) {
    loading.value = true
    error.value = ''
    try {
      loaded.value = await props.load()
    } catch (e) {
      error.value = (e as Error).message
      return
    } finally {
      loading.value = false
    }
    await new Promise((r) => setTimeout(r))
  }
  const a = el.value
  if (!a || !src.value) return
  if (a.paused) void a.play()
  else a.pause()
}
function seek(f: number) {
  const a = el.value
  if (!a || !duration.value) return
  a.currentTime = f * duration.value
  time.value = a.currentTime
}

defineExpose({ toggle, play: () => el.value?.play() })
onBeforeUnmount(() => cancelAnimationFrame(raf))
</script>

<template>
  <div class="mini">
    <button class="pb" :style="{ width: size + 'px', height: size + 'px' }" :aria-label="playing ? 'Pause' : 'Play'" :title="error || undefined" @click.stop="toggle">
      <span v-if="loading" class="w-spin"></span>
      <Icon v-else-if="error" name="alert" :size="14" />
      <Icon v-else :name="playing ? 'pause' : 'play'" :size="13" />
    </button>
    <div class="wv">
      <Waveform :peaks="peaks" :progress="progress" :height="height" :interactive="!!src" @seek="seek" />
    </div>
    <span class="t tabular">{{ playing || time ? fmtTime(time) : duration ? fmtTime(duration) : '' }}</span>
    <audio ref="el" :src="src || undefined" preload="auto" :autoplay="autoplay" @play="onPlay" @pause="onStop" @ended="onStop"></audio>
  </div>
</template>

<style scoped>
.mini {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.pb {
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 50%;
  border: 0;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  cursor: pointer;
  transition: transform 0.12s;
}
.pb:active {
  transform: scale(0.92);
}
.wv {
  flex: 1;
  min-width: 0;
}
.t {
  font-size: 11px;
  color: var(--ink-3);
  min-width: 32px;
  text-align: right;
}
</style>
