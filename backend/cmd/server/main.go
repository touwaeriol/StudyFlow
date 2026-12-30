package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/router"
	"github.com/touwaeriol/StudyFlow/backend/internal/seed"
)

func main() {
	cfg := config.Load()

	log.Printf("==================================================================")
	log.Printf("  StudyFlow (智学流 · 初中错题攻克与认知记忆推练引擎) Backend")
	log.Printf("==================================================================")

	dbCtx, err := infra.InitDatabase(cfg)
	if err != nil {
		log.Fatalf("[Fatal] Database initialization failed: %v", err)
	}
	defer func() { _ = dbCtx.Close() }()

	vkStore, err := infra.InitValkey(cfg)
	if err != nil {
		log.Fatalf("[Fatal] Valkey initialization failed: %v", err)
	}
	defer vkStore.Close()

	cbSvc, err := infra.InitCasbin(dbCtx.DB)
	if err != nil {
		log.Fatalf("[Fatal] Casbin RBAC initialization failed: %v", err)
	}

	if err := seed.SeedAll(dbCtx.DB, cfg); err != nil {
		log.Fatalf("[Fatal] Runtime seed failed: %v", err)
	}

	engine := router.SetupRouter(dbCtx, vkStore, cbSvc, cfg)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[Ready] Listening on http://127.0.0.1:%s | DB=%s | Cache=%s | CasbinPolicies=%d",
			cfg.Port, dbCtx.DriverDetail, vkStore.ModeDetail, cbSvc.PolicyCount())
		log.Printf("[Accounts] Demo Student: xiaohang / student123 (or student / student123) | Admin: admin / admin123")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[Fatal] HTTP server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Printf("[Shutdown] Gracefully stopping StudyFlow server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
