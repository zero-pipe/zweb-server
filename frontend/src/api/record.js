import request from '@/utils/request'

// 录制总览（按设备维度）：[{deviceId,deviceName,gbCode,online,channelCount,recordingCount,added,state}]
export function listRecordDevices() {
  return request.get('/record/plans')
}

// 某设备下通道录像状态（展开行用）
export function getDeviceRecordChannels(deviceId) {
  return request.get(`/record/plans/${deviceId}/channels`)
}

// 开启设备连续录制
export function enableDeviceRecord(deviceId) {
  return request.post(`/record/plans/${deviceId}/enable`)
}

// 停止设备连续录制
export function disableDeviceRecord(deviceId) {
  return request.post(`/record/plans/${deviceId}/disable`)
}

// 某通道某段时间的云端录像片段：{channelId,channelKey,playBase,segments:[...]}
export function listCloudRecords(channelId, startMs, endMs) {
  return request.get('/cloud-records', { params: { channelId, start: startMs, end: endMs } })
}

// 删除云端录像片段（不可恢复）
export function deleteCloudRecord(id) {
  return request.delete(`/cloud-records/${id}`)
}

// 打开回放源并取可播地址（新 ZCS 下直连 FLV 会 404，须后端先 playback/start）
// 返回 {url,startMs,durationMs}
export function playCloudRecord(id, startMs) {
  return request.post(`/cloud-records/${id}/play`, { startMs })
}
