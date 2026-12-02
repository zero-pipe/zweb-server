package model

// RecordPlan 设备录制配置（zws_record_plan，按设备连续录制，一台设备一条）。
type RecordPlan struct {
	ID             int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID       int64  `gorm:"column:device_id;uniqueIndex:uk_device_id" json:"deviceId"`
	DeviceInternal string `gorm:"column:device_internal;size:64" json:"deviceInternal"`
	DeviceGBCode   string `gorm:"column:device_gb_code;size:64" json:"deviceGbCode"`
	Enabled        bool   `gorm:"column:enabled" json:"enabled"`
	Remark         string `gorm:"column:remark;size:255" json:"remark"`
	CreateTime     string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime     string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (RecordPlan) TableName() string { return "zws_record_plan" }

// RecordPlanChannel 计划→通道录制任务（zws_record_plan_channel）。
type RecordPlanChannel struct {
	ID              int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	PlanID          int64  `gorm:"column:plan_id;index:idx_plan_id" json:"planId"`
	DeviceID        int64  `gorm:"column:device_id;index:idx_device_id" json:"deviceId"`
	ChannelID       int64  `gorm:"column:channel_id" json:"channelId"`
	ChannelInternal string `gorm:"column:channel_internal;size:64" json:"channelInternal"`
	ChannelKey      string `gorm:"column:channel_key;size:160;uniqueIndex:uk_channel_key" json:"channelKey"`
	RecState        int    `gorm:"column:rec_state" json:"recState"`
	CreateTime      string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime      string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (RecordPlanChannel) TableName() string { return "zws_record_plan_channel" }

// CloudRecord 云端录像片段（zws_cloud_record，on_record_object 封口登记，平台只录 PS）。
type CloudRecord struct {
	ID              int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DeviceID        int64  `gorm:"column:device_id" json:"deviceId"`
	ChannelID       int64  `gorm:"column:channel_id;index:idx_channel_time,priority:1" json:"channelId"`
	DeviceInternal  string `gorm:"column:device_internal;size:64" json:"deviceInternal"`
	ChannelInternal string `gorm:"column:channel_internal;size:64" json:"channelInternal"`
	ChannelKey      string `gorm:"column:channel_key;size:160;uniqueIndex:uk_channel_slot,priority:1" json:"channelKey"`
	SlotID          int64  `gorm:"column:slot_id;uniqueIndex:uk_channel_slot,priority:2" json:"slotId"`
	StartMs         int64  `gorm:"column:start_ms;index:idx_channel_time,priority:2;index:idx_start_ms" json:"startMs"`
	EndMs           int64  `gorm:"column:end_ms" json:"endMs"`
	DurationMs      int64  `gorm:"column:duration_ms" json:"durationMs"`
	SizeBytes       int64  `gorm:"column:size_bytes" json:"sizeBytes"`
	StorageNodeID   string `gorm:"column:storage_node_id;size:128" json:"storageNodeId"`
	Status          int    `gorm:"column:status" json:"status"`
	CreateTime      string `gorm:"column:create_time;size:50" json:"createTime"`
}

func (CloudRecord) TableName() string { return "zws_cloud_record" }
