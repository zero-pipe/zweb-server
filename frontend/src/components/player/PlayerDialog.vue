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
      <div class="zpd-stage" :class="{ 'is-live': firstFrame }">
        <!-- 浅色加载态：只保留动画，出画前不露深色/黑帧 -->
        <transition name="zpd-fade">
          <div v-if="loading" class="zpd-loading">
            <div class="zpd-ring">
              <i class="el-icon-video-camera" />
            </div>
            <div class="zpd-bars"><span /><span /><span /></div>
          </div>
        </transition>
        <div v-if="!loading && error" class="zpd-error-card">
          <div class="zpd-error-icon"><i class="el-icon-warning-outline" /></div>
          <div class="zpd-error-title">暂时无法播放</div>
          <div class="zpd-error-msg">{{ error }}</div>
          <el-button size="small" type="primary" icon="el-icon-refresh-right" @click="start">重新连接</el-button>
        </div>
        <Jessibuca
          ref="player"
          :video-url="streamUrl"
          :show-button="true"
          @playStatusChange="onPlayStatus"
          @playTimeChange="onFrame"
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

// 实时预览取流协议：优先 WS-FLV（wasm 解码，绕开 MSE 缓冲病，换地址不再僵尸），
// HTTP-FLV 作兜底。可用地址栏 ?liveproto=flv 临时 A/B 对比（默认 ws）。
// 点播/回放（云端录像，ZCS）仍走 HTTP-FLV，不在此处。
const LIVE_PROTOCOL = 'ws'
function pickLiveUrl(urls) {
  if (!urls) return ''
  let forced = ''
  try { forced = new URLSearchParams(window.location.search).get('liveproto') || '' } catch (e) { /* ignore */ }
  const proto = (forced === 'flv' || forced === 'ws') ? forced : LIVE_PROTOCOL
  if (proto === 'flv') return urls.flv || urls.ws || ''
  return urls.ws || urls.flv || ''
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
      awaitingFirstFrame: false,
      // 首帧是否真的已渲染：出画前保持浅色加载态，避免"加载态→黑帧→画面"的闪烁。
      firstFrame: false,
      startTimer: null,
      firstFrameTimer: null,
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
        // 关闭时立刻回收直播会话并复位状态。不再依赖 el-dialog 的 @closed：
        // 关→开 频繁切换时关闭动画会被打断，@closed 不会触发，会导致旧的 live/stop
        // 漏发、旧 streamUrl/firstFrame 残留到下一次打开（起流失败/转圈的主因之一）。
        this.teardown()
      }
    },
    // 播放器作为全局模块后，允许在弹窗已打开时切换通道（如从地图换设备）。
    // 先释放旧直播会话，再起新流；首次打开由 visible watcher 负责，避免双起流。
    channel: {
      handler(next, prev) {
        if (!this.visible || this.isVod) return
        const active = this.loading || this.playing || !!this.streamUrl
        if (!active) return
        const nid = next && next.id
        if (!nid || !prev) return
        // visible watcher（同一 tick 先执行）已经为当前通道起过流：非“弹窗内切换”，不重复起流。
        if (nid === this._startedChannelId) return
        if (prev.id) stopLive(prev.id, { role: prev.role || '' }).catch(() => {})
        this.start()
      },
      deep: true
    },
    directUrl(val) {
      // 点播模式切换片段：清空再赋值，确保即使新旧地址相同也触发 Jessibuca 重播。
      if (this.visible && this.isVod && val) {
        this.error = ''
        this.playing = false
        this.loading = true
        this.awaitingFirstFrame = true
        this.firstFrame = false
        this.clearFirstFrameTimer()
        this.armStartTimeout()
        this.streamUrl = ''
        this.$nextTick(() => { this.streamUrl = val })
      }
    }
  },
  created() {
    // 非响应式的生命周期跟踪：当前已起流的通道 id、是否持有活动 live 会话。
    this._startedChannelId = null
    this._liveActive = false
  },
  beforeDestroy() {
    this.stopClock()
    this.stopHeartbeat()
    this.clearStartTimeout()
    this.clearFirstFrameTimer()
    this.teardown()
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
          const url = pickLiveUrl(res && res.urls)
          if (url && url !== this.streamUrl) {
            this.streamUrl = url
            this.loading = true
            this.awaitingFirstFrame = true
            this.firstFrame = false
            this.clearFirstFrameTimer()
            this.armStartTimeout()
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
        this.awaitingFirstFrame = true
        this.firstFrame = false
        this.clearFirstFrameTimer()
        this.armStartTimeout()
        this.streamUrl = ''
        this.$nextTick(() => { this.streamUrl = this.directUrl })
        return
      }
      if (!this.channel || !this.channel.id) return
      this._startedChannelId = this.channel.id
      this._liveActive = true
      this.error = ''
      this.streamUrl = ''
      this.loading = true
      this.playing = false
      this.awaitingFirstFrame = true
      this.firstFrame = false
      this.clearFirstFrameTimer()
      this.armStartTimeout()
      startLive(this.channel.id, { role: this.channel.role || '' })
        .then((res) => {
          const url = pickLiveUrl(res && res.urls)
          if (!url) throw new Error('上游未返回播放地址')
          this.streamUrl = url
          // 保持加载态直到首帧出画（onPlayStatus），避免"地址已拿到但还没画面"的空白期。
          this.startHeartbeat()
        })
        .catch((e) => {
          this._liveActive = false
          this.clearStartTimeout()
          this.awaitingFirstFrame = false
          this.loading = false
          this.error = (e && e.message) || '拉流失败'
        })
    },
    // 起流看护：长时间未出画则给出可重试的提示，而不是无限转圈。
    armStartTimeout() {
      this.clearStartTimeout()
      this.startTimer = setTimeout(() => {
        this.startTimer = null
        if (!this.visible || !this.awaitingFirstFrame) return
        this.awaitingFirstFrame = false
        this.firstFrame = false
        this.clearFirstFrameTimer()
        this.loading = false
        this.error = '设备暂未响应当前无画面，请重试'
      }, 25000)
    },
    clearStartTimeout() {
      if (this.startTimer) {
        clearTimeout(this.startTimer)
        this.startTimer = null
      }
    },
    clearFirstFrameTimer() {
      if (this.firstFrameTimer) {
        clearTimeout(this.firstFrameTimer)
        this.firstFrameTimer = null
      }
    },
    // 首帧已渲染：淡出加载态并切深色舞台。此时画面已在，不会闪黑。
    revealFrame() {
      this.clearFirstFrameTimer()
      this.firstFrame = true
      this.loading = false
    },
    onFrame() {
      if (!this.firstFrame && this.playing) this.revealFrame()
    },
    onPlayStatus(playing) {
      this.playing = playing
      if (playing) {
        this.awaitingFirstFrame = false
        this.clearStartTimeout()
        this.error = ''
        if (this.firstFrame) {
          this.loading = false
        } else {
          // 正常由首帧 timeUpdate 收尾；兜底 1.2s，避免个别流不出时间戳时一直转圈。
          this.clearFirstFrameTimer()
          this.firstFrameTimer = setTimeout(() => {
            if (this.playing && !this.firstFrame) this.revealFrame()
          }, 1200)
        }
      } else if (!this.awaitingFirstFrame) {
        // 用户主动暂停/停止：退出加载态；重建引擎过程中的 pause 不算（仍在等首帧）。
        this.loading = false
      }
    },
    // 关闭/销毁时统一回收：发 live/stop 释放观看者引用（幂等，仅当持有时），复位状态。
    teardown() {
      this.clearStartTimeout()
      this.clearFirstFrameTimer()
      this.awaitingFirstFrame = false
      this.firstFrame = false
      this.stopHeartbeat()
      if (!this.isVod && this._liveActive && this.channel && this.channel.id) {
        stopLive(this.channel.id, { role: this.channel.role || '' }).catch(() => {})
      }
      this._liveActive = false
      this._startedChannelId = null
      this.streamUrl = ''
      this.playing = false
      this.loading = false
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
    background: $playerStageIdleBg;
    border: 1px solid $playerStageIdleBorder;
    box-shadow: $playerStageShadow;
    line-height: 0;
    transition: background 0.3s ease, border-color 0.3s ease;
    &.is-live {
      background: $playerStageLiveBg;
      border-color: transparent;
    }
  }
  .zpd-stage .jessibuca-container { border-radius: 12px; }

  // 首帧出现前隐藏视频层：加载动画下方不露黑帧，出画时再淡入。
  .zpd-stage video,
  .zpd-stage canvas {
    opacity: 1;
    transition: opacity 0.18s ease;
  }
  .zpd-stage:not(.is-live) video,
  .zpd-stage:not(.is-live) canvas {
    opacity: 0;
  }

  // 浅色加载态：只有品牌色旋转环 + 呼吸条，不出现任何文字
  .zpd-loading {
    position: absolute; inset: 0; z-index: 2;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 14px;
    background: transparent;
    line-height: 1.5;
    .zpd-ring {
      position: relative;
      width: 58px; height: 58px;
      display: flex; align-items: center; justify-content: center;
      border-radius: 50%;
      color: $playerRing;
      font-size: 24px;
      background: $surface;
      box-shadow: 0 10px 28px $playerRingSoft, inset 0 0 0 1px rgba(26, 115, 232, 0.08);
      &::before {
        content: '';
        position: absolute; inset: -5px;
        border-radius: 50%;
        background: conic-gradient($playerRing 0deg, rgba(26, 115, 232, 0.06) 120deg, rgba(26, 115, 232, 0) 240deg);
        mask: radial-gradient(farthest-side, transparent calc(100% - 3px), #000 calc(100% - 2px));
        -webkit-mask: radial-gradient(farthest-side, transparent calc(100% - 3px), #000 calc(100% - 2px));
        animation: zpd-spin 1.1s linear infinite;
      }
    }
    .zpd-bars {
      display: flex; gap: 5px;
      span {
        width: 22px; height: 4px; border-radius: 2px;
        background: $playerRing; opacity: 0.25;
        animation: zpd-bar 1.2s ease-in-out infinite;
        &:nth-child(2) { animation-delay: 0.15s; }
        &:nth-child(3) { animation-delay: 0.3s; }
      }
    }
  }

  // 浅色错误卡片：保留重试入口
  .zpd-error-card {
    position: absolute; inset: 0; z-index: 2;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 8px;
    background: $playerStageIdleBg;
    line-height: 1.5;
    .zpd-error-icon {
      width: 52px; height: 52px; border-radius: 50%;
      display: flex; align-items: center; justify-content: center;
      font-size: 24px; color: $playerErrorText;
      background: $playerErrorSoft;
    }
    .zpd-error-title { font-size: 15px; font-weight: 600; color: $playerLoadingText; }
    .zpd-error-msg {
      max-width: 70%; text-align: center;
      font-size: 12px; color: $playerErrorHint;
    }
    .el-button { margin-top: 6px; }
  }
}

// 加载态淡出，避免与首帧画面之间出现硬切
.zpd-fade-enter-active,
.zpd-fade-leave-active {
  transition: opacity 0.22s ease;
}
.zpd-fade-enter,
.zpd-fade-leave-to {
  opacity: 0;
}

@keyframes zpd-spin {
  to { transform: rotate(360deg); }
}
@keyframes zpd-bar {
  0%, 100% { opacity: 0.25; transform: scaleX(0.7); }
  50% { opacity: 0.9; transform: scaleX(1); }
}

@keyframes zpd-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.45; }
}
</style>
