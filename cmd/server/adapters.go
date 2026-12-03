package main

import (
	"context"
	"errors"
	"strconv"

	catalogapp "zweb-server/internal/application/catalog"
	controlapp "zweb-server/internal/application/control"
	gbconfigapp "zweb-server/internal/application/gbconfig"
	onvifapp "zweb-server/internal/application/onvif"
	previewapp "zweb-server/internal/application/preview"
	recordapp "zweb-server/internal/application/record"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/domain/gbcode"
	"zweb-server/internal/infrastructure/storageclient"
)

// onvifAccessAdapter 把 ONVIF 接入服务适配为 access 包所需的能力子集。
type onvifAccessAdapter struct {
	svc *onvifapp.Service
}

func (a onvifAccessAdapter) SyncDevice(ctx context.Context, deviceID int64) error {
	_, err := a.svc.Sync(ctx, deviceID)
	return err
}

func (a onvifAccessAdapter) SetEventSubscription(ctx context.Context, deviceID int64, kind string, enabled bool) (*event.Subscription, error) {
	return a.svc.SetEventSubscription(ctx, deviceID, kind, enabled)
}

// onvifPreviewAdapter 把 ONVIF 接入服务适配为 preview 所需的取流地址能力。
type onvifPreviewAdapter struct {
	svc *onvifapp.Service
}

func (a onvifPreviewAdapter) StreamURI(ctx context.Context, deviceID int64, profileToken string) (string, error) {
	return a.svc.StreamURI(ctx, deviceID, profileToken)
}

// onvifControlAdapter 把 ONVIF 服务适配为 control 包所需的云台/预置位能力。
type onvifControlAdapter struct {
	svc *onvifapp.Service
}

func (a onvifControlAdapter) MovePTZ(ctx context.Context, deviceID int64, profileToken string, panX, panY, zoom float64) error {
	return a.svc.MovePTZ(ctx, deviceID, profileToken, panX, panY, zoom)
}

func (a onvifControlAdapter) StopPTZ(ctx context.Context, deviceID int64, profileToken string) error {
	return a.svc.StopPTZ(ctx, deviceID, profileToken)
}

func (a onvifControlAdapter) ListPresets(ctx context.Context, deviceID int64, profileToken string) ([]controlapp.Preset, error) {
	list, err := a.svc.ListPresets(ctx, deviceID, profileToken)
	if err != nil {
		return nil, err
	}
	out := make([]controlapp.Preset, 0, len(list))
	for _, p := range list {
		out = append(out, controlapp.Preset{ID: p.ID, Name: p.Name})
	}
	return out, nil
}

func (a onvifControlAdapter) SetPreset(ctx context.Context, deviceID int64, profileToken string, presetNo int, name string) (*controlapp.Preset, error) {
	token, err := a.svc.SetPreset(ctx, deviceID, profileToken, name, strconv.Itoa(presetNo))
	if err != nil {
		return nil, err
	}
	return &controlapp.Preset{ID: token, Name: name}, nil
}

func (a onvifControlAdapter) GotoPreset(ctx context.Context, deviceID int64, profileToken, presetID string) error {
	return a.svc.GotoPreset(ctx, deviceID, profileToken, presetID)
}

func (a onvifControlAdapter) RemovePreset(ctx context.Context, deviceID int64, profileToken, presetID string) error {
	return a.svc.RemovePreset(ctx, deviceID, profileToken, presetID)
}

// previewLiveAdapter 用预览服务实现录制所需的取流能力：确保 GB 流在 ZMS 上常驻并返回 RTSP。
type previewLiveAdapter struct {
	svc *previewapp.Service
}

func (a previewLiveAdapter) EnsureLive(ctx context.Context, channelID int64) (string, error) {
	return a.svc.EnsureRecording(ctx, channelID)
}

func (a previewLiveAdapter) StopLive(ctx context.Context, channelID int64) error {
	return a.svc.ReleaseRecording(ctx, channelID)
}

func (a previewLiveAdapter) AliveStreams(ctx context.Context) (map[string]bool, error) {
	return a.svc.AliveStreams(ctx)
}

func (a previewLiveAdapter) HasSession(channelID int64) bool {
	return a.svc.HasSession(channelID)
}

// catalogAutomountAdapter 把目录服务 + 国标配置服务适配为 access 所需的自动挂载能力。
type catalogAutomountAdapter struct {
	catalog *catalogapp.Service
}

func (a catalogAutomountAdapter) AutoMountEnabled() (bool, error) {
	return a.catalog.AutoMountEnabled()
}

func (a catalogAutomountAdapter) EnsureMountChannel(civilCode string, channelID int64) error {
	return a.catalog.EnsureMountChannel(civilCode, channelID)
}

// gbCodeAllocatorAdapter 用平台国标编号前缀 + 序号表为无码设备分配国标码。
type gbCodeAllocatorAdapter struct {
	cfg *gbconfigapp.Service
	seq gbcode.SeqRepository
}

func (a gbCodeAllocatorAdapter) NextDeviceGBCode() (string, error) {
	c, err := a.cfg.Get()
	if err != nil {
		return "", err
	}
	if c == nil || len(c.DeviceID) < 10 || !gbcode.IsDigits(c.DeviceID[:10]) {
		return "", errors.New("国标 SIP 平台编码未配置")
	}
	prefix := c.DeviceID[:10]
	seq, err := a.seq.NextSeq(prefix + gbcode.TypeCamera + "0")
	if err != nil {
		return "", err
	}
	return gbcode.New(prefix, gbcode.TypeCamera, "0", seq), nil
}

// storageAdapter 把 ZCS 客户端适配为 record.StorageClient（转换任务列表类型）。
type storageAdapter struct {
	c *storageclient.ZCSClient
}

func newStorageAdapter(c *storageclient.ZCSClient) storageAdapter { return storageAdapter{c: c} }

func (a storageAdapter) RecordStart(ctx context.Context, ip string, httpPort int, secret, channel, pullURL string) error {
	return a.c.RecordStart(ctx, ip, httpPort, secret, channel, pullURL)
}

func (a storageAdapter) RecordStop(ctx context.Context, ip string, httpPort int, secret, channel string) error {
	return a.c.RecordStop(ctx, ip, httpPort, secret, channel)
}

func (a storageAdapter) RecordList(ctx context.Context, ip string, httpPort int, secret string) ([]recordapp.StorageTask, error) {
	tasks, err := a.c.RecordList(ctx, ip, httpPort, secret)
	if err != nil {
		return nil, err
	}
	out := make([]recordapp.StorageTask, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, recordapp.StorageTask{Channel: t.Channel, Recording: t.Recording, Online: t.Online})
	}
	return out, nil
}

func (a storageAdapter) RecordDelete(ctx context.Context, ip string, httpPort int, secret string, slots []uint32) (int, error) {
	return a.c.RecordDelete(ctx, ip, httpPort, secret, slots)
}

func (a storageAdapter) RecordDeleteObjects(ctx context.Context, ip string, httpPort int, secret string, objects []int64) (int, error) {
	return a.c.RecordDeleteObjects(ctx, ip, httpPort, secret, objects)
}

func (a storageAdapter) RecordQuery(ctx context.Context, ip string, httpPort int, secret, channel string, fromMs, toMs int64) ([]recordapp.StorageSegment, error) {
	segs, err := a.c.RecordQuery(ctx, ip, httpPort, secret, channel, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	out := make([]recordapp.StorageSegment, 0, len(segs))
	for _, s := range segs {
		out = append(out, recordapp.StorageSegment{
			Channel: s.Channel, SlotID: s.Slot, ObjectID: s.Object, Format: s.Format,
			Locator: s.Locator, StartMs: s.StartMs, EndMs: s.EndMs, SizeBytes: s.SizeBytes,
		})
	}
	return out, nil
}

func (a storageAdapter) PlaybackStart(ctx context.Context, ip string, httpPort int, secret, channel string, slot uint32, objectID int64, startMs int64) (string, string, error) {
	return a.c.PlaybackStart(ctx, ip, httpPort, secret, channel, slot, objectID, startMs)
}

func (a storageAdapter) PlaybackStop(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	return a.c.PlaybackStop(ctx, ip, httpPort, secret, app, stream)
}
