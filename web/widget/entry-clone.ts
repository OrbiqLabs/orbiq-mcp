import { createApp } from 'vue'
import '../src/styles/tokens.css'
import './ui.css'
import { connect } from './bridge'
import Clone from './Clone.vue'

void connect()
createApp(Clone).mount('#app')
