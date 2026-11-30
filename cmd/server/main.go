package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/gin-gonic/gin"

	"zweb-server/internal/application/auth"
	"zweb-server/internal/config"
	"zweb-server/internal/infrastructure/persistence"
	"zweb-server/internal/infrastructure/token"
	httpiface "zweb-server/internal/interfaces/http"
	"zweb-server/internal/interfaces/http/handler"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "配置文件路径")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	gin.SetMode(cfg.Server.Mode)

	db, err := persistence.Open(cfg.MySQL)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}

	issuer := token.NewIssuer(cfg.JWT.Secret)
	userRepo := persistence.NewUserRepository(db)
	authSvc := auth.NewService(userRepo, issuer, time.Duration(cfg.JWT.ExpireHours)*time.Hour)
	authHandler := handler.NewAuthHandler(authSvc)

	r := httpiface.NewRouter(authHandler, issuer)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("zws-web-base 启动于 %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}
