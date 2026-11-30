package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	previewapp "zweb-server/internal/application/preview"
	"zweb-server/internal/interfaces/http/response"
)

// PreviewHandler 预览接口（web 播放器：只取播放地址，不含云台/预置位）。
type PreviewHandler struct {
	svc *previewapp.Service
}

func NewPreviewHandler(svc *previewapp.Service) *PreviewHandler { return &PreviewHandler{svc: svc} }

// Start POST /api/v1/channels/:id/live/start
func (h *PreviewHandler) Start(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	res, err := h.svc.Start(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, res)
}

// Stop POST /api/v1/channels/:id/live/stop
func (h *PreviewHandler) Stop(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "通道 ID 非法")
		return
	}
	if err := h.svc.Stop(c.Request.Context(), id); err != nil {
		response.Fail(c, 7002, err.Error())
		return
	}
	response.OK(c, gin.H{"stopped": true})
}

// ListSessions GET /api/v1/media-sessions 活动媒体会话。
func (h *PreviewHandler) ListSessions(c *gin.Context) {
	list := h.svc.ListSessions()
	response.OK(c, gin.H{"list": list, "total": len(list)})
}
