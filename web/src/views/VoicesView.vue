<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from '../components/Icon.vue'
import VoiceOrb from '../components/VoiceOrb.vue'
import VoiceModal from '../components/VoiceModal.vue'
import { api, type Voice } from '../lib/api'
import { langName, langCode, fmtTime } from '../lib/format'
import { store, loadVoices, toast, newBlock } from '../store'

const route = useRoute()
const router = useRouter()
const q = ref('')
const lang = ref('')
const modal = ref<{ voice?: Voice } | null>(null)
const confirmDel = ref<string>('')

watch(
  () => route.query.new,
  (n) => {
    if (n) {
      modal.value = {}
      void router.replace({ query: {} })
    }
  },
  { immediate: true },
)

const langs = computed(() => [...new Set(store.voices.map((v) => langCode(v.language)).filter(Boolean))])
const list = computed(() => {
  const s = q.value.trim().toLowerCase()
  return store.voices.filter(
    (v) =>
      (!lang.value || langCode(v.language) === lang.value) &&
      (!s || [v.name, v.description, langName(v.language), ...(v.tags ?? [])].some((x) => x?.toLowerCase().includes(s))),
  )
})

// shared preview player
const audio = new Audio()
const playingId = ref('')
audio.addEventListener('ended', () => (playingId.value = ''))
audio.addEventListener('pause', () => (playingId.value = ''))
function preview(v: Voice) {
  if (playingId.value === v.voice_id) {
    audio.pause()
    return
  }
  audio.src = api.voiceAudioURL(v.voice_id)
  void audio.play().then(() => (playingId.value = v.voice_id))
}
onBeforeUnmount(() => audio.pause())

function use(v: Voice) {
  const b = store.blocks
  if (b.length === 1 && !b[0].text.trim()) b[0].voice_id = v.voice_id
  else if (b.length === 1) b[0].voice_id = v.voice_id
  else b.push(newBlock(v.voice_id))
  void router.push('/')
}

async function remove(v: Voice) {
  if (confirmDel.value !== v.voice_id) {
    confirmDel.value = v.voice_id
    window.setTimeout(() => confirmDel.value === v.voice_id && (confirmDel.value = ''), 3000)
    return
  }
  try {
    await api.deleteVoice(v.voice_id)
    await loadVoices()
    toast(`Deleted “${v.name}”.`, 'ok')
  } catch (e) {
    toast((e as Error).message, 'error')
  }
}
</script>

<template>
  <div class="page matte card">
    <header class="head">
      <div>
        <h1 class="page-title">Voices</h1>
        <p class="muted sub">Clone any voice from a few seconds of clean speech. References stay on this machine.</p>
      </div>
      <button class="btn dark" @click="modal = {}"><Icon name="plus" :size="16" /> Add voice</button>
    </header>

    <div class="tools">
      <div class="search">
        <Icon name="search" :size="16" />
        <input v-model="q" placeholder="Search by name, tag, language…" />
      </div>
      <div class="filters">
        <button class="chip fbtn" :class="{ accent: !lang }" @click="lang = ''">All · {{ store.voices.length }}</button>
        <button v-for="l in langs" :key="l" class="chip fbtn" :class="{ accent: lang === l }" @click="lang = lang === l ? '' : l">
          {{ langName(l) }}
        </button>
      </div>
    </div>

    <div class="grid scroll">
      <template v-if="!store.voicesLoaded">
        <div v-for="i in 6" :key="i" class="skeleton vsk"></div>
      </template>
      <article v-for="v in list" :key="v.voice_id" class="vcard">
        <div class="vtop">
          <button class="orbbtn" :title="playingId === v.voice_id ? 'Stop' : 'Preview reference'" @click="preview(v)">
            <VoiceOrb :id="v.voice_id" :size="52" :playing="playingId === v.voice_id" />
            <span class="ov"><Icon :name="playingId === v.voice_id ? 'pause' : 'play'" :size="16" /></span>
          </button>
          <div class="vmeta">
            <h3>{{ v.name }}</h3>
            <div class="vsub">
              <span>{{ langName(v.language) }}</span><span>·</span><span class="tabular" title="Reference length">{{ fmtTime(v.duration) }}</span>
            </div>
          </div>
          <span v-if="v.preset" class="chip accent pre">Sample</span>
        </div>
        <p class="desc">{{ v.description || v.ref_text }}</p>
        <div v-if="v.tags?.length" class="tags">
          <span v-for="t in v.tags.slice(0, 4)" :key="t" class="chip">{{ t }}</span>
        </div>
        <footer class="vfoot">
          <button class="btn sm dark" @click="use(v)"><Icon name="speech" :size="14" /> Use</button>
          <span class="grow"></span>
          <button class="icon-btn sm" title="Edit" @click="modal = { voice: v }"><Icon name="edit" :size="15" /></button>
          <button class="icon-btn sm" :class="{ confirm: confirmDel === v.voice_id }" :title="confirmDel === v.voice_id ? 'Click again to delete' : 'Delete'" @click="remove(v)">
            <Icon name="trash" :size="15" />
          </button>
        </footer>
      </article>
      <button v-if="store.voicesLoaded" class="vcard addcard" @click="modal = {}">
        <span class="plus"><Icon name="plus" :size="20" /></span>
        <strong>Clone a voice</strong>
        <span class="muted">Upload or record 8–15 s</span>
      </button>
    </div>

    <VoiceModal v-if="modal" :voice="modal.voice" @close="modal = null" />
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
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 26px 28px 8px;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
}
.tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  padding: 12px 28px 14px;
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
  width: min(340px, 100%);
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
.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.fbtn {
  cursor: pointer;
  height: 28px;
  padding: 0 11px;
}
.grid {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
  align-content: start;
  gap: 12px;
  padding: 4px 28px 28px;
}
.vsk {
  height: 190px;
  border-radius: 18px;
}
.vcard {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border-radius: 18px;
  background: var(--surface-2);
  border: 1px solid var(--line);
  box-shadow: var(--orbiq-shadow-sm);
  transition:
    box-shadow 0.2s,
    transform 0.2s;
}
.vcard:hover {
  box-shadow: var(--orbiq-shadow-md);
  transform: translateY(-1px);
}
.vtop {
  display: flex;
  gap: 12px;
  align-items: center;
}
.orbbtn {
  position: relative;
  border: 0;
  padding: 0;
  background: none;
  cursor: pointer;
  border-radius: 50%;
}
.ov {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  color: #fff;
  background: rgb(20 28 8 / 0.35);
  border-radius: 50%;
  opacity: 0;
  transition: opacity 0.15s;
}
.orbbtn:hover .ov {
  opacity: 1;
}
.vmeta h3 {
  font-size: 15px;
  font-weight: 600;
}
.vsub {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--ink-3);
}
.pre {
  height: 20px;
  font-size: 10.5px;
  margin-left: auto;
  align-self: flex-start;
}
.vmeta {
  min-width: 0;
}
.vsub {
  white-space: nowrap;
}
.desc {
  margin: 0;
  font-size: 13px;
  color: var(--ink-2);
  line-height: 1.5;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  min-height: 39px;
}
.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.vfoot {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-top: auto;
}
.grow {
  flex: 1;
}
.confirm {
  background: rgb(181 70 47 / 0.12);
  color: var(--danger);
}
.addcard {
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 190px;
  border: 1.5px dashed var(--line-strong);
  background: transparent;
  box-shadow: none;
  cursor: pointer;
  font-size: 13px;
  color: var(--ink);
}
.addcard:hover {
  border-color: var(--primary);
  background: var(--accent-soft);
}
.plus {
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: var(--surface-2);
  box-shadow: var(--orbiq-shadow-sm);
  margin-bottom: 4px;
}
</style>
