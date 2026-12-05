<script setup lang="ts">
// Canvas waveform from precomputed peaks; draws played/unplayed bars and supports click/drag seeking.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{ peaks: number[]; progress?: number; height?: number; bar?: number; gap?: number; interactive?: boolean }>(),
  { progress: 0, height: 40, bar: 2.5, gap: 2, interactive: true },
)
const emit = defineEmits<{ seek: [fraction: number] }>()

const canvas = ref<HTMLCanvasElement>()
const hover = ref(-1)
let ro: ResizeObserver | undefined
let mo: MutationObserver | undefined
let mq: MediaQueryList | undefined
let width = 0
let raf = 0

function css(name: string, el: Element) {
  return getComputedStyle(el).getPropertyValue(name).trim()
}

function resample(src: number[], n: number): number[] {
  if (!src.length) return new Array(n).fill(0.04)
  const out = new Array<number>(n)
  const step = src.length / n
  for (let i = 0; i < n; i++) {
    const a = Math.floor(i * step)
    const b = Math.max(a + 1, Math.floor((i + 1) * step))
    let m = 0
    for (let j = a; j < b && j < src.length; j++) m = Math.max(m, src[j])
    out[i] = m
  }
  return out
}

function draw() {
  raf = 0
  const c = canvas.value
  if (!c || !width) return
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  const h = props.height
  if (c.width !== Math.round(width * dpr) || c.height !== Math.round(h * dpr)) {
    c.width = Math.round(width * dpr)
    c.height = Math.round(h * dpr)
  }
  const ctx = c.getContext('2d')!
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, width, h)
  const unit = props.bar + props.gap
  const n = Math.max(8, Math.floor((width + props.gap) / unit))
  const bars = resample(props.peaks, n)
  const played = css('--wave-played', c) || '#52731f'
  const rest = css('--wave-rest', c) || 'rgba(40,50,20,.22)'
  const hov = css('--wave-hover', c) || 'rgba(82,115,31,.45)'
  const cut = props.progress * width
  const hx = hover.value * width
  for (let i = 0; i < n; i++) {
    const x = i * unit
    const amp = Math.max(0.06, Math.pow(bars[i], 0.8))
    const bh = Math.max(2, amp * (h - 2))
    const y = (h - bh) / 2
    ctx.fillStyle = x + props.bar <= cut ? played : hover.value >= 0 && x <= hx ? hov : rest
    ctx.beginPath()
    ctx.roundRect(x, y, props.bar, bh, props.bar / 2)
    ctx.fill()
  }
}

function schedule() {
  if (!raf) raf = requestAnimationFrame(draw)
}

function frac(e: PointerEvent) {
  const r = canvas.value!.getBoundingClientRect()
  return Math.min(1, Math.max(0, (e.clientX - r.left) / r.width))
}
let dragging = false
function down(e: PointerEvent) {
  if (!props.interactive) return
  dragging = true
  canvas.value!.setPointerCapture(e.pointerId)
  emit('seek', frac(e))
}
function move(e: PointerEvent) {
  if (!props.interactive) return
  hover.value = frac(e)
  if (dragging) emit('seek', hover.value)
  schedule()
}
function up() {
  dragging = false
}
function leave() {
  hover.value = -1
  schedule()
}

onMounted(() => {
  ro = new ResizeObserver(([e]) => {
    width = e.contentRect.width
    schedule()
  })
  ro.observe(canvas.value!)
  mq = window.matchMedia('(prefers-color-scheme: dark)')
  mq.addEventListener?.('change', schedule)
  mo = new MutationObserver(schedule)
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'style'] })
})
onBeforeUnmount(() => {
  ro?.disconnect()
  mo?.disconnect()
  mq?.removeEventListener?.('change', schedule)
  cancelAnimationFrame(raf)
})
watch(() => [props.peaks, props.progress, props.height], schedule)
</script>

<template>
  <canvas
    ref="canvas"
    class="wave"
    :class="{ interactive }"
    :style="{ height: height + 'px' }"
    @pointerdown="down"
    @pointermove="move"
    @pointerup="up"
    @pointerleave="leave"
  ></canvas>
</template>

<style scoped>
.wave {
  display: block;
  width: 100%;
  --wave-played: var(--primary);
  --wave-rest: var(--line-strong);
  --wave-hover: color-mix(in srgb, var(--primary) 45%, transparent);
  touch-action: none;
}
.wave.interactive {
  cursor: pointer;
}
</style>
