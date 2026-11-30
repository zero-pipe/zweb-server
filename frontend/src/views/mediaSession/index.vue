<template>
  <div class="app-container">
    <div class="app-card">
      <div class="head">
        <span class="title">媒体会话</span>
        <div>
          <el-button icon="el-icon-refresh-right" size="small" :loading="loading" @click="load">刷新</el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="当前没有活动会话">
        <el-table-column label="设备 / 通道" min-width="220">
          <template v-slot:default="{ row }">
            <div class="dc">
              <span class="dev">{{ row.deviceName || '—' }}</span>
              <span class="ch">{{ row.channelName || '—' }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="流标识" min-width="220" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.app }}/{{ row.stream }}</template>
        </el-table-column>
        <el-table-column label="媒体节点" min-width="170" show-overflow-tooltip>
          <template v-slot:default="{ row }">
            {{ row.mediaServerName || '—' }}<span class="hint">（{{ row.nodeIp }}:{{ row.httpPort }}）</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template v-slot:default="{ row }">
            <el-tag size="small" type="success" effect="plain">{{ row.state === 'live' ? '直播中' : row.state }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="开始时间" width="170">
          <template v-slot:default="{ row }">{{ fmtTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="播放地址 (HTTP-FLV)" min-width="260" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ (row.urls && row.urls.flv) || '—' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="play(row)">播放</el-button>
            <el-button type="text" size="small" @click="copy(row)">复制地址</el-button>
            <el-button type="text" size="small" class="danger" @click="stop(row)">停止</el-button>
          </template>
        </el-table-column>
      </el-table>

      <PlayerDialog :visible.sync="playerVisible" :channel="playerChannel" />
    </div>
  </div>
</template>

<script>
import { listMediaSessions } from '@/api/media'
import { stopLive } from '@/api/channel'
import PlayerDialog from '@/components/player/PlayerDialog.vue'

export default {
  name: 'MediaSession',
  components: { PlayerDialog },
  data() {
    return {
      loading: false,
      list: [],
      playerVisible: false,
      playerChannel: {}
    }
  },
  mounted() {
    this.load()
  },
  methods: {
    fmtTime(ms) {
      if (!ms) return '—'
      const d = new Date(Number(ms))
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    load() {
      this.loading = true
      listMediaSessions()
        .then((d) => { this.list = (d && d.list) || [] })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    play(row) {
      this.playerChannel = { id: row.channelId, name: row.channelName || '' }
      this.playerVisible = true
    },
    copy(row) {
      const url = row.urls && row.urls.flv
      if (!url) return
      if (navigator.clipboard) {
        navigator.clipboard.writeText(url).then(() => this.$message.success('已复制')).catch(() => {})
      } else {
        this.$message.info(url)
      }
    },
    stop(row) {
      stopLive(row.channelId)
        .then(() => { this.$message.success('已停止'); this.load() })
        .catch(() => {})
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: $space3;
  .title { font-size: 15px; font-weight: 600; color: $textMain; }
}
.dc { display: flex; flex-direction: column; gap: 2px; }
.dc .dev { color: $textMain; }
.dc .ch { color: $textSub; font-size: 12px; }
.hint { color: $textHint; font-size: 12px; }
.danger { color: $brandRed; }
</style>
