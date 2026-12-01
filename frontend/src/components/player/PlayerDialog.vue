<template>
  <el-dialog
    :visible="visible"
    :width="width"
    top="6vh"
    custom-class="zws-player-dialog"
    append-to-body
    :close-on-click-modal="false"
    :destroy-on-close="true"
    @update:visible="$emit('update:visible', $event)"
    @closed="onClosed"
  >
    <div slot="title" class="zpd-header">
      <span class="zpd-live" :class="{ 'is-idle': !playing }">
        <i class="zpd-dot" />
        <span class="zpd-live-label">{{ liveLabel }}</span>
      </span>
      <span class="zpd-name">{{ channel.name || (isVod ? '录像回放' : '实时预览') }}</span>
      <span class="zpd-clock">{{ clock }}</span>
    </div>

    <div class="zpd-body">
      <div class="zpd-stage">
        <div v-if="loading" class="zpd-mask">
          <i class="el-icon-loading zpd-spin" />
          <div>正在邀请设备推流…</div>
        </div>
        <div v-else-if="error" class="zpd-mask zpd-error">
          <i class="el-icon-warning-outline" />
          <div class="zpd-msg">{{ error }}</div>
          <el-button size="small" type="primary" @click="start">重试</el-button>
        </div>
        <Jessibuca
          ref="player"
          :video-url="streamUrl"
          :show-button="true"
          @playStatusChange="onPlayStatus"
        />
      </div>
    </div>
  </el-dialog>
</template>

<script>
import Jessibuca from './Jessibuca.vue'
import { startLive, stopLive, heartbeatLive } from '@/api/channel'

function pad(n) { return String(n).padStart(2, '0') }
function localClock() {
  const d = new Date()
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export default {
  name: 'PlayerDialog',
  components: { Jessibuca },
  props: {
    visible: { type: Boolean, default: false },
    // channel: { id, name, role? }；role 为 ONVIF 码流（main/sub/third），缺省主码流
    channel: { type: Object, default: () => ({}) },
    // directUrl 非空时进入点播模式：直接播放该 FLV 地址，不做 live start/stop。
    directUrl: { type: String, default: '' },
    width: { type: String, default: '1000px' }
  },
  data() {
    return {
      loading: false,
      error: '',
      streamUrl: '',
      playing: false,
      clock: localClock(),
      clockTimer: null,
      hbTimer: null
    }
  },
  computed: {
    isVod() { return !!this.directUrl },
    liveLabel() {
      if (this.isVod) return this.playing ? 'VOD' : 'IDLE'
      return this.playing ? 'LIVE' : 'IDLE'
    }
  },
  watch: {
    visible(v) {
      if (v) {
        this.startClock()
        this.start()
      } else {
        this.stopClock()
      }
    },
    directUrl(val) {
      // 点播模式切换片段：直接换 url，Jessibuca watch 会自动重播。
      if (this.visible && this.isVod && val) {
        this.error = ''
        this.playing = false
        this.streamUrl = val
      }
    }
  },
  beforeDestroy() {
    this.stopClock()
    this.stopHeartbeat()
  },
  methods: {
    startClock() {
      this.stopClock()
      this.clock = localClock()
      this.clockTimer = setInterval(() => { this.clock = localClock() }, 1000)
    },
    stopClock() {
      if (this.clockTimer) {
        clearInterval(this.clockTimer)
        this.clockTimer = null
      }
    },
    // 观看者心跳：20s 一次续租；返回的最新地址变化（媒体节点切换）则自动切播；
    // 会话丢失（如服务重启）时重新 start 重建。
    startHeartbeat() {
      this.stopHeartbeat()
      this.hbTimer = setInterval(() => this.heartbeat(), 20000)
    },
    stopHeartbeat() {
      if (this.hbTimer) {
        clearInterval(this.hbTimer)
        this.hbTimer = null
      }
    },
    heartbeat() {
      if (this.isVod || !this.visible || !this.channel || !this.channel.id) return
      heartbeatLive(this.channel.id, { role: this.channel.role || '' })
        .then((res) => {
          const url = res && res.urls && res.urls.flv
          if (url && url !== this.streamUrl) {
            this.streamUrl = url
            this.loading = true
          }
        })
        .catch(() => {
          // 会话已不在（服务重启/被回收）：重新取流。
          if (this.visible && !this.isVod) this.start()
        })
    },
    start() {
      // 点播模式：直接播放给定地址。
      if (this.isVod) {
        this.error = ''
        this.playing = false
        this.loading = true
        this.streamUrl = ''
        this.$nextTick(() => { this.streamUrl = this.directUrl })
        return
      }
      if (!this.channel || !this.channel.id) return
      this.error = ''
      this.streamUrl = ''
      this.loading = true
      this.playing = false
      startLive(this.channel.id, { role: this.channel.role || '' })
        .then((res) => {
          const url = res && res.urls && res.urls.flv
          if (!url) throw new Error('上游未返回播放地址')
          this.streamUrl = url
          this.loading = false
          this.startHeartbeat()
        })
        .catch((e) => {
          this.loading = false
          this.error = (e && e.message) || '拉流失败'
        })
    },
    onPlayStatus(playing) {
      this.playing = playing
      if (playing) this.loading = false
    },
    onClosed() {
      this.stopHeartbeat()
      if (!this.isVod && this.channel && this.channel.id) {
        stopLive(this.channel.id, { role: this.channel.role || '' }).catch(() => {})
      }
      this.streamUrl = ''
      this.playing = false
    }
  }
}
</script>

<!-- 非 scoped：el-dialog 挂到 body，需全局命名空间覆盖弹窗外壳 -->
<style lang="scss">
@import '@/styles/variables.scss';

.zws-player-dialog {
  background: $playerDialogBg !important;
  border-radius: 16px !important;
  overflow: hidden;
  border: 1px solid $playerDialogBorder;
  box-shadow: $playerShadow !important;
  margin-bottom: 0 !important;

  .el-dialog__header {
    padding: 14px 20px;
    background: linear-gradient(180deg, $playerHeaderFrom 0%, $playerHeaderTo 100%);
    border-bottom: 1px solid $playerDialogBorder;
    box-shadow: $playerInset;
  }
  .el-dialog__headerbtn {
    top: 14px;
    right: 14px;
    width: 30px;
    height: 30px;
    border-radius: 8px;
    transition: background 0.15s;
    .el-dialog__close { color: $playerDialogMuted; font-size: 18px; }
    &:hover { background: $playerBtnHover; }
  }
  .el-dialog__body {
    padding: 0 !important;
    background: $playerDialogBg;
  }

  .zpd-header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding-right: 40px;
    color: $playerDialogText;
  }
  .zpd-live {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    padding: 0 10px;
    border-radius: 999px;
    background: $playerLiveSoft;
    flex: none;
    .zpd-dot {
      width: 7px; height: 7px; border-radius: 50%;
      background: $playerLive;
      box-shadow: 0 0 0 3px $playerLiveRing;
      animation: zpd-pulse 1.6s ease-in-out infinite;
    }
    .zpd-live-label {
      font-size: 11px; color: $playerLive; font-weight: 800;
      letter-spacing: 0.08em; line-height: 1;
    }
    &.is-idle {
      background: $playerIdleSoft;
      .zpd-dot { background: $playerIdle; box-shadow: none; animation: none; }
      .zpd-live-label { color: $playerIdle; }
    }
  }
  .zpd-name {
    font-size: 16px; font-weight: 700; color: $playerDialogText;
    max-width: 520px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .zpd-clock {
    margin-left: auto; flex: none;
    font-size: 13px; font-weight: 600; color: $playerDialogMuted;
    font-variant-numeric: tabular-nums; letter-spacing: 0.02em;
  }

  .zpd-body { padding: 14px; }

  .zpd-stage {
    position: relative;
    width: 100%;
    aspect-ratio: 16 / 9;
    border-radius: 12px;
    overflow: hidden;
    background: $playerStageBg;
    box-shadow: $playerStageShadow;
    line-height: 0;
  }
  .zpd-stage .jessibuca-container { border-radius: 12px; }

  .zpd-mask {
    position: absolute; inset: 0; z-index: 2;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 12px; color: $playerMaskText; font-size: 14px;
    background: $playerMaskBg;
    line-height: 1.5;
    .zpd-spin { font-size: 26px; }
    &.zpd-error { color: $playerErrorText; }
    .zpd-msg { max-width: 520px; text-align: center; }
  }
}

@keyframes zpd-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.45; }
}
</style>
