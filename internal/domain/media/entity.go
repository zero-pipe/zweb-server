// Package media 媒体与存储节点的领域模型（E 切片）：ZMS 媒体节点、ZCS 存储节点。
// 节点由服务 hook 自注册，页面只改名+查看状态；secret 敏感字段永不出参。
package media

// MediaServer 媒体节点（ZMS）。
type MediaServer struct {
	ID            int64  `json:"id"`
	MediaServerID string `json:"mediaServerId"`
	Name          string `json:"name"`
	IP            string `json:"ip"`
	HookIP        string `json:"hookIp"`
	Secret        string `json:"-"`
	HTTPPort      int    `json:"httpPort"`
	HTTPSSLPort   int    `json:"httpSslPort"`
	RTSPPort      int    `json:"rtspPort"`
	RTSPSSLPort   int    `json:"rtspSslPort"`
	RTMPPort      int    `json:"rtmpPort"`
	RTMPSSLPort   int    `json:"rtmpSslPort"`
	SRTPort       int    `json:"srtPort"`
	WebRTCPortMin int    `json:"webrtcPortMin"`
	WebRTCPortMax int    `json:"webrtcPortMax"`
	EnableRTSP    bool   `json:"enableRtsp"`
	EnableRTMP    bool   `json:"enableRtmp"`
	EnableHLS     bool   `json:"enableHls"`
	EnableSRT     bool   `json:"enableSrt"`
	EnableWebRTC  bool   `json:"enableWebrtc"`
	Version       string `json:"version"`
	Online        bool   `json:"online"`
	LastHB        int64  `json:"lastHb"`
	CreateTime    string `json:"createTime"`
	UpdateTime    string `json:"updateTime"`
}

// StorageNode 存储节点（ZCS）。
type StorageNode struct {
	ID          int64  `json:"id"`
	NodeID      string `json:"nodeId"`
	Name        string `json:"name"`
	IP          string `json:"ip"`
	HookIP      string `json:"hookIp"`
	Secret      string `json:"-"`
	HTTPPort    int    `json:"httpPort"`
	RTSPPort    int    `json:"rtspPort"`
	CapacityGB  int64  `json:"capacityGb"`
	UsedGB      int64  `json:"usedGb"`
	Slots       int    `json:"slots"`
	FreeSlots   int    `json:"freeSlots"`
	PlaybackApp string `json:"playbackApp"`
	Version     string `json:"version"`
	Online      bool   `json:"online"`
	LastHB      int64  `json:"lastHb"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
}

// StreamStat ZMS 上某一路流的运行态（看护器健康判定用）。
// BytesSpeed 为最近秒级码率；GopCount 为已产出的 GOP 数（增长即代表有新关键帧/I 帧）。
type StreamStat struct {
	Stream     string  `json:"stream"`
	BytesSpeed int64   `json:"bytesSpeed"`
	TotalBytes int64   `json:"totalBytes"`
	GopCount   int64   `json:"gopCount"`
	VideoFps   float64 `json:"videoFps"`
	Readers    int     `json:"totalReaderCount"`
	AliveSec   int64   `json:"aliveSecond"`
}

// Repository 节点仓储。
type Repository interface {
	UpsertMediaServer(m *MediaServer) (*MediaServer, error)
	GetMediaServer(id int64) (*MediaServer, error)
	ListMediaServers() ([]*MediaServer, error)
	RenameMediaServer(id int64, name string) error

	UpsertStorageNode(n *StorageNode) (*StorageNode, error)
	GetStorageNode(id int64) (*StorageNode, error)
	ListStorageNodes() ([]*StorageNode, error)
	RenameStorageNode(id int64, name string) error

	// SweepNodesOffline 心跳超时置离线（两类节点一起处理），返回置离线行数。
	SweepNodesOffline(cutoffMS int64) (int64, error)
}
