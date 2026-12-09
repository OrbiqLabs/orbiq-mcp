import { createApp } from 'vue'
import '../src/styles/tokens.css'
import './ui.css'
import { connect } from './bridge'
import Composer from './Composer.vue'

void connect()
createApp(Composer).mount('#app')
