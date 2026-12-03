// Package channeldrv 通道驱动抽象。业务层只依赖 Driver 接口，
// 各接入协议（gb28181 / onvif）各自实现。本期能力：预览 / 事件订阅 / 云台（控制 + 预置位）。
// 云台与预置位供**客户端播放器**使用，web 播放器不接入。
package channeldrv

import (
	"context"
	"encoding/json"
	"errors"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
)

// PTZCommand 归一化云台指令（速度统一到 [0,1]）。
type PTZCommand struct {
	Direction string  `json:"direction"` // left/right/up/down/upleft/upright/downleft/downright/zoomin/zoomout/stop
	Speed     float64 `json:"speed"`     // 0~1
	Zoom      float64 `json:"zoom"`      // 0~1
}

// Preset 预置位。
type Preset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Stream 预览流结果（由驱动给出可直接播放的地址）。
type Stream struct {
	// URLs 按播放协议给出地址（flv/wsFlv/hls/rtsp/webrtc…），前端按需取用。
	URLs map[string]string `json:"urls"`
	// SessionID 驱动侧会话标识，停止预览时回传。
	SessionID string `json:"sessionId"`
}

// 未实现能力的标准错误（文案直接给前端/客户端看）。
var (
	ErrPlayUnsupported     = errors.New("该接入方式暂不支持预览")
	ErrEventUnsupported    = errors.New("该接入方式暂不支持事件订阅")
	ErrPTZUnsupported      = errors.New("该接入方式暂不支持云台")
	ErrPresetUnsupported   = errors.New("该接入方式暂不支持预置位")
	ErrPlaybackUnsupported = errors.New("该接入方式暂不支持设备录像回放")
)

// PlaybackSegment 设备侧录像片段（设备本地存储，如 NVR 硬盘）。
// 与平台云端录像（zws_cloud_record）不同，片段不落平台库，由驱动按协议实时查询。
type PlaybackSegment struct {
	StartMs    int64 `json:"startMs"`
	EndMs      int64 `json:"endMs"`
	DurationMs int64 `json:"durationMs"`
	SizeBytes  int64 `json:"sizeBytes"`
}

// PlaybackDriver 可选：支持设备侧录像查询/回放的驱动（设备本地存储，如 NVR）。
// 预留扩展点：本期（Phase 0）未实现，预留槽位；实现后 NVR 通道的回放由
// record 服务的 device Provider 经 Registry 分发到这里，业务层与客户端均不感知协议细节。
type PlaybackDriver interface {
	// ListRecords 查询 [fromMs, toMs] 内的设备录像片段。
	ListRecords(ctx context.Context, ch *channel.Channel, binding *device.Binding, fromMs, toMs int64) ([]PlaybackSegment, error)
	// StartPlayback 从片段内 offset 起播，返回可播放流（RTSP 等）与会话标识。
	StartPlayback(ctx context.Context, ch *channel.Channel, binding *device.Binding, seg PlaybackSegment, startMs int64) (*Stream, error)
	// StopPlayback 关闭该通道当前回放会话。
	StopPlayback(ctx context.Context, ch *channel.Channel, binding *device.Binding, sessionID string) error
}

// Driver 一种接入协议的通道操作。本期 play / events / ptz / preset。
// 云台与预置位仅由客户端播放器经接口调用，web 播放器不接入。
type Driver interface {
	Protocol() string

	// StartLive 开始预览，返回可播放流地址与会话标识。
	StartLive(ctx context.Context, ch *channel.Channel, binding *device.Binding) (*Stream, error)
	// StopLive 停止预览。
	StopLive(ctx context.Context, ch *channel.Channel, binding *device.Binding, sessionID string) error

	// PTZ 云台控制（客户端播放器使用）。
	PTZ(ctx context.Context, ch *channel.Channel, binding *device.Binding, cmd PTZCommand) error

	// ListPresets 列出预置位（客户端播放器使用）。
	ListPresets(ctx context.Context, ch *channel.Channel, binding *device.Binding) ([]Preset, error)
	// SetPreset 保存当前画面为预置位；返回落库后的预置位。
	SetPreset(ctx context.Context, ch *channel.Channel, binding *device.Binding, name string) (*Preset, error)
	// GotoPreset 调用预置位。
	GotoPreset(ctx context.Context, ch *channel.Channel, binding *device.Binding, presetID string) error
	// RemovePreset 删除预置位。
	RemovePreset(ctx context.Context, ch *channel.Channel, binding *device.Binding, presetID string) error

	// Capabilities 自报本协议真实实现的操作（唯一真相，词表见 capability 包）。
	Capabilities() []string
}

// EventSink 事件接收方（订阅到的告警/移动侦测等推向业务层）。
type EventSink interface {
	HandleEvent(ctx context.Context, deviceID int64, channelKey string, eventType string, payload json.RawMessage) error
}

// EventDriver 可选：支持事件订阅的驱动实现。
type EventDriver interface {
	// SubscribeEvents 为某设备建立事件订阅（幂等，重复调用应复用）。
	SubscribeEvents(ctx context.Context, binding *device.Binding, sink EventSink) error
	// UnsubscribeEvents 取消订阅。
	UnsubscribeEvents(ctx context.Context, deviceID int64) error
}

// Registry 协议 → 驱动。
type Registry map[string]Driver

// Get 取协议驱动，不存在返回 nil。
func (r Registry) Get(protocol string) Driver { return r[protocol] }
