import request from '@/utils/request'

// 通道详情
export function getChannel(id) {
  return request.get(`/channels/${id}`)
}

// 编辑通道（名称 / 类型 / 方位 / 启用）
export function updateChannel(id, data) {
  return request.put(`/channels/${id}`, data)
}
