// Package record 录制与云端录像应用服务（E 切片）。
// 设备维度连续录制：对设备全部视频通道，先把 GB 流常驻推入 ZMS（复用预览链路），
// 再让 ZCS 从 ZMS 拉 RTSP 连续落 PS。看护器按 ZCS record/list 对齐任务、回写录像状态。
// application 只依赖 domain/* + 注入的接口（infra 实现）。
package record

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	domainrecord "zweb-server/internal/domain/record"
)

var (
	ErrDeviceNotFound = errors.New("设备不存在")
	ErrNoStorageNode  = errors.New("无在线的存储节点")
)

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
}

// PSEvent ZCS on_record_ps 封口回调载荷。
type PSEvent struct {
	Channel    string `json:"channel"`
	Slot       int64  `json:"slot"`
	StartTime  int64  `json:"startTime"`
	EndTime    int64  `json:"endTime"`
	DurationMs int64  `json:"durationMs"`
	FileSize   int64  `json:"fileSize"`
	FilePath   string `json:"filePath"`
	Status     int    `json:"status"`
	IP         string `json:"ip"`
	NodeID     string `json:"mediaServerId"`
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

	mu sync.Mutex // 串行化 enable/disable/reconcile，避免重复下发
}

func NewService(plans domainrecord.Repository, devices device.Repository, channels channel.Repository, nodes domainmedia.Repository, live LiveStreamer, store StorageClient) *Service {
	return &Service{plans: plans, devices: devices, channels: channels, nodes: nodes, live: live, store: store}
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

// ListCloud 查询某通道某天（毫秒区间）的云端录像片段，含回放基址。
func (s *Service) ListCloud(ctx context.Context, channelID, fromMs, toMs int64) (*CloudRecordResult, error) {
	ch, err := s.channels.GetChannel(channelID)
	if err != nil || ch == nil {
		return nil, errors.New("通道不存在")
	}
	dev, err := s.devices.GetDevice(ch.DeviceID)
	if err != nil || dev == nil {
		return nil, ErrDeviceNotFound
	}
	key := liveStream(dev, ch)
	recs, err := s.plans.ListCloudRecords(channelID, fromMs, toMs)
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
	return &CloudRecordResult{ChannelID: channelID, ChannelKey: key, PlayBase: playBase, Segments: segs}, nil
}

// PlaybackResult 云端回放起播结果：直接可播的 HTTP-FLV 地址 + 起播点/剩余时长。
type PlaybackResult struct {
	URL        string `json:"url"`
	StartMs    int64  `json:"startMs"`
	DurationMs int64  `json:"durationMs"`
}

// Playback 按录像片段 + 绝对起播时间生成回放地址（封装 ZCS playback 路径细节）。
// startMs 允许落在片段内任意位置；越界自动收敛到片段边界。
func (s *Service) Playback(ctx context.Context, channelID, segmentID, startMs int64) (*PlaybackResult, error) {
	rec, err := s.plans.GetCloudRecord(segmentID)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.ChannelID != channelID {
		return nil, errors.New("录像片段不存在")
	}
	ch, err := s.channels.GetChannel(channelID)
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
	url := fmt.Sprintf("http://%s:%d/playback/%s_%d.flv?start=%d&end=%d",
		node.IP, node.HTTPPort, key, rec.SlotID, offset, remain)
	return &PlaybackResult{URL: url, StartMs: rec.StartMs + offset, DurationMs: remain}, nil
}

// DeleteCloud 删除云端录像片段（不可恢复）：先删 ZCS 存储槽，真正删成功后才删数据库记录。
// ZCS 只对“已封口且无读者”的槽生效；若片段正在回放或尚未封口，删除失败并保留记录，提示稍后重试。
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
	deleted, err := s.store.RecordDelete(ctx, node.IP, node.HTTPPort, node.Secret, []uint32{uint32(rec.SlotID)})
	if err != nil {
		return fmt.Errorf("删除存储片段失败: %w", err)
	}
	if deleted < 1 {
		return errors.New("删除失败：片段可能正在播放或尚未封口，请稍后重试")
	}
	if err := s.plans.DeleteCloudRecord(segmentID); err != nil {
		return fmt.Errorf("存储已删除，但记录清理失败: %w", err)
	}
	return nil
}

// IngestRecordPS 处理 ZCS on_record_ps：解析 channel_key 回填 device/channel id 后入库。
func (s *Service) IngestRecordPS(p *PSEvent) error {
	key := strings.TrimSpace(p.Channel)
	if key == "" {
		return errors.New("缺少 channel")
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
	return s.plans.UpsertCloudRecord(&domainrecord.CloudRecord{
		DeviceID: deviceID, ChannelID: channelID,
		DeviceInternal: devInt, ChannelInternal: chInt, ChannelKey: key,
		SlotID: p.Slot, StartMs: p.StartTime, EndMs: p.EndTime,
		DurationMs: p.DurationMs, SizeBytes: p.FileSize,
		StorageNodeID: firstNonEmpty(p.NodeID, p.IP), Status: status,
	})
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
