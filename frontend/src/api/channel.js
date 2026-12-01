import request from '@/utils/request'

// 通道详情
export function getChannel(id) {
  return request.get(`/channels/${id}`)
}

// 编辑通道（名称 / 类型 / 方位 / 启用）
export function updateChannel(id, data) {
  return request.put(`/channels/${id}`, data)
}

// 开始预览（返回 { stream, urls:{flv,hls,rtsp,whep,ws} }）
// role：ONVIF 多码流可选 main/sub/third，缺省主码流
export function startLive(id, data) {
  return request.post(`/channels/${id}/live/start`, data || {})
}

// 停止预览
export function stopLive(id, data) {
  return request.post(`/channels/${id}/live/stop`, data || {})
}
