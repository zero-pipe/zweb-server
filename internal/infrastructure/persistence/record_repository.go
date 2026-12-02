package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zweb-server/internal/domain/record"
	"zweb-server/internal/infrastructure/persistence/model"
)

const recordTimeLayout = "2006-01-02 15:04:05"

// RecordRepository 录制仓储（GORM）。
type RecordRepository struct {
	db *gorm.DB
}

func NewRecordRepository(db *gorm.DB) *RecordRepository { return &RecordRepository{db: db} }

// ===== 设备录制配置 =====

func (r *RecordRepository) GetPlanByDevice(deviceID int64) (*record.Plan, error) {
	var m model.RecordPlan
	err := r.db.Where("device_id = ?", deviceID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return planModelToDomain(&m), nil
}

func (r *RecordRepository) ListPlans() ([]*record.Plan, error) {
	var rows []model.RecordPlan
	if err := r.db.Order("id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*record.Plan, 0, len(rows))
	for i := range rows {
		out = append(out, planModelToDomain(&rows[i]))
	}
	return out, nil
}

// UpsertPlan 按 device_id 幂等写入，返回落库后的计划。
func (r *RecordRepository) UpsertPlan(p *record.Plan) (*record.Plan, error) {
	now := time.Now().Format(recordTimeLayout)
	var existing model.RecordPlan
	err := r.db.Where("device_id = ?", p.DeviceID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		m := &model.RecordPlan{
			DeviceID: p.DeviceID, DeviceInternal: p.DeviceInternal, DeviceGBCode: p.DeviceGBCode,
			Enabled: p.Enabled, Remark: p.Remark, CreateTime: now, UpdateTime: now,
		}
		if err := r.db.Create(m).Error; err != nil {
			return nil, err
		}
		return planModelToDomain(m), nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.db.Model(&model.RecordPlan{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"device_internal": p.DeviceInternal, "device_gb_code": p.DeviceGBCode,
		"enabled": p.Enabled, "remark": p.Remark, "update_time": now,
	}).Error; err != nil {
		return nil, err
	}
	return r.GetPlanByDevice(p.DeviceID)
}

func (r *RecordRepository) SetPlanEnabled(deviceID int64, enabled bool) error {
	return r.db.Model(&model.RecordPlan{}).Where("device_id = ?", deviceID).Updates(map[string]any{
		"enabled": enabled, "update_time": time.Now().Format(recordTimeLayout),
	}).Error
}

// ===== 计划通道任务 =====

// ReplacePlanChannels 全量替换某计划的通道任务（先删后插，保持与当前通道集合一致）。
func (r *RecordRepository) ReplacePlanChannels(planID int64, chs []*record.PlanChannel) error {
	now := time.Now().Format(recordTimeLayout)
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plan_id = ?", planID).Delete(&model.RecordPlanChannel{}).Error; err != nil {
			return err
		}
		for _, c := range chs {
			m := &model.RecordPlanChannel{
				PlanID: planID, DeviceID: c.DeviceID, ChannelID: c.ChannelID,
				ChannelInternal: c.ChannelInternal, ChannelKey: c.ChannelKey,
				RecState: c.RecState, CreateTime: now, UpdateTime: now,
			}
			if err := tx.Create(m).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *RecordRepository) ListPlanChannels(planID int64) ([]*record.PlanChannel, error) {
	var rows []model.RecordPlanChannel
	if err := r.db.Where("plan_id = ?", planID).Order("id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	return planChannelModelsToDomain(rows), nil
}

func (r *RecordRepository) ListAllPlanChannels() ([]*record.PlanChannel, error) {
	var rows []model.RecordPlanChannel
	if err := r.db.Find(&rows).Error; err != nil {
		return nil, err
	}
	return planChannelModelsToDomain(rows), nil
}

func (r *RecordRepository) SetChannelRecState(channelKey string, state int) error {
	return r.db.Model(&model.RecordPlanChannel{}).Where("channel_key = ?", channelKey).Updates(map[string]any{
		"rec_state": state, "update_time": time.Now().Format(recordTimeLayout),
	}).Error
}

// ===== 云端录像片段 =====

// UpsertCloudRecord 按 (channel_key, slot_id) 幂等写入。
func (r *RecordRepository) UpsertCloudRecord(c *record.CloudRecord) error {
	now := time.Now().Format(recordTimeLayout)
	var existing model.CloudRecord
	err := r.db.Where("channel_key = ? AND slot_id = ?", c.ChannelKey, c.SlotID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		m := &model.CloudRecord{
			DeviceID: c.DeviceID, ChannelID: c.ChannelID,
			DeviceInternal: c.DeviceInternal, ChannelInternal: c.ChannelInternal, ChannelKey: c.ChannelKey,
			SlotID: c.SlotID, StartMs: c.StartMs, EndMs: c.EndMs,
			DurationMs: c.DurationMs, SizeBytes: c.SizeBytes,
			StorageNodeID: c.StorageNodeID, Status: c.Status, CreateTime: now,
		}
		return r.db.Create(m).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.CloudRecord{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"device_id": c.DeviceID, "channel_id": c.ChannelID,
		"start_ms": c.StartMs, "end_ms": c.EndMs, "duration_ms": c.DurationMs,
		"size_bytes": c.SizeBytes, "storage_node_id": c.StorageNodeID, "status": c.Status,
	}).Error
}

// CreateCloudRecordIfAbsent 仅当 (channel_key, slot_id) 不存在时插入；
// 已存在（webhook 已登记）则原样保留，不覆盖 status/时长/大小。补录专用。
func (r *RecordRepository) CreateCloudRecordIfAbsent(c *record.CloudRecord) error {
	m := &model.CloudRecord{
		DeviceID: c.DeviceID, ChannelID: c.ChannelID,
		DeviceInternal: c.DeviceInternal, ChannelInternal: c.ChannelInternal, ChannelKey: c.ChannelKey,
		SlotID: c.SlotID, StartMs: c.StartMs, EndMs: c.EndMs,
		DurationMs: c.DurationMs, SizeBytes: c.SizeBytes,
		StorageNodeID: c.StorageNodeID, Status: c.Status, CreateTime: time.Now().Format(recordTimeLayout),
	}
	// 依赖唯一键 uk(channel_key, slot_id)：冲突即跳过（MySQL: INSERT IGNORE 语义）。
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(m).Error
}

func (r *RecordRepository) ListCloudRecords(channelID, fromMs, toMs int64) ([]*record.CloudRecord, error) {
	var rows []model.CloudRecord
	q := r.db.Where("channel_id = ?", channelID)
	if fromMs > 0 {
		q = q.Where("end_ms >= ?", fromMs)
	}
	if toMs > 0 {
		q = q.Where("start_ms <= ?", toMs)
	}
	if err := q.Order("start_ms asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*record.CloudRecord, 0, len(rows))
	for i := range rows {
		out = append(out, cloudModelToDomain(&rows[i]))
	}
	return out, nil
}

// GetCloudRecord 按 id 取单条云端录像片段（回放定位用）。
func (r *RecordRepository) GetCloudRecord(id int64) (*record.CloudRecord, error) {
	var row model.CloudRecord
	if err := r.db.Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return cloudModelToDomain(&row), nil
}

// DeleteCloudRecord 删除单条云端录像片段记录（物理录像文件由 ZCS 侧删除）。
func (r *RecordRepository) DeleteCloudRecord(id int64) error {
	return r.db.Where("id = ?", id).Delete(&model.CloudRecord{}).Error
}

// ===== 映射 =====

func planModelToDomain(m *model.RecordPlan) *record.Plan {
	return &record.Plan{
		ID: m.ID, DeviceID: m.DeviceID, DeviceInternal: m.DeviceInternal, DeviceGBCode: m.DeviceGBCode,
		Enabled: m.Enabled, Remark: m.Remark, CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
}

func planChannelModelsToDomain(rows []model.RecordPlanChannel) []*record.PlanChannel {
	out := make([]*record.PlanChannel, 0, len(rows))
	for i := range rows {
		m := &rows[i]
		out = append(out, &record.PlanChannel{
			ID: m.ID, PlanID: m.PlanID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
			ChannelInternal: m.ChannelInternal, ChannelKey: m.ChannelKey, RecState: m.RecState,
			CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
		})
	}
	return out
}

func cloudModelToDomain(m *model.CloudRecord) *record.CloudRecord {
	return &record.CloudRecord{
		ID: m.ID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
		DeviceInternal: m.DeviceInternal, ChannelInternal: m.ChannelInternal, ChannelKey: m.ChannelKey,
		SlotID: m.SlotID, StartMs: m.StartMs, EndMs: m.EndMs, DurationMs: m.DurationMs,
		SizeBytes: m.SizeBytes, StorageNodeID: m.StorageNodeID, Status: m.Status, CreateTime: m.CreateTime,
	}
}
