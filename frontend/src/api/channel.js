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
export function startLive(id) {
  return request.post(`/channels/${id}/live/start`)
}

// 停止预览
export function stopLive(id) {
  return request.post(`/channels/${id}/live/stop`)
}
