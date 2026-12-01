package main

import (
	"context"

	onvifapp "zweb-server/internal/application/onvif"
	previewapp "zweb-server/internal/application/preview"
	recordapp "zweb-server/internal/application/record"
	"zweb-server/internal/domain/event"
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

// previewLiveAdapter 用预览服务实现录制所需的取流能力：确保 GB 流在 ZMS 上常驻并返回 RTSP。
type previewLiveAdapter struct {
	svc *previewapp.Service
}

func (a previewLiveAdapter) EnsureLive(ctx context.Context, channelID int64) (string, error) {
	res, err := a.svc.Start(ctx, channelID, "")
	if err != nil {
		return "", err
	}
	return res.URLs["rtsp"], nil
}

func (a previewLiveAdapter) StopLive(ctx context.Context, channelID int64) error {
	return a.svc.Stop(ctx, channelID, "")
}

func (a previewLiveAdapter) AliveStreams(ctx context.Context) (map[string]bool, error) {
	return a.svc.AliveStreams(ctx)
}

func (a previewLiveAdapter) HasSession(channelID int64) bool {
	return a.svc.HasSession(channelID)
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
