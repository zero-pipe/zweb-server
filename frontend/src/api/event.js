import request from '@/utils/request'

// 事件列表
export function listEvents(params) {
  return request.get('/events', { params })
}

// 报警列表
export function listAlarms(params) {
  return request.get('/alarms', { params })
}

// 事件类型
export function listEventTypes() {
  return request.get('/event-types')
}

// 报警处置
export function disposeAlarm(id, data) {
  return request.put(`/alarms/${id}/disposal`, data)
}
