package http

import (
	"github.com/gin-gonic/gin"

	"zweb-server/internal/infrastructure/token"
	"zweb-server/internal/interfaces/http/handler"
	"zweb-server/internal/interfaces/http/middleware"
	"zweb-server/internal/interfaces/http/response"
)

// NewRouter 组装 HTTP 路由。
func NewRouter(
	authHandler *handler.AuthHandler,
	deviceHandler *handler.DeviceHandler,
	channelHandler *handler.ChannelHandler,
	dictHandler *handler.DictHandler,
	accessHandler *handler.AccessHandler,
	eventHandler *handler.EventHandler,
	gbConfigHandler *handler.GBConfigHandler,
	mediaHandler *handler.MediaHandler,
	previewHandler *handler.PreviewHandler,
	infraHandler *handler.InfraHandler,
	issuer *token.Issuer,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), middleware.CORS())

	r.GET("/health", func(c *gin.Context) { response.OK(c, gin.H{"status": "up"}) })

	// 节点自注册/心跳 hook（ZMS/ZCS 回调，plain HTTP，无鉴权）。
	r.POST("/index/hook/:event", mediaHandler.Hook)

	v1 := r.Group("/api/v1")
	{
		auth := v1.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.GET("/profile", middleware.Auth(issuer), authHandler.Profile)
		}

		api := v1.Group("")
		api.Use(middleware.Auth(issuer))
		{
			devices := api.Group("/devices")
			{
				devices.GET("", deviceHandler.List)
				devices.POST("", deviceHandler.Create)
				devices.GET("/:id", deviceHandler.Get)
				devices.PUT("/:id", deviceHandler.Update)
				devices.DELETE("/:id", deviceHandler.Delete)
				devices.GET("/:id/channels", channelHandler.ListByDevice)
				devices.POST("/:id/sync", accessHandler.Sync)
				devices.GET("/:id/subscriptions", accessHandler.ListSubscriptions)
				devices.PUT("/:id/subscriptions/:kind", accessHandler.SetSubscription)
			}
			channels := api.Group("/channels")
			{
				channels.GET("/:id", channelHandler.Get)
				channels.PUT("/:id", channelHandler.Update)
				channels.POST("/:id/live/start", previewHandler.Start)
				channels.POST("/:id/live/stop", previewHandler.Stop)
			}
			api.GET("/media-sessions", previewHandler.ListSessions)
			dicts := api.Group("/dict")
			{
				dicts.GET("/items", dictHandler.Items)
				dicts.POST("/items", dictHandler.CreateItem)
				dicts.PUT("/items/:id", dictHandler.UpdateItem)
				dicts.DELETE("/items/:id", dictHandler.DeleteItem)
				dicts.GET("/types", dictHandler.ListTypes)
				dicts.POST("/types", dictHandler.CreateType)
				dicts.PUT("/types/:id", dictHandler.UpdateType)
				dicts.DELETE("/types/:id", dictHandler.DeleteType)
			}
			api.GET("/events", eventHandler.ListEvents)
			api.GET("/event-types", eventHandler.EventTypes)
			api.GET("/alarms", eventHandler.ListAlarms)
			api.PUT("/alarms/:id/disposal", eventHandler.DisposeAlarm)

			gbConfig := api.Group("/gb-config")
			{
				gbConfig.GET("", gbConfigHandler.Get)
				gbConfig.PUT("", gbConfigHandler.Save)
			}

			mediaServers := api.Group("/media-servers")
			{
				mediaServers.GET("", mediaHandler.ListMediaServers)
				mediaServers.PUT("/:id", mediaHandler.RenameMediaServer)
			}
			storageNodes := api.Group("/storage-nodes")
			{
				storageNodes.GET("", mediaHandler.ListStorageNodes)
				storageNodes.PUT("/:id", mediaHandler.RenameStorageNode)
			}

			infra := api.Group("/infra")
			{
				infra.GET("/database", infraHandler.DatabaseOverview)
				infra.PUT("/mysql", infraHandler.SaveMySQL)
				infra.PUT("/redis", infraHandler.SaveRedis)
				infra.GET("/object-store", infraHandler.GetObjectStore)
				infra.PUT("/object-store", infraHandler.SaveObjectStore)
				infra.POST("/object-store/check", infraHandler.CheckObjectStore)
				infra.GET("/mqtt", infraHandler.GetMQTT)
				infra.PUT("/mqtt", infraHandler.SaveMQTT)
				infra.POST("/mqtt/check", infraHandler.CheckMQTT)
			}
		}
	}
	return r
}
