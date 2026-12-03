// Package playback 设备侧（NVR 本地存储等）录像查询与回放编排。
//
// 设计：业务层（record.deviceProvider）只依赖领域定义的 port.PlaybackDriver；
// 本包按接入协议注册驱动（GB28181 已实现；ONVIF Profile G / SDK 插件为后续扩展），
// 并统一管理回放会话（起播/停止/媒体状态 121 自动回收）。
// 媒体面统一走 ZMS：GB 采用 OpenRTP + SIP INVITE，流名 <设备内码>_<通道内码>_playback。
package playback

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/domain/port"
	"zweb-server/internal/gbsip"
)

const (
	liveApp          = "live"
	defaultTimeout   = 30 * time.Second // 设备侧录像检索超时
	fallbackRTSPPort = 554
)

var (
	ErrNoMediaNode   = errors.New("无在线的媒体节点")
	ErrRecordTimeout = errors.New("设备录像查询超时")
)

// MediaClient ZMS 媒体节点控制面（infrastructure/mediaclient 适配）。
type MediaClient interface {
	OpenRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string, tcpMode int) (int, error)
	CloseRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
	CloseStream(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
}

// GBPlaybacker GB28181 SIP 回放能力（gbsip.Manager 实现）。
type GBPlaybacker interface {
	Domain() string
	SendRecordInfoQuery(deviceID, channelID, startTime, endTime string) (string, <-chan *gbsip.RecordInfo, error)
	CancelRecordQuery(sn string)
	InvitePlayback(deviceID, channelGBID, sdpBody, ssrcCode, stream, streamMode, startTime, endTime string) error
	CloseInvite(stream string) error
}

// Service 设备侧回放服务。
type Service struct {
	media domainmedia.Repository
	zms   MediaClient
	gb    GBPlaybacker

	recordTimeout time.Duration
	seq           atomic.Int64

	mu       sync.Mutex
	drivers  map[string]port.PlaybackDriver
	sessions map[string]*session // stream -> 回放会话
}

// session 一路设备侧回放会话（停止/121 回收时恢复上下文）。
type session struct {
	deviceID  int64
	gbDevice  string // GB 设备国标码（MediaStatus 无通道号，按设备匹配）
	channelID int64
	protocol  string
	stream    string
	node      domainmedia.MediaServer
}

func NewService(media domainmedia.Repository, zms MediaClient) *Service {
	return &Service{
		media: media, zms: zms,
		recordTimeout: defaultTimeout,
		drivers:       make(map[string]port.PlaybackDriver),
		sessions:      make(map[string]*session),
	}
}

// SetGBPlaybacker 注入 GB28181 回放能力（SIP 未启用时可不注入）。
func (s *Service) SetGBPlaybacker(gb GBPlaybacker) {
	if gb == nil {
		return
	}
	s.drivers[device.ProtocolGB28181] = gbDriver{s: s, gb: gb}
	s.gb = gb
}

// ListRecords 设备侧录像检索（record.deviceProvider 调用）。
func (s *Service) ListRecords(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, fromMs, toMs int64) ([]port.RecordedSegment, error) {
	d, err := s.driver(b)
	if err != nil {
		return nil, err
	}
	return d.QueryRecords(ctx, ch, dev, b, port.RecordQuery{StartMs: fromMs, EndMs: toMs})
}

// StartPlayback 起播设备侧回放（record.deviceProvider 调用）。
func (s *Service) StartPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, startMs, endMs int64) (*port.PlaybackStream, error) {
	d, err := s.driver(b)
	if err != nil {
		return nil, err
	}
	if endMs <= startMs {
		return nil, errors.New("回放时间段无效")
	}
	return d.StartPlayback(ctx, ch, dev, b, port.PlaybackRequest{StartMs: startMs, EndMs: endMs})
}

// StopPlayback 停止设备侧回放（幂等）。
func (s *Service) StopPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding) error {
	d, err := s.driver(b)
	if err != nil {
		return nil
	}
	return d.StopPlayback(ctx, ch, dev, b)
}

// HandleMediaStatus GB MediaStatus 通知：NotifyType=121 表示历史文件发送结束，回收该设备回放。
func (s *Service) HandleMediaStatus(deviceID, _ string, notifyType string) {
	if strings.TrimSpace(notifyType) != "121" || strings.TrimSpace(deviceID) == "" {
		return
	}
	s.mu.Lock()
	var stale []*session
	for k, sess := range s.sessions {
		if sess.gbDevice == deviceID {
			stale = append(stale, sess)
			delete(s.sessions, k)
		}
	}
	s.mu.Unlock()
	for _, sess := range stale {
		s.closeSession(context.Background(), sess)
	}
}

// closeSession 释放一路回放：BYE + 关 RTP + 关流（各步尽力而为）。
func (s *Service) closeSession(ctx context.Context, sess *session) {
	if sess == nil || sess.protocol != device.ProtocolGB28181 {
		return
	}
	if gb := s.gb; gb != nil {
		_ = gb.CloseInvite(sess.stream)
	}
	if s.zms == nil {
		return
	}
	_ = s.zms.CloseRTP(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, liveApp, sess.stream)
	_ = s.zms.CloseStream(ctx, sess.node.IP, sess.node.HTTPPort, sess.node.Secret, liveApp, sess.stream)
}

func (s *Service) driver(b *device.Binding) (port.PlaybackDriver, error) {
	if b == nil {
		return nil, port.ErrPlaybackUnsupported
	}
	d, ok := s.drivers[strings.TrimSpace(b.Protocol)]
	if !ok {
		return nil, port.ErrPlaybackUnsupported
	}
	return d, nil
}

// pickNode 选择在线媒体节点。
func (s *Service) pickNode() (*domainmedia.MediaServer, error) {
	if s.media == nil {
		return nil, ErrNoMediaNode
	}
	nodes, err := s.media.ListMediaServers()
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n != nil && n.Online {
			return n, nil
		}
	}
	return nil, ErrNoMediaNode
}

// playbackStream 回放流标识：<设备内码>_<通道内码>_playback（与直播/录制流名区分）。
func playbackStream(dev *device.Device, ch *channel.Channel) string {
	d := strings.TrimSpace(dev.InternalCode)
	c := strings.TrimSpace(ch.InternalCode)
	if d == "" || c == "" {
		return ""
	}
	return d + "_" + c + "_playback"
}

// playURLs 由媒体节点拼播放地址。
func playURLs(node domainmedia.MediaServer, app, stream string) map[string]string {
	rtspPort := node.RTSPPort
	if rtspPort <= 0 {
		rtspPort = fallbackRTSPPort
	}
	httpBase := "http://" + node.IP + ":" + strconv.Itoa(node.HTTPPort)
	return map[string]string{
		"rtsp": "rtsp://" + node.IP + ":" + strconv.Itoa(rtspPort) + "/" + app + "/" + stream,
		"flv":  httpBase + "/" + app + "/" + stream + ".flv",
		"hls":  httpBase + "/" + app + "/" + stream + ".m3u8",
	}
}
