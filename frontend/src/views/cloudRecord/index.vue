<template>
  <div class="app-container">
    <div class="app-card">
      <div class="head">
        <span class="title">云端录像</span>
      </div>

      <div class="filters">
        <el-select v-model="deviceId" size="small" filterable placeholder="选择设备"
                   style="width: 220px" @change="onDeviceChange">
          <el-option v-for="d in devices" :key="d.id"
                     :label="d.name || d.internalCode || ('设备#' + d.id)" :value="d.id" />
        </el-select>
        <el-select v-model="channelId" size="small" placeholder="选择通道"
                   style="width: 200px" :disabled="!channelOptions.length" @change="loadSegs">
          <el-option v-for="c in channelOptions" :key="c.id" :label="c.name" :value="c.id" />
        </el-select>
        <el-date-picker v-model="date" type="date" size="small" value-format="yyyy-MM-dd"
                        placeholder="选择日期" style="width: 160px" @change="loadSegs" />
        <el-button-group>
          <el-button size="small" :type="quick === 'today' ? 'primary' : ''" @click="setQuick('today')">今天</el-button>
          <el-button size="small" :type="quick === 'yesterday' ? 'primary' : ''" @click="setQuick('yesterday')">昨天</el-button>
          <el-button size="small" :type="quick === 'before' ? 'primary' : ''" @click="setQuick('before')">前天</el-button>
        </el-button-group>
      </div>

      <div v-loading="loading" class="timeline-wrap">
        <div class="tl-ruler">
          <span v-for="h in hourTicks" :key="h" class="tl-tick" :style="{ left: (h / 24 * 100) + '%' }">{{ h }}:00</span>
        </div>
        <div class="tl-track">
          <el-tooltip v-for="seg in segs" :key="seg.id" placement="top"
                      :content="segTip(seg)">
            <div class="tl-block" :style="blockStyle(seg)" @click="play(seg)" />
          </el-tooltip>
        </div>
      </div>

      <el-table v-if="segs.length" :data="segs" size="small" border style="margin-top: 16px">
        <el-table-column type="index" label="#" width="50" align="center" />
        <el-table-column label="时间范围" min-width="220">
          <template v-slot:default="{ row }">{{ fmtClock(row.startMs) }} – {{ fmtClock(row.endMs) }}</template>
        </el-table-column>
        <el-table-column label="时长" width="110" align="center">
          <template v-slot:default="{ row }">{{ fmtDur(row.durationMs || (row.endMs - row.startMs)) }}</template>
        </el-table-column>
        <el-table-column label="大小" width="110" align="center">
          <template v-slot:default="{ row }">{{ fmtSize(row.sizeBytes) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="130" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="play(row)">播放</el-button>
            <el-button type="text" size="small" class="btn-danger" @click="del(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script>
import { listDevices, listDeviceChannels } from '@/api/device'
import { listCloudRecords, deleteCloudRecord, playCloudRecord } from '@/api/record'

const DAY_MS = 24 * 3600 * 1000

function pad(n) { return String(n).padStart(2, '0') }
function todayStr(offset = 0) {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export default {
  name: 'CloudRecord',
  data() {
    return {
      devices: [],
      channelOptions: [],
      deviceId: null,
      channelId: null,
      date: todayStr(0),
      quick: 'today',
      segs: [],
      playBase: '',
      channelKey: '',
      loading: false,
      queryed: false,
      hourTicks: [0, 6, 12, 18, 24]
    }
  },
  computed: {
    dayStartMs() {
      const [y, m, d] = this.date.split('-').map(Number)
      return new Date(y, m - 1, d, 0, 0, 0, 0).getTime()
    }
  },
  mounted() {
    this.loadDevices()
  },
  methods: {
    loadDevices() {
      listDevices({ page: 1, count: 1000 })
        .then((data) => {
          this.devices = ((data && data.list) || []).map((s) => s.device || {}).filter((d) => d.id)
          const qId = this.$route.query.deviceId ? Number(this.$route.query.deviceId) : null
          if (qId && this.devices.some((d) => d.id === qId)) {
            this.deviceId = qId
            this.onDeviceChange()
          }
        })
        .catch(() => {})
    },
    onDeviceChange() {
      this.channelOptions = []
      this.channelId = null
      this.segs = []
      this.queryed = false
      if (!this.deviceId) return
      listDeviceChannels(this.deviceId, { page: 1, count: 1000 })
        .then((data) => {
          const rows = (data && data.list) || []
          this.channelOptions = rows
            .map((d) => d.channel || {})
            .filter((c) => c.id && c.kind === 'video_sensor')
          if (this.channelOptions.length) {
            this.channelId = this.channelOptions[0].id
            this.loadSegs()
          }
        })
        .catch(() => {})
    },
    setQuick(k) {
      this.quick = k
      this.date = todayStr(k === 'today' ? 0 : k === 'yesterday' ? -1 : -2)
      this.loadSegs()
    },
    loadSegs() {
      if (!this.channelId || !this.date) return
      this.loading = true
      this.queryed = false
      listCloudRecords(this.channelId, this.dayStartMs, this.dayStartMs + DAY_MS)
        .then((d) => {
          this.segs = (d && d.segments) || []
          this.playBase = (d && d.playBase) || ''
          this.channelKey = (d && d.channelKey) || ''
          this.queryed = true
        })
        .catch(() => { this.segs = []; this.queryed = true })
        .finally(() => { this.loading = false })
    },
    blockStyle(seg) {
      const start = Math.max(seg.startMs - this.dayStartMs, 0)
      const end = Math.min(seg.endMs - this.dayStartMs, DAY_MS)
      const left = Math.max(0, (start / DAY_MS) * 100)
      const width = Math.max(0.2, ((end - start) / DAY_MS) * 100)
      return { left: left + '%', width: width + '%' }
    },
    play(seg) {
      const title = `${this.channelName()} 回放 ${this.fmtClock(seg.startMs)}`
      // 新 ZCS：直连 FLV 会 404，须先由后端开回放源再拿可播地址。
      playCloudRecord(seg.id, seg.startMs)
        .then((d) => {
          if (!d || !d.url) { this.$message.warning('回放地址无效'); return }
          this.$player.openUrl(d.url, title)
        })
        .catch((e) => { this.$message.error((e && e.message) || '回放失败') })
    },
    del(row) {
      this.$confirm('删除后不可恢复，确定删除该录像片段吗？', '删除确认', {
        type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消'
      }).then(() => {
        return deleteCloudRecord(row.id)
          .then(() => { this.$message.success('已删除'); this.loadSegs() })
          .catch((e) => { this.$message.error((e && e.message) || '删除失败') })
      }).catch(() => {})
    },
    channelName() {
      const c = this.channelOptions.find((x) => x.id === this.channelId)
      return (c && c.name) || '通道'
    },
    segTip(seg) {
      return `${this.fmtClock(seg.startMs)} – ${this.fmtClock(seg.endMs)}（${this.fmtDur(seg.durationMs || (seg.endMs - seg.startMs))}）`
    },
    fmtClock(ms) {
      const d = new Date(Number(ms))
      return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
    },
    fmtDur(ms) {
      const s = Math.round((ms || 0) / 1000)
      const h = Math.floor(s / 3600)
      const m = Math.floor((s % 3600) / 60)
      const sec = s % 60
      return h > 0 ? `${h}时${pad(m)}分` : `${m}分${pad(sec)}秒`
    },
    fmtSize(b) {
      if (!b) return '—'
      const mb = b / (1024 * 1024)
      return mb >= 1024 ? (mb / 1024).toFixed(2) + ' GB' : mb.toFixed(1) + ' MB'
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.head {
  display: flex; align-items: center; justify-content: space-between; margin-bottom: $space3;
  .title { font-size: 15px; font-weight: 600; color: $textMain; }
}
.filters { display: flex; align-items: center; gap: $space2; margin-bottom: $space4; flex-wrap: wrap; }
.timeline-wrap { padding: $space2 0; }
.tl-ruler { position: relative; height: 18px; }
.tl-tick {
  position: absolute; top: 0; transform: translateX(-50%);
  font-size: 11px; color: $textHint; font-variant-numeric: tabular-nums;
}
.tl-track {
  position: relative; height: 40px; border-radius: $radiusSm;
  background: $pageBg; border: 1px solid $borderColor; overflow: hidden;
}
.tl-block {
  position: absolute; top: 6px; bottom: 6px; border-radius: 3px;
  background: $brandBlue; opacity: 0.85; cursor: pointer; transition: opacity 0.15s;
  &:hover { opacity: 1; }
}
.btn-danger { color: $danger; }
.btn-danger:hover, .btn-danger:focus { color: $danger; opacity: 0.8; }
</style>
