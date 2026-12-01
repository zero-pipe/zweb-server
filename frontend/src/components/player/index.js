// web 播放器独立模块入口：任意页面通过 this.$player.open(...) 调起统一播放弹窗。
//
// 设计：
//   - 状态用 Vue.observable 全局单例，PlayerHost 在布局层挂载一次；
//   - 页面不再各自 import PlayerDialog / 维护 visible、channel，入口收敛为 2 个方法；
//   - 直播：open({ id, name, role })；点播/回放：openUrl(url, title)。
import Vue from 'vue'

const state = Vue.observable({
  visible: false,
  channel: {},
  directUrl: ''
})

export const playerState = state

const player = {
  /** 打开实时预览（channel: { id, name, role? }）。 */
  open(channel = {}) {
    state.channel = { ...channel }
    state.directUrl = ''
    state.visible = true
  },
  /** 打开点播/回放直连地址（如云端录像 HTTP-FLV 片段）。 */
  openUrl(url, name = '') {
    state.channel = { name }
    state.directUrl = url || ''
    state.visible = true
  },
  /** 关闭播放器（已打开的直播流由弹窗关闭逻辑释放）。 */
  close() {
    state.visible = false
  }
}

export default {
  install(V) {
    V.prototype.$player = player
  }
}
