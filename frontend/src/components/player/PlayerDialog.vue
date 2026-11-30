<template>
  <el-dialog
    :visible="visible"
    :width="width"
    top="6vh"
    custom-class="zws-player-dialog"
    :close-on-click-modal="false"
    :destroy-on-close="true"
    @update:visible="$emit('update:visible', $event)"
    @closed="onClosed"
  >
    <div slot="title" class="zpd-header">
      <span class="zpd-live" :class="{ 'is-idle': !playing }">
        <i class="zpd-dot" />
        <span class="zpd-live-label">{{ playing ? 'LIVE' : 'IDLE' }}</span>
      </span>
      <span class="zpd-name">{{ channel.name || '实时预览' }}</span>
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
import { startLive, stopLive } from '@/api/channel'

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
    channel: { type: Object, default: () => ({}) },
    width: { type: String, default: '1000px' }
  },
  data() {
    return {
      loading: false,
      error: '',
      streamUrl: '',
      playing: false,
      clock: localClock(),
      clockTimer: null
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
    }
  },
  beforeDestroy() {
    this.stopClock()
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
    start() {
      if (!this.channel || !this.channel.id) return
      this.error = ''
      this.streamUrl = ''
      this.loading = true
      this.playing = false
      startLive(this.channel.id)
        .then((res) => {
          const url = res && res.urls && res.urls.flv
          if (!url) throw new Error('上游未返回播放地址')
          this.streamUrl = url
          this.loading = false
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
      if (this.channel && this.channel.id) {
        stopLive(this.channel.id).catch(() => {})
      }
      this.streamUrl = ''
      this.playing = false
    }
  }
}
</script>

<!-- 非 scoped：el-dialog 挂到 body，需全局命名空间覆盖弹窗外壳 -->
<style lang="scss">
.zws-player-dialog {
  background: #eef1f5 !important;
  border-radius: 16px !important;
  overflow: hidden;
  border: 1px solid #d3d9e3;
  box-shadow: 0 24px 64px rgba(15, 23, 42, 0.28) !important;
  margin-bottom: 0 !important;

  .el-dialog__header {
    padding: 14px 20px;
    background: linear-gradient(180deg, #ffffff 0%, #f2f5f9 100%);
    border-bottom: 1px solid #d3d9e3;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.6);
  }
  .el-dialog__headerbtn {
    top: 14px;
    right: 14px;
    width: 30px;
    height: 30px;
    border-radius: 8px;
    transition: background 0.15s;
    .el-dialog__close { color: #5f6b7a; font-size: 18px; }
    &:hover { background: rgba(95, 107, 122, 0.12); }
  }
  .el-dialog__body {
    padding: 0 !important;
    background: #eef1f5;
  }

  .zpd-header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding-right: 40px;
    color: #1b2430;
  }
  .zpd-live {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    padding: 0 10px;
    border-radius: 999px;
    background: rgba(234, 67, 53, 0.1);
    flex: none;
    .zpd-dot {
      width: 7px; height: 7px; border-radius: 50%;
      background: #ea4335;
      box-shadow: 0 0 0 3px rgba(234, 67, 53, 0.18);
      animation: zpd-pulse 1.6s ease-in-out infinite;
    }
    .zpd-live-label {
      font-size: 11px; color: #ea4335; font-weight: 800;
      letter-spacing: 0.08em; line-height: 1;
    }
    &.is-idle {
      background: rgba(95, 107, 122, 0.12);
      .zpd-dot { background: #8a94a3; box-shadow: none; animation: none; }
      .zpd-live-label { color: #8a94a3; }
    }
  }
  .zpd-name {
    font-size: 16px; font-weight: 700; color: #1b2430;
    max-width: 520px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .zpd-clock {
    margin-left: auto; flex: none;
    font-size: 13px; font-weight: 600; color: #5f6b7a;
    font-variant-numeric: tabular-nums; letter-spacing: 0.02em;
  }

  .zpd-body { padding: 14px; }

  .zpd-stage {
    position: relative;
    width: 100%;
    aspect-ratio: 16 / 9;
    border-radius: 12px;
    overflow: hidden;
    background: #3a4556;
    box-shadow: 0 2px 12px rgba(15, 23, 42, 0.12);
    line-height: 0;
  }
  .zpd-stage .jessibuca-container { border-radius: 12px; }

  .zpd-mask {
    position: absolute; inset: 0; z-index: 2;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 12px; color: #dfe4ea; font-size: 14px;
    background: rgba(20, 24, 31, 0.55);
    line-height: 1.5;
    .zpd-spin { font-size: 26px; }
    &.zpd-error { color: #ffc3ba; }
    .zpd-msg { max-width: 520px; text-align: center; }
  }
}

@keyframes zpd-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.45; }
}
</style>
