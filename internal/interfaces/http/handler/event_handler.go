package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	eventapp "zweb-server/internal/application/event"
	"zweb-server/internal/domain/event"
	"zweb-server/internal/interfaces/http/response"
)

// EventHandler 事件/报警接口。
type EventHandler struct {
	svc *eventapp.Service
}

func NewEventHandler(svc *eventapp.Service) *EventHandler { return &EventHandler{svc: svc} }

// ListEvents GET /api/v1/events
func (h *EventHandler) ListEvents(c *gin.Context) {
	f := parseEventFilter(c)
	list, total, err := h.svc.ListEvents(c.Request.Context(), f)
	if err != nil {
		response.Fail(c, 6000, "加载事件失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// ListAlarms GET /api/v1/alarms
func (h *EventHandler) ListAlarms(c *gin.Context) {
	f := parseEventFilter(c)
	list, total, err := h.svc.ListAlarms(c.Request.Context(), f)
	if err != nil {
		response.Fail(c, 6000, "加载报警失败")
		return
	}
	response.OK(c, gin.H{"list": list, "total": total})
}

// EventTypes GET /api/v1/event-types
func (h *EventHandler) EventTypes(c *gin.Context) {
	list, err := h.svc.EventTypes(c.Request.Context())
	if err != nil {
		response.Fail(c, 6000, "加载事件类型失败")
		return
	}
	response.OK(c, gin.H{"list": list})
}

type disposalReq struct {
	Status    string `json:"status"`
	HandledBy string `json:"handledBy"`
	Remark    string `json:"remark"`
}

// DisposeAlarm PUT /api/v1/alarms/:id/disposal
func (h *EventHandler) DisposeAlarm(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "报警 ID 非法")
		return
	}
	var req disposalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	if err := h.svc.DisposeAlarm(c.Request.Context(), id, req.Status, req.HandledBy, req.Remark); err != nil {
		response.Fail(c, 6000, "处置失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func parseEventFilter(c *gin.Context) event.Filter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	count, _ := strconv.Atoi(c.DefaultQuery("count", "20"))
	deviceID, _ := strconv.ParseInt(c.Query("deviceId"), 10, 64)
	channelID, _ := strconv.ParseInt(c.Query("channelId"), 10, 64)
	start, _ := strconv.ParseInt(c.Query("start"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end"), 10, 64)
	return event.Filter{
		Page: page, Count: count,
		DeviceID: deviceID, ChannelID: channelID,
		EventType: c.Query("eventType"),
		Severity:  c.Query("severity"),
		Status:    c.Query("status"),
		StartMs:   start, EndMs: end,
		Order: c.Query("order"),
	}
}
