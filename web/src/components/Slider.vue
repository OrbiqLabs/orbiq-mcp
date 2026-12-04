<script setup lang="ts">
import { computed } from 'vue'

const model = defineModel<number>({ required: true })
const props = withDefaults(
  defineProps<{ label: string; min: number; max: number; step?: number; left?: string; right?: string; hint?: string; digits?: number; def?: number }>(),
  { step: 0.01, digits: 2 },
)
const pct = computed(() => ((model.value - props.min) / (props.max - props.min)) * 100)
const changed = computed(() => props.def !== undefined && Math.abs(model.value - props.def) > props.step / 2)
</script>

<template>
  <div class="sl">
    <div class="top">
      <span class="label" :title="hint">{{ label }}</span>
      <button v-if="changed" class="reset" title="Reset to default" @click="model = def!">reset</button>
      <span class="val tabular">{{ model.toFixed(digits) }}</span>
    </div>
    <input
      type="range"
      :min="min"
      :max="max"
      :step="step"
      :value="model"
      :style="{ '--p': pct + '%' }"
      :aria-label="label"
      @input="model = Number(($event.target as HTMLInputElement).value)"
    />
    <div v-if="left || right" class="ends">
      <span>{{ left }}</span><span>{{ right }}</span>
    </div>
  </div>
</template>

<style scoped>
.sl {
  display: grid;
  gap: 8px;
}
.top {
  display: flex;
  align-items: center;
  gap: 8px;
}
.val {
  margin-left: auto;
  font-size: 12px;
  color: var(--ink-2);
  padding: 1px 7px;
  border-radius: 6px;
  background: var(--surface-sunk);
}
.reset {
  border: 0;
  background: none;
  padding: 0;
  font-size: 11px;
  color: var(--primary);
  cursor: pointer;
}
.ends {
  display: flex;
  justify-content: space-between;
  font-size: 11.5px;
  color: var(--ink-3);
  margin-top: -2px;
}
input[type='range'] {
  -webkit-appearance: none;
  appearance: none;
  width: 100%;
  height: 18px;
  background: transparent;
  margin: 0;
  cursor: pointer;
}
input[type='range']::-webkit-slider-runnable-track {
  height: 4px;
  border-radius: 99px;
  background: linear-gradient(90deg, var(--primary) var(--p), var(--line-strong) var(--p));
}
input[type='range']::-moz-range-track {
  height: 4px;
  border-radius: 99px;
  background: linear-gradient(90deg, var(--primary) var(--p), var(--line-strong) var(--p));
}
input[type='range']::-webkit-slider-thumb {
  -webkit-appearance: none;
  width: 16px;
  height: 16px;
  margin-top: -6px;
  border-radius: 50%;
  background: var(--surface-solid);
  border: 1px solid var(--line-strong);
  box-shadow: 0 1px 3px rgb(30 40 10 / 0.3);
  transition: transform 0.12s;
}
input[type='range']::-moz-range-thumb {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: var(--surface-solid);
  border: 1px solid var(--line-strong);
  box-shadow: 0 1px 3px rgb(30 40 10 / 0.3);
}
input[type='range']:active::-webkit-slider-thumb {
  transform: scale(1.15);
}
</style>
