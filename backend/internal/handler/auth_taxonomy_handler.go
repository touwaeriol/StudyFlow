package handler

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/middleware"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/jwtutil"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"golang.org/x/crypto/bcrypt"
)

func (h *Handler) PublicAuthConfig(c *gin.Context) {
	response.OK(c, gin.H{
		"demo_quick_login": h.Cfg.PublicDemoMode,
	})
}

func (h *Handler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入用户名和密码")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		response.BadRequest(c, "用户名和密码不能为空")
		return
	}

	var user model.User
	if err := h.DB.Where("username = ?", username).First(&user).Error; err != nil {
		response.Unauthorized(c, "用户名或密码不正确")
		return
	}
	if user.Status == "disabled" {
		response.Forbidden(c, "该账号已被停用，请联系管理员")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		response.Unauthorized(c, "用户名或密码不正确")
		return
	}

	now := time.Now()
	user.LastActiveAt = &now
	_ = h.DB.Model(&user).Update("last_active_at", now).Error
	if h.Valkey != nil {
		h.Valkey.TouchUserOnline(c.Request.Context(), user.ID)
	}

	token, err := jwtutil.GenerateToken(h.Cfg.JWTSecret, user.ID, user.Username, user.Role, 7*24*time.Hour)
	if err != nil {
		response.InternalError(c, "签发登录令牌失败")
		return
	}
	response.OK(c, dto.AuthResponse{
		Token: token,
		User:  service.ToUserDTO(user),
	})
}

func (h *Handler) Register(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
		Grade    string `json:"grade"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "注册参数格式错误")
		return
	}
	username := strings.TrimSpace(req.Username)
	nickname := strings.TrimSpace(req.Nickname)
	if len(username) < 3 {
		response.BadRequest(c, "用户名至少需要 3 个字符")
		return
	}
	if len(req.Password) < 6 {
		response.BadRequest(c, "密码长度至少需要 6 位")
		return
	}
	if nickname == "" {
		nickname = username
	}
	grade := strings.TrimSpace(req.Grade)
	if grade == "" {
		grade = "初二(上)"
	}

	var count int64
	h.DB.Model(&model.User{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		response.BadRequest(c, "该用户名已被注册，请换一个试试")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.InternalError(c, "密码加密失败")
		return
	}
	now := time.Now()
	user := model.User{
		Username:         username,
		PasswordHash:     string(hash),
		Nickname:         nickname,
		Role:             "student",
		Grade:            grade,
		StreakDays:       1,
		XP:               50,
		DailyGoal:        10,
		ParentNote:       "欢迎来到智学流 StudyFlow！从记录第一道错题开始，让每一次失误都变成考场上的稳稳得分！",
		ParentNoteAuthor: "智学流伴学导师",
		Status:           "active",
		LastActiveAt:     &now,
	}
	if err := h.DB.Create(&user).Error; err != nil {
		response.InternalError(c, "创建账号失败: "+err.Error())
		return
	}
	if h.Valkey != nil {
		h.Valkey.TouchUserOnline(c.Request.Context(), user.ID)
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}

	token, err := jwtutil.GenerateToken(h.Cfg.JWTSecret, user.ID, user.Username, user.Role, 7*24*time.Hour)
	if err != nil {
		response.InternalError(c, "签发登录令牌失败")
		return
	}
	response.OK(c, dto.AuthResponse{
		Token: token,
		User:  service.ToUserDTO(user),
	})
}

func (h *Handler) Me(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var user model.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		response.Unauthorized(c, "未找到当前用户信息")
		return
	}

	var unconqueredCnt int64
	h.DB.Model(&model.Mistake{}).Where("user_id = ? AND status != ?", userID, "conquered").Count(&unconqueredCnt)

	_, _, dueToday, _ := h.Cognitive.BuildMemoryItemsAndDist(userID)
	analysis, _ := h.Cognitive.BuildClusterAnalysis(c.Request.Context(), userID, "")

	response.OK(c, dto.MeResponse{
		User: service.ToUserDTO(user),
		Badges: dto.MeBadges{
			DueReviewCount:          len(dueToday),
			PriorityQueueCount:      len(analysis.PriorityQueue),
			UnconqueredMistakeCount: int(unconqueredCnt),
		},
	})
}

func (h *Handler) GetKnowledgeTree(c *gin.Context) {
	subject := strings.TrimSpace(c.Query("subject"))
	q := h.DB.Model(&model.KnowledgePoint{})
	if subject != "" {
		q = q.Where("subject = ?", subject)
	}
	var points []model.KnowledgePoint
	if err := q.Order("id ASC").Find(&points).Error; err != nil {
		response.InternalError(c, "加载知识图谱失败")
		return
	}

	flat := service.ToKnowledgePointDTOs(points)

	// Preserve clean subject order: 物理 -> 数学 -> 语文 -> others
	subjOrder := []string{}
	subjSeen := map[string]bool{}
	for _, preferred := range []string{"物理", "数学", "语文"} {
		for _, p := range flat {
			if p.Subject == preferred && !subjSeen[preferred] {
				subjSeen[preferred] = true
				subjOrder = append(subjOrder, preferred)
			}
		}
	}
	for _, p := range flat {
		if !subjSeen[p.Subject] {
			subjSeen[p.Subject] = true
			subjOrder = append(subjOrder, p.Subject)
		}
	}

	tree := make([]dto.SubjectTreeNode, 0, len(subjOrder))
	for _, subj := range subjOrder {
		chapOrder := []string{}
		chapMap := map[string][]dto.KnowledgePointDTO{}
		for _, p := range flat {
			if p.Subject != subj {
				continue
			}
			ch := p.Chapter
			if ch == "" {
				ch = "核心章节"
			}
			if _, ok := chapMap[ch]; !ok {
				chapOrder = append(chapOrder, ch)
			}
			chapMap[ch] = append(chapMap[ch], p)
		}
		chapters := make([]dto.ChapterTreeNode, 0, len(chapOrder))
		for _, ch := range chapOrder {
			chapters = append(chapters, dto.ChapterTreeNode{
				Chapter: ch,
				Points:  chapMap[ch],
			})
		}
		tree = append(tree, dto.SubjectTreeNode{
			Subject:  subj,
			Chapters: chapters,
		})
	}

	response.OK(c, gin.H{
		"tree": tree,
		"flat": flat,
	})
}

func (h *Handler) GetErrorTags(c *gin.Context) {
	var tags []model.ErrorTag
	if err := h.DB.Order("severity_weight DESC, id ASC").Find(&tags).Error; err != nil {
		response.InternalError(c, "加载错因标签失败")
		return
	}
	response.OK(c, service.ToErrorTagDTOs(tags))
}
