import request from '@/utils/request'

// 媒体节点列表（ZMS 自注册）
export function listMediaServers() {
  return request.get('/media-servers')
}

// 媒体节点改名
export function renameMediaServer(id, name) {
  return request.put(`/media-servers/${id}`, { name })
}

// 存储节点列表（ZCS 自注册）
export function listStorageNodes() {
  return request.get('/storage-nodes')
}

// 存储节点改名
export function renameStorageNode(id, name) {
  return request.put(`/storage-nodes/${id}`, { name })
}

// 活动媒体会话（排障用）
export function listMediaSessions() {
  return request.get('/media-sessions')
}
