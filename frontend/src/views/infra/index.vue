<template>
  <div class="app-container">
    <div class="app-card">
      <div class="head">
        <span class="title">基础设施</span>
      </div>
      <p class="tip">MySQL / Redis 为部署配置（写回 config.yaml，重启后生效）；对象存储与消息队列为入库配置。敏感项留空表示不修改。</p>
      <el-alert
        v-if="restartRequired"
        type="warning"
        :closable="false"
        show-icon
        title="MySQL / Redis 配置已保存，请重启服务后生效"
        class="restart-alert"
      />

      <el-tabs v-model="tab" type="border-card">
        <el-tab-pane label="MySQL" name="mysql">
          <div class="status-line">
            <span class="status-label">连接状态</span>
            <el-tag size="small" :type="myStatus.online ? 'success' : 'info'" effect="plain">
              {{ myStatus.online ? '在线' : '离线' }}
            </el-tag>
            <span v-if="!myStatus.online && myStatus.error" class="status-err">{{ myStatus.error }}</span>
            <el-button type="text" size="small" icon="el-icon-refresh-right" :loading="dbLoading" @click="loadDatabase">刷新</el-button>
          </div>
          <el-form
            v-loading="dbLoading"
            :model="myForm"
            label-width="140px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <el-form-item label="Host" required>
              <el-input v-model="myForm.host" />
            </el-form-item>
            <el-form-item label="Port" required>
              <el-input-number v-model="myForm.port" :min="1" :max="65535" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item label="User" required>
              <el-input v-model="myForm.user" />
            </el-form-item>
            <el-form-item label="Password">
              <el-input v-model="myForm.password" type="password" show-password placeholder="留空则不修改" />
            </el-form-item>
            <el-form-item label="Database" required>
              <el-input v-model="myForm.database" />
            </el-form-item>
            <el-form-item label="Charset">
              <el-input v-model="myForm.charset" placeholder="utf8mb4" />
            </el-form-item>
            <el-form-item label="MaxIdleConns">
              <el-input-number v-model="myForm.maxIdleConns" :min="0" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item label="MaxOpenConns">
              <el-input-number v-model="myForm.maxOpenConns" :min="0" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="mySaving" @click="saveMySQL">保存</el-button>
              <span class="hint">保存后需重启服务生效</span>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="Redis" name="redis">
          <div class="status-line">
            <span class="status-label">连接状态</span>
            <el-tag size="small" :type="rdStatus.online ? 'success' : 'info'" effect="plain">
              {{ rdStatus.online ? '在线' : '离线' }}
            </el-tag>
            <span v-if="!rdStatus.online && rdStatus.error" class="status-err">{{ rdStatus.error }}</span>
            <el-button type="text" size="small" icon="el-icon-refresh-right" :loading="dbLoading" @click="loadDatabase">刷新</el-button>
          </div>
          <el-form
            v-loading="dbLoading"
            :model="rdForm"
            label-width="140px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <el-form-item label="Host" required>
              <el-input v-model="rdForm.host" />
            </el-form-item>
            <el-form-item label="Port" required>
              <el-input-number v-model="rdForm.port" :min="1" :max="65535" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item label="Password">
              <el-input v-model="rdForm.password" type="password" show-password placeholder="留空则不修改" />
            </el-form-item>
            <el-form-item label="Database">
              <el-input-number v-model="rdForm.database" :min="0" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item label="PoolSize">
              <el-input-number v-model="rdForm.poolSize" :min="1" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="rdSaving" @click="saveRedis">保存</el-button>
              <span class="hint">保存后需重启服务生效</span>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="对象存储" name="objectStore">
          <el-form
            v-loading="osLoading"
            :model="osForm"
            label-width="120px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <el-form-item label="启用">
              <el-switch v-model="osForm.enabled" />
            </el-form-item>
            <el-form-item label="驱动">
              <el-select v-model="osForm.provider" style="width: 100%">
                <el-option label="noop（未对接）" value="noop" />
                <el-option label="MinIO" value="minio" />
                <el-option label="S3 兼容" value="s3" />
              </el-select>
            </el-form-item>
            <el-form-item label="Endpoint">
              <el-input v-model="osForm.endpoint" placeholder="如 192.168.1.10:9000" />
            </el-form-item>
            <el-form-item label="Region">
              <el-input v-model="osForm.region" placeholder="S3 区域，MinIO 可空" />
            </el-form-item>
            <el-form-item label="Bucket">
              <el-input v-model="osForm.bucket" />
            </el-form-item>
            <el-form-item label="AccessKey">
              <el-input v-model="osForm.accessKey" />
            </el-form-item>
            <el-form-item label="SecretKey">
              <el-input v-model="osForm.secretKey" type="password" show-password placeholder="留空则不修改" />
            </el-form-item>
            <el-form-item label="HTTPS">
              <el-switch v-model="osForm.useSSL" />
            </el-form-item>
            <el-form-item label="PathStyle">
              <el-switch v-model="osForm.pathStyle" />
              <span class="hint">MinIO 建议开启</span>
            </el-form-item>
            <el-form-item label="公网前缀">
              <el-input v-model="osForm.publicBase" placeholder="可选，用于拼接直链" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="osSaving" @click="saveOS">保存</el-button>
              <el-button :loading="osChecking" @click="runCheckOS">连通性检查</el-button>
              <span class="hint">检查已保存配置的端口连通性</span>
            </el-form-item>
            <el-form-item v-if="osResult">
              <el-alert :type="osResult.ok ? 'success' : 'warning'" :closable="false" show-icon :title="osResult.title" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="消息队列（MQTT）" name="mqtt">
          <el-form
            v-loading="mqttLoading"
            :model="mqttForm"
            label-width="130px"
            size="small"
            class="config-form"
            @submit.native.prevent
          >
            <el-form-item label="启用">
              <el-switch v-model="mqttForm.enabled" />
            </el-form-item>
            <el-form-item label="Broker">
              <el-input v-model="mqttForm.broker" placeholder="tcp://192.168.1.10:1883 或 ssl://..." />
            </el-form-item>
            <el-form-item label="ClientID 前缀">
              <el-input v-model="mqttForm.clientIdPrefix" />
            </el-form-item>
            <el-form-item label="用户名">
              <el-input v-model="mqttForm.username" />
            </el-form-item>
            <el-form-item label="密码">
              <el-input v-model="mqttForm.password" type="password" show-password placeholder="留空则不修改" />
            </el-form-item>
            <el-form-item label="Topic 前缀">
              <el-input v-model="mqttForm.topicPrefix" placeholder="zws/events" />
            </el-form-item>
            <el-form-item label="QoS">
              <el-select v-model="mqttForm.qos" style="width: 140px">
                <el-option :value="0" label="0" />
                <el-option :value="1" label="1（推荐）" />
                <el-option :value="2" label="2" />
              </el-select>
            </el-form-item>
            <el-form-item label="KeepAlive(秒)">
              <el-input-number v-model="mqttForm.keepAliveSec" :min="5" controls-position="right" style="width: 180px" />
            </el-form-item>
            <el-form-item label="TLS">
              <el-switch v-model="mqttForm.tlsEnabled" />
            </el-form-item>
            <template v-if="mqttForm.tlsEnabled">
              <el-form-item label="CA 文件路径">
                <el-input v-model="mqttForm.caCert" />
              </el-form-item>
              <el-form-item label="客户端证书">
                <el-input v-model="mqttForm.clientCert" />
              </el-form-item>
              <el-form-item label="客户端私钥">
                <el-input v-model="mqttForm.clientKey" />
              </el-form-item>
            </template>
            <el-form-item>
              <el-button type="primary" :loading="mqttSaving" @click="saveMQTT">保存</el-button>
              <el-button :loading="mqttChecking" @click="runCheckMQTT">连通性检查</el-button>
              <span class="hint">检查已保存配置的端口连通性</span>
            </el-form-item>
            <el-form-item v-if="mqttResult">
              <el-alert :type="mqttResult.ok ? 'success' : 'warning'" :closable="false" show-icon :title="mqttResult.title" />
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

export default {
  name: 'Infra',
  data() {
    return {
      tab: 'mysql',
      dbLoading: false,
      restartRequired: false,
      myForm: emptyMySQL(),
      mySaving: false,
      myStatus: { online: false, error: '' },
      rdForm: emptyRedis(),
      rdSaving: false,
      rdStatus: { online: false, error: '' },
      osLoading: false,
      osSaving: false,
      osChecking: false,
      osForm: emptyOS(),
      osResult: null,
      mqttLoading: false,
      mqttSaving: false,
      mqttChecking: false,
      mqttForm: emptyMQTT(),
      mqttResult: null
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
          this.myStatus = my.status || { online: false, error: '' }
          const rd = data.redis || {}
          this.rdForm = {
            host: rd.host || '',
            port: rd.port || 6379,
            password: '',
            database: rd.database || 0,
            poolSize: rd.poolSize || 10
          }
          this.rdStatus = rd.status || { online: false, error: '' }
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
        })
        .catch(() => {})
        .finally(() => { this.osLoading = false })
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
        })
        .catch(() => {})
        .finally(() => { this.mqttLoading = false })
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
          this.osResult = null
          this.loadOS()
        })
        .catch(() => {})
        .finally(() => { this.osSaving = false })
    },
    runCheckOS() {
      this.osChecking = true
      checkObjectStore()
        .then((d) => {
          const r = d || {}
          this.osResult = {
            ok: !!r.ok,
            title: r.ok ? `端口可达：${r.address}` : `不可达：${r.error || '未知原因'}`
          }
        })
        .catch(() => {})
        .finally(() => { this.osChecking = false })
    },
    saveMQTT() {
      const f = this.mqttForm
      if (f.enabled && !(f.broker || '').trim()) { this.$message.warning('请填写 Broker'); return }
      this.mqttSaving = true
      saveMQTTConfig(f)
        .then(() => {
          this.$message.success('已保存')
          this.mqttResult = null
          this.loadMQTT()
        })
        .catch(() => {})
        .finally(() => { this.mqttSaving = false })
    },
    runCheckMQTT() {
      this.mqttChecking = true
      checkMQTT()
        .then((d) => {
          const r = d || {}
          this.mqttResult = {
            ok: !!r.ok,
            title: r.ok ? `端口可达：${r.address}` : `不可达：${r.error || '未知原因'}`
          }
        })
        .catch(() => {})
        .finally(() => { this.mqttChecking = false })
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
.tip {
  margin: 0 0 $space3;
  color: $textHint;
  font-size: $fontSizeXs;
}
.config-form {
  max-width: 680px;
  padding-top: $space2;
}
.restart-alert {
  margin-bottom: $space3;
}
.status-line {
  display: flex;
  align-items: center;
  gap: $space2;
  margin-bottom: $space3;
  font-size: $fontSizeSm;
  color: $textSub;
  .status-label { color: $textHint; }
  .status-err {
    color: $brandRed;
    font-size: $fontSizeXs;
    word-break: break-all;
  }
}
.hint {
  margin-left: $space3;
  color: $textHint;
  font-size: $fontSizeXs;
}
</style>
