<script setup lang="ts">
import { ref } from 'vue'
import Icon from './Icon.vue'
import Popover from './Popover.vue'
import { TAG_GROUPS, tagKind } from '../lib/tags'
import { activeEditor } from '../lib/editor'

const open = ref(false)
const custom = ref('')

function pick(tag: string, scope = false) {
  activeEditor.value?.insert(tag, scope)
  open.value = false
}
function addCustom() {
  const t = custom.value.trim().replace(/^\[|\]$/g, '')
  if (!t) return
  pick(`[${t}]`)
  custom.value = ''
}
function cls(tag: string, scope?: boolean) {
  return scope ? 'tk-scope' : `tk-${tagKind(tag)}`
}
</script>

<template>
  <Popover :open="open" :width="360" @close="open = false">
    <template #trigger>
      <button class="btn sm" :class="{ on: open }" title="Insert audio tag" @click="open = !open">
        <Icon name="tag" :size="15" /> Tags
      </button>
    </template>
    <div class="menu scroll">
      <div v-for="g in TAG_GROUPS" :key="g.label" class="group">
        <div class="ghead">
          <span class="eyebrow">{{ g.label }}</span><span class="muted ghint">{{ g.hint }}</span>
        </div>
        <div class="tags">
          <button v-for="t in g.items" :key="t.tag" class="tagbtn" @mousedown.prevent @click="pick(t.tag, t.scope)">
            <span :class="cls(t.tag, t.scope)">{{ t.scope ? `${t.tag}…` : t.tag }}</span>
          </button>
        </div>
      </div>
      <form class="custom" @submit.prevent="addCustom">
        <span class="muted">[</span>
        <input v-model="custom" placeholder="any direction, e.g. barely holding back tears" @mousedown.stop />
        <span class="muted">]</span>
        <button class="btn sm dark" type="submit" :disabled="!custom.trim()">Insert</button>
      </form>
    </div>
  </Popover>
</template>

<style scoped>
.btn.on {
  background: var(--surface-solid);
  border-color: var(--ink-4);
}
.menu {
  padding: 6px 6px 4px;
  display: grid;
  gap: 12px;
}
.ghead {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-bottom: 7px;
}
.ghint {
  font-size: 11.5px;
}
.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.tagbtn {
  border: 0;
  background: transparent;
  padding: 2px;
  border-radius: 7px;
  cursor: pointer;
  font-size: 13px;
  transition: transform 0.12s;
}
.tagbtn:hover {
  transform: translateY(-1px);
}
.tagbtn span {
  padding: 1px 3px;
}
.custom {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 10px 2px 2px;
  border-top: 1px solid var(--line);
}
.custom input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 13px;
  height: 30px;
}
</style>
