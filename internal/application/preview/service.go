// Package preview 预览取流编排：GB28181 走「选媒体节点→开 RTP→SIP INVITE」；
// ONVIF 走「取 RTSP 地址→媒体节点拉流代理」。停止则回收会话与代理。
// application 只依赖 domain/* 与 gbsip。媒体节点操作经 MediaClient 接口注入（infra 实现）。
package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/gbsip"
)

var (
	ErrChannelNotFound   = errors.New("通道不存在")
	ErrNotGBChannel      = errors.New("仅 GB28181 通道支持预览")
	ErrSIPDisabled       = errors.New("GB28181 SIP 未启用")
	ErrONVIFDisabled     = errors.New("ONVIF 接入未启用")
	ErrUnsupportedLive   = errors.New("该接入方式暂不支持预览")
	ErrNoProfile         = errors.New("通道缺少媒体 profile，请先同步设备")
	ErrNoMediaNode       = errors.New("无在线的媒体节点")
	ErrInternalCodeMiss  = errors.New("设备或通道内码缺失")
)

const liveApp = "live"

// MediaClient 媒体节点操作（ZMS WebAPI），由 infrastructure 实现。
type MediaClient interface {
	OpenRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string, tcpMode int) (int, error)
	CloseRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
	CloseStream(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
	// Streams 返回某 app 下当前有数据的流名集合（用于录制看护器判断源流是否存活）。
	Streams(ctx context.Context, ip string, httpPort int, secret, app string) (map[string]bool, error)
	// AddStreamProxy 让媒体节点以 RTSP 拉流方式代理源流（ONVIF 预览），返回代理 key。
	AddStreamProxy(ctx context.Context, ip string, httpPort int, secret, app, stream, sourceURL string) (string, error)
	// DelStreamProxy 按代理 key 删除拉流代理。
	DelStreamProxy(ctx context.Context, ip string, httpPort int, secret, key string) error
}

// Inviter SIP 预览能力（gbsip.Manager 实现）。
type Inviter interface {
	InvitePlay(deviceID, channelGBID, sdpBody, ssrc, stream, streamMode string) error
	CloseInvite(stream string) error
	Domain() string
}

// ONVIFStreamer ONVIF 取流地址（application/onvif.Service 经 main 适配注入）。
type ONVIFStreamer interface {
	StreamURI(ctx context.Context, deviceID int64, profileToken string) (string, error)
}

// StreamResult 预览结果：流标识 + 各协议播放地址。
type StreamResult struct {
	Stream string            `json:"stream"`
	URLs   map[string]string `json:"urls"`
}

// SessionInfo 活动媒体会话（排障用：谁在看哪路、落在哪个节点、播放地址）。
type SessionInfo struct {
	Stream          string            `json:"stream"`
	App             string            `json:"app"`
	DeviceID        int64             `json:"deviceId"`
	DeviceName      string            `json:"deviceName"`
	ChannelID       int64             `json:"channelId"`
	ChannelName     string            `json:"channelName"`
	MediaServerID   int64             `json:"mediaServerId"`
	MediaServerName string            `json:"mediaServerName"`
	NodeIP          string            `json:"nodeIp"`
	HTTPPort        int               `json:"httpPort"`
	State           string            `json:"state"`
	CreatedAt       int64             `json:"createdAt"`
	URLs            map[string]string `json:"urls"`
}

type session struct {
	node      domainmedia.MediaServer
	app       string
	stream    string
	protocol  string
	proxyKey  string // ONVIF 拉流代理 key（删除时代理侧使用）
	deviceID  int64
	channelID int64
	createdAt int64
}

// Service 预览应用服务。
type Service struct {
	channels channel.Repository
	devices  device.Repository
	nodes    domainmedia.Repository
	inviter  Inviter
	media    MediaClient
	onvif    ONVIFStreamer

	seq      atomic.Int64
	mu       sync.Mutex
	sessions map[string]*session
}

func NewService(channels channel.Repository, devices device.Repository, nodes domainmedia.Repository, inviter Inviter, media MediaClient, onvif ONVIFStreamer) *Service {
	return &Service{channels: channels, devices: devices, nodes: nodes, inviter: inviter, media: media, onvif: onvif, sessions: make(map[string]*session)}
}

// Start 开始预览某通道，按协议取流：GB 走 SIP INVITE，ONVIF 走媒体节点 RTSP 拉流代理。
// role 仅 ONVIF 有多个码流时生效（main/sub/third），空表示主码流。
func (s *Service) Start(ctx context.Context, channelID int64, role string) (*StreamResult, error) {
	ch, dev, binding, err := s.resolve(channelID)
	if err != nil {
		return nil, err
	}
	app, stream := liveApp, liveStreamRole(dev, ch, role)
	if stream == "" {
		return nil, ErrInternalCodeMiss
	}

	// 已有会话：直接复用播放地址（避免二次取流）。
	s.mu.Lock()
	if sess, ok := s.sessions[stream]; ok {
		s.mu.Unlock()
		return &StreamResult{Stream: stream, URLs: playURLs(sess.node, app, stream)}, nil
	}
	s.mu.Unlock()

	node, err := s.pickNode()
	if err != nil {
		return nil, err
	}

	var proxyKey string
	switch binding.Protocol {
	case device.ProtocolGB28181:
		if s.inviter == nil {
			return nil, ErrSIPDisabled
		}
		if err := s.startGB(ctx, *node, binding, ch, app, stream); err != nil {
			return nil, err
		}
	case device.ProtocolONVIF:
		if s.onvif == nil {
			return nil, ErrONVIFDisabled
		}
		profileToken, err := s.onvifProfileToken(ch.ID, role)
		if err != nil {
			return nil, err
		}
		rtsp, err := s.onvif.StreamURI(ctx, dev.ID, profileToken)
		if err != nil {
			return nil, fmt.Errorf("获取取流地址失败: %w", err)
		}
		key, err := s.media.AddStreamProxy(ctx, node.IP, node.HTTPPort, node.Secret, app, stream, rtsp)
		if err != nil {
			return nil, fmt.Errorf("媒体节点拉流失败: %w", err)
		}
		proxyKey = key
	default:
		return nil, ErrUnsupportedLive
	}

	s.mu.Lock()
	s.sessions[stream] = &session{
		node: *node, app: app, stream: stream, protocol: binding.Protocol, proxyKey: proxyKey,
		deviceID: dev.ID, channelID: ch.ID, createdAt: time.Now().UnixMilli(),
	}
	s.mu.Unlock()

	return &StreamResult{Stream: stream, URLs: playURLs(*node, app, stream)}, nil
}

// startGB GB28181 取流：开 RTP → SIP INVITE。
func (s *Service) startGB(ctx context.Context, node domainmedia.MediaServer, binding *device.Binding, ch *channel.Channel, app, stream string) error {
	port, err := s.media.OpenRTP(ctx, node.IP, node.HTTPPort, node.Secret, app, stream, 0)
	if err != nil {
		return fmt.Errorf("开启收流失败: %w", err)
	}
	ssrc := gbsip.PlaySSRC(s.inviter.Domain(), int(s.seq.Add(1)))
	sdp := gbsip.BuildPlaySDP(binding.ExternalID, node.IP, port, ssrc, "UDP")
	if err := s.inviter.InvitePlay(binding.ExternalID, ch.GBCode, sdp, ssrc, stream, "UDP"); err != nil {
		_ = s.media.CloseRTP(ctx, node.IP, node.HTTPPort, node.Secret, app, stream)
		return fmt.Errorf("发起预览失败: %w", err)
	}
	return nil
}

// Stop 停止预览某通道：GB 走 BYE+关 RTP；ONVIF 删除拉流代理；随后关流。role 与 Start 对应。
func (s *Service) Stop(ctx context.Context, channelID int64, role string) error {
	ch, dev, binding, err := s.resolve(channelID)
	if err != nil {
		return err
	}
	stream := liveStreamRole(dev, ch, role)
	if stream == "" {
		return ErrInternalCodeMiss
	}

	s.mu.Lock()
	sess := s.sessions[stream]
	delete(s.sessions, stream)
	s.mu.Unlock()

	proto := binding.Protocol
	node := sess
	if node == nil {
		// 会话不在内存（如服务重启）：尽量用在线节点回收一次。
		if n, e := s.pickNode(); e == nil {
			node = &session{node: *n, app: liveApp, stream: stream, protocol: proto}
		}
	}
	if node == nil {
		return nil
	}
	app := node.app
	if app == "" {
		app = liveApp
	}
	switch proto {
	case device.ProtocolGB28181:
		if s.inviter != nil {
			_ = s.inviter.CloseInvite(stream)
		}
		_ = s.media.CloseRTP(ctx, node.node.IP, node.node.HTTPPort, node.node.Secret, app, stream)
	case device.ProtocolONVIF:
		if node.proxyKey != "" {
			_ = s.media.DelStreamProxy(ctx, node.node.IP, node.node.HTTPPort, node.node.Secret, node.proxyKey)
		}
	}
	_ = s.media.CloseStream(ctx, node.node.IP, node.node.HTTPPort, node.node.Secret, app, stream)
	return nil
}

// onvifProfileToken 取通道指定码流的 profile token（role 为空按主码流；找不到再回落主码流/默认码流）。
func (s *Service) onvifProfileToken(channelID int64, role string) (string, error) {
	profiles, err := s.channels.ListProfiles(channelID)
	if err != nil {
		return "", err
	}
	want := role
	if want == "" {
		want = channel.RoleMain
	}
	var mainToken, defaultToken, firstToken string
	for _, p := range profiles {
		var sel struct {
			ProfileToken string `json:"profileToken"`
		}
		if json.Unmarshal([]byte(p.Selector), &sel) != nil || sel.ProfileToken == "" {
			continue
		}
		if firstToken == "" {
			firstToken = sel.ProfileToken
		}
		if p.Role == want {
			return sel.ProfileToken, nil
		}
		if p.Role == channel.RoleMain && mainToken == "" {
			mainToken = sel.ProfileToken
		}
		if p.IsDefault && defaultToken == "" {
			defaultToken = sel.ProfileToken
		}
	}
	switch {
	case mainToken != "":
		return mainToken, nil
	case defaultToken != "":
		return defaultToken, nil
	case firstToken != "":
		return firstToken, nil
	}
	return "", ErrNoProfile
}

// ListSessions 当前活动媒体会话（排障用）。先取快照再补名称，避免持锁查库。
func (s *Service) ListSessions() []SessionInfo {
	s.mu.Lock()
	snaps := make([]session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		snaps = append(snaps, *sess)
	}
	s.mu.Unlock()

	out := make([]SessionInfo, 0, len(snaps))
	for _, sess := range snaps {
		info := SessionInfo{
			Stream: sess.stream, App: sess.app,
			DeviceID: sess.deviceID, ChannelID: sess.channelID,
			MediaServerID: sess.node.ID, MediaServerName: sess.node.Name,
			NodeIP: sess.node.IP, HTTPPort: sess.node.HTTPPort,
			State: "live", CreatedAt: sess.createdAt,
			URLs: playURLs(sess.node, sess.app, sess.stream),
		}
		if d, err := s.devices.GetDevice(sess.deviceID); err == nil && d != nil {
			info.DeviceName = d.Name
		}
		if c, err := s.channels.GetChannel(sess.channelID); err == nil && c != nil {
			info.ChannelName = c.Name
		}
		out = append(out, info)
	}
	return out
}

func (s *Service) resolve(channelID int64) (*channel.Channel, *device.Device, *device.Binding, error) {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil || ch == nil {
		return nil, nil, nil, ErrChannelNotFound
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return nil, nil, nil, ErrChannelNotFound
	}
	b, err := s.devices.GetBindingByDevice(dev.ID)
	if err != nil || b == nil {
		return nil, nil, nil, ErrUnsupportedLive
	}
	return ch, dev, b, nil
}

// HasSession 本进程是否已跟踪某通道的预览/录制会话（用于录制看护器判断是否需要重建会话）。
func (s *Service) HasSession(channelID int64) bool {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil || ch == nil {
		return false
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return false
	}
	stream := liveStream(dev, ch)
	if stream == "" {
		return false
	}
	s.mu.Lock()
	_, ok := s.sessions[stream]
	s.mu.Unlock()
	return ok
}

// AliveStreams 返回当前在 ZMS 上有数据的 live 流名集合（录制看护器判断源流存活用）。
func (s *Service) AliveStreams(ctx context.Context) (map[string]bool, error) {
	node, err := s.pickNode()
	if err != nil {
		return nil, err
	}
	return s.media.Streams(ctx, node.IP, node.HTTPPort, node.Secret, liveApp)
}

func (s *Service) pickNode() (*domainmedia.MediaServer, error) {	nodes, err := s.nodes.ListMediaServers()
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.Online && n.HTTPPort > 0 {
			return n, nil
		}
	}
	return nil, ErrNoMediaNode
}

// liveStream 统一流标识：<设备内码>_<通道内码>（与存储 channel_key 一致）。
func liveStream(dev *device.Device, ch *channel.Channel) string {
	d := strings.TrimSpace(dev.InternalCode)
	c := strings.TrimSpace(ch.InternalCode)
	if d == "" || c == "" {
		return ""
	}
	return d + "_" + c
}

// liveStreamRole 流标识按码流区分：主码流沿用 <设备内码>_<通道内码>（与录制/存储 channel_key 一致），
// 非主码流追加角色后缀，避免同一通道不同码流复用同一会话/地址。
func liveStreamRole(dev *device.Device, ch *channel.Channel, role string) string {
	base := liveStream(dev, ch)
	if base == "" || role == "" || role == channel.RoleMain {
		return base
	}
	return base + "_" + role
}

func playURLs(node domainmedia.MediaServer, app, stream string) map[string]string {
	httpBase := fmt.Sprintf("http://%s:%d", node.IP, node.HTTPPort)
	rtspBase := fmt.Sprintf("rtsp://%s:%d", node.IP, node.RTSPPort)
	return map[string]string{
		"flv":  fmt.Sprintf("%s/%s/%s.flv", httpBase, app, stream),
		"ws":   fmt.Sprintf("ws://%s:%d/%s/%s.flv", node.IP, node.HTTPPort, app, stream),
		"hls":  fmt.Sprintf("%s/%s/%s.m3u8", httpBase, app, stream),
		"rtsp": fmt.Sprintf("%s/%s/%s", rtspBase, app, stream),
		"whep": fmt.Sprintf("%s/index/api/whep?app=%s&stream=%s", httpBase, app, stream),
	}
}
