// 电子地图设备类型图标（唯一来源，见 docs/前端规范.md §8）。
// 一类型一图标，统一风格 SVG；由同一图形派生四态：在线 / 离线(灰) / 选中(品牌蓝辉光) / 离线选中。
// 锚点：图标底边中点对齐地理坐标（viewBox -4..36，art 占 0..32，bottom=32 → anchorY=0.9）。

const BODY_ON = '#2B3A55'
const ACC_ON = '#1A73E8'
const BODY_OFF = '#9AA0A6'
const ACC_OFF = '#C3C8CF'
const GLOW = '#1A73E8'

// 字典 device_type → 图标 id
const ICON_ID_BY_TYPE = {
  bullet: 'gun',
  dome: 'dome',
  ptz: 'ptz',
  remote_ptz: 'gun_remote',
  remote_dome: 'dome_remote',
  multi_panorama: 'panorama',
  multi_split: 'multi_split',
  other: 'camera'
}

// 每个图标：32×32 坐标系内的形状；{B}=主体色 {A}=镜头/强调色
const SHAPES = {
  gun: '<rect x="15" y="18" width="2" height="8" fill="{B}"/><rect x="14" y="24" width="4" height="6" fill="{B}"/><rect x="5" y="10" width="22" height="9" rx="3" fill="{B}"/><circle cx="10" cy="14.5" r="2.4" fill="{A}"/><rect x="25" y="12.5" width="3" height="4" rx="1" fill="{A}"/>',
  dome: '<rect x="7" y="27" width="18" height="3" rx="1" fill="{B}"/><path d="M8 27 A8 8 0 0 1 24 27 Z" fill="{B}"/><circle cx="16" cy="24" r="2.4" fill="{A}"/>',
  ptz: '<rect x="10" y="28" width="12" height="3" rx="1" fill="{B}"/><rect x="15" y="22" width="2" height="7" fill="{B}"/><circle cx="16" cy="16" r="6.5" fill="{B}"/><circle cx="16" cy="16" r="2.6" fill="{A}"/>',
  gun_remote: '<rect x="15" y="18" width="2" height="8" fill="{B}"/><rect x="14" y="24" width="4" height="6" fill="{B}"/><rect x="6" y="11" width="18" height="8" rx="3" fill="{B}"/><circle cx="10" cy="15" r="2.1" fill="{A}"/><path d="M24 6 a6 6 0 0 1 0 10" fill="none" stroke="{A}" stroke-width="1.6"/><path d="M26 3 a9 9 0 0 1 0 16" fill="none" stroke="{A}" stroke-width="1.3" opacity="0.7"/>',
  dome_remote: '<rect x="7" y="27" width="18" height="3" rx="1" fill="{B}"/><path d="M8 27 A8 8 0 0 1 24 27 Z" fill="{B}"/><circle cx="16" cy="24" r="2.2" fill="{A}"/><path d="M25 6 a6 6 0 0 1 0 10" fill="none" stroke="{A}" stroke-width="1.6"/><path d="M27 3 a9 9 0 0 1 0 16" fill="none" stroke="{A}" stroke-width="1.3" opacity="0.7"/>',
  panorama: '<rect x="14" y="22" width="4" height="7" fill="{B}"/><rect x="11" y="29" width="10" height="2.5" rx="1" fill="{B}"/><rect x="3" y="13" width="26" height="9" rx="3" fill="{B}"/><circle cx="9" cy="17.5" r="2.1" fill="{A}"/><circle cx="16" cy="17.5" r="2.1" fill="{A}"/><circle cx="23" cy="17.5" r="2.1" fill="{A}"/>',
  multi_split: '<rect x="14" y="27" width="4" height="3" fill="{B}"/><rect x="6" y="6" width="20" height="21" rx="3" fill="{B}"/><rect x="8.5" y="8.5" width="6.5" height="7" rx="1" fill="{A}"/><rect x="17" y="8.5" width="6.5" height="7" rx="1" fill="{A}"/><rect x="8.5" y="17.5" width="6.5" height="7" rx="1" fill="{A}"/><rect x="17" y="17.5" width="6.5" height="7" rx="1" fill="{A}"/>',
  camera: '<rect x="14" y="24" width="4" height="6" fill="{B}"/><rect x="5" y="11" width="22" height="14" rx="3" fill="{B}"/><circle cx="16" cy="18" r="4.6" fill="{A}"/><circle cx="16" cy="18" r="1.7" fill="{B}"/>'
}

export const ICON_ANCHOR = [0.5, 0.9]

export function iconIdForType(deviceType) {
  return ICON_ID_BY_TYPE[deviceType] || 'camera'
}

// 由设备类型 + 在线 + 选中 得到图标 data URL（四态）。
export function iconSrc(deviceType, online, selected) {
  const id = iconIdForType(deviceType)
  const shape = SHAPES[id] || SHAPES.camera
  const body = online ? BODY_ON : BODY_OFF
  const acc = online ? ACC_ON : ACC_OFF
  const inner = shape.replace(/\{B\}/g, body).replace(/\{A\}/g, acc)
  const glow = selected
    ? `<defs><filter id="g" x="-60%" y="-60%" width="220%" height="220%"><feDropShadow dx="0" dy="0" stdDeviation="2.4" flood-color="${GLOW}" flood-opacity="1"/></filter></defs>`
    : ''
  const g = selected ? `<g filter="url(#g)">${inner}</g>` : `<g>${inner}</g>`
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-4 -4 40 40" width="40" height="40">${glow}${g}</svg>`
  return 'data:image/svg+xml,' + encodeURIComponent(svg)
}
