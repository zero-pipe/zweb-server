import Vue from 'vue'
import ElementUI from 'element-ui'
import 'element-ui/lib/theme-chalk/index.css'
import '@/styles/index.scss'

import App from './App.vue'
import router from './router'
import store from './store'
import playerPlugin from '@/components/player'

Vue.use(ElementUI)
// 全局 web 播放器模块：任意页面 this.$player.open(...) / openUrl(...)
Vue.use(playerPlugin)
Vue.config.productionTip = false

new Vue({
  router,
  store,
  render: (h) => h(App)
}).$mount('#app')
