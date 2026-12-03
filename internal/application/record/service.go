// Package record 录制与云端录像应用服务（E 切片）。
// 设备维度连续录制：对设备全部视频通道，先把 GB 流常驻推入 ZMS（复用预览链路），
// 再让 ZCS 从 ZMS 拉 RTSP 连续落 PS。看护器按 ZCS record/list 对齐任务、回写录像状态。
// application 只依赖 domain/* + 注入的接口（infra 实现）。
package record

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/domain/port"
	domainrecord "zweb-server/internal/domain/record"
)

// 对账补录窗口：回看最近 6 小时，按 1 小时切片查询 ZCS record/query，
// 兜底 webhook 丢失（平台宕机/升级期间封口的片段）。切片可避免单次查询被
// ZCS 的 256 条上限截断。
const (
	backfillLookbackMs = 6 * 3600 * 1000
	backfillSliceMs    = 3600 * 1000
)

var (
	ErrDeviceNotFound = errors.New("设备不存在")
	ErrNoStorageNode  = errors.New("无在线的存储节点")
	// ErrDeviceStoragePlayback 设备本地存储回放分发失败（未实现该协议或不支持）。
	ErrDeviceStoragePlayback = errors.New("该设备使用本地存储，暂不支持设备录像回放")
)

// DevicePlayback 设备侧（NVR 本地存储）录像查询/回放能力（application/playback.Service 实现，
// 由 cmd/server 注入；未注入时设备来源回放返回 ErrDeviceStoragePlayback）。
type DevicePlayback interface {
	ListRecords(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, fromMs, toMs int64) ([]port.RecordedSegment, error)
	StartPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding, startMs, endMs int64) (*port.PlaybackStream, error)
	StopPlayback(ctx context.Context, ch *channel.Channel, dev *device.Device, b *device.Binding) error
}

// SegmentProvider 一种存储来源的录像查询/回放提供方（按设备 storage_kind 分发）。
// cloud=平台云端录像（ZCS）；device=设备本地存储（NVR：GB28181 / ONVIF Profile G 已实现，SDK 插件 P2）。
// 客户端不感知来源：只按通道+时间/片段标识请求，由 record.Service 反查设备来源后分发。
type SegmentProvider interface {
	Source() string
	List(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error)
	Start(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs int64) (*PlaybackResult, error)
	Stop(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID int64) error
}

// cloudProvider 云端存储提供方：复用连续录制（ZCS）+ zws_cloud_record 回放逻辑。
type cloudProvider struct{ s *Service }

func (cloudProvider) Source() string { return device.StorageCloud }

func (p cloudProvider) List(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error) {
	return p.s.listCloud(ctx, ch, dev, fromMs, toMs)
}

func (p cloudProvider) Start(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs int64) (*PlaybackResult, error) {
	return p.s.startCloud(ctx, ch, dev, segmentID, startMs)
}

func (p cloudProvider) Stop(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID int64) error {
	return p.s.stopCloud(ctx, ch, dev, segmentID)
}

// deviceProvider 设备本地存储提供方（NVR 硬盘等）：经 DevicePlayback（application/playback）
// 按接入协议分发到 GB28181 / ONVIF(Profile G) / SDK 插件驱动。
type deviceProvider struct {
	devices device.Repository
	pb      DevicePlayback
}

func (deviceProvider) Source() string { return device.StorageDevice }

func (p deviceProvider) List(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error) {
	if p.pb == nil {
		return nil, ErrDeviceStoragePlayback
	}
	b, err := p.devices.GetBindingByDevice(dev.ID)
	if err != nil {
		return nil, err
	}
	segs, err := p.pb.ListRecords(ctx, ch, dev, b, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	out := make([]CloudSegment, 0, len(segs))
	for _, s := range segs {
		// 设备片段不落平台库：以片段结束时间（epoch 毫秒，正数）作不透明标识，
		// 客户端原样回传、起播时反解结束时间。按通道已先分发存储来源，不会与云端自增 id 混淆。
		out = append(out, CloudSegment{
			ID: s.EndMs, StartMs: s.StartMs, EndMs: s.EndMs,
			DurationMs: s.DurationMs, SizeBytes: s.SizeBytes,
		})
	}
	return &CloudRecordResult{ChannelID: ch.ID, ChannelKey: liveStream(dev, ch), Segments: out}, nil
}

func (p deviceProvider) Start(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs int64) (*PlaybackResult, error) {
	if p.pb == nil {
		return nil, ErrDeviceStoragePlayback
	}
	endMs := segmentID
	if endMs <= startMs {
		return nil, errors.New("录像片段标识无效")
	}
	b, err := p.devices.GetBindingByDevice(dev.ID)
	if err != nil {
		return nil, err
	}
	st, err := p.pb.StartPlayback(ctx, ch, dev, b, startMs, endMs)
	if err != nil {
		return nil, err
	}
	url := st.URLs["rtsp"]
	if url == "" {
		for _, u := range st.URLs {
			url = u
			break
		}
	}
	if url == "" {
		return nil, errors.New("回放地址为空")
	}
	return &PlaybackResult{URL: url, StartMs: startMs, DurationMs: endMs - startMs}, nil
}

// Stop 停止设备侧回放（幂等）。
func (p deviceProvider) Stop(ctx context.Context, ch *channel.Channel, dev *device.Device, _ int64) error {
	if p.pb == nil {
		return nil
	}
	b, err := p.devices.GetBindingByDevice(dev.ID)
	if err != nil {
		return err
	}
	return p.pb.StopPlayback(ctx, ch, dev, b)
}

// LiveStreamer 预览取流编排（preview.Service 适配）。返回 ZMS RTSP 地址供 ZCS 拉流录制。
type LiveStreamer interface {
	EnsureLive(ctx context.Context, channelID int64) (rtspURL string, err error)
	StopLive(ctx context.Context, channelID int64) error
	// AliveStreams 返回 ZMS 上当前有数据的流名集合（判断源流是否真实存活）。
	AliveStreams(ctx context.Context) (map[string]bool, error)
	// HasSession 本进程是否已跟踪该通道会话（重启后需重建以恢复媒体会话与单一受控流）。
	HasSession(channelID int64) bool
}

// StorageTask ZCS 当前录制任务。
type StorageTask struct {
	Channel   string
	Recording bool
	Online    bool
}

// StorageClient ZCS 录制控制面（infrastructure/storageclient 适配）。
type StorageClient interface {
	RecordStart(ctx context.Context, ip string, httpPort int, secret, channel, pullURL string) error
	RecordStop(ctx context.Context, ip string, httpPort int, secret, channel string) error
	RecordList(ctx context.Context, ip string, httpPort int, secret string) ([]StorageTask, error)
	// RecordDelete 删除录像槽，返回实际删除槽数（正在播放/未封口的槽不删）。
	RecordDelete(ctx context.Context, ip string, httpPort int, secret string, slots []uint32) (int, error)
	// RecordDeleteObjects 按对象 id 删除录像对象，返回实际删除数（不受槽位回收复用影响）。
	RecordDeleteObjects(ctx context.Context, ip string, httpPort int, secret string, objects []int64) (int, error)
	// RecordQuery 查询某通道 [fromMs, toMs] 内已封口段（对账补录 / 解析对象 id 用）。
	RecordQuery(ctx context.Context, ip string, httpPort int, secret, channel string, fromMs, toMs int64) ([]StorageSegment, error)
	// PlaybackStart 打开回放 VOD 源，返回 app/stream（新 ZCS 下 HTTP-FLV 出流前必须先打开）。
	// objectID>0 时按对象定位，否则回退按槽号。
	PlaybackStart(ctx context.Context, ip string, httpPort int, secret, channel string, slot uint32, objectID int64, startMs int64) (app, stream string, err error)
	// PlaybackStop 关闭回放 VOD 源，释放该 app/stream 占用的源（不关闭会泄漏源）。
	PlaybackStop(ctx context.Context, ip string, httpPort int, secret, app, stream string) error
}

// StorageSegment ZCS record/query 返回的已封口段（PS 用 slot，MP4/fMP4 用 object/locator）。
type StorageSegment struct {
	Channel   string
	SlotID    int64
	ObjectID  int64
	Format    int
	Locator   string
	StartMs   int64
	EndMs     int64
	SizeBytes int64
}

// RecordObjectEvent ZCS 封口回调载荷（on_record_object）。
//
// 新 ZCS 统一发 on_record_object（PS/MP4/fMP4 同一事件），字段为
// channel/format/locator/...；本平台只做 PS，format 缺省(0)按 PS 处理，
// 槽位号从 locator（"slot:<id>"）解析。Slot/FilePath/IP 为兼容旧 on_record_ps。
type RecordObjectEvent struct {
	Channel    string `json:"channel"`
	Format     int    `json:"format"`
	Locator    string `json:"locator"`
	StartTime  int64  `json:"startTime"`
	EndTime    int64  `json:"endTime"`
	DurationMs int64  `json:"durationMs"`
	FileSize   int64  `json:"fileSize"`
	Status     int    `json:"status"`
	NodeID     string `json:"mediaServerId"`

	// 旧 on_record_ps 兼容字段（新 ZCS 不再发送）。
	Slot     int64  `json:"slot"`
	FilePath string `json:"filePath"`
	IP       string `json:"ip"`
}

// DeviceRecordView 设备录制列表项（按设备维度）。
type DeviceRecordView struct {
	DeviceID       int64  `json:"deviceId"`
	DeviceName     string `json:"deviceName"`
	GBCode         string `json:"gbCode"`
	Online         bool   `json:"online"`
	ChannelCount   int    `json:"channelCount"`
	RecordingCount int    `json:"recordingCount"`
	Added          bool   `json:"added"`
	State          string `json:"state"` // not_added | recording | stopped
}

// ChannelRecordView 设备下通道录像状态（展开用）。
type ChannelRecordView struct {
	ChannelID   int64  `json:"channelId"`
	ChannelName string `json:"channelName"`
	ChannelKey  string `json:"channelKey"`
	Online      bool   `json:"online"`
	RecState    int    `json:"recState"`
}

// CloudSegment 云端录像片段（回放用）。
type CloudSegment struct {
	ID         int64 `json:"id"`
	SlotID     int64 `json:"slotId"`
	StartMs    int64 `json:"startMs"`
	EndMs      int64 `json:"endMs"`
	DurationMs int64 `json:"durationMs"`
	SizeBytes  int64 `json:"sizeBytes"`
}

// CloudRecordResult 云端录像查询结果（含回放基址）。
type CloudRecordResult struct {
	ChannelID  int64          `json:"channelId"`
	ChannelKey string         `json:"channelKey"`
	PlayBase   string         `json:"playBase"` // 例 http://ip:port/playback/<key>，前端拼 _<slot>.flv?start=&end=
	Segments   []CloudSegment `json:"segments"`
}

// Service 录制应用服务。
type Service struct {
	plans    domainrecord.Repository
	devices  device.Repository
	channels channel.Repository
	nodes    domainmedia.Repository
	live     LiveStreamer
	store    StorageClient

	mu         sync.Mutex // 串行化 enable/disable/reconcile，避免重复下发
	backfillMu sync.Mutex // 串行化对账补录，避免多轮并发叠加

	playMu       sync.Mutex                // 保护 playSessions
	playSessions map[int64]playbackSession // 片段id(segmentId) -> 已打开的回放源（供 stop 精确关闭）

	providers map[string]SegmentProvider // storage_kind -> 提供方
}

// playbackSession 记录某片段当前已打开的回放 VOD 源。按 segmentId 索引而非通道，
// 使切段时“停旧段、起新段”两个并发请求互不误伤（若按通道索引，stop 可能关掉刚起的新源）。
type playbackSession struct {
	channelID int64
	app       string
	stream    string
}

func NewService(plans domainrecord.Repository, devices device.Repository, channels channel.Repository, nodes domainmedia.Repository, live LiveStreamer, store StorageClient, pb DevicePlayback) *Service {
	s := &Service{plans: plans, devices: devices, channels: channels, nodes: nodes, live: live, store: store,
		playSessions: make(map[int64]playbackSession)}
	s.providers = map[string]SegmentProvider{
		device.StorageCloud:  cloudProvider{s: s},
		device.StorageDevice: deviceProvider{devices: devices, pb: pb},
	}
	return s
}

// providerFor 按设备存储来源选择回放提供方；未知/空按云端（历史设备默认行为）。
func (s *Service) providerFor(dev *device.Device) SegmentProvider {
	if dev != nil {
		if p, ok := s.providers[dev.StorageKind]; ok {
			return p
		}
	}
	return s.providers[device.StorageCloud]
}

// loadChannelDevice 载入通道及其设备（回放分发前统一校验归属）。
func (s *Service) loadChannelDevice(channelID int64) (*channel.Channel, *device.Device, error) {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil {
		return nil, nil, err
	}
	if ch == nil {
		return nil, nil, errors.New("通道不存在")
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil {
		return nil, nil, err
	}
	if dev == nil {
		return nil, nil, ErrDeviceNotFound
	}
	return ch, dev, nil
}

// ListDevices 设备录制总览。
func (s *Service) ListDevices(_ context.Context) ([]*DeviceRecordView, error) {
	summaries, _, err := s.devices.ListDevices(1, 10000, "", "", "", "")
	if err != nil {
		return nil, err
	}
	plans, err := s.plans.ListPlans()
	if err != nil {
		return nil, err
	}
	planByDev := make(map[int64]bool, len(plans))
	for _, p := range plans {
		planByDev[p.DeviceID] = p.Enabled
	}
	chans, err := s.plans.ListAllPlanChannels()
	if err != nil {
		return nil, err
	}
	recByDev := make(map[int64]int)
	for _, c := range chans {
		if c.RecState == domainrecord.RecStateRecording {
			recByDev[c.DeviceID]++
		}
	}

	out := make([]*DeviceRecordView, 0, len(summaries))
	for _, sm := range summaries {
		if sm.Device == nil {
			continue
		}
		added := planByDev[sm.Device.ID]
		rec := recByDev[sm.Device.ID]
		state := "not_added"
		if added {
			if rec > 0 {
				state = "recording"
			} else {
				state = "stopped"
			}
		}
		out = append(out, &DeviceRecordView{
			DeviceID: sm.Device.ID, DeviceName: sm.Device.Name, GBCode: sm.Device.GBCode,
			Online: sm.Device.Online, ChannelCount: sm.ChannelCount,
			RecordingCount: rec, Added: added, State: state,
		})
	}
	return out, nil
}

// DeviceChannels 某设备的通道录像状态（展开行用）。
// 已开启录制：以录制计划通道为准（含流标识与录像状态）；
// 未开启：回退为该设备的视频通道（录像状态=未录制，流标识与开启后一致），
// 与页面契约「展开行列出该设备各视频通道」一致——任何协议（GB/ONVIF）同步出通道即可见。
func (s *Service) DeviceChannels(_ context.Context, deviceID int64) ([]*ChannelRecordView, error) {
	plan, err := s.plans.GetPlanByDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return s.deviceVideoChannels(deviceID)
	}
	chs, err := s.plans.ListPlanChannels(plan.ID)
	if err != nil {
		return nil, err
	}
	out := make([]*ChannelRecordView, 0, len(chs))
	for _, c := range chs {
		name := ""
		online := false
		if ch, e := s.channels.GetChannel(c.ChannelID); e == nil && ch != nil {
			name, online = ch.Name, ch.Online
		}
		out = append(out, &ChannelRecordView{
			ChannelID: c.ChannelID, ChannelName: name, ChannelKey: c.ChannelKey,
			Online: online, RecState: c.RecState,
		})
	}
	return out, nil
}

// deviceVideoChannels 未开启录制时展开行展示设备全部视频通道（录像状态=未录制）。
func (s *Service) deviceVideoChannels(deviceID int64) ([]*ChannelRecordView, error) {
	dev, err := s.devices.GetDevice(deviceID)
	if err != nil {
		return nil, err
	}
	if dev == nil {
		return nil, ErrDeviceNotFound
	}
	chs, _, err := s.channels.ListChannels(deviceID, 1, 10000, "")
	if err != nil {
		return nil, err
	}
	out := make([]*ChannelRecordView, 0, len(chs))
	for _, ch := range chs {
		if ch.Kind != channel.KindVideoSensor {
			continue
		}
		out = append(out, &ChannelRecordView{
			ChannelID: ch.ID, ChannelName: ch.Name, ChannelKey: liveStream(dev, ch),
			Online: ch.Online, RecState: domainrecord.RecStateIdle,
		})
	}
	return out, nil
}

// Enable 开启某设备的连续录制（对其全部视频通道）。
func (s *Service) Enable(ctx context.Context, deviceID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dev, err := s.devices.GetDevice(deviceID)
	if err != nil || dev == nil {
		return ErrDeviceNotFound
	}
	node, err := s.pickStorageNode()
	if err != nil {
		return err
	}
	chans, _, err := s.channels.ListChannels(deviceID, 1, 10000, "")
	if err != nil {
		return err
	}

	planChs := make([]*domainrecord.PlanChannel, 0, len(chans))
	var firstErr error
	for _, ch := range chans {
		if ch.Kind != channel.KindVideoSensor {
			continue
		}
		key := liveStream(dev, ch)
		if key == "" {
			continue
		}
		state := domainrecord.RecStateRecording
		rtsp, e := s.live.EnsureLive(ctx, ch.ID)
		if e != nil {
			state = domainrecord.RecStateError
			if firstErr == nil {
				firstErr = fmt.Errorf("通道 %s 取流失败: %w", ch.Name, e)
			}
		} else if e := s.store.RecordStart(ctx, node.IP, node.HTTPPort, node.Secret, key, rtsp); e != nil {
			state = domainrecord.RecStateError
			if firstErr == nil {
				firstErr = fmt.Errorf("通道 %s 启动录制失败: %w", ch.Name, e)
			}
		}
		planChs = append(planChs, &domainrecord.PlanChannel{
			DeviceID: dev.ID, ChannelID: ch.ID, ChannelInternal: ch.InternalCode, ChannelKey: key, RecState: state,
		})
	}

	plan, err := s.plans.UpsertPlan(&domainrecord.Plan{
		DeviceID: dev.ID, DeviceInternal: dev.InternalCode, DeviceGBCode: dev.GBCode, Enabled: true,
	})
	if err != nil {
		return err
	}
	if err := s.plans.ReplacePlanChannels(plan.ID, planChs); err != nil {
		return err
	}
	// 设备加入云端录制后，存储来源统一切换为云端（NVR 不再走设备本地录像属性）。
	// 停止录制不回切（历史云端片段需继续可回放），详见 docs「存储来源与回放路由」。
	if dev.StorageKind != device.StorageCloud {
		if err := s.devices.SetStorageKind(dev.ID, device.StorageCloud); err != nil {
			return err
		}
	}
	return firstErr
}

// Disable 停止某设备的连续录制。
func (s *Service) Disable(ctx context.Context, deviceID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	plan, err := s.plans.GetPlanByDevice(deviceID)
	if err != nil {
		return err
	}
	if plan == nil {
		return nil
	}
	node, _ := s.pickStorageNode()
	chs, err := s.plans.ListPlanChannels(plan.ID)
	if err != nil {
		return err
	}
	for _, c := range chs {
		if node != nil {
			_ = s.store.RecordStop(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey)
		}
		_ = s.live.StopLive(ctx, c.ChannelID)
		_ = s.plans.SetChannelRecState(c.ChannelKey, domainrecord.RecStateIdle)
	}
	return s.plans.SetPlanEnabled(deviceID, false)
}

// Reconcile 看护器单轮：以 ZMS 源流存活为准自愈，并对齐 ZCS 任务、回写录像状态。
func (s *Service) Reconcile(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	plans, err := s.plans.ListPlans()
	if err != nil {
		return
	}
	node, err := s.pickStorageNode()
	if err != nil {
		return // 无存储节点：不处理（状态保持）
	}
	// 源流存活集合：ZMS 不可达则不处理，避免误判导致反复重启取流。
	alive, err := s.live.AliveStreams(ctx)
	if err != nil {
		return
	}
	tasks, err := s.store.RecordList(ctx, node.IP, node.HTTPPort, node.Secret)
	if err != nil {
		return // ZCS 不可达：不误判
	}
	running := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		if t.Recording {
			running[t.Channel] = true
		}
	}

	for _, p := range plans {
		if !p.Enabled {
			continue
		}
		chs, err := s.plans.ListPlanChannels(p.ID)
		if err != nil {
			continue
		}
		for _, c := range chs {
			// 1) 源流不存活，或本进程未跟踪该会话（重启后）：交给预览看护器/EnsureLive 重建，
			//    不再 Stop→Start 主动“掐流”（会连带打断正在观看的预览，且与看护器互相抢流）。
			if !alive[c.ChannelKey] || !s.live.HasSession(c.ChannelID) {
				if _, e := s.live.EnsureLive(ctx, c.ChannelID); e != nil {
					s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateError)
					continue
				}
			}
			// 2) ZCS 无该任务：下发起录。
			if !running[c.ChannelKey] {
				rtsp, e := s.live.EnsureLive(ctx, c.ChannelID)
				if e != nil || s.store.RecordStart(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey, rtsp) != nil {
					s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateError)
					continue
				}
			}
			// 3) 流存活且任务在：正常录制。
			s.setState(c.ChannelKey, c.RecState, domainrecord.RecStateRecording)
		}
	}
}

// setState 仅在状态变化时写库，减少无谓更新。
func (s *Service) setState(channelKey string, cur, want int) {
	if cur == want {
		return
	}
	_ = s.plans.SetChannelRecState(channelKey, want)
}

// ListCloud 云端录像片段查询（web「云端录像」页用，固定查平台 ZCS 云端录像，
// 不按 storage_kind 分发；设备本地存储的录像不在该页管理）。
func (s *Service) ListCloud(ctx context.Context, channelID, fromMs, toMs int64) (*CloudRecordResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	return s.listCloud(ctx, ch, dev, fromMs, toMs)
}

// ListPlayback 客户端回放片段查询：按设备存储来源分发（cloud → ZCS；device → 设备接入协议）。
func (s *Service) ListPlayback(ctx context.Context, channelID, fromMs, toMs int64) (*CloudRecordResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	return s.providerFor(dev).List(ctx, ch, dev, fromMs, toMs)
}

// listCloud 云端录像片段查询（ZCS + zws_cloud_record）。
func (s *Service) listCloud(ctx context.Context, ch *channel.Channel, dev *device.Device, fromMs, toMs int64) (*CloudRecordResult, error) {
	key := liveStream(dev, ch)
	recs, err := s.plans.ListCloudRecords(ch.ID, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	segs := make([]CloudSegment, 0, len(recs))
	for _, r := range recs {
		segs = append(segs, CloudSegment{
			ID: r.ID, SlotID: r.SlotID, StartMs: r.StartMs, EndMs: r.EndMs,
			DurationMs: r.DurationMs, SizeBytes: r.SizeBytes,
		})
	}
	playBase := ""
	if node, e := s.pickStorageNode(); e == nil {
		playBase = fmt.Sprintf("http://%s:%d/playback/%s", node.IP, node.HTTPPort, key)
	}
	return &CloudRecordResult{ChannelID: ch.ID, ChannelKey: key, PlayBase: playBase, Segments: segs}, nil
}

// PlaybackResult 云端回放起播结果：RTSP 地址 + 起播点/剩余时长。
type PlaybackResult struct {
	URL        string `json:"url"`
	StartMs    int64  `json:"startMs"`
	DurationMs int64  `json:"durationMs"`
}

// Playback 按录像片段 + 绝对起播时间生成回放地址（客户端 API 用，校验通道归属）。
// startMs 允许落在片段内任意位置；越界自动收敛到片段边界。
// 按设备存储来源分发：云端（ZCS）或设备本地（NVR；GB28181 / ONVIF 已实现）。客户端只回传不透明的 segmentId。
func (s *Service) Playback(ctx context.Context, channelID, segmentID, startMs int64) (*PlaybackResult, error) {
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return nil, err
	}
	return s.providerFor(dev).Start(ctx, ch, dev, segmentID, startMs)
}

// startCloud 云端片段回放（zws_cloud_record + ZCS VOD 源）。
func (s *Service) startCloud(ctx context.Context, ch *channel.Channel, dev *device.Device, segmentID, startMs int64) (*PlaybackResult, error) {
	rec, err := s.plans.GetCloudRecord(segmentID)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.ChannelID != ch.ID {
		return nil, errors.New("录像片段不存在")
	}
	return s.playbackForRecord(ctx, rec, startMs)
}

// playbackForRecord 生成可播的 RTSP 地址：先让 ZCS 打开该槽位的回放 VOD 源
// （新 ZCS 下不先打开会 404），再用 ZCS 返回的 app/stream 拼 RTSP 地址。
// 回放只走 RTSP（仅 CS 桌面客户端使用）。
func (s *Service) playbackForRecord(ctx context.Context, rec *domainrecord.CloudRecord, startMs int64) (*PlaybackResult, error) {
	if rec.SlotID <= 0 {
		return nil, errors.New("该录像片段无槽位号，暂不支持回放")
	}
	ch, err := s.channels.GetChannel(rec.ChannelID)
	if err != nil || ch == nil {
		return nil, errors.New("通道不存在")
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return nil, ErrDeviceNotFound
	}
	key := liveStream(dev, ch)
	if key == "" {
		return nil, errors.New("设备或通道内码缺失")
	}
	node, err := s.pickStorageNode()
	if err != nil {
		return nil, err
	}
	duration := rec.DurationMs
	if duration <= 0 {
		duration = rec.EndMs - rec.StartMs
	}
	offset := startMs - rec.StartMs
	if offset < 0 {
		offset = 0
	}
	if duration > 0 && offset >= duration {
		offset = duration - 1
	}
	if offset < 0 {
		offset = 0
	}
	remain := duration - offset
	if remain <= 0 {
		remain = duration
	}
	// 以对象身份为准：按“通道+段时间”向 ZCS 实时解析该段当前的对象 id，
	// 避免槽位复用后按旧槽号回放到错误的数据。
	objID, found, err := s.resolveSegmentObject(ctx, node, rec)
	if err != nil {
		return nil, fmt.Errorf("查询存储片段失败: %w", err)
	}
	if !found {
		return nil, errors.New("录像片段已失效（可能已被覆盖或删除）")
	}
	app, stream, err := s.store.PlaybackStart(ctx, node.IP, node.HTTPPort, node.Secret, key,
		uint32(rec.SlotID), objID, offset)
	if err != nil {
		return nil, fmt.Errorf("打开回放源失败: %w", err)
	}
	// 记录本次打开的回放源（按 segmentId 索引），供 PlaybackStop 精确关闭。
	// 同时关闭该通道其它片段残留的旧源：切段时客户端 stop/start 并发，靠服务端兜底，
	// 避免旧源泄漏或多关新源。
	var stale []playbackSession
	s.playMu.Lock()
	for sid, old := range s.playSessions {
		if old.channelID == rec.ChannelID && sid != rec.ID {
			stale = append(stale, old)
			delete(s.playSessions, sid)
		}
	}
	s.playSessions[rec.ID] = playbackSession{channelID: rec.ChannelID, app: app, stream: stream}
	s.playMu.Unlock()
	for _, old := range stale {
		_ = s.store.PlaybackStop(ctx, node.IP, node.HTTPPort, node.Secret, old.app, old.stream)
	}
	// 回放只走 RTSP（仅 CS 桌面客户端使用）；web 端不提供回放入口。
	rtspPort := node.RTSPPort
	if rtspPort <= 0 {
		rtspPort = 8554
	}
	url := fmt.Sprintf("rtsp://%s:%d/%s/%s?start=%d", node.IP, rtspPort, app, stream, offset)
	return &PlaybackResult{URL: url, StartMs: rec.StartMs + offset, DurationMs: remain}, nil
}

// StopPlayback 关闭某片段回放打开的回放源（释放 ZCS 侧资源）。
// 按设备存储来源分发；channelID<=0（旧客户端不带通道）时退回云端按片段关闭。
func (s *Service) StopPlayback(ctx context.Context, channelID, segmentID int64) error {
	if channelID <= 0 {
		return s.stopCloud(ctx, nil, nil, segmentID)
	}
	ch, dev, err := s.loadChannelDevice(channelID)
	if err != nil {
		return err
	}
	return s.providerFor(dev).Stop(ctx, ch, dev, segmentID)
}

// stopCloud 关闭 ZCS 回放 VOD 源。
// segmentID>0 时只关闭该片段对应的源（切段时不会误关新源）；segmentID<=0 时
// 关闭该通道当前任意进行中的回放源（兼容旧客户端不带 segmentId 的 stop）。
func (s *Service) stopCloud(ctx context.Context, ch *channel.Channel, _ *device.Device, segmentID int64) error {
	var channelID int64
	if ch != nil {
		channelID = ch.ID
	}
	s.playMu.Lock()
	var sess playbackSession
	ok := false
	if segmentID > 0 {
		if s2, exists := s.playSessions[segmentID]; exists && (channelID <= 0 || s2.channelID == channelID) {
			sess, ok = s2, true
			delete(s.playSessions, segmentID)
		}
	} else {
		for sid, s2 := range s.playSessions {
			if s2.channelID == channelID {
				sess, ok = s2, true
				delete(s.playSessions, sid)
				break
			}
		}
	}
	s.playMu.Unlock()
	if !ok {
		return nil
	}
	node, err := s.pickStorageNode()
	if err != nil {
		return err
	}
	return s.store.PlaybackStop(ctx, node.IP, node.HTTPPort, node.Secret, sess.app, sess.stream)
}

// resolveSegmentObject 用 ZCS record/query 以“通道 + 段时间”解析该片段当前对应的对象 id。
// 槽号会回收复用、删库会重置，因此对象身份不缓存，而在操作时向权威源（ZCS 盘上数据）实时解析：
//   - found=true：该段仍以同一 start_ms 存在，objID 可信（可能为 0，需回退按槽号）；
//   - found=false：该段已被覆盖/删除（物理数据不存在），调用方应视为“已失效”。
//
// 槽位复用后同一槽号对应的新段起始毫秒必然不同，故按 start_ms 精确匹配不会误配到新段。
func (s *Service) resolveSegmentObject(ctx context.Context, node *domainmedia.StorageNode, rec *domainrecord.CloudRecord) (objID int64, found bool, err error) {
	if rec.ChannelKey == "" {
		return 0, false, errors.New("片段缺少通道标识")
	}
	segs, err := s.store.RecordQuery(ctx, node.IP, node.HTTPPort, node.Secret, rec.ChannelKey, rec.StartMs, rec.EndMs)
	if err != nil {
		return 0, false, err
	}
	for _, seg := range segs {
		if seg.StartMs != rec.StartMs {
			continue
		}
		if rec.SlotID > 0 && seg.SlotID != rec.SlotID {
			continue
		}
		return seg.ObjectID, true, nil
	}
	return 0, false, nil
}

// DeleteCloud 删除云端录像片段（不可恢复）：以对象身份删除 ZCS 存储，成功后才删数据库记录。
// 先用 record/query 解析该段当前对象 id：存在则按对象删除（正在回放/未封口时失败保留并提示稍后重试）；
// 不存在（已被覆盖/删除，例如数据目录重置、槽位回收）则视为已删除，直接清理记录。
func (s *Service) DeleteCloud(ctx context.Context, segmentID int64) error {
	rec, err := s.plans.GetCloudRecord(segmentID)
	if err != nil {
		return err
	}
	if rec == nil {
		return errors.New("录像片段不存在")
	}
	node, err := s.pickStorageNode()
	if err != nil {
		return err
	}
	objID, found, err := s.resolveSegmentObject(ctx, node, rec)
	if err != nil {
		return fmt.Errorf("查询存储片段失败: %w", err)
	}
	if found {
		deleted, err := s.deleteObjectOrSlot(ctx, node, rec, objID)
		if err != nil {
			return fmt.Errorf("删除存储片段失败: %w", err)
		}
		if deleted < 1 {
			return errors.New("删除失败：片段可能正在播放或尚未封口，请稍后重试")
		}
	}
	// found=false：物理数据已不存在，清理平台记录即完成删除。
	if err := s.plans.DeleteCloudRecord(segmentID); err != nil {
		return fmt.Errorf("存储已删除，但记录清理失败: %w", err)
	}
	return nil
}

// deleteObjectOrSlot 优先按对象 id 删除；对象 id 缺失时回退按槽号删除。
func (s *Service) deleteObjectOrSlot(ctx context.Context, node *domainmedia.StorageNode, rec *domainrecord.CloudRecord, objID int64) (int, error) {
	if objID > 0 {
		return s.store.RecordDeleteObjects(ctx, node.IP, node.HTTPPort, node.Secret, []int64{objID})
	}
	if rec.SlotID <= 0 {
		return 0, errors.New("片段缺少槽位号")
	}
	return s.store.RecordDelete(ctx, node.IP, node.HTTPPort, node.Secret, []uint32{uint32(rec.SlotID)})
}

// IngestRecordObject 处理 ZCS on_record_object 封口回调：解析 channel_key 回填 device/channel id 后入库。
// 本平台只录 PS：format 缺省(0)按 PS 处理，非 PS 格式忽略；槽位号从 locator（"slot:<id>"）解析。
func (s *Service) IngestRecordObject(p *RecordObjectEvent) error {
	key := strings.TrimSpace(p.Channel)
	if key == "" {
		return errors.New("缺少 channel")
	}
	if p.Format != 0 && p.Format != domainrecord.FormatPS {
		return nil // 仅处理 PS；MP4/fMP4 不属于本平台录制契约
	}
	slot := p.Slot
	if slot <= 0 {
		slot = parseSlotLocator(p.Locator)
	}
	if slot <= 0 {
		return fmt.Errorf("缺少槽位号（locator=%q 非 slot:<id>）", p.Locator)
	}
	devInt, chInt := splitChannelKey(key)
	var deviceID, channelID int64
	if dev, err := s.devices.GetDeviceByInternalCode(devInt); err == nil && dev != nil {
		deviceID = dev.ID
	}
	if ch, err := s.channels.GetChannelByInternalCode(chInt); err == nil && ch != nil {
		channelID = ch.ID
	}
	status := p.Status
	if status < domainrecord.CloudStatusRecording || status > domainrecord.CloudStatusFragment {
		status = domainrecord.CloudStatusNormal
	}
	duration := p.DurationMs
	if duration <= 0 {
		duration = p.EndTime - p.StartTime
	}
	return s.plans.UpsertCloudRecord(&domainrecord.CloudRecord{
		DeviceID: deviceID, ChannelID: channelID,
		DeviceInternal: devInt, ChannelInternal: chInt, ChannelKey: key,
		SlotID: slot, StartMs: p.StartTime, EndMs: p.EndTime,
		DurationMs: duration, SizeBytes: p.FileSize,
		StorageNodeID: firstNonEmpty(p.NodeID, p.IP), Status: status,
	})
}

// BackfillCloud 对账补录：以 ZCS record/query 为准，把漏收封口回调的已封口 PS 段补进 zws_cloud_record。
// 只插入缺失片段（按 (channel_key, slot_id) 判重），**不覆盖** webhook 已登记的记录
// （status/时长/大小原样保留，避免把"残片"洗成"正常"）；ZCS 不可达时跳过，不阻断看护器。
func (s *Service) BackfillCloud(ctx context.Context) {
	s.backfillMu.Lock()
	defer s.backfillMu.Unlock()

	node, err := s.pickStorageNode()
	if err != nil {
		return // 无在线存储节点：下一轮再试
	}
	plans, err := s.plans.ListPlans()
	if err != nil {
		return
	}
	now := time.Now().UnixMilli()
	from := now - backfillLookbackMs
	for _, p := range plans {
		if !p.Enabled {
			continue
		}
		chs, err := s.plans.ListPlanChannels(p.ID)
		if err != nil {
			continue
		}
		for _, c := range chs {
			devInt, chInt := splitChannelKey(c.ChannelKey)
			for t := from; t < now; t += backfillSliceMs {
				end := t + backfillSliceMs
				if end > now {
					end = now
				}
				segs, err := s.store.RecordQuery(ctx, node.IP, node.HTTPPort, node.Secret, c.ChannelKey, t, end)
				if err != nil {
					break // ZCS 不可达：本通道本轮放弃
				}
				for _, seg := range segs {
					if seg.Format != 0 && seg.Format != domainrecord.FormatPS {
						continue
					}
					slot := seg.SlotID
					if slot <= 0 {
						slot = parseSlotLocator(seg.Locator)
					}
					if slot <= 0 {
						continue
					}
					_ = s.plans.CreateCloudRecordIfAbsent(&domainrecord.CloudRecord{
						DeviceID: c.DeviceID, ChannelID: c.ChannelID,
						DeviceInternal: devInt, ChannelInternal: chInt, ChannelKey: c.ChannelKey,
						SlotID: slot, StartMs: seg.StartMs, EndMs: seg.EndMs,
						DurationMs: seg.EndMs - seg.StartMs, SizeBytes: seg.SizeBytes,
						StorageNodeID: node.NodeID, Status: domainrecord.CloudStatusNormal,
					})
				}
			}
		}
	}
}

// parseSlotLocator 从 ZCS locator（PS 为 "slot:<id>"）解析槽位号；非法返回 0。
func parseSlotLocator(locator string) int64 {
	const prefix = "slot:"
	locator = strings.TrimSpace(locator)
	if !strings.HasPrefix(locator, prefix) {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(locator[len(prefix):]), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func (s *Service) pickStorageNode() (*domainmedia.StorageNode, error) {
	nodes, err := s.nodes.ListStorageNodes()
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.Online && n.HTTPPort > 0 {
			return n, nil
		}
	}
	return nil, ErrNoStorageNode
}

// liveStream 与预览一致的流标识：<设备内码>_<通道内码>（= ZCS channel）。
func liveStream(dev *device.Device, ch *channel.Channel) string {
	d := strings.TrimSpace(dev.InternalCode)
	c := strings.TrimSpace(ch.InternalCode)
	if d == "" || c == "" {
		return ""
	}
	return d + "_" + c
}

func splitChannelKey(key string) (devInt, chInt string) {
	if i := strings.Index(key, "_"); i >= 0 {
		return key[:i], key[i+1:]
	}
	return key, ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
