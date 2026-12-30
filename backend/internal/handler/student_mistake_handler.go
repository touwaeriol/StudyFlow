package handler

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/middleware"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"gorm.io/gorm"
)

func (h *Handler) GetStudentDashboard(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var user model.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		response.NotFound(c, "未找到学生账号")
		return
	}

	now := time.Now()
	startToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var todayAttempts []model.PracticeAttempt
	_ = h.DB.Where("user_id = ? AND created_at >= ?", userID, startToday).Find(&todayAttempts).Error
	todayPracticed := len(todayAttempts)
	todayCorrect := 0
	for _, a := range todayAttempts {
		if a.IsCorrect {
			todayCorrect++
		}
	}
	todayAcc := 0.0
	if todayPracticed > 0 {
		todayAcc = service.Round1(float64(todayCorrect) / float64(todayPracticed) * 100.0)
	}

	var mistakes []model.Mistake
	_ = h.DB.Where("user_id = ?", userID).Find(&mistakes).Error
	totalMistakes := len(mistakes)
	unconquered := 0
	consolidating := 0
	conquered := 0
	for _, m := range mistakes {
		if m.Status == "conquered" {
			conquered++
			if m.MemoryLevel >= 2 && m.MemoryLevel < 5 {
				consolidating++
			}
		} else {
			unconquered++
			if m.MemoryLevel == 1 {
				consolidating++
			}
		}
	}
	conquestRate := 0.0
	if totalMistakes > 0 {
		conquestRate = service.Round1(float64(conquered) / float64(totalMistakes) * 100.0)
	}

	analysis, _ := h.Cognitive.BuildClusterAnalysis(c.Request.Context(), userID, "")
	memDist, _, dueToday, _ := h.Cognitive.BuildMemoryItemsAndDist(userID)
	subjMastery := h.Cognitive.ComputeSubjectMastery(userID)

	topClusters := analysis.ErrorTagClusters
	if len(topClusters) > 4 {
		topClusters = topClusters[:4]
	}
	topPQ := analysis.PriorityQueue
	if len(topPQ) > 6 {
		topPQ = topPQ[:6]
	}

	// Build personalized daily advice
	headline := "今日状态极佳！建议挑选一套北京初二真题进行限时演练，保持手感！"
	highlights := make([]string, 0, 3)
	if len(dueToday) > 0 && len(topPQ) > 0 {
		headline = fmt.Sprintf("今日建议先用 %d 分钟完成 %d 个到期记忆巩固点，再集中突破【%s·%s × %s】！",
			len(dueToday)*3, len(dueToday), topPQ[0].Subject, topPQ[0].KnowledgePointName, topPQ[0].ErrorTagName)
	} else if len(topPQ) > 0 {
		headline = fmt.Sprintf("今日主攻目标：集中火力攻克【%s·%s × %s】，连对达标即可移出优先清单！",
			topPQ[0].Subject, topPQ[0].KnowledgePointName, topPQ[0].ErrorTagName)
	} else if len(dueToday) > 0 {
		headline = fmt.Sprintf("优先练习清单已全部清零！今天只需花 %d 分钟完成 %d 个到期记忆保鲜抽查！",
			len(dueToday)*3, len(dueToday))
	}

	if len(topClusters) > 0 {
		tc := topClusters[0]
		highlights = append(highlights, fmt.Sprintf("高频错因预警：【%s】占你错因总数的 %.1f%%，%s", tc.TagName, tc.SharePercent, tc.CoachDiagnosis))
	}
	if len(dueToday) > 0 {
		d0 := dueToday[0]
		highlights = append(highlights, fmt.Sprintf("记忆保鲜提示：【%s · %s】处于 %s（当前留存率 %.1f%%），今天完成 1 道变式提取即可晋升下一记忆等级！",
			d0.Subject, d0.KnowledgePointName, d0.MemoryLevelName, d0.RetentionEstimate))
	}
	if len(topPQ) > 0 && topPQ[0].ConsecutiveCorrect > 0 {
		highlights = append(highlights, fmt.Sprintf("冲刺破壁机会：【%s】已连对 %d 次，再答对 1 道同类真题即可正式标记【已攻克】！",
			topPQ[0].KnowledgePointName, topPQ[0].ConsecutiveCorrect))
	}
	if len(highlights) == 0 {
		highlights = append(highlights, "坚持‘错题归因 → 变式推练 → 复验攻克 → 间隔巩固’四步闭环，考前稳步提升长期记忆留存率。")
	}

	response.OK(c, dto.StudentDashboardDTO{
		UserSummary: dto.UserSummaryDTO{
			UserDTO:        service.ToUserDTO(user),
			TodayPracticed: todayPracticed,
			TodayCorrect:   todayCorrect,
			TodayAccuracy:  todayAcc,
		},
		KPI: dto.StudentKPIDTO{
			TotalMistakes:       totalMistakes,
			UnconqueredMistakes: unconquered,
			ConsolidatingCount:  consolidating,
			ConqueredMistakes:   conquered,
			ConquestRate:        conquestRate,
			DueReviewsToday:     len(dueToday),
			PriorityItemsCount:  len(analysis.PriorityQueue),
		},
		TopErrorClusters:   topClusters,
		PriorityQueue:      topPQ,
		DueReviews:         dueToday,
		SubjectMastery:     subjMastery,
		MemoryDistribution: memDist,
		AIDailyAdvice: dto.AIDailyAdviceDTO{
			Headline:   headline,
			Highlights: highlights,
		},
	})
}

func (h *Handler) ListMistakes(c *gin.Context) {
	userID := middleware.GetUserID(c)
	page, pageSize, offset := parsePageParams(c)

	subject := strings.TrimSpace(c.Query("subject"))
	status := strings.TrimSpace(c.Query("status"))
	tagCode := strings.TrimSpace(c.Query("error_tag_code"))
	kpCode := strings.TrimSpace(c.Query("knowledge_point_code"))
	keyword := strings.TrimSpace(c.Query("keyword"))

	q := h.DB.Model(&model.Mistake{}).Where("mistakes.user_id = ?", userID)
	if subject != "" {
		q = q.Where("mistakes.subject = ?", subject)
	}
	if status != "" {
		q = q.Where("mistakes.status = ?", status)
	}
	if tagCode != "" {
		q = q.Where("mistakes.id IN (?)",
			h.DB.Table("mistake_error_tags").
				Select("mistake_error_tags.mistake_id").
				Joins("JOIN error_tags ON error_tags.id = mistake_error_tags.error_tag_id").
				Where("error_tags.code = ?", tagCode))
	}
	if kpCode != "" {
		q = q.Where("mistakes.id IN (?)",
			h.DB.Table("mistake_knowledge_points").
				Select("mistake_knowledge_points.mistake_id").
				Joins("JOIN knowledge_points ON knowledge_points.id = mistake_knowledge_points.knowledge_point_id").
				Where("knowledge_points.code = ?", kpCode))
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Joins("LEFT JOIN questions ON questions.id = mistakes.question_id").
			Where("mistakes.why_wrong LIKE ? OR questions.stem LIKE ? OR questions.source_paper_title LIKE ?", like, like, like)
	}

	var total int64
	_ = q.Count(&total).Error

	var rows []model.Mistake
	if err := q.Preload("Question").
		Preload("Question.KnowledgePoints").
		Preload("ErrorTags").
		Preload("KnowledgePoints").
		Order("mistakes.status DESC, mistakes.priority_score DESC, mistakes.updated_at DESC").
		Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
		response.InternalError(c, "查询错题本失败")
		return
	}

	now := time.Now()
	items := make([]dto.MistakeDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, service.ToMistakeDTO(r, now))
	}
	response.OK(c, dto.PageResult[dto.MistakeDTO]{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func (h *Handler) GetMistakeDetail(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的错题 ID")
		return
	}

	var m model.Mistake
	if err := h.DB.Preload("Question").
		Preload("Question.KnowledgePoints").
		Preload("Question.ProneErrorTags").
		Preload("ErrorTags").
		Preload("KnowledgePoints").
		Where("id = ? AND user_id = ?", id, userID).First(&m).Error; err != nil {
		response.NotFound(c, "未找到该错题记录")
		return
	}

	var attempts []model.PracticeAttempt
	_ = h.DB.Where("user_id = ? AND (question_id = ? OR mistake_id = ?)", userID, m.QuestionID, m.ID).
		Order("created_at DESC").Limit(15).Find(&attempts).Error
	attemptDTOs := make([]dto.PracticeAttemptDTO, 0, len(attempts))
	for _, a := range attempts {
		attemptDTOs = append(attemptDTOs, service.ToPracticeAttemptDTO(a, m.Question.Stem))
	}

	// Find up to 4 similar true questions from same knowledge point or subject
	var simQuestions []model.Question
	kps := m.KnowledgePoints
	if len(kps) == 0 {
		kps = m.Question.KnowledgePoints
	}
	if len(kps) > 0 {
		_ = h.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").
			Where("is_custom = ? AND id != ? AND id IN (?)",
				false, m.QuestionID,
				h.DB.Table("question_knowledge_points").Select("question_id").Where("knowledge_point_id = ?", kps[0].ID)).
			Limit(4).Find(&simQuestions).Error
	}
	if len(simQuestions) < 3 {
		var extra []model.Question
		_ = h.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").
			Where("is_custom = ? AND subject = ? AND id != ?", false, m.Subject, m.QuestionID).
			Limit(4).Find(&extra).Error
		seen := map[uint]bool{m.QuestionID: true}
		for _, sq := range simQuestions {
			seen[sq.ID] = true
		}
		for _, eq := range extra {
			if !seen[eq.ID] && len(simQuestions) < 4 {
				seen[eq.ID] = true
				simQuestions = append(simQuestions, eq)
			}
		}
	}
	simDTOs := make([]dto.QuestionDTO, 0, len(simQuestions))
	for _, sq := range simQuestions {
		simDTOs = append(simDTOs, service.ToQuestionDTO(sq, "同考点举一反三北京真题"))
	}

	response.OK(c, gin.H{
		"mistake":           service.ToMistakeDTO(m, time.Now()),
		"attempts":          attemptDTOs,
		"similar_questions": simDTOs,
	})
}

func (h *Handler) CreateMistake(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req struct {
		QuestionID          uint     `json:"question_id"`
		Subject             string   `json:"subject"`
		CustomStem          string   `json:"custom_stem"`
		CustomType          string   `json:"custom_type"`
		CustomOptions       []string `json:"custom_options"`
		CustomImages        []string `json:"custom_images"`
		CustomAnswer        string   `json:"custom_answer"`
		CustomExplanation   string   `json:"custom_explanation"`
		MyWrongAnswer       string   `json:"my_wrong_answer"`
		WhyWrong            string   `json:"why_wrong"`
		ErrorTagCodes       []string `json:"error_tag_codes"`
		KnowledgePointCodes []string `json:"knowledge_point_codes"`
		Severity            int      `json:"severity"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "错题录入参数格式错误")
		return
	}

	var tags []model.ErrorTag
	if len(req.ErrorTagCodes) > 0 {
		_ = h.DB.Where("code IN ?", req.ErrorTagCodes).Find(&tags).Error
	}
	var kps []model.KnowledgePoint
	if len(req.KnowledgePointCodes) > 0 {
		_ = h.DB.Where("code IN ?", req.KnowledgePointCodes).Find(&kps).Error
	}

	var q model.Question
	if req.QuestionID > 0 {
		if err := h.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").First(&q, req.QuestionID).Error; err != nil {
			response.NotFound(c, "所选真题不存在")
			return
		}
	} else {
		stem := strings.TrimSpace(req.CustomStem)
		if stem == "" {
			response.BadRequest(c, "请选择真题库题目或填写自定义错题题干")
			return
		}
		subj := strings.TrimSpace(req.Subject)
		if subj == "" {
			subj = "物理"
		}
		qType := strings.TrimSpace(req.CustomType)
		if qType == "" {
			qType = "single_choice"
		}
		cleanImages := make([]string, 0, len(req.CustomImages))
		for _, img := range req.CustomImages {
			img = strings.TrimSpace(strings.ReplaceAll(img, "\\", "/"))
			if img == "" {
				continue
			}
			if !strings.HasPrefix(img, "/uploads/") && !strings.HasPrefix(img, "http://") && !strings.HasPrefix(img, "https://") && !strings.HasPrefix(img, "data:image/") {
				if strings.HasPrefix(img, "uploads/") {
					img = "/" + img
				} else {
					img = "/uploads/" + strings.TrimLeft(img, "/")
				}
			}
			cleanImages = append(cleanImages, img)
		}
		q = model.Question{
			Code:             fmt.Sprintf("Q_CUSTOM_U%d_%d", userID, time.Now().UnixNano()),
			Subject:          subj,
			QuestionType:     qType,
			Stem:             stem,
			OptionsJSON:      model.EncodeStringSlice(req.CustomOptions),
			ImagesJSON:       model.EncodeStringSlice(cleanImages),
			Answer:           strings.TrimSpace(req.CustomAnswer),
			Explanation:      strings.TrimSpace(req.CustomExplanation),
			ConsolidationTip: "结合错因反思定期完成闭卷变式复验。",
			Difficulty:       3,
			Score:            2,
			SourcePaperTitle: "手动录入错题",
			IsCustom:         true,
			KnowledgePoints:  kps,
			ProneErrorTags:   tags,
		}
		if err := h.DB.Create(&q).Error; err != nil {
			response.InternalError(c, "创建自定义题目失败: "+err.Error())
			return
		}
	}

	if len(kps) == 0 && len(q.KnowledgePoints) > 0 {
		kps = q.KnowledgePoints
	}
	if len(tags) == 0 && len(q.ProneErrorTags) > 0 {
		tags = q.ProneErrorTags[:1]
	}
	if len(tags) == 0 {
		_ = h.DB.Where("code = ?", "CONCEPT_CONFUSION").Find(&tags).Error
	}

	severity := req.Severity
	if severity < 1 || severity > 3 {
		severity = 2
	}
	subj := strings.TrimSpace(req.Subject)
	if subj == "" {
		subj = q.Subject
	}

	now := time.Now()
	nextAt := now.Add(12 * time.Hour)

	// Check if mistake for (user_id, question_id) already exists -> update & reopen cleanly
	var existing model.Mistake
	if err := h.DB.Where("user_id = ? AND question_id = ?", userID, q.ID).First(&existing).Error; err == nil {
		existing.MyWrongAnswer = strings.TrimSpace(req.MyWrongAnswer)
		if strings.TrimSpace(req.WhyWrong) != "" {
			existing.WhyWrong = strings.TrimSpace(req.WhyWrong)
		}
		existing.Severity = severity
		existing.Status = "unconquered"
		existing.InPriorityQueue = true
		existing.MemoryLevel = 0
		existing.ConsecutiveCorrect = 0
		existing.NextReviewAt = &nextAt
		_ = h.DB.Model(&existing).Association("ErrorTags").Replace(tags)
		_ = h.DB.Model(&existing).Association("KnowledgePoints").Replace(kps)
		existing.ErrorTags = tags
		existing.KnowledgePoints = kps
		existing.PriorityScore = service.ComputeMistakePriorityScore(existing, now)
		_ = h.DB.Save(&existing).Error
		existing.Question = q

		if h.Valkey != nil {
			h.Valkey.InvalidateUserCaches(c.Request.Context(), userID)
		}
		response.OK(c, service.ToMistakeDTO(existing, now))
		return
	}

	m := model.Mistake{
		UserID:             userID,
		QuestionID:         q.ID,
		Question:           q,
		Subject:            subj,
		MyWrongAnswer:      strings.TrimSpace(req.MyWrongAnswer),
		WhyWrong:           strings.TrimSpace(req.WhyWrong),
		Severity:           severity,
		Status:             "unconquered",
		MemoryLevel:        0,
		PracticeCount:      1,
		CorrectCount:       0,
		ConsecutiveCorrect: 0,
		InPriorityQueue:    true,
		LastPracticedAt:    &now,
		NextReviewAt:       &nextAt,
		ErrorTags:          tags,
		KnowledgePoints:    kps,
	}
	m.PriorityScore = service.ComputeMistakePriorityScore(m, now)
	if err := h.DB.Create(&m).Error; err != nil {
		response.InternalError(c, "保存错题失败: "+err.Error())
		return
	}

	if h.Valkey != nil {
		h.Valkey.InvalidateUserCaches(c.Request.Context(), userID)
	}
	response.OK(c, service.ToMistakeDTO(m, now))
}

func (h *Handler) UpdateMistake(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的错题 ID")
		return
	}

	var m model.Mistake
	if err := h.DB.Preload("Question").Preload("ErrorTags").Preload("KnowledgePoints").
		Where("id = ? AND user_id = ?", id, userID).First(&m).Error; err != nil {
		response.NotFound(c, "未找到该错题")
		return
	}

	var req struct {
		MyWrongAnswer       *string  `json:"my_wrong_answer"`
		WhyWrong            *string  `json:"why_wrong"`
		ErrorTagCodes       []string `json:"error_tag_codes"`
		KnowledgePointCodes []string `json:"knowledge_point_codes"`
		Severity            *int     `json:"severity"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "更新参数格式错误")
		return
	}

	if req.MyWrongAnswer != nil {
		m.MyWrongAnswer = strings.TrimSpace(*req.MyWrongAnswer)
	}
	if req.WhyWrong != nil {
		m.WhyWrong = strings.TrimSpace(*req.WhyWrong)
	}
	if req.Severity != nil && *req.Severity >= 1 && *req.Severity <= 3 {
		m.Severity = *req.Severity
	}
	if req.ErrorTagCodes != nil {
		var tags []model.ErrorTag
		if len(req.ErrorTagCodes) > 0 {
			_ = h.DB.Where("code IN ?", req.ErrorTagCodes).Find(&tags).Error
		}
		_ = h.DB.Model(&m).Association("ErrorTags").Replace(tags)
		m.ErrorTags = tags
	}
	if req.KnowledgePointCodes != nil {
		var kps []model.KnowledgePoint
		if len(req.KnowledgePointCodes) > 0 {
			_ = h.DB.Where("code IN ?", req.KnowledgePointCodes).Find(&kps).Error
		}
		_ = h.DB.Model(&m).Association("KnowledgePoints").Replace(kps)
		m.KnowledgePoints = kps
	}

	now := time.Now()
	m.PriorityScore = service.ComputeMistakePriorityScore(m, now)
	if err := h.DB.Save(&m).Error; err != nil {
		response.InternalError(c, "更新错题失败")
		return
	}

	if h.Valkey != nil {
		h.Valkey.InvalidateUserCaches(c.Request.Context(), userID)
	}
	response.OK(c, service.ToMistakeDTO(m, now))
}

func (h *Handler) DeleteMistake(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的错题 ID")
		return
	}

	var m model.Mistake
	if err := h.DB.Where("id = ? AND user_id = ?", id, userID).First(&m).Error; err != nil {
		response.NotFound(c, "未找到该错题")
		return
	}
	_ = h.DB.Model(&m).Association("ErrorTags").Clear()
	_ = h.DB.Model(&m).Association("KnowledgePoints").Clear()
	if err := h.DB.Delete(&m).Error; err != nil {
		response.InternalError(c, "删除错题失败")
		return
	}
	if h.Valkey != nil {
		h.Valkey.InvalidateUserCaches(c.Request.Context(), userID)
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) ReverifyMistake(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的错题 ID")
		return
	}

	var m model.Mistake
	if err := h.DB.Preload("Question").Preload("Question.KnowledgePoints").
		Preload("ErrorTags").Preload("KnowledgePoints").
		Where("id = ? AND user_id = ?", id, userID).First(&m).Error; err != nil {
		response.NotFound(c, "未找到该错题")
		return
	}

	var req struct {
		Passed bool   `json:"passed"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "复验参数错误")
		return
	}

	now := time.Now()
	intervals, streakToConquer := h.Cognitive.GetIntervalsDays()
	if strings.TrimSpace(req.Note) != "" {
		m.ReverifyNote = strings.TrimSpace(req.Note)
		if m.WhyWrong == "" {
			m.WhyWrong = m.ReverifyNote
		}
	}

	kpName := m.Subject + "核心考点"
	if len(m.KnowledgePoints) > 0 {
		kpName = m.KnowledgePoints[0].Name
	} else if len(m.Question.KnowledgePoints) > 0 {
		kpName = m.Question.KnowledgePoints[0].Name
	}

	var enc dto.EncouragementDTO
	var nextPlan string

	if req.Passed {
		m.Status = "conquered"
		m.InPriorityQueue = false
		if m.MemoryLevel < 2 {
			m.MemoryLevel = 2
		} else if m.MemoryLevel < 5 {
			m.MemoryLevel++
		}
		m.PracticeCount++
		m.CorrectCount++
		if m.ConsecutiveCorrect < streakToConquer {
			m.ConsecutiveCorrect = streakToConquer
		} else {
			m.ConsecutiveCorrect++
		}
		m.ConqueredAt = &now
		m.LastPracticedAt = &now
		nextAt, nextLabel := service.ComputeNextReviewTime(now, m.MemoryLevel, m.ErrorTags, intervals)
		m.NextReviewAt = &nextAt
		m.PriorityScore = service.ComputeMistakePriorityScore(m, now)
		_ = h.DB.Save(&m).Error

		_ = h.DB.Model(&model.User{}).Where("id = ?", userID).
			Update("xp", gorm.Expr("xp + ?", 30)).Error

		nextPlan = fmt.Sprintf("已升至 L%d，将于 %s（%s）自动提醒进行记忆保鲜巩固",
			m.MemoryLevel, nextAt.Format("01月02日"), nextLabel)
		enc = dto.EncouragementDTO{
			Tone:     "milestone",
			Badge:    "🏆 复验通关 · 移出优先清单 +30 XP",
			Headline: fmt.Sprintf("祝贺！你已彻底攻克【%s】！", kpName),
			Message:  fmt.Sprintf("这道错题已正式标记为【已攻克】，自动退出优先练习清单并转入艾宾浩斯 L%d 记忆巩固计划（%s）！", m.MemoryLevel, nextLabel),
		}
	} else {
		m.Status = "unconquered"
		m.InPriorityQueue = true
		m.MemoryLevel = 0
		m.PracticeCount++
		m.ConsecutiveCorrect = 0
		m.LastPracticedAt = &now
		nextAt := now.Add(12 * time.Hour)
		m.NextReviewAt = &nextAt
		m.PriorityScore = service.ComputeMistakePriorityScore(m, now)
		_ = h.DB.Save(&m).Error

		nextPlan = "已保留在优先练习清单（L0 易错警示期），建议今天结合同类真题变式再练一轮"
		enc = dto.EncouragementDTO{
			Tone:     "warm_encourage",
			Badge:    "🌱 诚实复验是真学霸的品质",
			Headline: "主动发现还没吃透的地方，比盲目过关更有价值！",
			Message:  fmt.Sprintf("已将【%s】保留在优先练习清单首位，点击‘定向推练’做 3 道北京同类真题对比一下，很快就能真正拿下！", kpName),
		}
	}

	if h.Valkey != nil {
		h.Valkey.InvalidateUserCaches(c.Request.Context(), userID)
	}

	response.OK(c, gin.H{
		"mistake":          service.ToMistakeDTO(m, now),
		"encouragement":    enc,
		"next_review_plan": nextPlan,
	})
}
