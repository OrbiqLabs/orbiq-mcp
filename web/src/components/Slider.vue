<script setup lang="ts">
import { computed } from 'vue'
import InfoTip from './InfoTip.vue'
import Icon from './Icon.vue'
import type { ParamSpec } from '../lib/api'
import { paramCaution } from '../lib/sampling'

const model = defineModel<number>({ required: true })
const props = withDefaults(defineProps<{ spec: ParamSpec; tipMode?: 'float' | 'inline' }>(), { tipMode: 'float' })

const span = computed(() => Math.max(props.spec.max - props.spec.min, 1e-6))
const clampPct = (v: number) => Math.max(0, Math.min(100, ((v - props.spec.min) / span.value) * 100))

const pct = computed(() => clampPct(model.value))
const defPct = computed(() => clampPct(props.spec.default))
const recStart = computed(() => clampPct(props.spec.recommended_min))
const recWidth = computed(() => Math.max(2, clampPct(props.spec.recommended_max) - recStart.value))
const changed = computed(() => Math.abs(model.value - props.spec.default) > props.spec.step / 2)
const caution = computed(() => paramCaution(props.spec, model.value))
const recLabel = computed(
  () => `${props.spec.recommended_min.toFixed(props.spec.digits)} – ${props.spec.recommended_max.toFixed(props.spec.digits)}`,
)
</script>

<template>
  <div class="sl" :class="{ warn: !!caution }">
    <div class="top">
      <div class="title-row">
        <span class="label">{{ spec.label }}</span>
        <InfoTip
          :label="spec.label"
          :api-key="spec.key"
          :summary="spec.summary"
          :recommended="recLabel"
          :engine-note="spec.engine_note"
          :caution="caution"
          :mode="tipMode"
        />
        <button v-if="changed" type="button" class="reset" title="Reset to model default" @click="model = spec.default">reset</button>
        <span class="val tabular" :class="{ warn: !!caution }">
          <span v-if="caution" class="wdot" aria-hidden="true"></span>
          {{ model.toFixed(spec.digits) }}
        </span>
      </div>
    </div>

    <div class="track-wrap">
      <div class="rail" aria-hidden="true">
        <span class="sweet" :style="{ left: recStart + '%', width: recWidth + '%' }"></span>
        <span class="fill" :style="{ width: pct + '%' }"></span>
        <span class="def-tick" :style="{ left: defPct + '%' }"></span>
      </div>
      <input
        type="range"
        :min="spec.min"
        :max="spec.max"
        :step="spec.step"
        :value="model"
        :aria-label="spec.label"
        @input="model = Number(($event.target as HTMLInputElement).value)"
      />
    </div>

    <div v-if="spec.left_label || spec.right_label" class="ends">
      <span>{{ spec.left_label }}</span><span>{{ spec.right_label }}</span>
    </div>
    <p v-if="caution" class="caution-line">
      <Icon name="alert" :size="12" />
      <span>{{ caution }}</span>
    </p>
  </div>
</template>

<style scoped>
.sl {
  display: grid;
  gap: 6px;
  align-content: start;
}
.top {
  display: grid;
  gap: 4px;
}
.title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.val {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-2);
  padding: 1px 7px;
  border-radius: 6px;
  background: var(--surface-sunk);
  border: 1px solid transparent;
}
.val.warn {
  background: var(--warn-soft);
  color: var(--warn-ink);
  border-color: rgb(181 126 31 / 0.25);
}
.wdot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--warn);
}
.reset {
  border: 0;
  background: none;
  padding: 0;
  font-size: 11px;
  font-weight: 500;
  color: var(--primary);
  cursor: pointer;
}
.reset:hover {
  text-decoration: underline;
}
.track-wrap {
  position: relative;
  height: 20px;
  display: flex;
  align-items: center;
}
.rail {
  position: relative;
  width: 100%;
  height: 5px;
  border-radius: 99px;
  background: var(--line-strong);
  overflow: visible;
  pointer-events: none;
}
.sweet {
  position: absolute;
  top: -1px;
  bottom: -1px;
  border-radius: 99px;
  background: rgb(105 148 42 / 0.22);
}
.fill {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: 99px;
  background: var(--primary);
}
.sl.warn .fill {
  background: var(--warn);
}
.def-tick {
  position: absolute;
  top: -3px;
  width: 2px;
  height: 11px;
  margin-left: -1px;
  border-radius: 1px;
  background: var(--ink-4);
  opacity: 0.7;
}
input[type='range'] {
  position: absolute;
  inset: 0;
  -webkit-appearance: none;
  appearance: none;
  width: 100%;
  height: 20px;
  background: transparent;
  margin: 0;
  cursor: pointer;
}
input[type='range']::-webkit-slider-runnable-track {
  height: 5px;
  background: transparent;
}
input[type='range']::-moz-range-track {
  height: 5px;
  background: transparent;
}
input[type='range']::-webkit-slider-thumb {
  -webkit-appearance: none;
  width: 16px;
  height: 16px;
  margin-top: -5.5px;
  border-radius: 50%;
  background: var(--surface-solid);
  border: 1.5px solid var(--primary);
  box-shadow: 0 1px 4px rgb(24 36 8 / 0.24);
  transition: transform 0.12s;
}
.sl.warn input[type='range']::-webkit-slider-thumb {
  border-color: var(--warn);
}
input[type='range']::-moz-range-thumb {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: var(--surface-solid);
  border: 1.5px solid var(--primary);
  box-shadow: 0 1px 4px rgb(24 36 8 / 0.24);
}
.sl.warn input[type='range']::-moz-range-thumb {
  border-color: var(--warn);
}
input[type='range']:active::-webkit-slider-thumb {
  transform: scale(1.14);
}
.ends {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
  color: var(--ink-3);
  margin-top: -2px;
}
.caution-line {
  margin: 0;
  display: flex;
  align-items: flex-start;
  gap: 5px;
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--warn-ink);
}
.caution-line :deep(.icon) {
  margin-top: 2px;
}
</style>
