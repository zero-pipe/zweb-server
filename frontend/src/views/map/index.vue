<template>
  <div class="map-page">
    <!-- 左侧：行政区划 / 业务分组 树（点设备定位到地图） -->
    <aside class="map-side">
      <el-tabs v-model="tab" class="side-tabs">
        <el-tab-pane label="行政区划" name="region">
          <el-tree :key="'r'" lazy :load="loadRegionNode" :props="treeProps" node-key="id"
                   highlight-current @node-click="onTreeClick">
            <template slot-scope="{ data }">
              <span class="tn">
                <i :class="data.isDevice ? 'el-icon-video-camera' : 'el-icon-folder'" />
                <span class="tn-name">{{ data.name }}</span>
                <i v-if="data.isDevice && data.online === false" class="tn-off">离线</i>
              </span>
            </template>
          </el-tree>
        </el-tab-pane>
        <el-tab-pane label="业务分组" name="group">
          <el-tree :key="'g'" lazy :load="loadGroupNode" :props="treeProps" node-key="id"
                   highlight-current @node-click="onTreeClick">
            <template slot-scope="{ data }">
              <span class="tn">
                <i :class="data.isDevice ? 'el-icon-video-camera' : 'el-icon-folder'" />
                <span class="tn-name">{{ data.name }}</span>
                <i v-if="data.isDevice && data.online === false" class="tn-off">离线</i>
              </span>
            </template>
          </el-tree>
        </el-tab-pane>
      </el-tabs>
    </aside>

    <!-- 右侧：地图 -->
    <div class="map-main">
      <div ref="mapEl" class="map-canvas" />

      <div class="map-toolbar">
        <el-input v-model="keyword" size="small" clearable placeholder="搜索设备名称 / 编号"
                  prefix-icon="el-icon-search" style="width: 200px" />
        <el-checkbox v-model="onlyOnline" class="tb-check">只看在线</el-checkbox>
        <el-button size="small" icon="el-icon-refresh-right" :loading="loading" @click="load">刷新</el-button>
        <el-button size="small" icon="el-icon-location-outline" @click="saveCenter">设为默认中心</el-button>
        <span class="tb-count">已定位 {{ list.length }} 台 · 显示 {{ filtered.length }} 台</span>
      </div>

      <div class="map-legend">
        <span><i class="dot on" />在线</span>
        <span><i class="dot off" />离线</span>
      </div>

      <transition name="el-fade-in">
        <div v-if="selected" class="map-card">
          <div class="mc-head">
            <span class="mc-name">{{ selected.name || '未命名设备' }}</span>
            <i class="el-icon-close mc-close" @click="selected = null" />
          </div>
          <div class="mc-row"><label>编号</label><span>{{ selected.gbCode || '—' }}</span></div>
          <div class="mc-row"><label>类型</label><span>{{ deviceTypeLabel(selected.deviceType) }}</span></div>
          <div class="mc-row"><label>地址</label><span>{{ selected.address || '—' }}</span></div>
          <div class="mc-row"><label>通道</label><span>{{ selected.channelCount }}</span></div>
          <div class="mc-row">
            <label>状态</label>
            <el-tag size="mini" :type="selected.online ? 'success' : 'info'" effect="plain">
              {{ selected.online ? '在线' : '离线' }}
            </el-tag>
          </div>
          <div class="mc-actions">
            <el-button size="small" type="primary" icon="el-icon-video-play"
                       :loading="previewing" @click="preview(selected)">预览</el-button>
            <el-button size="small" @click="focus(selected)">定位</el-button>
          </div>
        </div>
      </transition>

      <PlayerDialog :visible.sync="playerVisible" :channel="playerChannel" />
    </div>
  </div>
</template>

<script>
/**
 * 电子地图（OpenLayers）。左侧行政区划/业务分组树，右侧地图打点。
 * 点树中设备 → 定位到地图；设备标记按在线/离线着色并带名称标签；点击标记弹卡并可预览。
 * 底图高德 XYZ（免 key，GCJ02）；设备坐标按 WGS84 存，展示前 wgs84→gcj02 纠偏。
 */
import Map from 'ol/Map'
import View from 'ol/View'
import { defaults as defaultControls } from 'ol/control'
import TileLayer from 'ol/layer/Tile'
import XYZ from 'ol/source/XYZ'
import VectorLayer from 'ol/layer/Vector'
import VectorSource from 'ol/source/Vector'
import Feature from 'ol/Feature'
import Point from 'ol/geom/Point'
import Style from 'ol/style/Style'
import CircleStyle from 'ol/style/Circle'
import Fill from 'ol/style/Fill'
import Stroke from 'ol/style/Stroke'
import Text from 'ol/style/Text'
import Icon from 'ol/style/Icon'
import { fromLonLat, toLonLat } from 'ol/proj'
import 'ol/ol.css'
import { listDeviceLocations, listDeviceChannels } from '@/api/device'
import { listChildren, listNodeDevices } from '@/api/catalog'
import { getMapConfig, saveMapConfig } from '@/api/map'
import { getDictItems } from '@/utils/dict'
import PlayerDialog from '@/components/player/PlayerDialog.vue'

const DEFAULT_CENTER = [104.07329, 30.54496] // 成都（WGS84），仅初始视野
const COLOR_ON = '#34A853'
const COLOR_OFF = '#9AA0A6'

// 高德 XYZ 底图（免 key，国内可达；坐标系 GCJ02）。
const GAODE_TILES = [
  'http://webrd01.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}',
  'http://webrd02.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}',
  'http://webrd03.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}',
  'http://webrd04.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}'
]

function outOfChina(lng, lat) {
  return !(lng > 73.66 && lng < 135.05 && lat > 3.86 && lat < 53.55)
}
function transformLat(x, y) {
  let r = -100.0 + 2.0 * x + 3.0 * y + 0.2 * y * y + 0.1 * x * y + 0.2 * Math.sqrt(Math.abs(x))
  r += (20.0 * Math.sin(6.0 * x * Math.PI) + 20.0 * Math.sin(2.0 * x * Math.PI)) * 2.0 / 3.0
  r += (20.0 * Math.sin(y * Math.PI) + 40.0 * Math.sin(y / 3.0 * Math.PI)) * 2.0 / 3.0
  r += (160.0 * Math.sin(y / 12.0 * Math.PI) + 320 * Math.sin(y * Math.PI / 30.0)) * 2.0 / 3.0
  return r
}
function transformLng(x, y) {
  let r = 300.0 + x + 2.0 * y + 0.1 * x * x + 0.1 * x * y + 0.1 * Math.sqrt(Math.abs(x))
  r += (20.0 * Math.sin(6.0 * x * Math.PI) + 20.0 * Math.sin(2.0 * x * Math.PI)) * 2.0 / 3.0
  r += (20.0 * Math.sin(x * Math.PI) + 40.0 * Math.sin(x / 3.0 * Math.PI)) * 2.0 / 3.0
  r += (150.0 * Math.sin(x / 12.0 * Math.PI) + 300.0 * Math.sin(x / 30.0 * Math.PI)) * 2.0 / 3.0
  return r
}
// WGS84 → GCJ02（高德底图纠偏）。
function wgs84ToGcj02(lng, lat) {
  if (outOfChina(lng, lat)) return [lng, lat]
  const a = 6378245.0
  const ee = 0.00669342162296594323
  let dLat = transformLat(lng - 105.0, lat - 35.0)
  let dLng = transformLng(lng - 105.0, lat - 35.0)
  const radLat = lat / 180.0 * Math.PI
  let magic = Math.sin(radLat)
  magic = 1 - ee * magic * magic
  const sqrtMagic = Math.sqrt(magic)
  dLat = (dLat * 180.0) / ((a * (1 - ee)) / (magic * sqrtMagic) * Math.PI)
  dLng = (dLng * 180.0) / (a / sqrtMagic * Math.cos(radLat) * Math.PI)
  return [lng + dLng, lat + dLat]
}

export default {
  name: 'MapView',
  components: { PlayerDialog },
  data() {
    return {
      list: [],
      keyword: '',
      onlyOnline: false,
      loading: false,
      selected: null,
      previewing: false,
      playerVisible: false,
      playerChannel: {},
      map: null,
      vectorSource: null,
      hasCenter: false,
      tab: 'region',
      deviceTypeMap: {},
      treeProps: { label: 'name', isLeaf: (d) => !!d.leaf }
    }
  },
  computed: {
    filtered() {
      const kw = (this.keyword || '').trim().toLowerCase()
      return this.list.filter((d) => {
        if (this.onlyOnline && !d.online) return false
        if (!kw) return true
        return (d.name || '').toLowerCase().includes(kw) || (d.gbCode || '').toLowerCase().includes(kw)
      })
    }
  },
  watch: {
    filtered() {
      this.renderMarkers()
    }
  },
  mounted() {
    getDictItems('device_type').then((items) => {
      const m = {}
      ;(items || []).forEach((it) => { m[it.value] = it.label })
      this.deviceTypeMap = m
    }).catch(() => {})
    this.$nextTick(() => {
      this.initMap()
      this.loadConfig()
    })
  },
  beforeDestroy() {
    if (this.map) { this.map.setTarget(null); this.map = null }
  },
  methods: {
    initMap() {
      if (!this.$refs.mapEl) return
      this.vectorSource = new VectorSource()
      const vectorLayer = new VectorLayer({ source: this.vectorSource, style: this.featureStyle })
      this.map = new Map({
        target: this.$refs.mapEl,
        controls: defaultControls(),
        layers: [new TileLayer({ source: new XYZ({ urls: GAODE_TILES, crossOrigin: 'anonymous' }) }), vectorLayer],
        view: new View({ center: fromLonLat(wgs84ToGcj02(DEFAULT_CENTER[0], DEFAULT_CENTER[1])), zoom: 12 })
      })
      this.map.on('singleclick', (evt) => {
        let hit = null
        this.map.forEachFeatureAtPixel(evt.pixel, (f) => { hit = f })
        if (hit) {
          this.selected = hit.get('device')
          this.focus(this.selected, 16)
        }
      })
      this.map.on('pointermove', (evt) => {
        const hit = this.map.hasFeatureAtPixel(evt.pixel)
        this.map.getTargetElement().style.cursor = hit ? 'pointer' : ''
      })
      setTimeout(() => this.map && this.map.updateSize(), 60)
    },
    deviceTypeLabel(code) {
      return this.deviceTypeMap[code] || code || '—'
    },
    iconBase(deviceType) {
      switch (deviceType) {
        case 'bullet':
        case 'remote_ptz':
          return 'camera3'
        case 'ptz':
          return 'camera2'
        case 'dome':
        case 'remote_dome':
          return 'camera1'
        default:
          return 'camera'
      }
    },
    featureStyle(feature) {
      const online = feature.get('online')
      const src = `/static/images/gis/${this.iconBase(feature.get('deviceType'))}${online ? '' : '-offline'}.png`
      return new Style({
        image: new Icon({ src, anchor: [0.5, 1], scale: 0.9 }),
        text: new Text({
          text: feature.get('name') || '',
          offsetY: 14,
          font: '600 12px sans-serif',
          fill: new Fill({ color: '#202124' }),
          stroke: new Stroke({ color: '#FFFFFF', width: 3 }),
          overflow: true
        })
      })
    },
    load() {
      this.loading = true
      listDeviceLocations()
        .then((d) => {
          this.list = (d && d.list) || []
          this.renderMarkers()
          if (!this.hasCenter) this.fitAll()
        })
        .catch(() => {})
        .finally(() => { this.loading = false })
    },
    loadConfig() {
      getMapConfig()
        .then((d) => {
          const cfg = d && d.config
          if (cfg && cfg.centerLng != null && cfg.centerLat != null && this.map) {
            this.hasCenter = true
            this.map.getView().setCenter(fromLonLat([cfg.centerLng, cfg.centerLat]))
            this.map.getView().setZoom(cfg.zoom || 12)
          }
        })
        .catch(() => {})
        .finally(() => { this.load() })
    },
    saveCenter() {
      if (!this.map) return
      const view = this.map.getView()
      const c = toLonLat(view.getCenter())
      saveMapConfig({ centerLng: c[0], centerLat: c[1], zoom: Math.round(view.getZoom()) })
        .then(() => {
          this.hasCenter = true
          this.$message.success('已设为默认中心，下次进入将定位到此')
        })
        .catch(() => {})
    },
    renderMarkers() {
      if (!this.vectorSource) return
      this.vectorSource.clear()
      const feats = this.filtered
        .filter((d) => d.longitude != null && d.latitude != null)
        .map((d) => {
          const [glng, glat] = wgs84ToGcj02(d.longitude, d.latitude)
          const f = new Feature({ geometry: new Point(fromLonLat([glng, glat])) })
          f.set('device', d)
          f.set('online', !!d.online)
          f.set('name', d.name)
          f.set('deviceType', d.deviceType)
          return f
        })
      this.vectorSource.addFeatures(feats)
    },
    fitAll() {
      if (!this.map || !this.vectorSource) return
      if (!this.vectorSource.getFeatures().length) return
      this.map.getView().fit(this.vectorSource.getExtent(), { padding: [60, 60, 60, 60], maxZoom: 15, duration: 400 })
    },
    focus(dev, zoom = 16) {
      if (!this.map || !dev || dev.longitude == null) return
      const [glng, glat] = wgs84ToGcj02(dev.longitude, dev.latitude)
      this.map.getView().animate({ center: fromLonLat([glng, glat]), zoom, duration: 400 })
    },
    // ---- 树（懒加载） ----
    loadTree(kind, node, resolve) {
      const root = node.level === 0
      const parentId = root ? undefined : node.data.id
      const childrenP = listChildren(kind, parentId != null ? { parentId } : {})
      const devicesP = root ? Promise.resolve({ list: [] }) : listNodeDevices(kind, node.data.id, { page: 1, count: 500 })
      Promise.all([childrenP, devicesP])
        .then(([ch, dv]) => {
          const arr = ((ch && ch.list) || []).map((n) => ({
            id: n.id,
            name: n.name,
            isNode: true,
            leaf: !n.hasChildren && !(n.deviceCount > 0)
          }))
          if (!root) {
            ((dv && dv.list) || []).forEach((d) => {
              arr.push({ id: 'd' + d.id, name: d.name, isDevice: true, deviceId: d.id, online: d.online, leaf: true })
            })
          }
          resolve(arr)
        })
        .catch(() => resolve([]))
    },
    loadRegionNode(node, resolve) { this.loadTree('region', node, resolve) },
    loadGroupNode(node, resolve) { this.loadTree('group', node, resolve) },
    onTreeClick(data) {
      if (!data || !data.isDevice) return
      const dev = this.list.find((d) => d.deviceId === data.deviceId)
      if (!dev) { this.$message.info('该设备未配置经纬度，无法在地图定位'); return }
      this.selected = { ...dev }
      this.focus(dev)
    },
    preview(dev) {
      if (!dev || !dev.deviceId) return
      this.previewing = true
      listDeviceChannels(dev.deviceId, { page: 1, count: 100 })
        .then((d) => {
          const rows = (d && d.list) || []
          const ch = rows.map((r) => r.channel || {}).find((c) => c.kind === 'video_sensor')
          if (!ch) { this.$message.warning('该设备暂无视频通道'); return }
          this.playerChannel = { id: ch.id, name: ch.name }
          this.playerVisible = true
        })
        .catch(() => {})
        .finally(() => { this.previewing = false })
    }
  }
}
</script>

<style lang="scss" scoped>
@import '@/styles/variables.scss';

.map-page {
  display: flex;
  height: calc(100vh - 130px);
  border-radius: $radiusLg;
  overflow: hidden;
  border: 1px solid $borderColor;
  background: $surface;
}
.map-side {
  width: 260px;
  flex: none;
  border-right: 1px solid $borderColor;
  background: $surface;
  overflow: auto;
  padding: 6px 10px 10px;
  .side-tabs { height: 100%; }
}
.map-main {
  position: relative;
  flex: 1;
  min-width: 0;
}
.map-canvas { width: 100%; height: 100%; }

// 树节点
.tn {
  display: inline-flex; align-items: center; gap: 6px; font-size: 13px;
  .tn-name { color: $textMain; }
  .tn-off { font-style: normal; font-size: 11px; color: $textHint; }
  i { color: $textSub; }
}

.map-toolbar {
  position: absolute; right: 16px; top: 16px; z-index: 10;
  display: flex; align-items: center; gap: $space2;
  padding: 8px 12px;
  background: rgba(255, 255, 255, 0.95);
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  box-shadow: $shadowMd;
  backdrop-filter: blur(4px);
  .tb-check { margin-left: $space1; }
  .tb-count { font-size: 12px; color: $textSub; margin-left: $space2; }
}
.map-legend {
  position: absolute; left: 16px; bottom: 16px; z-index: 10;
  display: flex; gap: $space3;
  padding: 6px 12px;
  background: rgba(255, 255, 255, 0.95);
  border: 1px solid $borderColor;
  border-radius: $radiusSm;
  font-size: 12px; color: $textSub;
  span { display: inline-flex; align-items: center; gap: 6px; }
  .dot { width: 9px; height: 9px; border-radius: 50%; display: inline-block; }
  .dot.on { background: $brandGreen; }
  .dot.off { background: $textDisabled; }
}
.map-card {
  position: absolute; right: 16px; bottom: 16px; z-index: 10;
  width: 260px;
  padding: 12px 14px;
  background: $surface;
  border: 1px solid $borderColor;
  border-radius: $radiusMd;
  box-shadow: $shadowMd;
  .mc-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: $space2; }
  .mc-name { font-size: 15px; font-weight: 600; color: $textMain; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mc-close { cursor: pointer; color: $textHint; &:hover { color: $textSub; } }
  .mc-row {
    display: flex; align-items: center; gap: $space2; font-size: 13px; margin: 6px 0;
    label { color: $textHint; flex: none; width: 40px; }
    span { color: $textMain; word-break: break-all; }
  }
  .mc-actions { display: flex; gap: $space2; margin-top: $space3; }
}
</style>
