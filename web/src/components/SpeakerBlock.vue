<script setup lang="ts">
// One speaker turn: voice chip + text area whose tags are highlighted by a backdrop layer
// that mirrors the textarea glyph for glyph.
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from './Icon.vue'
import VoicePicker from './VoicePicker.vue'
import { highlight, spokenLength } from '../lib/tags'
import { activeEditor, type EditorHandle } from '../lib/editor'
import type { EditorBlock } from '../store'

const props = defineProps<{ block: EditorBlock; index: number; count: number; placeholder?: string }>()
const emit = defineEmits<{ remove: []; moveUp: []; moveDown: []; submit: [] }>()

const ta = ref<HTMLTextAreaElement>()
const focused = ref(false)
const html = computed(() => highlight(props.block.text) + '​\n')
const spoken = computed(() => spokenLength(props.block.text))

const handle: EditorHandle = {
  key: props.block.key,
  focus: () => ta.value?.focus(),
  insert(tag, scope) {
    const el = ta.value
    if (!el) return
    const v = props.block.text
    const s = el.selectionStart ?? v.length
    const e = el.selectionEnd ?? v.length
    let ins: string
    let caretA: number
    let caretB: number
    if (scope) {
      const name = tag.replace(/[<>/]/g, '')
      const sel = v.slice(s, e)
      ins = `<${name}>${sel}</${name}>`
      caretA = s + name.length + 2
      caretB = caretA + sel.length
    } else {
      const before = s > 0 && !/\s/.test(v[s - 1]) ? ' ' : ''
      const after = v[e] && !/\s/.test(v[e]) ? ' ' : v[e] ? '' : ' '
      ins = before + tag + after
      caretA = caretB = s + ins.length
    }
    props.block.text = v.slice(0, s) + ins + v.slice(e)
    void nextTick(() => {
      el.focus()
      el.setSelectionRange(caretA, caretB)
    })
  },
}

function onFocus() {
  focused.value = true
  activeEditor.value = handle
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
    e.preventDefault()
    emit('submit')
  }
}
onMounted(() => {
  if (!activeEditor.value) activeEditor.value = handle
})
onBeforeUnmount(() => {
  if (activeEditor.value === handle) activeEditor.value = null
})
defineExpose(handle)
</script>

<template>
  <section class="block" :class="{ focused }" :data-block-key="block.key">
    <header class="bhead">
      <VoicePicker v-model="block.voice_id" compact />
      <span v-if="count > 1" class="turn muted">Turn {{ index + 1 }}</span>
      <span class="grow"></span>
      <span class="cc tabular muted" :title="`${spoken} spoken characters`">{{ block.text.length }}</span>
      <template v-if="count > 1">
        <button class="icon-btn sm" title="Move up" :disabled="index === 0" @click="emit('moveUp')">
          <Icon name="chevron" :size="14" style="transform: rotate(180deg)" />
        </button>
        <button class="icon-btn sm" title="Move down" :disabled="index === count - 1" @click="emit('moveDown')">
          <Icon name="chevron" :size="14" />
        </button>
        <button class="icon-btn sm" title="Remove speaker" @click="emit('remove')"><Icon name="x" :size="14" /></button>
      </template>
    </header>
    <div class="ed">
      <div class="hl" aria-hidden="true" v-html="html"></div>
      <textarea
        ref="ta"
        v-model="block.text"
        class="ta"
        spellcheck="false"
        :placeholder="placeholder ?? 'Start typing here or paste any text you want to turn into lifelike speech…'"
        @focus="onFocus"
        @blur="focused = false"
        @keydown="onKey"
      ></textarea>
    </div>
  </section>
</template>

<style scoped>
.block {
  position: relative;
  padding: 10px 4px 6px;
  border-radius: 14px;
  transition: background-color 0.2s;
}
.block + .block {
  margin-top: 6px;
}
.block.focused {
  background: rgb(255 255 255 / 0.22);
}
:root[data-theme='dark'] .block.focused {
  background: rgb(255 255 255 / 0.025);
}
.bhead {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 10px 6px;
}
.turn {
  font-size: 12px;
}
.grow {
  flex: 1;
}
.cc {
  font-size: 11.5px;
  margin-right: 4px;
}
.ed {
  position: relative;
  display: grid;
}
.hl,
.ta {
  grid-area: 1 / 1;
  margin: 0;
  padding: 4px 14px 8px;
  font-family: var(--font-sans);
  font-size: 17px;
  line-height: 1.75;
  letter-spacing: 0;
  white-space: pre-wrap;
  overflow-wrap: break-word;
  word-break: normal;
  tab-size: 4;
  border: 0;
}
.hl {
  color: var(--ink);
  pointer-events: none;
  min-height: 3.5em;
}
.ta {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  resize: none;
  overflow: hidden;
  background: transparent;
  color: transparent;
  caret-color: var(--ink);
  outline: none;
}
.ta::placeholder {
  color: var(--ink-4);
}
.ta::selection {
  color: transparent;
  background: rgb(141 176 74 / 0.3);
}
</style>
