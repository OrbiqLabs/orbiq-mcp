import { createApp } from 'vue'
import '../src/styles/tokens.css'
import './ui.css'
import { connect } from './bridge'
import Player from './Player.vue'

void connect()
createApp(Player).mount('#app')
