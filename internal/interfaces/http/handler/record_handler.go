package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	recordapp "zweb-server/internal/application/record"
	"zweb-server/internal/interfaces/http/response"
)

// ZCS 封口回调事件名（/index/hook/:event 分派用）。
// 新 ZCS 统一发 on_record_object（PS/MP4/fMP4），on_record_ps 为旧事件名，保留兼容。
const (
	HookEventRecordObject = "on_record_object"
	HookEventRecordPS     = "on_record_ps"
)

// RecordHandler 录制与云端录像接口（设备维度连续录制 + 云端录像回放）。
type RecordHandler struct {
	svc *recordapp.Service
}

func NewRecordHandler(svc *recordapp.Service) *RecordHandler { return &RecordHandler{svc: svc} }

// ListDevices GET /api/v1/record/plans  设备录制总览。
func (h *RecordHandler) ListDevices(c *gin.Context) {
	list, err := h.svc.ListDevices(c.Request.Context())
	if err != nil {
		response.Fail(c, 7100, "加载录制总览失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": len(list)})
}

// DeviceChannels GET /api/v1/record/plans/:deviceId/channels  设备下通道录像状态。
func (h *RecordHandler) DeviceChannels(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("deviceId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	list, err := h.svc.DeviceChannels(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, 7100, err.Error())
		return
	}
	response.OK(c, gin.H{"list": list, "total": len(list)})
}

// Enable POST /api/v1/record/plans/:deviceId/enable  开启设备连续录制。
func (h *RecordHandler) Enable(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("deviceId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	// 部分通道失败也返回成功，并以 message 提示；前端按列表状态自行刷新。
	msg := "已开启录制"
	if err := h.svc.Enable(c.Request.Context(), id); err != nil {
		msg = "部分通道开启失败：" + err.Error()
	}
	response.OK(c, gin.H{"message": msg})
}

// Disable POST /api/v1/record/plans/:deviceId/disable  停止设备连续录制。
func (h *RecordHandler) Disable(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("deviceId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "设备 ID 非法")
		return
	}
	if err := h.svc.Disable(c.Request.Context(), id); err != nil {
		response.Fail(c, 7100, err.Error())
		return
	}
	response.OK(c, gin.H{"message": "已停止录制"})
}

// ListCloud GET /api/v1/cloud-records?channelId=&start=&end=  某通道某天录像片段。
func (h *RecordHandler) ListCloud(c *gin.Context) {
	channelID, err := strconv.ParseInt(c.Query("channelId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	start, _ := strconv.ParseInt(c.Query("start"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end"), 10, 64)
	res, err := h.svc.ListCloud(c.Request.Context(), channelID, start, end)
	if err != nil {
		response.Fail(c, 7101, err.Error())
		return
	}
	response.OK(c, res)
}

// DeleteCloud DELETE /api/v1/cloud-records/:id  删除录像片段（不可恢复）。
func (h *RecordHandler) DeleteCloud(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "片段 ID 非法")
		return
	}
	if err := h.svc.DeleteCloud(c.Request.Context(), id); err != nil {
		response.Fail(c, 7102, err.Error())
		return
	}
	response.OK(c, gin.H{"message": "已删除"})
}

// PlayCloud POST /api/v1/cloud-records/:id/play  打开回放源并返回可播地址（网页云端录像回放用）。
// body 可空 {startMs}：不传则从片段起点播放。返回 {url,startMs,durationMs}。
func (h *RecordHandler) PlayCloud(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "片段 ID 非法")
		return
	}
	var req struct {
		StartMs int64 `json:"startMs"`
	}
	_ = c.ShouldBindJSON(&req) // body 可空
	res, err := h.svc.PlaybackBySegment(c.Request.Context(), id, req.StartMs)
	if err != nil {
		response.Fail(c, 7103, err.Error())
		return
	}
	response.OK(c, res)
}

// HookRecordObject POST /index/hook/on_record_object（兼容 /index/hook/on_record_ps）
// ZCS 录像封口回调（无鉴权）：登记云端录像片段。
func (h *RecordHandler) HookRecordObject(c *gin.Context) {
	var p recordapp.RecordObjectEvent
	if err := c.ShouldBindJSON(&p); err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "ok"})
		return
	}
	_ = h.svc.IngestRecordObject(&p)
	c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "ok"})
}
