<template>
  <div class="app-container">
    <div class="app-card">
      <el-form :inline="true" size="small" class="toolbar">
        <el-form-item label="级别">
          <el-select v-model="filter.severity" clearable placeholder="全部" style="width: 120px" @change="reload">
            <el-option v-for="s in severities" :key="s.value" :label="s.label" :value="s.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="处置状态">
          <el-select v-model="filter.status" clearable placeholder="全部" style="width: 130px" @change="reload">
            <el-option label="未处理" value="unhandled" />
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
        <el-form-item>
          <el-button icon="el-icon-refresh-right" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>

      <el-table v-loading="loading" :data="list" size="small" border empty-text="暂无报警">
        <el-table-column label="报警时间" width="170">
          <template v-slot:default="{ row }">{{ formatMs(row.alarmTime) }}</template>
        </el-table-column>
        <el-table-column label="设备" min-width="130" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.deviceName || '—' }}</template>
        </el-table-column>
        <el-table-column label="通道" min-width="130" show-overflow-tooltip>
          <template v-slot:default="{ row }">{{ row.channelName || '—' }}</template>
        </el-table-column>
        <el-table-column label="报警类型" width="130">
          <template v-slot:default="{ row }">{{ typeName(row.alarmCode) }}</template>
        </el-table-column>
        <el-table-column label="级别" width="100">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="severityTag(row.severity)">{{ severityLabel(row.severity) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="处置状态" width="110">
          <template v-slot:default="{ row }">
            <el-tag size="mini" :type="row.status === 'unhandled' ? 'danger' : 'success'">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="handledBy" label="处置人" width="110" />
        <el-table-column label="操作" width="100" fixed="right">
          <template v-slot:default="{ row }">
            <el-button type="text" size="small" @click="openDispose(row)">处置</el-button>
          </template>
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

    <el-dialog title="报警处置" :visible.sync="disposeVisible" width="460px" append-to-body>
      <el-form :model="disposeForm" label-width="80px" size="small">
        <el-form-item label="处置">
          <el-radio-group v-model="disposeForm.status">
            <el-radio label="handled">已处理</el-radio>
            <el-radio label="ignored">忽略</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="处置人">
          <el-input v-model="disposeForm.handledBy" placeholder="处理人" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="disposeForm.remark" type="textarea" :rows="3" />
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button size="small" @click="disposeVisible = false">取消</el-button>
        <el-button type="primary" size="small" :loading="disposing" @click="submitDispose">确定</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { listAlarms, listEventTypes, disposeAlarm } from '@/api/event'

export default {
  name: 'Alarm',
  data() {
    return {
      loading: false, list: [], total: 0, page: 1, count: 15,
      range: null,
      filter: { severity: '', status: '' },
      types: [],
      severities: [
        { value: 'critical', label: '紧急' },
        { value: 'major', label: '重要' },
        { value: 'warning', label: '警告' },
        { value: 'info', label: '提示' }
      ],
      disposeVisible: false,
      disposing: false,
      disposeForm: { id: null, status: 'handled', handledBy: '', remark: '' }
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
    statusLabel(s) { return { unhandled: '未处理', handled: '已处理', ignored: '已忽略' }[s] || (s || '—') },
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
        severity: this.filter.severity || undefined,
        status: this.filter.status || undefined
      }
      if (this.range && this.range.length === 2) {
        params.start = this.range[0]
        params.end = this.range[1]
      }
      listAlarms(params)
        .then((d) => { this.list = (d && d.list) || []; this.total = (d && d.total) || 0 })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    openDispose(row) {
      this.disposeForm = { id: row.id, status: 'handled', handledBy: '', remark: '' }
      this.disposeVisible = true
    },
    submitDispose() {
      this.disposing = true
      disposeAlarm(this.disposeForm.id, {
        status: this.disposeForm.status,
        handledBy: this.disposeForm.handledBy,
        remark: this.disposeForm.remark
      })
        .then(() => {
          this.$message.success('已处置')
          this.disposeVisible = false
          this.loadList()
        })
        .catch(() => {})
        .finally(() => { this.disposing = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';
.toolbar { margin-bottom: $space2; }
.pager { margin-top: $space4; text-align: right; }
</style>
