package persistence

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zweb-server/internal/domain/event"
	"zweb-server/internal/infrastructure/persistence/model"
)

// EventRepository zws_event / zws_alarm / zws_event_type / zws_event_subscription 的 GORM 实现。
type EventRepository struct {
	db *gorm.DB
}

func NewEventRepository(db *gorm.DB) *EventRepository { return &EventRepository{db: db} }

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (r *EventRepository) SaveEvent(e *event.Event) error {
	m := &model.Event{
		EventID:             e.EventID,
		DeviceID:            e.DeviceID,
		ChannelID:           e.ChannelID,
		EventType:           e.EventType,
		Severity:            e.Severity,
		Status:              e.Status,
		OccurredAt:          e.OccurredAt,
		ReceivedAt:          e.ReceivedAt,
		DeviceInternalCode:  e.DeviceInternalCode,
		ChannelInternalCode: e.ChannelInternalCode,
		BBoxJSON:            strPtrOrNil(e.BBoxJSON),
		ImageURL:            strPtrOrNil(e.ImageURL),
		RawJSON:             strPtrOrNil(e.RawJSON),
		Source:              e.Source,
		CreateTime:          e.CreateTime,
	}
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).Create(m).Error
}

func (r *EventRepository) SaveAlarm(a *event.Alarm) error {
	m := &model.Alarm{
		EventID:             a.EventID,
		DeviceID:            a.DeviceID,
		ChannelID:           a.ChannelID,
		AlarmCode:           a.AlarmCode,
		Severity:            strPtrOrNil(a.Severity),
		AlarmTime:           a.AlarmTime,
		DeviceInternalCode:  a.DeviceInternalCode,
		ChannelInternalCode: a.ChannelInternalCode,
		Longitude:           a.Longitude,
		Latitude:            a.Latitude,
		BBoxJSON:            strPtrOrNil(a.BBoxJSON),
		Status:              a.Status,
		CreateTime:          a.CreateTime,
	}
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).Create(m).Error
}

func (r *EventRepository) GetEventType(code string) (*event.Type, error) {
	var m model.EventType
	err := r.db.Where("code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t := &event.Type{
		Code:          m.Code,
		Name:          m.Name,
		AlarmEligible: m.AlarmEligible,
		RequiresVideo: m.RequiresVideo,
		Enabled:       m.Enabled,
	}
	if m.Category != nil {
		t.Category = *m.Category
	}
	if m.Severity != nil {
		t.Severity = *m.Severity
	}
	return t, nil
}

func (r *EventRepository) ListEventTypes() ([]*event.Type, error) {
	var ms []model.EventType
	if err := r.db.Order("sort ASC, code ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*event.Type, 0, len(ms))
	for i := range ms {
		t := &event.Type{Code: ms[i].Code, Name: ms[i].Name, AlarmEligible: ms[i].AlarmEligible,
			RequiresVideo: ms[i].RequiresVideo, Enabled: ms[i].Enabled}
		if ms[i].Category != nil {
			t.Category = *ms[i].Category
		}
		if ms[i].Severity != nil {
			t.Severity = *ms[i].Severity
		}
		out = append(out, t)
	}
	return out, nil
}

func (r *EventRepository) UpsertSubscription(s *event.Subscription) error {
	m := &model.EventSubscription{
		DeviceID:    s.DeviceID,
		Protocol:    s.Protocol,
		Kind:        s.Kind,
		Enabled:     s.Enabled,
		CycleSec:    s.CycleSec,
		IntervalSec: s.IntervalSec,
		RemoteID:    strPtrOrNil(s.RemoteID),
		Status:      s.Status,
		LastError:   strPtrOrNil(s.LastError),
		LastNotify:  s.LastNotify,
		ExpireAt:    s.ExpireAt,
		CreateTime:  s.CreateTime,
		UpdateTime:  s.UpdateTime,
	}
	var existing model.EventSubscription
	err := r.db.Where("device_id = ? AND kind = ?", s.DeviceID, s.Kind).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := r.db.Create(m).Error; err != nil {
			return err
		}
		s.ID = m.ID
		return nil
	}
	if err != nil {
		return err
	}
	return r.db.Model(&model.EventSubscription{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"protocol":     m.Protocol,
		"enabled":      m.Enabled,
		"cycle_sec":    m.CycleSec,
		"interval_sec": m.IntervalSec,
		"remote_id":    m.RemoteID,
		"status":       m.Status,
		"last_error":   m.LastError,
		"expire_at":    m.ExpireAt,
		"update_time":  m.UpdateTime,
	}).Error
}

func (r *EventRepository) GetSubscription(deviceID int64, kind string) (*event.Subscription, error) {
	var m model.EventSubscription
	err := r.db.Where("device_id = ? AND kind = ?", deviceID, kind).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toSubscription(&m), nil
}

func (r *EventRepository) ListSubscriptions(deviceID int64) ([]*event.Subscription, error) {
	var ms []model.EventSubscription
	if err := r.db.Where("device_id = ?", deviceID).Order("kind ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*event.Subscription, 0, len(ms))
	for i := range ms {
		out = append(out, toSubscription(&ms[i]))
	}
	return out, nil
}

func (r *EventRepository) TouchSubscriptionNotify(deviceID int64, kind string, ts int64) error {
	return r.db.Model(&model.EventSubscription{}).Where("device_id = ? AND kind = ?", deviceID, kind).
		Update("last_notify", ts).Error
}

// ListRenewDue 返回 enabled 且 expire_at 落在 (0, nowMs+leadMs] 的订阅（待续订）。
func (r *EventRepository) ListRenewDue(nowMs, leadMs int64) ([]*event.Subscription, error) {
	var ms []model.EventSubscription
	if err := r.db.Where("enabled = ? AND expire_at > 0 AND expire_at <= ?", true, nowMs+leadMs).
		Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*event.Subscription, 0, len(ms))
	for i := range ms {
		out = append(out, toSubscription(&ms[i]))
	}
	return out, nil
}

func (r *EventRepository) ListEvents(f event.Filter) ([]*event.Event, int64, error) {
	q := r.db.Model(&model.Event{})
	q = applyEventFilter(q, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var ms []model.Event
	if err := q.Order(orderClause(f, "occurred_at")).Offset((f.Page - 1) * f.Count).Limit(f.Count).Find(&ms).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*event.Event, 0, len(ms))
	for i := range ms {
		out = append(out, toEvent(&ms[i]))
	}
	r.fillEventNames(out)
	return out, total, nil
}

func (r *EventRepository) ListAlarms(f event.Filter) ([]*event.Alarm, int64, error) {
	q := r.db.Model(&model.Alarm{})
	q = applyAlarmFilter(q, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var ms []model.Alarm
	if err := q.Order(orderClause(f, "alarm_time")).Offset((f.Page - 1) * f.Count).Limit(f.Count).Find(&ms).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*event.Alarm, 0, len(ms))
	for i := range ms {
		out = append(out, toAlarm(&ms[i]))
	}
	r.fillAlarmNames(out)
	return out, total, nil
}

func (r *EventRepository) UpdateAlarmDisposal(id int64, status, handledBy, remark string, handledAt int64) error {
	return r.db.Model(&model.Alarm{}).Where("id = ?", id).Updates(map[string]any{
		"status":     status,
		"handled_by": strPtrOrNil(handledBy),
		"remark":     strPtrOrNil(remark),
		"handled_at": handledAt,
	}).Error
}

// fillEventNames 批量补全设备/通道可读名称（内码 → 名称），避免前端展示内码。
func (r *EventRepository) fillEventNames(list []*event.Event) {
	if len(list) == 0 {
		return
	}
	dc := make([]string, 0, len(list))
	cc := make([]string, 0, len(list))
	for _, e := range list {
		dc = append(dc, e.DeviceInternalCode)
		cc = append(cc, e.ChannelInternalCode)
	}
	dm := r.nameMap(&model.Device{}, dc)
	cm := r.nameMap(&model.Channel{}, cc)
	for _, e := range list {
		e.DeviceName = dm[e.DeviceInternalCode]
		e.ChannelName = cm[e.ChannelInternalCode]
	}
}

func (r *EventRepository) fillAlarmNames(list []*event.Alarm) {
	if len(list) == 0 {
		return
	}
	dc := make([]string, 0, len(list))
	cc := make([]string, 0, len(list))
	for _, a := range list {
		dc = append(dc, a.DeviceInternalCode)
		cc = append(cc, a.ChannelInternalCode)
	}
	dm := r.nameMap(&model.Device{}, dc)
	cm := r.nameMap(&model.Channel{}, cc)
	for _, a := range list {
		a.DeviceName = dm[a.DeviceInternalCode]
		a.ChannelName = cm[a.ChannelInternalCode]
	}
}

// nameMap 按 internal_code 批量取 name（空/缺失的跳过）。
func (r *EventRepository) nameMap(m any, codes []string) map[string]string {
	out := map[string]string{}
	if len(codes) == 0 {
		return out
	}
	var rows []struct {
		InternalCode string `gorm:"column:internal_code"`
		Name         string `gorm:"column:name"`
	}
	if err := r.db.Model(m).Select("internal_code, name").Where("internal_code IN ?", codes).Scan(&rows).Error; err != nil {
		return out
	}
	for _, x := range rows {
		out[x.InternalCode] = x.Name
	}
	return out
}

// orderClause 按 Filter.Order 生成排序：asc=最早在前，其它=最新在前（默认）。
func orderClause(f event.Filter, timeCol string) string {
	if strings.EqualFold(f.Order, "asc") {
		return timeCol + " ASC, id ASC"
	}
	return timeCol + " DESC, id DESC"
}

func applyEventFilter(q *gorm.DB, f event.Filter) *gorm.DB {
	if f.DeviceID > 0 {
		q = q.Where("device_id = ?", f.DeviceID)
	}
	if f.ChannelID > 0 {
		q = q.Where("channel_id = ?", f.ChannelID)
	}
	if f.EventType != "" {
		q = q.Where("event_type = ?", f.EventType)
	}
	if f.Severity != "" {
		q = q.Where("severity = ?", f.Severity)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.StartMs > 0 {
		q = q.Where("occurred_at >= ?", f.StartMs)
	}
	if f.EndMs > 0 {
		q = q.Where("occurred_at <= ?", f.EndMs)
	}
	return q
}

func applyAlarmFilter(q *gorm.DB, f event.Filter) *gorm.DB {
	if f.DeviceID > 0 {
		q = q.Where("device_id = ?", f.DeviceID)
	}
	if f.ChannelID > 0 {
		q = q.Where("channel_id = ?", f.ChannelID)
	}
	if f.EventType != "" {
		q = q.Where("alarm_code = ?", f.EventType)
	}
	if f.Severity != "" {
		q = q.Where("severity = ?", f.Severity)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.StartMs > 0 {
		q = q.Where("alarm_time >= ?", f.StartMs)
	}
	if f.EndMs > 0 {
		q = q.Where("alarm_time <= ?", f.EndMs)
	}
	return q
}

func toEvent(m *model.Event) *event.Event {
	e := &event.Event{
		ID: m.ID, EventID: m.EventID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
		EventType: m.EventType, Severity: m.Severity, Status: m.Status,
		OccurredAt: m.OccurredAt, ReceivedAt: m.ReceivedAt,
		DeviceInternalCode: m.DeviceInternalCode, ChannelInternalCode: m.ChannelInternalCode,
		Source: m.Source, CreateTime: m.CreateTime,
	}
	if m.BBoxJSON != nil {
		e.BBoxJSON = *m.BBoxJSON
	}
	if m.ImageURL != nil {
		e.ImageURL = *m.ImageURL
	}
	if m.RawJSON != nil {
		e.RawJSON = *m.RawJSON
	}
	return e
}

func toAlarm(m *model.Alarm) *event.Alarm {
	a := &event.Alarm{
		ID: m.ID, EventID: m.EventID, DeviceID: m.DeviceID, ChannelID: m.ChannelID,
		AlarmCode: m.AlarmCode, AlarmTime: m.AlarmTime,
		DeviceInternalCode: m.DeviceInternalCode, ChannelInternalCode: m.ChannelInternalCode,
		Longitude: m.Longitude, Latitude: m.Latitude,
		Status: m.Status, HandledAt: zeroOr(m.HandledAt), CreateTime: m.CreateTime,
	}
	if m.Severity != nil {
		a.Severity = *m.Severity
	}
	if m.BBoxJSON != nil {
		a.BBoxJSON = *m.BBoxJSON
	}
	if m.HandledBy != nil {
		a.HandledBy = *m.HandledBy
	}
	if m.Remark != nil {
		a.Remark = *m.Remark
	}
	return a
}

func toSubscription(m *model.EventSubscription) *event.Subscription {
	s := &event.Subscription{
		ID: m.ID, DeviceID: m.DeviceID, Protocol: m.Protocol, Kind: m.Kind,
		Enabled: m.Enabled, CycleSec: m.CycleSec, IntervalSec: m.IntervalSec,
		Status: m.Status, LastNotify: m.LastNotify, ExpireAt: m.ExpireAt,
		CreateTime: m.CreateTime, UpdateTime: m.UpdateTime,
	}
	if m.RemoteID != nil {
		s.RemoteID = *m.RemoteID
	}
	if m.LastError != nil {
		s.LastError = *m.LastError
	}
	return s
}

func zeroOr(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
