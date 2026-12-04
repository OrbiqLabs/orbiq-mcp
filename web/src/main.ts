import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'

import '@fontsource/be-vietnam-pro/400.css'
import '@fontsource/be-vietnam-pro/500.css'
import '@fontsource/be-vietnam-pro/600.css'
import '@fontsource/newsreader/400.css'
import '@fontsource/newsreader/400-italic.css'
import '@fontsource/newsreader/500.css'
import './styles/tokens.css'
import './styles/app.css'

import App from './App.vue'
import SpeechView from './views/SpeechView.vue'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', name: 'speech', component: SpeechView },
    { path: '/voices', name: 'voices', component: () => import('./views/VoicesView.vue') },
    { path: '/history', name: 'history', component: () => import('./views/HistoryView.vue') },
    { path: '/engine', name: 'engine', component: () => import('./views/EngineView.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

createApp(App).use(router).mount('#app')
