package router

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/handler"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/middleware"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
)

func SetupRouter(dbCtx *infra.DBContext, vk *infra.ValkeyStore, cb *infra.CasbinService, cfg config.Config) *gin.Engine {
	if cfg.GinMode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORSMiddleware())

	h := handler.NewHandler(dbCtx, vk, cb, cfg)

	// Health endpoint
	r.GET("/healthz", func(c *gin.Context) {
		latency := 0.0
		vkStatus := "disconnected"
		if vk != nil {
			latency, vkStatus = vk.PingLatencyMs(c.Request.Context())
		}
		response.OK(c, gin.H{
			"service":           "studyflow-backend",
			"db_driver":         dbCtx.DriverDetail,
			"db_status":         dbCtx.PingStatus(),
			"valkey_status":     vkStatus,
			"valkey_latency_ms": latency,
		})
	})

	// Static exam media serving (/uploads -> ./uploads or UPLOAD_DIR)
	uploadDir := resolveExistingOrCreateDir(cfg.UploadDir, []string{"./uploads", "./backend/uploads", "../backend/uploads"})
	r.Static("/uploads", uploadDir)

	v1 := r.Group("/api/v1")
	{
		// Public Auth endpoints
		v1.GET("/auth/public-config", h.PublicAuthConfig)
		v1.POST("/auth/login", h.Login)
		v1.POST("/auth/register", h.Register)

		// Protected endpoints (JWT + Casbin RBAC)
		protected := v1.Group("")
		protected.Use(middleware.JWTAuthMiddleware(cfg.JWTSecret, dbCtx.DB, vk))
		protected.Use(middleware.CasbinMiddleware(cb))
		{
			protected.GET("/auth/me", h.Me)

			// Taxonomy
			protected.GET("/taxonomy/knowledge-tree", h.GetKnowledgeTree)
			protected.GET("/taxonomy/error-tags", h.GetErrorTags)

			// Student Dashboard
			protected.GET("/student/dashboard", h.GetStudentDashboard)

			// Mistake Notebook
			protected.GET("/mistakes", h.ListMistakes)
			protected.POST("/mistakes", h.CreateMistake)
			protected.GET("/mistakes/:id", h.GetMistakeDetail)
			protected.PUT("/mistakes/:id", h.UpdateMistake)
			protected.DELETE("/mistakes/:id", h.DeleteMistake)
			protected.POST("/mistakes/:id/reverify", h.ReverifyMistake)

			// Auto-Clustering & Priority Queue
			protected.GET("/clusters/analysis", h.GetClusterAnalysis)

			// True Question Bank & Papers
			protected.GET("/papers", h.ListPapers)
			protected.GET("/papers/:id", h.GetPaperDetail)
			protected.GET("/questions", h.ListQuestions)
			protected.GET("/questions/:id", h.GetQuestionDetail)

			// Targeted Practice & Backfill
			protected.POST("/practice/generate", h.GeneratePractice)
			protected.GET("/practice/session/:session_id", h.GetPracticeSession)
			protected.POST("/practice/submit-item", h.SubmitPracticeItem)
			protected.POST("/practice/finish/:session_id", h.FinishPractice)

			// Cognitive Memory Engine
			protected.GET("/memory/overview", h.GetMemoryOverview)
			protected.POST("/memory/ai-plan", h.RefreshAIMemoryPlan)

			// Custom Dual-Protocol ReAct AI Agent Engine
			protected.GET("/agent/tools", h.GetAgentTools)
			protected.POST("/agent/upload", h.UploadAgentFiles)
			protected.GET("/agent/sessions", h.ListAgentSessions)
			protected.GET("/agent/sessions/:id", h.GetAgentSessionDetail)
			protected.DELETE("/agent/sessions/:id", h.DeleteAgentSession)
			protected.POST("/agent/run", h.RunAgent)
			protected.POST("/agent/stream", h.StreamAgent)

			// Admin Console (restricted to 'admin' role via Casbin policy)
			admin := protected.Group("/admin")
			{
				admin.GET("/dashboard", h.GetAdminDashboard)
				admin.GET("/users", h.AdminListUsers)
				admin.POST("/users", h.AdminCreateUser)
				admin.PUT("/users/:id", h.AdminUpdateUser)
				admin.GET("/users/:id/insights", h.AdminGetUserInsights)
				admin.POST("/users/:id/encourage", h.AdminEncourageUser)

				admin.POST("/questions", h.AdminCreateQuestion)
				admin.PUT("/questions/:id", h.AdminUpdateQuestion)
				admin.DELETE("/questions/:id", h.AdminDeleteQuestion)
				admin.POST("/import/scan-local", h.AdminScanLocalBank)

				admin.POST("/taxonomy/knowledge-points", h.AdminCreateKnowledgePoint)
				admin.PUT("/taxonomy/knowledge-points/:id", h.AdminUpdateKnowledgePoint)
				admin.DELETE("/taxonomy/knowledge-points/:id", h.AdminDeleteKnowledgePoint)
				admin.POST("/taxonomy/error-tags", h.AdminCreateErrorTag)
				admin.PUT("/taxonomy/error-tags/:id", h.AdminUpdateErrorTag)

				admin.GET("/settings", h.AdminGetSettings)
				admin.PUT("/settings", h.AdminUpdateSettings)
				admin.POST("/ai/test-connection", h.AdminTestAIConnection)

				admin.GET("/casbin/policies", h.AdminListCasbinPolicies)
				admin.POST("/casbin/policies", h.AdminAddCasbinPolicy)
				admin.DELETE("/casbin/policies", h.AdminRemoveCasbinPolicy)
			}
		}
	}

	// Optional standalone SPA static asset serving if ../frontend/dist/index.html exists
	distIndex := filepath.Join(cfg.FrontendDistDir, "index.html")
	if _, err := os.Stat(distIndex); err == nil {
		assetsDir := filepath.Join(cfg.FrontendDistDir, "assets")
		if _, aErr := os.Stat(assetsDir); aErr == nil {
			r.Static("/assets", assetsDir)
		}
		r.NoRoute(func(c *gin.Context) {
			p := c.Request.URL.Path
			if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/uploads/") {
				response.NotFound(c, "接口路径不存在: "+p)
				return
			}
			cleanRel := strings.TrimPrefix(filepath.Clean(p), string(filepath.Separator))
			candidate := filepath.Join(cfg.FrontendDistDir, cleanRel)
			if info, fErr := os.Stat(candidate); fErr == nil && !info.IsDir() {
				c.File(candidate)
				return
			}
			c.File(distIndex)
		})
	} else {
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				response.NotFound(c, "接口路径不存在: "+c.Request.URL.Path)
				return
			}
			c.JSON(http.StatusOK, gin.H{
				"service": "StudyFlow Cognitive Memory Engine API",
				"status":  "running",
				"docs":    "/api/v1",
			})
		})
	}

	return r
}

func resolveExistingOrCreateDir(primary string, fallbacks []string) string {
	for _, d := range append([]string{primary}, fallbacks...) {
		if d == "" {
			continue
		}
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			return d
		}
	}
	if primary == "" {
		primary = "./uploads"
	}
	_ = os.MkdirAll(primary, 0o755)
	return primary
}
