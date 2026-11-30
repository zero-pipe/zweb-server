<template>
  <div class="app-container">
    <div class="app-card">
      <el-form :inline="true" size="small" class="toolbar">
        <el-form-item label="事件类型">
          <el-select v-model="filter.eventType" clearable placeholder="全部" style="width: 150px" @change="reload">
            <el-option v-for="t in types" :key="t.code" :label="t.name" :value="t.code" />
          </el-select>
        </el-form-item>
        <el-form-item label="级别">
          <el-select v-model="filter.severity" clearable placeholder="全部" style="width: 120px" @change="reload">
            <el-option v-for="s in severities" :key="s.value" :label="s.label" :value="s.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="filter.status" clearable placeholder="全部" style="width: 120px" @change="reload">
            <el-option label="新事件" value="new" />
            <el-option label="已处理" value="handled" />
            <el-option label="已忽略" value="ignored" />
          </el-select>
        </el-form-item>
        <el-form-item label="时间">
          <el-date-picker
            v-model="range"
            type="datetimerange"
            value-format="timestamp"
            range-separator="至"
            start-placeholder="开始"
            end-placeholder="结束"
            style="width: 340px"
            @change="reload"
          />
        </el-form-item>
        <el-form-item label="排序">
          <el-radio-group v-model="order" size="small" @change="reload">
            <el-radio-button label="desc">最新在前</el-radio-button>
            <el-radio-button label="asc">最早在前</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="暂无事件">
        <el-table-column label="发生时间" width="170">
          <template v-slot:default="{ row }">{{ formatMs(row.occurredAt) }}</template>
        </el-table-column>
        <el-table-column label="设备" min-width="130" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.deviceName || '—' }}</template>
        </el-table-column>
        <el-table-column label="通道" min-width="130" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.channelName || '—' }}</template>
        </el-table-column>
        <el-table-column label="事件类型" width="130">
          <template v-slot:default="{ row }">{{ typeName(row.eventType) }}</template>
        </el-table-column>
        <el-table-column label="级别" width="100">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="severityTag(row.severity)">{{ severityLabel(row.severity) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template v-slot:default="{ row }">{{ statusLabel(row.status) }}</template>
        </el-table-column>
      </el-table>

      <el-pagination
        class="pager"
        layout="total, sizes, prev, pager, next"
        :total="total"
        :page-size="count"
        :current-page.sync="page"
        :page-sizes="[10, 15, 20, 50]"
        @current-change="loadList"
        @size-change="onSizeChange"
      />
    </div>
  </div>
</template>

<script>
import { listEvents, listEventTypes } from '@/api/event'

export default {
  name: 'Events',
  data() {
    return {
      loading: false, list: [], total: 0, page: 1, count: 15,
      range: null,
      order: 'desc',
      filter: { eventType: '', severity: '', status: '' },
      types: [],
      severities: [
        { value: 'critical', label: '紧急' },
        { value: 'major', label: '重要' },
        { value: 'warning', label: '警告' },
        { value: 'info', label: '提示' }
      ]
    }
  },
  mounted() {
    listEventTypes().then((d) => { this.types = (d && d.list) || [] }).catch(() => {})
    this.loadList()
  },
  methods: {
    reload() { this.page = 1; this.loadList() },
    onSizeChange(v) { this.count = v; this.reload() },
    typeName(code) {
      const t = this.types.find((x) => x.code === code)
      return t ? t.name : (code || '—')
    },
    severityLabel(s) { return { critical: '紧急', major: '重要', warning: '警告', info: '提示' }[s] || (s || '—') },
    severityTag(s) { return { critical: 'danger', major: 'warning', warning: 'warning', info: 'info' }[s] || 'info' },
    statusLabel(s) { return { new: '新事件', handled: '已处理', ignored: '已忽略' }[s] || (s || '—') },
    formatMs(ms) {
      if (!ms) return '—'
      const d = new Date(ms)
      const p = (n) => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    },
    loadList() {
      this.loading = true
      const params = {
        page: this.page, count: this.count,
        order: this.order,
        eventType: this.filter.eventType || undefined,
        severity: this.filter.severity || undefined,
        status: this.filter.status || undefined
      }
      if (this.range && this.range.length === 2) {
        params.start = this.range[0]
        params.end = this.range[1]
      }
      listEvents(params)
        .then((d) => { this.list = (d && d.list) || []; this.total = (d && d.total) || 0 })
        .catch(() => {})
        .finally(() => { this.loading = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.toolbar { margin-bottom: $space2; }
.pager { margin-top: $space4; text-align: right; }
</style>
