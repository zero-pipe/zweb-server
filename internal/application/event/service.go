// Package event 事件与报警查询/处置应用服务。
package event

import (
	"context"
	"errors"
	"time"

	"zweb-server/internal/domain/event"
)

var ErrAlarmNotFound = errors.New("报警不存在")

const timeLayout = "2006-01-02 15:04:05"

// Service 事件/报警应用服务（只读 + 报警处置）。
type Service struct {
	repo event.Repository
	now  func() time.Time
}

func NewService(repo event.Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// ListEvents 分页事件。
func (s *Service) ListEvents(ctx context.Context, f event.Filter) ([]*event.Event, int64, error) {
	normalize(&f)
	return s.repo.ListEvents(f)
}

// ListAlarms 分页报警。
func (s *Service) ListAlarms(ctx context.Context, f event.Filter) ([]*event.Alarm, int64, error) {
	normalize(&f)
	return s.repo.ListAlarms(f)
}

// EventTypes 事件类型列表。
func (s *Service) EventTypes(ctx context.Context) ([]*event.Type, error) {
	return s.repo.ListEventTypes()
}

// DisposeAlarm 报警处置。
func (s *Service) DisposeAlarm(ctx context.Context, id int64, status, handledBy, remark string) error {
	if status == "" {
		status = event.AlarmHandled
	}
	return s.repo.UpdateAlarmDisposal(id, status, handledBy, remark, s.now().UnixMilli())
}

func normalize(f *event.Filter) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.Count <= 0 || f.Count > 200 {
		f.Count = 20
	}
}
