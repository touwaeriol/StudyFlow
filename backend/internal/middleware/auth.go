package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/jwtutil"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
	"gorm.io/gorm"
)

const (
	CtxUserIDKey   = "sf_user_id"
	CtxUsernameKey = "sf_username"
	CtxUserRoleKey = "sf_user_role"
)

func CORSMiddleware() gin.HandlerFunc {
	allowedOrigins := map[string]bool{
		"http://localhost:5173": true,
		"http://127.0.0.1:5173": true,
		"http://localhost:4173": true,
		"http://127.0.0.1:4173": true,
		"http://localhost:8080": true,
		"http://127.0.0.1:8080": true,
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if allowedOrigins[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
		} else if origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Requested-With")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func JWTAuthMiddleware(jwtSecret string, db *gorm.DB, vk *infra.ValkeyStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if authHeader == "" {
			response.Unauthorized(c, "未登录或登录凭证缺失，请重新登录")
			return
		}
		tokenStr := authHeader
		if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			tokenStr = strings.TrimSpace(authHeader[7:])
		}
		claims, err := jwtutil.ParseToken(jwtSecret, tokenStr)
		if err != nil {
			response.Unauthorized(c, "登录凭证已过期或无效，请重新登录")
			return
		}

		var user model.User
		if err := db.Select("id", "username", "role", "status", "last_active_at").First(&user, claims.UserID).Error; err != nil {
			response.Unauthorized(c, "当前账号不存在，请重新登录")
			return
		}
		if user.Status == "disabled" {
			response.Forbidden(c, "该账号已被停用，请联系教研管理员")
			return
		}

		c.Set(CtxUserIDKey, user.ID)
		c.Set(CtxUsernameKey, user.Username)
		c.Set(CtxUserRoleKey, user.Role)

		// Record active heartbeat in Valkey & throttle DB last_active_at update
		if vk != nil {
			vk.TouchUserOnline(c.Request.Context(), user.ID)
		}
		now := time.Now()
		if user.LastActiveAt == nil || now.Sub(*user.LastActiveAt) > 5*time.Minute {
			_ = db.Model(&model.User{}).Where("id = ?", user.ID).Update("last_active_at", now).Error
		}

		c.Next()
	}
}

func CasbinMiddleware(cb *infra.CasbinService) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleVal, exists := c.Get(CtxUserRoleKey)
		if !exists {
			response.Unauthorized(c, "未识别到用户角色信息")
			return
		}
		role, _ := roleVal.(string)
		obj := c.Request.URL.Path
		act := c.Request.Method

		allowed, err := cb.Enforce(role, obj, act)
		if err != nil {
			response.InternalError(c, "权限策略校验异常: "+err.Error())
			return
		}
		if !allowed {
			response.Forbidden(c, "权限不足：当前角色无权访问该资源")
			return
		}
		c.Next()
	}
}

func GetUserID(c *gin.Context) uint {
	if v, ok := c.Get(CtxUserIDKey); ok {
		if id, ok := v.(uint); ok {
			return id
		}
	}
	return 0
}

func GetUserRole(c *gin.Context) string {
	if v, ok := c.Get(CtxUserRoleKey); ok {
		if r, ok := v.(string); ok {
			return r
		}
	}
	return ""
}
