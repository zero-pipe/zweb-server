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
	issuer *token.Issuer,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), middleware.CORS())

	r.GET("/health", func(c *gin.Context) { response.OK(c, gin.H{"status": "up"}) })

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
			}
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
		}
	}
	return r
}
