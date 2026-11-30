package http

import (
	"github.com/gin-gonic/gin"

	"zweb-server/internal/infrastructure/token"
	"zweb-server/internal/interfaces/http/handler"
	"zweb-server/internal/interfaces/http/middleware"
	"zweb-server/internal/interfaces/http/response"
)

// NewRouter 组装 HTTP 路由。
func NewRouter(authHandler *handler.AuthHandler, issuer *token.Issuer) *gin.Engine {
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
	}
	return r
}
