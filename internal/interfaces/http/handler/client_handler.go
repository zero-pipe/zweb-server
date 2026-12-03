package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"zweb-server/internal/application/clientcatalog"
	"zweb-server/internal/application/control"
	previewapp "zweb-server/internal/application/preview"
	recordapp "zweb-server/internal/application/record"
	"zweb-server/internal/interfaces/http/clientapi"
	"zweb-server/internal/interfaces/http/response"
)

// ClientHandler 桌面客户端 API（/api/v1/client/*）：统一目录、直播、云台/预置位、云端回放。
// 契约见 api/openapi.json；返回类型来自生成物 clientapi，保证与契约同步。
type ClientHandler struct {
	catalog *clientcatalog.Service
	preview *previewapp.Service
	control *control.Service
	record  *recordapp.Service
}

func NewClientHandler(catalog *clientcatalog.Service, preview *previewapp.Service,
	ctl *control.Service, rec *recordapp.Service) *ClientHandler {
	return &ClientHandler{catalog: catalog, preview: preview, control: ctl, record: rec}
}

// CatalogChildren GET /api/v1/client/catalog/children
func (h *ClientHandler) CatalogChildren(c *gin.Context) {
	parentType := c.DefaultQuery("parentType", "root")
	parentID, _ := strconv.ParseInt(c.Query("parentId"), 10, 64)
	list, err := h.catalog.Children(parentType, parentID, c.Query("scope"))
	if err != nil {
		response.Fail(c, 7300, err.Error())
		return
	}
	out := make([]clientapi.TreeNode, 0, len(list))
	for _, n := range list {
		caps := n.Capabilities
		if caps == nil {
			caps = []string{}
		}
		out = append(out, clientapi.TreeNode{
			ID:           n.ID,
			Type:         n.Type,
			Name:         n.Name,
			Kind:         n.Kind,
			DeviceType:   n.DeviceType,
			Online:       n.Online,
			HasChildren:  n.HasChildren,
			DeviceCount:  n.DeviceCount,
			RegionID:     n.RegionID,
			GroupID:      n.GroupID,
			DeviceID:     n.DeviceID,
			ChannelID:    n.ChannelID,
			GBCode:       n.GBCode,
			DeviceCode:   n.DeviceCode,
			ChannelCode:  n.ChannelCode,
			Capabilities: caps,
		})
	}
	response.OK(c, clientapi.TreeNodeList{List: out})
}

// CatalogSummary GET /api/v1/client/catalog/summary
// 客户端根节点徽标：当前 scope 下的通道总数 / 在线通道数（去重，不统计设备）。
func (h *ClientHandler) CatalogSummary(c *gin.Context) {
	sum, err := h.catalog.Summary(c.Query("scope"))
	if err != nil {
		response.Fail(c, 7300, err.Error())
		return
	}
	response.OK(c, clientapi.CatalogSummary{
		ChannelTotal:  sum.ChannelTotal,
		ChannelOnline: sum.ChannelOnline,
	})
}

// LiveStart POST /api/v1/client/channels/:channelId/live/start
func (h *ClientHandler) LiveStart(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	res, err := h.preview.Start(c.Request.Context(), id, liveRole(c))
	if err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, clientStream(res))
}

// LiveHeartbeat POST /api/v1/client/channels/:channelId/live/heartbeat
func (h *ClientHandler) LiveHeartbeat(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	res, err := h.preview.ViewerHeartbeat(id, liveRole(c))
	if err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, clientStream(res))
}

// LiveStop POST /api/v1/client/channels/:channelId/live/stop
func (h *ClientHandler) LiveStop(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	if err := h.preview.Stop(c.Request.Context(), id, liveRole(c)); err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, clientapi.StopResult{Stopped: true})
}

// PTZ POST /api/v1/client/channels/:channelId/ptz
func (h *ClientHandler) PTZ(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	var req clientapi.PTZRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	speed := int(req.Speed)
	zoom := int(req.Zoom)
	if err := h.control.PTZ(c.Request.Context(), id, req.Direction, speed, zoom); err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, clientapi.SimpleOK{OK: true})
}

// PresetList GET /api/v1/client/channels/:channelId/presets
func (h *ClientHandler) PresetList(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	list, err := h.control.ListPresets(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	out := make([]clientapi.PresetItem, 0, len(list))
	for _, p := range list {
		out = append(out, clientapi.PresetItem{ID: p.ID, Name: p.Name})
	}
	response.OK(c, clientapi.PresetList{List: out})
}

// PresetSave POST /api/v1/client/channels/:channelId/presets
func (h *ClientHandler) PresetSave(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	var req clientapi.PresetSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	p, err := h.control.SetPreset(c.Request.Context(), id, int(req.PresetID), req.Name)
	if err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, clientapi.PresetItem{ID: p.ID, Name: p.Name})
}

// PresetGoto POST /api/v1/client/channels/:channelId/presets/:presetId/goto
func (h *ClientHandler) PresetGoto(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	if err := h.control.GotoPreset(c.Request.Context(), id, c.Param("presetId")); err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, clientapi.SimpleOK{OK: true})
}

// PresetDelete DELETE /api/v1/client/channels/:channelId/presets/:presetId
func (h *ClientHandler) PresetDelete(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	if err := h.control.RemovePreset(c.Request.Context(), id, c.Param("presetId")); err != nil {
		response.Fail(c, 7200, err.Error())
		return
	}
	response.OK(c, clientapi.SimpleOK{OK: true})
}

// PlaybackSegments GET /api/v1/client/channels/:channelId/playback/segments?start=&end=
func (h *ClientHandler) PlaybackSegments(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	start, _ := strconv.ParseInt(c.Query("start"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end"), 10, 64)
	res, err := h.record.ListPlayback(c.Request.Context(), id, start, end)
	if err != nil {
		response.Fail(c, 7101, err.Error())
		return
	}
	segs := make([]clientapi.CloudSegment, 0, len(res.Segments))
	for _, s := range res.Segments {
		segs = append(segs, clientapi.CloudSegment{
			SegmentID:  s.ID,
			SlotID:     s.SlotID,
			StartMs:    s.StartMs,
			EndMs:      s.EndMs,
			DurationMs: s.DurationMs,
			SizeBytes:  s.SizeBytes,
		})
	}
	response.OK(c, clientapi.PlaybackSegmentsResult{ChannelID: res.ChannelID, ChannelKey: res.ChannelKey, Segments: segs})
}

// PlaybackStart POST /api/v1/client/channels/:channelId/playback/start
func (h *ClientHandler) PlaybackStart(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	var req clientapi.PlaybackStartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	res, err := h.record.Playback(c.Request.Context(), id, req.SegmentID, req.StartMs)
	if err != nil {
		response.Fail(c, 7101, err.Error())
		return
	}
	response.OK(c, clientapi.PlaybackStartResult{URL: res.URL, StartMs: res.StartMs, DurationMs: res.DurationMs})
}

// PlaybackStop POST /api/v1/client/channels/:channelId/playback/stop
// body 可带 {segmentId}：按片段精确关闭，避免切段时 stop/start 并发误关新源；
// 不带则关闭该通道当前进行中的回放源。
func (h *ClientHandler) PlaybackStop(c *gin.Context) {
	id, ok := clientChannelID(c)
	if !ok {
		return
	}
	var req struct {
		SegmentID int64 `json:"segmentId"`
	}
	_ = c.ShouldBindJSON(&req) // body 可空
	if err := h.record.StopPlayback(c.Request.Context(), id, req.SegmentID); err != nil {
		response.Fail(c, 7102, err.Error())
		return
	}
	response.OK(c, clientapi.StopResult{Stopped: true})
}

// clientChannelID 解析路径里的通道 id。
func clientChannelID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("channelId"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return 0, false
	}
	return id, true
}

func clientStream(res *previewapp.StreamResult) clientapi.StreamResult {
	if res == nil {
		return clientapi.StreamResult{}
	}
	return clientapi.StreamResult{Stream: res.Stream, URLs: res.URLs}
}
