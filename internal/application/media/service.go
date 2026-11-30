// Package media 媒体/存储节点应用服务：hook 自注册入库、列表、改名、离线巡检。
// application 只依赖 domain/media。
package media

import (
	"errors"
	"fmt"
	"strings"
	"time"

	domainmedia "zweb-server/internal/domain/media"
)

const timeLayout = "2006-01-02 15:04:05"

// NodeOfflineWindow 心跳超时窗口：心跳 30s×3。超过即置离线。
const NodeOfflineWindow = 90 * time.Second

var ErrNameRequired = errors.New("名称不能为空")

// HookPayload 节点 hook 上报载荷（ZMS on_server_* / ZCS on_storage_* 字段并集）。
type HookPayload struct {
	Version       string `json:"version"`
	Type          string `json:"type"`
	IP            string `json:"ip"`
	HookIP        string `json:"hookIp"`
	Secret        string `json:"secret"`
	MediaServerID string `json:"mediaServerId"`

	HTTPPort      int `json:"httpPort"`
	HTTPSSLPort   int `json:"httpSslPort"`
	RTSPPort      int `json:"rtspPort"`
	RTSPSSLPort   int `json:"rtspSslPort"`
	RTMPPort      int `json:"rtmpPort"`
	RTMPSSLPort   int `json:"rtmpSslPort"`
	SRTPort       int `json:"srtPort"`
	WebRTCPortMin int `json:"webrtcPortMin"`
	WebRTCPortMax int `json:"webrtcPortMax"`

	EnableRTSP   bool `json:"enableRtsp"`
	EnableRTMP   bool `json:"enableRtmp"`
	EnableHLS    bool `json:"enableHls"`
	EnableSRT    bool `json:"enableSrt"`
	EnableWebRTC bool `json:"enableWebrtc"`

	CapacityGB int64 `json:"capacityGb"`
	UsedGB     int64 `json:"usedGb"`
	Slots      int   `json:"slots"`
	FreeSlots  int   `json:"freeSlots"`
}

// Service 节点应用服务。
type Service struct {
	repo domainmedia.Repository
	now  func() time.Time
}

func NewService(repo domainmedia.Repository) *Service { return &Service{repo: repo, now: time.Now} }

// ListMediaServers 媒体节点列表。
func (s *Service) ListMediaServers() ([]*domainmedia.MediaServer, error) {
	return s.repo.ListMediaServers()
}

// RenameMediaServer 媒体节点改名。
func (s *Service) RenameMediaServer(id int64, name string) (*domainmedia.MediaServer, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if err := s.repo.RenameMediaServer(id, name); err != nil {
		return nil, err
	}
	return s.repo.GetMediaServer(id)
}

// ListStorageNodes 存储节点列表。
func (s *Service) ListStorageNodes() ([]*domainmedia.StorageNode, error) {
	return s.repo.ListStorageNodes()
}

// RenameStorageNode 存储节点改名。
func (s *Service) RenameStorageNode(id int64, name string) (*domainmedia.StorageNode, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if err := s.repo.RenameStorageNode(id, name); err != nil {
		return nil, err
	}
	return s.repo.GetStorageNode(id)
}

// IngestMediaServer 处理 ZMS 启动注册/心跳。
func (s *Service) IngestMediaServer(p *HookPayload) (*domainmedia.MediaServer, error) {
	m := &domainmedia.MediaServer{
		MediaServerID: strings.TrimSpace(p.MediaServerID),
		IP:            p.IP, HookIP: p.HookIP, Secret: p.Secret,
		HTTPPort: p.HTTPPort, HTTPSSLPort: p.HTTPSSLPort,
		RTSPPort: p.RTSPPort, RTSPSSLPort: p.RTSPSSLPort,
		RTMPPort: p.RTMPPort, RTMPSSLPort: p.RTMPSSLPort,
		SRTPort: p.SRTPort, WebRTCPortMin: p.WebRTCPortMin, WebRTCPortMax: p.WebRTCPortMax,
		EnableRTSP: p.EnableRTSP, EnableRTMP: p.EnableRTMP, EnableHLS: p.EnableHLS,
		EnableSRT: p.EnableSRT, EnableWebRTC: p.EnableWebRTC,
		Version: p.Version, Online: true, LastHB: s.now().UnixMilli(),
	}
	if m.MediaServerID == "" {
		return nil, errors.New("缺少 mediaServerId")
	}
	m.Name = defaultNodeName("ZMS", m.IP, m.MediaServerID)
	return s.repo.UpsertMediaServer(m)
}

// IngestStorageNode 处理 ZCS 启动注册/心跳。
func (s *Service) IngestStorageNode(p *HookPayload) (*domainmedia.StorageNode, error) {
	n := &domainmedia.StorageNode{
		NodeID: strings.TrimSpace(p.MediaServerID),
		IP:     p.IP, HookIP: p.HookIP, Secret: p.Secret,
		HTTPPort: p.HTTPPort, RTSPPort: p.RTSPPort,
		CapacityGB: p.CapacityGB, UsedGB: p.UsedGB,
		Slots: p.Slots, FreeSlots: p.FreeSlots,
		PlaybackApp: "playback",
		Version:     p.Version, Online: true, LastHB: s.now().UnixMilli(),
	}
	if n.NodeID == "" {
		return nil, errors.New("缺少 mediaServerId")
	}
	n.Name = defaultNodeName("ZCS", n.IP, n.NodeID)
	return s.repo.UpsertStorageNode(n)
}

// SweepOffline 心跳超时的节点置离线，返回受影响行数（两类合计）。
func (s *Service) SweepOffline(window time.Duration) (int64, error) {
	if window <= 0 {
		window = NodeOfflineWindow
	}
	return s.repo.SweepNodesOffline(s.now().Add(-window).UnixMilli())
}

func defaultNodeName(prefix, ip, id string) string {
	if strings.TrimSpace(ip) != "" {
		return fmt.Sprintf("%s-%s", prefix, ip)
	}
	return fmt.Sprintf("%s-%s", prefix, id)
}
