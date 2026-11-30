// Package capability 定义能力/操作标识常量。
// 业务代码只引用这些常量，禁止硬编码字符串（CLAUDE.md §3）。
package capability

// 操作标识（与 zws_protocol_operation.operation、zws_capability.operation 对齐）。
// 本期 gb28181/onvif 只实现：预览/云台/事件订阅。预置位、录像查询、回放本期不做。
const (
	OpPlay     = "play"     // 实时预览
	OpPTZ      = "ptz"      // 云台控制
	OpEvent    = "event"    // 事件订阅
	OpPreset   = "preset"   // 预置位（本期不实现）
	OpRecord   = "record"   // 录像查询（本期不实现）
	OpPlayback = "playback" // 回放（本期不实现）
	OpSnapshot = "snapshot" // 抓图（本期不实现）
)

// AllOps 全部操作标识（用于展示/校验）。
var AllOps = []string{OpPlay, OpPTZ, OpEvent, OpPreset, OpRecord, OpPlayback, OpSnapshot}
