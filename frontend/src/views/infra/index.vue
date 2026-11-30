<template>
  <div class="app-container">
    <div class="app-card">
      <div class="head">
        <span class="title">基础设施</span>
      </div>
      <el-alert
        v-if="restartRequired"
        type="warning"
        :closable="false"
        show-icon
        title="MySQL / Redis 配置已保存，重启服务后生效"
        class="restart-alert"
      />

      <el-tabs v-model="tab" class="infra-tabs">
        <!-- ===== MySQL ===== -->
        <el-tab-pane label="MySQL" name="mysql">
          <div class="status-line">
            <span class="dot" :class="myStatus.level" />
            <span class="status-text">{{ myStatus.text }}</span>
            <span class="status-desc">{{ myDesc }}</span>
            <span v-if="myStatus.detail" class="status-detail">{{ myStatus.detail }}</span>
            <el-button type="text" size="small" icon="el-icon-refresh" :loading="dbLoading" @click="loadDatabase">刷新</el-button>
          </div>
          <el-form
            v-loading="dbLoading"
            :model="myForm"
            label-width="110px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Host" required>
                  <el-input v-model="myForm.host" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Port" required>
                  <el-input-number v-model="myForm.port" :min="1" :max="65535" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="User" required>
                  <el-input v-model="myForm.user" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Password">
                  <el-input v-model="myForm.password" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Database" required>
                  <el-input v-model="myForm.database" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Charset">
                  <el-input v-model="myForm.charset" />
                </el-form-item>
              </el-col>
            </el-row>

            <div class="group-title">连接池</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="MaxIdle">
                  <el-input-number v-model="myForm.maxIdleConns" :min="0" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="MaxOpen">
                  <el-input-number v-model="myForm.maxOpenConns" :min="0" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="mySaving" @click="saveMySQL">保存</el-button>
              <el-button @click="loadDatabase">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- ===== Redis ===== -->
        <el-tab-pane label="Redis" name="redis">
          <div class="status-line">
            <span class="dot" :class="rdStatus.level" />
            <span class="status-text">{{ rdStatus.text }}</span>
            <span class="status-desc">{{ rdDesc }}</span>
            <span v-if="rdStatus.detail" class="status-detail">{{ rdStatus.detail }}</span>
            <el-button type="text" size="small" icon="el-icon-refresh" :loading="dbLoading" @click="loadDatabase">刷新</el-button>
          </div>
          <el-form
            v-loading="dbLoading"
            :model="rdForm"
            label-width="110px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Host" required>
                  <el-input v-model="rdForm.host" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Port" required>
                  <el-input-number v-model="rdForm.port" :min="1" :max="65535" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Password">
                  <el-input v-model="rdForm.password" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Database">
                  <el-input-number v-model="rdForm.database" :min="0" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="PoolSize">
                  <el-input-number v-model="rdForm.poolSize" :min="1" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="rdSaving" @click="saveRedis">保存</el-button>
              <el-button @click="loadDatabase">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- ===== 对象存储 ===== -->
        <el-tab-pane label="对象存储" name="objectStore">
          <div class="status-line">
            <span class="dot" :class="osStatus.level" />
            <span class="status-text">{{ osStatus.text }}</span>
            <span class="status-desc">{{ osStatus.desc }}</span>
            <span v-if="osStatus.detail" class="status-detail">{{ osStatus.detail }}</span>
            <el-button type="text" size="small" icon="el-icon-refresh" :loading="osLoading" @click="loadOS">刷新</el-button>
          </div>
          <el-form
            v-loading="osLoading"
            :model="osForm"
            label-width="110px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="启用">
                  <el-switch v-model="osForm.enabled" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="驱动">
                  <el-select v-model="osForm.provider" style="width: 100%">
                    <el-option label="noop（未对接）" value="noop" />
                    <el-option label="MinIO" value="minio" />
                    <el-option label="S3 兼容" value="s3" />
                  </el-select>
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Endpoint">
                  <el-input v-model="osForm.endpoint" placeholder="如 192.168.1.10:9000" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Region">
                  <el-input v-model="osForm.region" placeholder="S3 区域，MinIO 可空" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="Bucket">
                  <el-input v-model="osForm.bucket" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="AccessKey">
                  <el-input v-model="osForm.accessKey" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="SecretKey">
                  <el-input v-model="osForm.secretKey" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="公网前缀">
                  <el-input v-model="osForm.publicBase" placeholder="可选，用于拼接直链" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="HTTPS">
                  <el-switch v-model="osForm.useSSL" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="PathStyle">
                  <el-switch v-model="osForm.pathStyle" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="osSaving" @click="saveOS">保存</el-button>
              <el-button @click="loadOS">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- ===== MQTT ===== -->
        <el-tab-pane label="消息队列（MQTT）" name="mqtt">
          <div class="status-line">
            <span class="dot" :class="mqttStatus.level" />
            <span class="status-text">{{ mqttStatus.text }}</span>
            <span class="status-desc">{{ mqttStatus.desc }}</span>
            <span v-if="mqttStatus.detail" class="status-detail">{{ mqttStatus.detail }}</span>
            <el-button type="text" size="small" icon="el-icon-refresh" :loading="mqttLoading" @click="loadMQTT">刷新</el-button>
          </div>
          <el-form
            v-loading="mqttLoading"
            :model="mqttForm"
            label-width="120px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <div class="group-title">连接</div>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="启用">
                  <el-switch v-model="mqttForm.enabled" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="TLS">
                  <el-switch v-model="mqttForm.tlsEnabled" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-form-item label="Broker">
              <el-input v-model="mqttForm.broker" placeholder="tcp://192.168.1.10:1883 或 ssl://..." />
            </el-form-item>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="ClientID 前缀">
                  <el-input v-model="mqttForm.clientIdPrefix" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="用户名">
                  <el-input v-model="mqttForm.username" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="密码">
                  <el-input v-model="mqttForm.password" type="password" show-password placeholder="留空则不修改" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="Topic 前缀">
                  <el-input v-model="mqttForm.topicPrefix" placeholder="zws/events" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="16">
              <el-col :span="12">
                <el-form-item label="QoS">
                  <el-select v-model="mqttForm.qos" style="width: 100%">
                    <el-option :value="0" label="0" />
                    <el-option :value="1" label="1（推荐）" />
                    <el-option :value="2" label="2" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="KeepAlive">
                  <el-input-number v-model="mqttForm.keepAliveSec" :min="5" controls-position="right" class="num-input" />
                </el-form-item>
              </el-col>
            </el-row>

            <template v-if="mqttForm.tlsEnabled">
              <div class="group-title">TLS 证书</div>
              <el-form-item label="CA 文件">
                <el-input v-model="mqttForm.caCert" />
              </el-form-item>
              <el-row :gutter="16">
                <el-col :span="12">
                  <el-form-item label="客户端证书">
                    <el-input v-model="mqttForm.clientCert" />
                  </el-form-item>
                </el-col>
                <el-col :span="12">
                  <el-form-item label="客户端私钥">
                    <el-input v-model="mqttForm.clientKey" />
                  </el-form-item>
                </el-col>
              </el-row>
            </template>

            <el-form-item label-width="0" class="actions">
              <el-button type="primary" :loading="mqttSaving" @click="saveMQTT">保存</el-button>
              <el-button @click="loadMQTT">重置</el-button>
            </el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<script>
import {
  getDatabaseOverview, saveMySQLConfig, saveRedisConfig,
  getObjectStoreConfig, saveObjectStoreConfig, checkObjectStore,
  getMQTTConfig, saveMQTTConfig, checkMQTT
} from '@/api/infra'

function emptyMySQL() {
  return {
    host: '', port: 3306, user: '', password: '', database: '',
    charset: 'utf8mb4', maxIdleConns: 10, maxOpenConns: 100
  }
}

function emptyRedis() {
  return { host: '', port: 6379, password: '', database: 0, poolSize: 10 }
}

function emptyOS() {
  return {
    enabled: false, provider: 'noop', endpoint: '', region: '', bucket: '',
    accessKey: '', secretKey: '', useSSL: false, pathStyle: true, publicBase: ''
  }
}

function emptyMQTT() {
  return {
    enabled: false, broker: '', clientIdPrefix: 'zws', username: '', password: '',
    topicPrefix: 'zws/events', qos: 1, keepAliveSec: 30, tlsEnabled: false,
    caCert: '', clientCert: '', clientKey: ''
  }
}

function statusOf(st, offlineText) {
  if (st && st.online) return { level: 'online', text: '在线', desc: '', detail: '' }
  const err = (st && st.error) || ''
  if (!err) return { level: 'muted', text: offlineText, desc: '', detail: '' }
  if (err === '未配置') return { level: 'muted', text: '未配置', desc: '', detail: '' }
  if (err.indexOf('重启后生效') >= 0) return { level: 'warning', text: err, desc: '', detail: '' }
  return { level: 'offline', text: offlineText, desc: '', detail: err }
}

export default {
  name: 'Infra',
  data() {
    return {
      tab: 'mysql',
      restartRequired: false,
      dbLoading: false,

      myForm: emptyMySQL(),
      mySaving: false,
      myStatus: { level: 'muted', text: '—', desc: '', detail: '' },

      rdForm: emptyRedis(),
      rdSaving: false,
      rdStatus: { level: 'muted', text: '—', desc: '', detail: '' },

      osLoading: false,
      osSaving: false,
      osForm: emptyOS(),
      osStatus: { level: 'muted', text: '—', desc: '', detail: '' },

      mqttLoading: false,
      mqttSaving: false,
      mqttForm: emptyMQTT(),
      mqttStatus: { level: 'muted', text: '—', desc: '', detail: '' }
    }
  },
  computed: {
    myDesc() {
      const f = this.myForm
      if (!f.host) return ''
      return `${f.host}:${f.port}${f.database ? ' · ' + f.database : ''}`
    },
    rdDesc() {
      const f = this.rdForm
      if (!f.host) return ''
      return `${f.host}:${f.port} · db ${f.database}`
    }
  },
  mounted() {
    this.loadDatabase()
    this.loadOS()
    this.loadMQTT()
  },
  methods: {
    loadDatabase() {
      this.dbLoading = true
      getDatabaseOverview()
        .then((d) => {
          const data = d || {}
          this.restartRequired = !!data.restartRequired
          const my = data.mysql || {}
          this.myForm = {
            host: my.host || '',
            port: my.port || 3306,
            user: my.user || '',
            password: '',
            database: my.database || '',
            charset: my.charset || 'utf8mb4',
            maxIdleConns: my.maxIdleConns == null ? 10 : my.maxIdleConns,
            maxOpenConns: my.maxOpenConns == null ? 100 : my.maxOpenConns
          }
          this.myStatus = statusOf(my.status, '离线')
          const rd = data.redis || {}
          this.rdForm = {
            host: rd.host || '',
            port: rd.port || 6379,
            password: '',
            database: rd.database || 0,
            poolSize: rd.poolSize || 10
          }
          this.rdStatus = statusOf(rd.status, '离线')
        })
        .catch(() => {})
        .finally(() => { this.dbLoading = false })
    },
    saveMySQL() {
      const f = this.myForm
      if (!(f.host || '').trim()) { this.$message.warning('请填写 Host'); return }
      if (!f.port) { this.$message.warning('请填写 Port'); return }
      if (!(f.user || '').trim()) { this.$message.warning('请填写 User'); return }
      if (!(f.database || '').trim()) { this.$message.warning('请填写 Database'); return }
      this.mySaving = true
      saveMySQLConfig(f)
        .then(() => {
          this.$message.success('已保存，重启服务后生效')
          this.loadDatabase()
        })
        .catch(() => {})
        .finally(() => { this.mySaving = false })
    },
    saveRedis() {
      const f = this.rdForm
      if (!(f.host || '').trim()) { this.$message.warning('请填写 Host'); return }
      if (!f.port) { this.$message.warning('请填写 Port'); return }
      this.rdSaving = true
      saveRedisConfig(f)
        .then(() => {
          this.$message.success('已保存，重启服务后生效')
          this.loadDatabase()
        })
        .catch(() => {})
        .finally(() => { this.rdSaving = false })
    },
    loadOS() {
      this.osLoading = true
      getObjectStoreConfig()
        .then((d) => {
          const c = d || {}
          this.osForm = {
            enabled: !!c.enabled,
            provider: c.provider || 'noop',
            endpoint: c.endpoint || '',
            region: c.region || '',
            bucket: c.bucket || '',
            accessKey: c.accessKey || '',
            secretKey: '',
            useSSL: !!c.useSSL,
            pathStyle: c.pathStyle !== false,
            publicBase: c.publicBase || ''
          }
          return this.refreshOSStatus()
        })
        .catch(() => {})
        .finally(() => { this.osLoading = false })
    },
    refreshOSStatus() {
      if (!this.osForm.enabled) {
        this.osStatus = { level: 'muted', text: '未启用', desc: this.osForm.provider === 'noop' ? '' : this.osForm.endpoint, detail: '' }
        return Promise.resolve()
      }
      return checkObjectStore()
        .then((r) => {
          const v = r || {}
          this.osStatus = v.ok
            ? { level: 'online', text: '可达', desc: v.address, detail: '' }
            : { level: 'offline', text: '不可达', desc: this.osForm.endpoint, detail: v.error || '未知原因' }
        })
        .catch(() => {})
    },
    saveOS() {
      const f = this.osForm
      if (f.enabled && f.provider !== 'noop') {
        if (!(f.endpoint || '').trim()) { this.$message.warning('请填写 Endpoint'); return }
        if (!(f.bucket || '').trim()) { this.$message.warning('请填写 Bucket'); return }
        if (!(f.accessKey || '').trim()) { this.$message.warning('请填写 AccessKey'); return }
      }
      this.osSaving = true
      saveObjectStoreConfig(f)
        .then(() => {
          this.$message.success('已保存')
          this.loadOS()
        })
        .catch(() => {})
        .finally(() => { this.osSaving = false })
    },
    loadMQTT() {
      this.mqttLoading = true
      getMQTTConfig()
        .then((d) => {
          const c = d || {}
          this.mqttForm = {
            enabled: !!c.enabled,
            broker: c.broker || '',
            clientIdPrefix: c.clientIdPrefix || 'zws',
            username: c.username || '',
            password: '',
            topicPrefix: c.topicPrefix || 'zws/events',
            qos: c.qos == null ? 1 : c.qos,
            keepAliveSec: c.keepAliveSec || 30,
            tlsEnabled: !!c.tlsEnabled,
            caCert: c.caCert || '',
            clientCert: c.clientCert || '',
            clientKey: c.clientKey || ''
          }
          return this.refreshMQTTStatus()
        })
        .catch(() => {})
        .finally(() => { this.mqttLoading = false })
    },
    refreshMQTTStatus() {
      if (!this.mqttForm.enabled) {
        this.mqttStatus = { level: 'muted', text: '未启用', desc: this.mqttForm.broker, detail: '' }
        return Promise.resolve()
      }
      return checkMQTT()
        .then((r) => {
          const v = r || {}
          this.mqttStatus = v.ok
            ? { level: 'online', text: '可达', desc: v.address, detail: '' }
            : { level: 'offline', text: '不可达', desc: this.mqttForm.broker, detail: v.error || '未知原因' }
        })
        .catch(() => {})
    },
    saveMQTT() {
      const f = this.mqttForm
      if (f.enabled && !(f.broker || '').trim()) { this.$message.warning('请填写 Broker'); return }
      this.mqttSaving = true
      saveMQTTConfig(f)
        .then(() => {
          this.$message.success('已保存')
          this.loadMQTT()
        })
        .catch(() => {})
        .finally(() => { this.mqttSaving = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.head {
  margin-bottom: $space3;
  .title { font-size: 15px; font-weight: 600; color: $textMain; }
}
.restart-alert {
  margin-bottom: $space3;
}
.infra-tabs {
  &::v-deep .el-tabs__header { margin-bottom: $space4; }
  &::v-deep .el-tabs__item { font-weight: 500; }
}
.status-line {
  display: flex;
  align-items: center;
  gap: $space2;
  min-height: 24px;
  margin-bottom: $space4;
  font-size: $fontSizeSm;
  color: $textMain;
  .status-desc { color: $textHint; }
  .status-detail {
    color: $textHint;
    font-size: $fontSizeXs;
    word-break: break-all;
  }
  .el-button { margin-left: auto; }
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: $textDisabled;
  &.online { background: $brandGreen; }
  &.offline { background: $brandRed; }
  &.warning { background: $brandYellow; }
  &.muted { background: $textDisabled; }
}
.config-form {
  max-width: 760px;
}
.group-title {
  margin: $space2 0 $space3;
  padding-bottom: $space1;
  border-bottom: 1px solid $borderColor;
  color: $textSub;
  font-size: $fontSizeXs;
  font-weight: 600;
}
.num-input {
  width: 100%;
}
.actions {
  margin-top: $space4;
}
</style>
