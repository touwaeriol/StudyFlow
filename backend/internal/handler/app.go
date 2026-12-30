package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/agent"
	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"gorm.io/gorm"
)

type Handler struct {
	DB        *gorm.DB
	DBCtx     *infra.DBContext
	Valkey    *infra.ValkeyStore
	Casbin    *infra.CasbinService
	Cognitive *service.CognitiveService
	Agent     *agent.AgentEngine
	Cfg       config.Config
}

func NewHandler(dbCtx *infra.DBContext, vk *infra.ValkeyStore, cb *infra.CasbinService, cfg config.Config) *Handler {
	cog := service.NewCognitiveService(dbCtx.DB, vk, cfg)
	return &Handler{
		DB:        dbCtx.DB,
		DBCtx:     dbCtx,
		Valkey:    vk,
		Casbin:    cb,
		Cognitive: cog,
		Agent:     agent.NewAgentEngine(dbCtx.DB, vk, cog),
		Cfg:       cfg,
	}
}

func parsePageParams(c *gin.Context) (page, pageSize, offset int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset = (page - 1) * pageSize
	return page, pageSize, offset
}

func parseUintParam(c *gin.Context, name string) (uint, bool) {
	v, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || v == 0 {
		return 0, false
	}
	return uint(v), true
}
