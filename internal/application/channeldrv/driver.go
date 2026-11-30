// Package channeldrv 通道驱动抽象。业务层只依赖 ChannelDriver 接口，
// 各接入协议（gb28181 / onvif）各自实现。本期能力：预览 / 云台 / 事件订阅。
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

// Stream 预览流结果（由驱动给出可直接播放的地址）。
type Stream struct {
	// URLs 按播放协议给出地址（flv/wsFlv/hls/rtsp/webrtc…），前端按需取用。
	URLs map[string]string `json:"urls"`
	// SessionID 驱动侧会话标识，停止预览时回传。
	SessionID string `json:"sessionId"`
}

// 未实现能力的标准错误（文案直接给前端看）。
var (
	ErrPlayUnsupported  = errors.New("该接入方式暂不支持预览")
	ErrPTZUnsupported   = errors.New("该接入方式暂不支持云台")
	ErrEventUnsupported = errors.New("该接入方式暂不支持事件订阅")
)

// Driver 一种接入协议的通道操作。本期只要求 play / ptz / events。
type Driver interface {
	Protocol() string

	// StartLive 开始预览，返回可播放流地址与会话标识。
	StartLive(ctx context.Context, ch *channel.Channel, binding *device.Binding) (*Stream, error)
	// StopLive 停止预览。
	StopLive(ctx context.Context, ch *channel.Channel, binding *device.Binding, sessionID string) error

	// PTZ 云台控制。
	PTZ(ctx context.Context, ch *channel.Channel, binding *device.Binding, cmd PTZCommand) error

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
