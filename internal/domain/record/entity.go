// Package record 录制与云端录像领域（E 切片）：设备录制配置、计划通道任务、云端录像片段。
// 录制由 ZCS 承担，按设备连续录制；application 只依赖本包接口与其它 domain。
package record

// 通道录制状态。
const (
	RecStateIdle      = 0 // 未录制
	RecStateRecording = 1 // 录制中
	RecStateError     = 2 // 异常
)

// 云端录像片段状态。
const (
	CloudStatusRecording = 1 // 录制中
	CloudStatusNormal    = 2 // 正常
	CloudStatusFragment  = 3 // 残片
)

// 录像格式（ZCS record_object.format）。本平台只做 PS。
const (
	FormatPS   = 1 // MPEG-PS 槽位
	FormatMP4  = 2 // MP4 文件分段
	FormatFMP4 = 3 // fMP4 HLS 分片
)

// Plan 设备录制配置（一台设备一条）。
type Plan struct {
	ID             int64  `json:"id"`
	DeviceID       int64  `json:"deviceId"`
	DeviceInternal string `json:"deviceInternal"`
	DeviceGBCode   string `json:"deviceGbCode"`
	Enabled        bool   `json:"enabled"`
	Remark         string `json:"remark"`
	CreateTime     string `json:"createTime"`
	UpdateTime     string `json:"updateTime"`
}

// PlanChannel 计划→通道录制任务。
type PlanChannel struct {
	ID              int64  `json:"id"`
	PlanID          int64  `json:"planId"`
	DeviceID        int64  `json:"deviceId"`
	ChannelID       int64  `json:"channelId"`
	ChannelInternal string `json:"channelInternal"`
	ChannelKey      string `json:"channelKey"`
	RecState        int    `json:"recState"`
	CreateTime      string `json:"createTime"`
	UpdateTime      string `json:"updateTime"`
}

// CloudRecord 云端录像片段。
type CloudRecord struct {
	ID              int64  `json:"id"`
	DeviceID        int64  `json:"deviceId"`
	ChannelID       int64  `json:"channelId"`
	DeviceInternal  string `json:"deviceInternal"`
	ChannelInternal string `json:"channelInternal"`
	ChannelKey      string `json:"channelKey"`
	SlotID          int64  `json:"slotId"`
	StartMs         int64  `json:"startMs"`
	EndMs           int64  `json:"endMs"`
	DurationMs      int64  `json:"durationMs"`
	SizeBytes       int64  `json:"sizeBytes"`
	StorageNodeID   string `json:"storageNodeId"`
	Status          int    `json:"status"`
	CreateTime      string `json:"createTime"`
}

// Repository 录制仓储。
type Repository interface {
	// 设备录制配置（按 device_id 唯一）。
	GetPlanByDevice(deviceID int64) (*Plan, error)
	ListPlans() ([]*Plan, error)
	UpsertPlan(p *Plan) (*Plan, error) // 按 device_id 幂等
	SetPlanEnabled(deviceID int64, enabled bool) error

	// 计划通道任务。
	ReplacePlanChannels(planID int64, chs []*PlanChannel) error
	ListPlanChannels(planID int64) ([]*PlanChannel, error)
	ListAllPlanChannels() ([]*PlanChannel, error)
	SetChannelRecState(channelKey string, state int) error

	// 云端录像片段。
	UpsertCloudRecord(r *CloudRecord) error
	// CreateCloudRecordIfAbsent 仅当 (channel_key, slot_id) 不存在时插入（补录用，不覆盖已登记片段）。
	CreateCloudRecordIfAbsent(r *CloudRecord) error
	ListCloudRecords(channelID, fromMs, toMs int64) ([]*CloudRecord, error)
	GetCloudRecord(id int64) (*CloudRecord, error)
	DeleteCloudRecord(id int64) error
}
