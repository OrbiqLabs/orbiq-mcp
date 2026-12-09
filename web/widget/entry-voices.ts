import { createApp } from 'vue'
import '../src/styles/tokens.css'
import './ui.css'
import { connect } from './bridge'
import Voices from './Voices.vue'

void connect()
createApp(Voices).mount('#app')
