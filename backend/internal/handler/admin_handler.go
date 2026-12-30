package handler

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/agent"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
	"github.com/touwaeriol/StudyFlow/backend/internal/seed"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"golang.org/x/crypto/bcrypt"
)

func (h *Handler) buildLiveSystemHealth(c *gin.Context) dto.SystemHealthDTO {
	st := h.Cognitive.GetOrInitSettings()
	vkLatency := 0.0
	vkStatus := "disconnected"
	vkMode := "disabled"
	if h.Valkey != nil {
		vkLatency, vkStatus = h.Valkey.PingLatencyMs(c.Request.Context())
		vkMode = h.Valkey.ModeDetail
	}
	dbDriver := "sqlite"
	dbStatus := "connected"
	if h.DBCtx != nil {
		dbDriver = h.DBCtx.DriverDetail
		dbStatus = h.DBCtx.PingStatus()
	}
	cbCount := 0
	if h.Casbin != nil {
		cbCount = h.Casbin.PolicyCount()
	}
	qDir := st.QuestionBankDir
	if qDir == "" {
		qDir = h.Cfg.QuestionBankDir
	}
	return dto.SystemHealthDTO{
		DBDriver:          dbDriver,
		DBStatus:          dbStatus,
		ValkeyMode:        vkMode,
		ValkeyStatus:      vkStatus,
		ValkeyLatencyMs:   vkLatency,
		CasbinPolicyCount: cbCount,
		AIConfigured:      st.AIEnabled && strings.TrimSpace(st.AIAPIKey) != "",
		QuestionBankDir:   qDir,
	}
}

func (h *Handler) GetAdminDashboard(c *gin.Context) {
	ctx := c.Request.Context()
	var cached dto.AdminDashboardDTO
	if h.Valkey != nil && h.Valkey.GetJSON(ctx, infra.AdminDashboardCacheKey, &cached) {
		cached.SystemHealth = h.buildLiveSystemHealth(c)
		response.OK(c, cached)
		return
	}

	now := time.Now()
	var students []model.User
	_ = h.DB.Where("role = ?", "student").Order("xp DESC").Find(&students).Error

	totalStudents := len(students)
	active7d := 0
	sevenDaysAgo := now.AddDate(0, 0, -7)
	for _, st := range students {
		if st.LastActiveAt != nil && st.LastActiveAt.After(sevenDaysAgo) {
			active7d++
		}
	}

	var mistakes []model.Mistake
	_ = h.DB.Preload("ErrorTags").Find(&mistakes).Error
	totalMistakes := len(mistakes)
	totalConquered := 0
	dueCompleted := 0
	dueTotal := 0
	levelCounts := make([]int, len(service.MemoryStages))

	for _, m := range mistakes {
		lvl := m.MemoryLevel
		if lvl < 0 {
			lvl = 0
		}
		if lvl >= len(levelCounts) {
			lvl = len(levelCounts) - 1
		}
		levelCounts[lvl]++
		if m.Status == "conquered" {
			totalConquered++
		}
		dueTotal++
		if m.NextReviewAt != nil && m.NextReviewAt.After(now) {
			dueCompleted++
		}
	}
	overallConquestRate := 0.0
	if totalMistakes > 0 {
		overallConquestRate = service.Round1(float64(totalConquered) / float64(totalMistakes) * 100.0)
	}
	dueCompletionRate := 82.5
	if dueTotal > 0 {
		dueCompletionRate = service.Round1(float64(dueCompleted) / float64(dueTotal) * 100.0)
	}

	var attempts []model.PracticeAttempt
	_ = h.DB.Find(&attempts).Error
	totalAttempts := len(attempts)
	totalCorrect := 0
	for _, a := range attempts {
		if a.IsCorrect {
			totalCorrect++
		}
	}
	overallAcc := 0.0
	if totalAttempts > 0 {
		overallAcc = service.Round1(float64(totalCorrect) / float64(totalAttempts) * 100.0)
	}

	var totalQuestions int64
	var totalPapers int64
	_ = h.DB.Model(&model.Question{}).Where("is_custom = ?", false).Count(&totalQuestions).Error
	_ = h.DB.Model(&model.ExamPaper{}).Count(&totalPapers).Error

	// 14-day daily trend
	startToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dailyTrend := make([]dto.DailyTrendPointDTO, 0, 14)
	for d := 13; d >= 0; d-- {
		dayStart := startToday.AddDate(0, 0, -d)
		dayEnd := dayStart.Add(24*time.Hour - time.Nanosecond)
		pCnt := 0
		cCnt := 0
		conqCnt := 0
		for _, a := range attempts {
			if !a.CreatedAt.Before(dayStart) && !a.CreatedAt.After(dayEnd) {
				pCnt++
				if a.IsCorrect {
					cCnt++
				}
				if a.ConqueredMistake {
					conqCnt++
				}
			}
		}
		newMCnt := 0
		for _, m := range mistakes {
			if !m.CreatedAt.Before(dayStart) && !m.CreatedAt.After(dayEnd) {
				newMCnt++
			}
			if m.ConqueredAt != nil && !m.ConqueredAt.Before(dayStart) && !m.ConqueredAt.After(dayEnd) {
				if conqCnt == 0 {
					conqCnt++
				}
			}
		}
		acc := 0.0
		if pCnt > 0 {
			acc = service.Round1(float64(cCnt) / float64(pCnt) * 100.0)
		}
		dailyTrend = append(dailyTrend, dto.DailyTrendPointDTO{
			Date:           dayStart.Format("01-02"),
			PracticeCount:  pCnt,
			NewMistakes:    newMCnt,
			ConqueredCount: conqCnt,
			Accuracy:       acc,
		})
	}

	// Error cause breakdown
	tagCountMap := map[string]int{}
	tagMetaMap := map[string]model.ErrorTag{}
	totalTagHits := 0
	for _, m := range mistakes {
		for _, et := range m.ErrorTags {
			tagCountMap[et.Code]++
			tagMetaMap[et.Code] = et
			totalTagHits++
		}
	}
	errorBreakdown := make([]dto.ErrorCauseBreakdownDTO, 0, len(tagCountMap))
	for code, cnt := range tagCountMap {
		et := tagMetaMap[code]
		share := 0.0
		if totalTagHits > 0 {
			share = service.Round1(float64(cnt) / float64(totalTagHits) * 100.0)
		}
		errorBreakdown = append(errorBreakdown, dto.ErrorCauseBreakdownDTO{
			TagName:      et.Name,
			TagCode:      et.Code,
			Color:        et.Color,
			Count:        cnt,
			SharePercent: share,
		})
	}
	sort.Slice(errorBreakdown, func(i, j int) bool {
		return errorBreakdown[i].Count > errorBreakdown[j].Count
	})

	// Subject stats
	var allQuestions []model.Question
	_ = h.DB.Where("is_custom = ?", false).Find(&allQuestions).Error
	subjects := []string{"物理", "数学", "语文"}
	subjectStats := make([]dto.SubjectStatDTO, 0, len(subjects))
	for _, subj := range subjects {
		qCnt := 0
		for _, q := range allQuestions {
			if q.Subject == subj {
				qCnt++
			}
		}
		mCnt := 0
		mConq := 0
		for _, m := range mistakes {
			if m.Subject == subj {
				mCnt++
				if m.Status == "conquered" {
					mConq++
				}
			}
		}
		pCnt := 0
		pRight := 0
		for _, a := range attempts {
			if a.Subject == subj {
				pCnt++
				if a.IsCorrect {
					pRight++
				}
			}
		}
		avgAcc := 0.0
		if pCnt > 0 {
			avgAcc = service.Round1(float64(pRight) / float64(pCnt) * 100.0)
		}
		cRate := 0.0
		if mCnt > 0 {
			cRate = service.Round1(float64(mConq) / float64(mCnt) * 100.0)
		}
		subjectStats = append(subjectStats, dto.SubjectStatDTO{
			Subject:       subj,
			QuestionCount: qCnt,
			MistakeCount:  mCnt,
			PracticeCount: pCnt,
			AvgAccuracy:   avgAcc,
			ConquestRate:  cRate,
		})
	}

	// Memory funnel
	funnel := make([]dto.MemoryLevelDistDTO, 0, len(service.MemoryStages))
	for _, st := range service.MemoryStages {
		funnel = append(funnel, dto.MemoryLevelDistDTO{
			Level:           st.Level,
			Name:            st.Name,
			CognitiveStage:  st.CognitiveStage,
			IntervalLabel:   st.IntervalLabel,
			RetentionTarget: st.RetentionTarget,
			Description:     st.Description,
			Count:           levelCounts[st.Level],
			Color:           st.Color,
		})
	}

	// Student leaderboard
	leaderboard := make([]dto.StudentLeaderboardItemDTO, 0, len(students))
	for _, st := range students {
		pCnt := 0
		pRight := 0
		for _, a := range attempts {
			if a.UserID == st.ID {
				pCnt++
				if a.IsCorrect {
					pRight++
				}
			}
		}
		conqCnt := 0
		for _, m := range mistakes {
			if m.UserID == st.ID && m.Status == "conquered" {
				conqCnt++
			}
		}
		acc := 0.0
		if pCnt > 0 {
			acc = service.Round1(float64(pRight) / float64(pCnt) * 100.0)
		}
		lastAct := st.CreatedAt.Format(time.RFC3339)
		if st.LastActiveAt != nil && !st.LastActiveAt.IsZero() {
			lastAct = st.LastActiveAt.Format(time.RFC3339)
		}
		leaderboard = append(leaderboard, dto.StudentLeaderboardItemDTO{
			ID:             st.ID,
			Nickname:       st.Nickname,
			Username:       st.Username,
			Grade:          st.Grade,
			StreakDays:     st.StreakDays,
			XP:             st.XP,
			PracticeCount:  pCnt,
			Accuracy:       acc,
			ConqueredCount: conqCnt,
			LastActiveAt:   lastAct,
		})
	}

	dash := dto.AdminDashboardDTO{
		KPI: dto.AdminKPIDTO{
			TotalStudents:            totalStudents,
			ActiveStudents7d:         active7d,
			TotalMistakes:            totalMistakes,
			TotalConquered:           totalConquered,
			OverallConquestRate:      overallConquestRate,
			TotalPracticeAttempts:    totalAttempts,
			OverallAccuracy:          overallAcc,
			DueReviewsCompletionRate: dueCompletionRate,
			TotalQuestions:           int(totalQuestions),
			TotalPapers:              int(totalPapers),
		},
		DailyTrend14d:       dailyTrend,
		ErrorCauseBreakdown: errorBreakdown,
		SubjectStats:        subjectStats,
		MemoryFunnel:        funnel,
		StudentLeaderboard:  leaderboard,
		SystemHealth:        h.buildLiveSystemHealth(c),
	}

	if h.Valkey != nil {
		_ = h.Valkey.SetJSON(ctx, infra.AdminDashboardCacheKey, dash, 60*time.Second)
	}
	response.OK(c, dash)
}

func (h *Handler) AdminListUsers(c *gin.Context) {
	page, pageSize, offset := parsePageParams(c)
	keyword := strings.TrimSpace(c.Query("keyword"))
	role := strings.TrimSpace(c.Query("role"))

	q := h.DB.Model(&model.User{})
	if role != "" {
		q = q.Where("role = ?", role)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("username LIKE ? OR nickname LIKE ? OR grade LIKE ?", like, like, like)
	}

	var total int64
	_ = q.Count(&total).Error

	var users []model.User
	if err := q.Order("id ASC").Offset(offset).Limit(pageSize).Find(&users).Error; err != nil {
		response.InternalError(c, "查询用户列表失败")
		return
	}

	items := make([]dto.UserDTO, 0, len(users))
	for _, u := range users {
		uDTO := service.ToUserDTO(u)
		var mTotal, mConq, pTotal, pRight int64
		h.DB.Model(&model.Mistake{}).Where("user_id = ?", u.ID).Count(&mTotal)
		h.DB.Model(&model.Mistake{}).Where("user_id = ? AND status = ?", u.ID, "conquered").Count(&mConq)
		h.DB.Model(&model.PracticeAttempt{}).Where("user_id = ?", u.ID).Count(&pTotal)
		h.DB.Model(&model.PracticeAttempt{}).Where("user_id = ? AND is_correct = ?", u.ID, true).Count(&pRight)

		mt := int(mTotal)
		mc := int(mConq)
		pt := int(pTotal)
		acc := 0.0
		if pTotal > 0 {
			acc = service.Round1(float64(pRight) / float64(pTotal) * 100.0)
		}
		uDTO.MistakeCount = &mt
		uDTO.ConqueredCount = &mc
		uDTO.PracticeCount = &pt
		uDTO.Accuracy = &acc
		items = append(items, uDTO)
	}

	response.OK(c, dto.PageResult[dto.UserDTO]{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func (h *Handler) AdminCreateUser(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
		Role     string `json:"role"`
		Grade    string `json:"grade"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式错误")
		return
	}
	username := strings.TrimSpace(req.Username)
	if len(username) < 2 || len(req.Password) < 6 {
		response.BadRequest(c, "用户名至少 2 位，密码至少 6 位")
		return
	}
	var cnt int64
	h.DB.Model(&model.User{}).Where("username = ?", username).Count(&cnt)
	if cnt > 0 {
		response.BadRequest(c, "该用户名已存在")
		return
	}

	role := strings.TrimSpace(req.Role)
	if role != "admin" {
		role = "student"
	}
	grade := strings.TrimSpace(req.Grade)
	if grade == "" {
		grade = "初二(上)"
	}
	nickname := strings.TrimSpace(req.Nickname)
	if nickname == "" {
		nickname = username
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	now := time.Now()
	u := model.User{
		Username:     username,
		PasswordHash: string(hash),
		Nickname:     nickname,
		Role:         role,
		Grade:        grade,
		StreakDays:   1,
		XP:           50,
		DailyGoal:    10,
		Status:       "active",
		LastActiveAt: &now,
	}
	if err := h.DB.Create(&u).Error; err != nil {
		response.InternalError(c, "创建用户失败: "+err.Error())
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, service.ToUserDTO(u))
}

func (h *Handler) AdminUpdateUser(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的用户 ID")
		return
	}
	var u model.User
	if err := h.DB.First(&u, id).Error; err != nil {
		response.NotFound(c, "未找到该用户")
		return
	}

	var req struct {
		Nickname  *string `json:"nickname"`
		Role      *string `json:"role"`
		Grade     *string `json:"grade"`
		Status    *string `json:"status"`
		Password  *string `json:"password"`
		DailyGoal *int    `json:"daily_goal"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式错误")
		return
	}

	if req.Nickname != nil && strings.TrimSpace(*req.Nickname) != "" {
		u.Nickname = strings.TrimSpace(*req.Nickname)
	}
	if req.Role != nil && (*req.Role == "student" || *req.Role == "admin") {
		u.Role = *req.Role
	}
	if req.Grade != nil {
		u.Grade = strings.TrimSpace(*req.Grade)
	}
	if req.Status != nil && (*req.Status == "active" || *req.Status == "disabled") {
		u.Status = *req.Status
	}
	if req.DailyGoal != nil && *req.DailyGoal > 0 {
		u.DailyGoal = *req.DailyGoal
	}
	if req.Password != nil && strings.TrimSpace(*req.Password) != "" {
		if len(strings.TrimSpace(*req.Password)) < 6 {
			response.BadRequest(c, "新密码长度至少需要 6 位")
			return
		}
		hash, _ := bcrypt.GenerateFromPassword([]byte(strings.TrimSpace(*req.Password)), bcrypt.DefaultCost)
		u.PasswordHash = string(hash)
	}

	if err := h.DB.Save(&u).Error; err != nil {
		response.InternalError(c, "更新用户失败")
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, service.ToUserDTO(u))
}

func (h *Handler) AdminGetUserInsights(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的用户 ID")
		return
	}
	var u model.User
	if err := h.DB.First(&u, id).Error; err != nil {
		response.NotFound(c, "未找到该用户")
		return
	}

	now := time.Now()
	uDTO := service.ToUserDTO(u)
	var mTotal, mConq, pTotal, pRight int64
	h.DB.Model(&model.Mistake{}).Where("user_id = ?", u.ID).Count(&mTotal)
	h.DB.Model(&model.Mistake{}).Where("user_id = ? AND status = ?", u.ID, "conquered").Count(&mConq)
	h.DB.Model(&model.PracticeAttempt{}).Where("user_id = ?", u.ID).Count(&pTotal)
	h.DB.Model(&model.PracticeAttempt{}).Where("user_id = ? AND is_correct = ?", u.ID, true).Count(&pRight)
	mt := int(mTotal)
	mc := int(mConq)
	pt := int(pTotal)
	acc := 0.0
	if pTotal > 0 {
		acc = service.Round1(float64(pRight) / float64(pTotal) * 100.0)
	}
	uDTO.MistakeCount = &mt
	uDTO.ConqueredCount = &mc
	uDTO.PracticeCount = &pt
	uDTO.Accuracy = &acc

	subjMastery := h.Cognitive.ComputeSubjectMastery(u.ID)
	analysis, _ := h.Cognitive.BuildClusterAnalysis(c.Request.Context(), u.ID, "")
	memDist, _, _, _ := h.Cognitive.BuildMemoryItemsAndDist(u.ID)

	var recentMistakes []model.Mistake
	_ = h.DB.Preload("Question").Preload("ErrorTags").Preload("KnowledgePoints").
		Where("user_id = ?", u.ID).Order("updated_at DESC").Limit(8).Find(&recentMistakes).Error
	mDTOs := make([]dto.MistakeDTO, 0, len(recentMistakes))
	for _, rm := range recentMistakes {
		mDTOs = append(mDTOs, service.ToMistakeDTO(rm, now))
	}

	var recentAttempts []model.PracticeAttempt
	_ = h.DB.Where("user_id = ?", u.ID).Order("created_at DESC").Limit(12).Find(&recentAttempts).Error
	qIDs := make([]uint, 0, len(recentAttempts))
	for _, ra := range recentAttempts {
		qIDs = append(qIDs, ra.QuestionID)
	}
	stemMap := map[uint]string{}
	if len(qIDs) > 0 {
		var qs []model.Question
		_ = h.DB.Select("id", "stem").Where("id IN ?", qIDs).Find(&qs).Error
		for _, q := range qs {
			stemMap[q.ID] = q.Stem
		}
	}
	aDTOs := make([]dto.PracticeAttemptDTO, 0, len(recentAttempts))
	for _, ra := range recentAttempts {
		aDTOs = append(aDTOs, service.ToPracticeAttemptDTO(ra, stemMap[ra.QuestionID]))
	}

	response.OK(c, dto.StudentInsightsDTO{
		User:               uDTO,
		SubjectMastery:     subjMastery,
		PriorityQueue:      analysis.PriorityQueue,
		RecentMistakes:     mDTOs,
		RecentAttempts:     aDTOs,
		MemoryDistribution: memDist,
	})
}

func (h *Handler) AdminEncourageUser(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的用户 ID")
		return
	}
	var u model.User
	if err := h.DB.First(&u, id).Error; err != nil {
		response.NotFound(c, "未找到该用户")
		return
	}
	var req struct {
		Note   string `json:"note"`
		Author string `json:"author"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "寄语内容格式错误")
		return
	}
	u.ParentNote = strings.TrimSpace(req.Note)
	author := strings.TrimSpace(req.Author)
	if author == "" {
		author = "姐姐 黄丽"
	}
	u.ParentNoteAuthor = author
	if err := h.DB.Save(&u).Error; err != nil {
		response.InternalError(c, "保存鼓励寄语失败")
		return
	}
	response.OK(c, service.ToUserDTO(u))
}

type adminQuestionPayload struct {
	Code                string                  `json:"code"`
	Subject             string                  `json:"subject"`
	QuestionType        string                  `json:"question_type"`
	Stem                string                  `json:"stem"`
	Options             []string                `json:"options"`
	Images              []string                `json:"images"`
	Answer              string                  `json:"answer"`
	Explanation         string                  `json:"explanation"`
	ConsolidationTip    string                  `json:"consolidation_tip"`
	Difficulty          int                     `json:"difficulty"`
	Score               float64                 `json:"score"`
	PaperID             uint                    `json:"paper_id"`
	SourcePaperTitle    string                  `json:"source_paper_title"`
	KnowledgePointCodes []string                `json:"knowledge_point_codes"`
	ProneErrorTagCodes  []string                `json:"prone_error_tag_codes"`
	KnowledgePoints     []dto.KnowledgePointDTO `json:"knowledge_points"`
	ProneErrorTags      []dto.ErrorTagDTO       `json:"prone_error_tags"`
}

func (h *Handler) resolveQuestionAssociations(req adminQuestionPayload) ([]model.KnowledgePoint, []model.ErrorTag) {
	kpCodes := append([]string{}, req.KnowledgePointCodes...)
	for _, kp := range req.KnowledgePoints {
		if kp.Code != "" {
			kpCodes = append(kpCodes, kp.Code)
		}
	}
	tagCodes := append([]string{}, req.ProneErrorTagCodes...)
	for _, et := range req.ProneErrorTags {
		if et.Code != "" {
			tagCodes = append(tagCodes, et.Code)
		}
	}
	var kps []model.KnowledgePoint
	if len(kpCodes) > 0 {
		_ = h.DB.Where("code IN ?", kpCodes).Find(&kps).Error
	}
	var tags []model.ErrorTag
	if len(tagCodes) > 0 {
		_ = h.DB.Where("code IN ?", tagCodes).Find(&tags).Error
	}
	return kps, tags
}

func (h *Handler) AdminCreateQuestion(c *gin.Context) {
	var req adminQuestionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "真题参数格式错误")
		return
	}
	if strings.TrimSpace(req.Stem) == "" {
		response.BadRequest(c, "题干不能为空")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		code = fmt.Sprintf("Q_ADM_%d", time.Now().UnixNano())
	}
	subj := strings.TrimSpace(req.Subject)
	if subj == "" {
		subj = "物理"
	}
	qType := strings.TrimSpace(req.QuestionType)
	if qType == "" {
		qType = "single_choice"
	}
	diff := req.Difficulty
	if diff <= 0 {
		diff = 3
	}
	score := req.Score
	if score <= 0 {
		score = 2
	}
	paperTitle := strings.TrimSpace(req.SourcePaperTitle)
	if req.PaperID > 0 && paperTitle == "" {
		var p model.ExamPaper
		if h.DB.First(&p, req.PaperID).Error == nil {
			paperTitle = p.Title
		}
	}
	kps, tags := h.resolveQuestionAssociations(req)
	q := model.Question{
		Code:             code,
		Subject:          subj,
		QuestionType:     qType,
		Stem:             strings.TrimSpace(req.Stem),
		OptionsJSON:      model.EncodeStringSlice(req.Options),
		ImagesJSON:       model.EncodeStringSlice(req.Images),
		Answer:           strings.TrimSpace(req.Answer),
		Explanation:      strings.TrimSpace(req.Explanation),
		ConsolidationTip: strings.TrimSpace(req.ConsolidationTip),
		Difficulty:       diff,
		Score:            score,
		PaperID:          req.PaperID,
		SourcePaperTitle: paperTitle,
		KnowledgePoints:  kps,
		ProneErrorTags:   tags,
	}
	if err := h.DB.Create(&q).Error; err != nil {
		response.BadRequest(c, "创建真题失败: "+err.Error())
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, service.ToQuestionDTO(q, ""))
}

func (h *Handler) AdminUpdateQuestion(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的题目 ID")
		return
	}
	var q model.Question
	if err := h.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").First(&q, id).Error; err != nil {
		response.NotFound(c, "未找到该题目")
		return
	}
	var req adminQuestionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式错误")
		return
	}
	if strings.TrimSpace(req.Subject) != "" {
		q.Subject = strings.TrimSpace(req.Subject)
	}
	if strings.TrimSpace(req.QuestionType) != "" {
		q.QuestionType = strings.TrimSpace(req.QuestionType)
	}
	if strings.TrimSpace(req.Stem) != "" {
		q.Stem = strings.TrimSpace(req.Stem)
	}
	if req.Options != nil {
		q.OptionsJSON = model.EncodeStringSlice(req.Options)
	}
	if req.Images != nil {
		q.ImagesJSON = model.EncodeStringSlice(req.Images)
	}
	if req.Answer != "" {
		q.Answer = strings.TrimSpace(req.Answer)
	}
	if req.Explanation != "" {
		q.Explanation = strings.TrimSpace(req.Explanation)
	}
	if req.ConsolidationTip != "" {
		q.ConsolidationTip = strings.TrimSpace(req.ConsolidationTip)
	}
	if req.Difficulty > 0 {
		q.Difficulty = req.Difficulty
	}
	if req.Score > 0 {
		q.Score = req.Score
	}
	if req.PaperID > 0 {
		q.PaperID = req.PaperID
	}
	if req.SourcePaperTitle != "" {
		q.SourcePaperTitle = strings.TrimSpace(req.SourcePaperTitle)
	}

	kps, tags := h.resolveQuestionAssociations(req)
	if req.KnowledgePointCodes != nil || req.KnowledgePoints != nil {
		_ = h.DB.Model(&q).Association("KnowledgePoints").Replace(kps)
		q.KnowledgePoints = kps
	}
	if req.ProneErrorTagCodes != nil || req.ProneErrorTags != nil {
		_ = h.DB.Model(&q).Association("ProneErrorTags").Replace(tags)
		q.ProneErrorTags = tags
	}

	if err := h.DB.Save(&q).Error; err != nil {
		response.InternalError(c, "更新真题失败")
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, service.ToQuestionDTO(q, ""))
}

func (h *Handler) AdminDeleteQuestion(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的题目 ID")
		return
	}
	var q model.Question
	if err := h.DB.First(&q, id).Error; err != nil {
		response.NotFound(c, "未找到该题目")
		return
	}
	_ = h.DB.Model(&q).Association("KnowledgePoints").Clear()
	_ = h.DB.Model(&q).Association("ProneErrorTags").Clear()
	if err := h.DB.Delete(&q).Error; err != nil {
		response.InternalError(c, "删除题目失败")
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) AdminScanLocalBank(c *gin.Context) {
	var req struct {
		DirPath string `json:"dir_path"`
	}
	_ = c.ShouldBindJSON(&req)
	dirPath := strings.TrimSpace(req.DirPath)
	st := h.Cognitive.GetOrInitSettings()
	if dirPath == "" {
		dirPath = st.QuestionBankDir
	}
	if dirPath == "" {
		dirPath = h.Cfg.QuestionBankDir
	}
	if dirPath != "" && dirPath != st.QuestionBankDir {
		st.QuestionBankDir = dirPath
		_ = h.DB.Save(&st).Error
	}

	stats, err := seed.SyncQuestionBank(h.DB, h.Cfg.SeedDir, dirPath)
	if err != nil {
		response.InternalError(c, "扫描同步本地真题库失败: "+err.Error())
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, gin.H{
		"scanned_files":   stats.ScannedFiles,
		"papers_synced":   stats.PapersSynced,
		"questions_total": stats.QuestionsTotal,
		"message":         stats.Message,
	})
}

func (h *Handler) AdminCreateKnowledgePoint(c *gin.Context) {
	var req dto.KnowledgePointDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "知识点参数格式错误")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.BadRequest(c, "知识点名称不能为空")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		code = fmt.Sprintf("KP_ADM_%d", time.Now().Unix())
	}
	subj := strings.TrimSpace(req.Subject)
	if subj == "" {
		subj = "物理"
	}
	diff := req.Difficulty
	if diff <= 0 {
		diff = 3
	}
	imp := req.Importance
	if imp <= 0 {
		imp = 4
	}
	kp := model.KnowledgePoint{
		Code:        code,
		Subject:     subj,
		Chapter:     firstNonBlank(req.Chapter, "综合专题"),
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		FormulaTip:  strings.TrimSpace(req.FormulaTip),
		PitfallTip:  strings.TrimSpace(req.PitfallTip),
		Difficulty:  diff,
		Importance:  imp,
	}
	if err := h.DB.Create(&kp).Error; err != nil {
		response.BadRequest(c, "创建知识点失败: "+err.Error())
		return
	}
	response.OK(c, service.ToKnowledgePointDTO(kp))
}

func (h *Handler) AdminUpdateKnowledgePoint(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的知识点 ID")
		return
	}
	var kp model.KnowledgePoint
	if err := h.DB.First(&kp, id).Error; err != nil {
		response.NotFound(c, "未找到该知识点")
		return
	}
	var req dto.KnowledgePointDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式错误")
		return
	}
	if strings.TrimSpace(req.Subject) != "" {
		kp.Subject = strings.TrimSpace(req.Subject)
	}
	if strings.TrimSpace(req.Chapter) != "" {
		kp.Chapter = strings.TrimSpace(req.Chapter)
	}
	if strings.TrimSpace(req.Name) != "" {
		kp.Name = strings.TrimSpace(req.Name)
	}
	kp.Description = strings.TrimSpace(req.Description)
	kp.FormulaTip = strings.TrimSpace(req.FormulaTip)
	kp.PitfallTip = strings.TrimSpace(req.PitfallTip)
	if req.Difficulty > 0 {
		kp.Difficulty = req.Difficulty
	}
	if req.Importance > 0 {
		kp.Importance = req.Importance
	}
	if err := h.DB.Save(&kp).Error; err != nil {
		response.InternalError(c, "更新知识点失败")
		return
	}
	response.OK(c, service.ToKnowledgePointDTO(kp))
}

func (h *Handler) AdminDeleteKnowledgePoint(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的知识点 ID")
		return
	}
	if err := h.DB.Delete(&model.KnowledgePoint{}, id).Error; err != nil {
		response.InternalError(c, "删除知识点失败")
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) AdminCreateErrorTag(c *gin.Context) {
	var req dto.ErrorTagDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "错因参数格式错误")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.BadRequest(c, "错因标签名称不能为空")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		code = fmt.Sprintf("TAG_ADM_%d", time.Now().Unix())
	}
	sw := req.SeverityWeight
	if sw <= 0 {
		sw = 1.15
	}
	mf := req.MemoryIntervalFactor
	if mf <= 0 {
		mf = 0.95
	}
	et := model.ErrorTag{
		Code:                 code,
		Name:                 strings.TrimSpace(req.Name),
		Category:             firstNonBlank(req.Category, "认知理解"),
		Color:                firstNonBlank(req.Color, "#EF4444"),
		Icon:                 firstNonBlank(req.Icon, "Warning"),
		SeverityWeight:       sw,
		MemoryIntervalFactor: mf,
		RecommendedIntervals: firstNonBlank(req.RecommendedIntervals, "1天 → 3天 → 7天 → 15天 → 30天"),
		CoachAdvice:          strings.TrimSpace(req.CoachAdvice),
	}
	if err := h.DB.Create(&et).Error; err != nil {
		response.BadRequest(c, "创建错因标签失败: "+err.Error())
		return
	}
	response.OK(c, service.ToErrorTagDTO(et))
}

func (h *Handler) AdminUpdateErrorTag(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的错因标签 ID")
		return
	}
	var et model.ErrorTag
	if err := h.DB.First(&et, id).Error; err != nil {
		response.NotFound(c, "未找到该错因标签")
		return
	}
	var req dto.ErrorTagDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式错误")
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		et.Name = strings.TrimSpace(req.Name)
	}
	if strings.TrimSpace(req.Category) != "" {
		et.Category = strings.TrimSpace(req.Category)
	}
	if strings.TrimSpace(req.Color) != "" {
		et.Color = strings.TrimSpace(req.Color)
	}
	if strings.TrimSpace(req.Icon) != "" {
		et.Icon = strings.TrimSpace(req.Icon)
	}
	if req.SeverityWeight > 0 {
		et.SeverityWeight = req.SeverityWeight
	}
	if req.MemoryIntervalFactor > 0 {
		et.MemoryIntervalFactor = req.MemoryIntervalFactor
	}
	if strings.TrimSpace(req.RecommendedIntervals) != "" {
		et.RecommendedIntervals = strings.TrimSpace(req.RecommendedIntervals)
	}
	if strings.TrimSpace(req.CoachAdvice) != "" {
		et.CoachAdvice = strings.TrimSpace(req.CoachAdvice)
	}
	if err := h.DB.Save(&et).Error; err != nil {
		response.InternalError(c, "更新错因标签失败")
		return
	}
	response.OK(c, service.ToErrorTagDTO(et))
}

func maskAPIKey(k string) string {
	k = strings.TrimSpace(k)
	if k == "" {
		return ""
	}
	if len(k) <= 8 {
		return "sk-****"
	}
	return k[:3] + "-****" + k[len(k)-4:]
}

func toSettingsDTO(st model.SystemSetting) dto.SystemSettingsDTO {
	intervals := model.DecodeIntSlice(st.MemoryIntervalsJSON)
	if len(intervals) < 6 {
		intervals = []int{0, 1, 3, 7, 15, 30}
	}
	provider := strings.ToLower(strings.TrimSpace(st.AIProvider))
	if provider != "anthropic" {
		provider = "openai"
	}
	ver := strings.TrimSpace(st.AIAnthropicVersion)
	if ver == "" {
		ver = "2023-06-01"
	}
	authMode := strings.ToLower(strings.TrimSpace(st.AIAuthMode))
	if authMode != "x-api-key" && authMode != "bearer" {
		authMode = "auto"
	}
	maxSteps := st.AIMaxToolSteps
	if maxSteps < 1 || maxSteps > 12 {
		maxSteps = 6
	}
	temp := st.AITemperature
	if temp < 0 || temp > 2 {
		temp = 0.3
	}
	return dto.SystemSettingsDTO{
		AIProvider:          provider,
		AIBaseURL:           st.AIBaseURL,
		AIModel:             st.AIModel,
		AIAPIKeyMasked:      maskAPIKey(st.AIAPIKey),
		AIEnabled:           st.AIEnabled,
		AIAnthropicVersion:  ver,
		AIAuthMode:          authMode,
		AIMaxToolSteps:      maxSteps,
		AITemperature:       temp,
		MemoryIntervalsDays: intervals,
		DailyReviewCap:      st.DailyReviewCap,
		StreakToConquer:     st.StreakToConquer,
		QuestionBankDir:     st.QuestionBankDir,
	}
}

func (h *Handler) AdminGetSettings(c *gin.Context) {
	st := h.Cognitive.GetOrInitSettings()
	response.OK(c, toSettingsDTO(st))
}

func (h *Handler) AdminUpdateSettings(c *gin.Context) {
	st := h.Cognitive.GetOrInitSettings()
	var req struct {
		AIProvider          *string  `json:"ai_provider"`
		AIBaseURL           *string  `json:"ai_base_url"`
		AIModel             *string  `json:"ai_model"`
		AIAPIKey            *string  `json:"ai_api_key"`
		AIEnabled           *bool    `json:"ai_enabled"`
		AIAnthropicVersion  *string  `json:"ai_anthropic_version"`
		AIAuthMode          *string  `json:"ai_auth_mode"`
		AIMaxToolSteps      *int     `json:"ai_max_tool_steps"`
		AITemperature       *float64 `json:"ai_temperature"`
		MemoryIntervalsDays []int    `json:"memory_intervals_days"`
		DailyReviewCap      *int     `json:"daily_review_cap"`
		StreakToConquer     *int     `json:"streak_to_conquer"`
		QuestionBankDir     *string  `json:"question_bank_dir"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "系统设置参数格式错误")
		return
	}
	if req.AIProvider != nil {
		p := strings.ToLower(strings.TrimSpace(*req.AIProvider))
		if p == "anthropic" {
			st.AIProvider = "anthropic"
		} else if p != "" {
			st.AIProvider = "openai"
		}
	}
	if req.AIBaseURL != nil && strings.TrimSpace(*req.AIBaseURL) != "" {
		st.AIBaseURL = strings.TrimSpace(*req.AIBaseURL)
	}
	if req.AIModel != nil && strings.TrimSpace(*req.AIModel) != "" {
		st.AIModel = strings.TrimSpace(*req.AIModel)
	}
	if req.AIAPIKey != nil {
		trimmed := strings.TrimSpace(*req.AIAPIKey)
		if !strings.Contains(trimmed, "****") {
			st.AIAPIKey = trimmed
		}
	}
	if req.AIEnabled != nil {
		st.AIEnabled = *req.AIEnabled
	}
	if req.AIAnthropicVersion != nil && strings.TrimSpace(*req.AIAnthropicVersion) != "" {
		st.AIAnthropicVersion = strings.TrimSpace(*req.AIAnthropicVersion)
	}
	if req.AIAuthMode != nil && strings.TrimSpace(*req.AIAuthMode) != "" {
		m := strings.ToLower(strings.TrimSpace(*req.AIAuthMode))
		if m == "x-api-key" || m == "bearer" || m == "auto" {
			st.AIAuthMode = m
		}
	}
	if req.AIMaxToolSteps != nil {
		steps := *req.AIMaxToolSteps
		if steps < 1 {
			steps = 1
		}
		if steps > 12 {
			steps = 12
		}
		st.AIMaxToolSteps = steps
	}
	if req.AITemperature != nil && *req.AITemperature >= 0 && *req.AITemperature <= 2 {
		st.AITemperature = *req.AITemperature
	}
	if len(req.MemoryIntervalsDays) >= 5 {
		if len(req.MemoryIntervalsDays) == 5 {
			req.MemoryIntervalsDays = append([]int{0}, req.MemoryIntervalsDays...)
		}
		st.MemoryIntervalsJSON = model.EncodeIntSlice(req.MemoryIntervalsDays)
	}
	if req.DailyReviewCap != nil && *req.DailyReviewCap > 0 {
		st.DailyReviewCap = *req.DailyReviewCap
	}
	if req.StreakToConquer != nil && *req.StreakToConquer >= 1 {
		st.StreakToConquer = *req.StreakToConquer
	}
	if req.QuestionBankDir != nil {
		st.QuestionBankDir = strings.TrimSpace(*req.QuestionBankDir)
	}

	if err := h.DB.Save(&st).Error; err != nil {
		response.InternalError(c, "保存系统设置失败")
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateAdminCache(c.Request.Context())
	}
	response.OK(c, toSettingsDTO(st))
}

func (h *Handler) AdminTestAIConnection(c *gin.Context) {
	var req agent.TestConnectionOverride
	_ = c.ShouldBindJSON(&req)
	res := h.Agent.TestConnection(c.Request.Context(), req)
	response.OK(c, res)
}

func (h *Handler) AdminListCasbinPolicies(c *gin.Context) {
	response.OK(c, h.Casbin.ListPolicies())
}

func (h *Handler) AdminAddCasbinPolicy(c *gin.Context) {
	var req dto.CasbinPolicyDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "权限策略格式错误")
		return
	}
	if strings.TrimSpace(req.Role) == "" || strings.TrimSpace(req.Path) == "" {
		response.BadRequest(c, "角色 (role) 与路径 (path) 不能为空")
		return
	}
	policies, err := h.Casbin.AddPolicy(req.Role, req.Path, req.Method)
	if err != nil {
		response.BadRequest(c, "添加权限策略失败: "+err.Error())
		return
	}
	response.OK(c, policies)
}

func (h *Handler) AdminRemoveCasbinPolicy(c *gin.Context) {
	var req dto.CasbinPolicyDTO
	_ = c.ShouldBindJSON(&req)
	if req.Role == "" {
		req.Role = c.Query("role")
	}
	if req.Path == "" {
		req.Path = c.Query("path")
	}
	if req.Method == "" {
		req.Method = c.Query("method")
	}
	if strings.TrimSpace(req.Role) == "" || strings.TrimSpace(req.Path) == "" {
		response.BadRequest(c, "角色 (role) 与路径 (path) 不能为空")
		return
	}
	policies, err := h.Casbin.RemovePolicy(req.Role, req.Path, req.Method)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, policies)
}

func firstNonBlank(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}
