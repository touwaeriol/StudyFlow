package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/middleware"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
)

func (h *Handler) GetClusterAnalysis(c *gin.Context) {
	userID := middleware.GetUserID(c)
	subject := strings.TrimSpace(c.Query("subject"))
	analysis, err := h.Cognitive.BuildClusterAnalysis(c.Request.Context(), userID, subject)
	if err != nil {
		response.InternalError(c, "错因聚类分析失败: "+err.Error())
		return
	}
	response.OK(c, analysis)
}

func (h *Handler) ListPapers(c *gin.Context) {
	subject := strings.TrimSpace(c.Query("subject"))
	q := h.DB.Model(&model.ExamPaper{})
	if subject != "" {
		q = q.Where("subject = ?", subject)
	}
	var papers []model.ExamPaper
	if err := q.Order("id ASC").Find(&papers).Error; err != nil {
		response.InternalError(c, "查询真题试卷列表失败")
		return
	}

	type paperCnt struct {
		PaperID uint
		Cnt     int
	}
	var cnts []paperCnt
	_ = h.DB.Model(&model.Question{}).Select("paper_id, count(*) as cnt").
		Where("is_custom = ?", false).Group("paper_id").Scan(&cnts).Error
	cntMap := map[uint]int{}
	for _, pc := range cnts {
		cntMap[pc.PaperID] = pc.Cnt
	}

	out := make([]dto.ExamPaperDTO, 0, len(papers))
	for _, p := range papers {
		out = append(out, service.ToExamPaperDTO(p, cntMap[p.ID]))
	}
	response.OK(c, out)
}

func (h *Handler) GetPaperDetail(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的试卷 ID")
		return
	}
	var paper model.ExamPaper
	if err := h.DB.First(&paper, id).Error; err != nil {
		response.NotFound(c, "未找到该真题试卷")
		return
	}
	var questions []model.Question
	_ = h.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").
		Where("paper_id = ?", paper.ID).Order("id ASC").Find(&questions).Error

	qDTOs := make([]dto.QuestionDTO, 0, len(questions))
	for _, q := range questions {
		qDTOs = append(qDTOs, service.ToQuestionDTO(q, ""))
	}
	response.OK(c, gin.H{
		"paper":     service.ToExamPaperDTO(paper, len(qDTOs)),
		"questions": qDTOs,
	})
}

func (h *Handler) ListQuestions(c *gin.Context) {
	page, pageSize, offset := parsePageParams(c)

	subject := strings.TrimSpace(c.Query("subject"))
	qType := strings.TrimSpace(c.Query("question_type"))
	kpCode := strings.TrimSpace(c.Query("knowledge_point_code"))
	tagCode := strings.TrimSpace(c.Query("error_tag_code"))
	paperID, _ := strconv.Atoi(c.Query("paper_id"))
	difficulty, _ := strconv.Atoi(c.Query("difficulty"))
	keyword := strings.TrimSpace(c.Query("keyword"))

	q := h.DB.Model(&model.Question{}).Where("questions.is_custom = ?", false)
	if subject != "" {
		q = q.Where("questions.subject = ?", subject)
	}
	if qType != "" {
		q = q.Where("questions.question_type = ?", qType)
	}
	if paperID > 0 {
		q = q.Where("questions.paper_id = ?", paperID)
	}
	if difficulty > 0 {
		q = q.Where("questions.difficulty = ?", difficulty)
	}
	if kpCode != "" {
		q = q.Where("questions.id IN (?)",
			h.DB.Table("question_knowledge_points").
				Select("question_knowledge_points.question_id").
				Joins("JOIN knowledge_points ON knowledge_points.id = question_knowledge_points.knowledge_point_id").
				Where("knowledge_points.code = ?", kpCode))
	}
	if tagCode != "" {
		q = q.Where("questions.id IN (?)",
			h.DB.Table("question_error_tags").
				Select("question_error_tags.question_id").
				Joins("JOIN error_tags ON error_tags.id = question_error_tags.error_tag_id").
				Where("error_tags.code = ?", tagCode))
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("questions.stem LIKE ? OR questions.explanation LIKE ? OR questions.source_paper_title LIKE ?", like, like, like)
	}

	var total int64
	_ = q.Count(&total).Error

	var rows []model.Question
	if err := q.Preload("KnowledgePoints").Preload("ProneErrorTags").
		Order("questions.id ASC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
		response.InternalError(c, "查询真题列表失败")
		return
	}
	items := make([]dto.QuestionDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, service.ToQuestionDTO(r, ""))
	}
	response.OK(c, dto.PageResult[dto.QuestionDTO]{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func (h *Handler) GetQuestionDetail(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的真题 ID")
		return
	}
	var q model.Question
	if err := h.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").First(&q, id).Error; err != nil {
		response.NotFound(c, "未找到该真题")
		return
	}
	response.OK(c, service.ToQuestionDTO(q, ""))
}

func (h *Handler) GeneratePractice(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req service.GeneratePracticeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "推练请求参数格式错误")
		return
	}
	sess, err := h.Cognitive.GeneratePracticeSession(c.Request.Context(), userID, req)
	if err != nil {
		response.InternalError(c, "生成定向推练失败: "+err.Error())
		return
	}
	response.OK(c, sess)
}

func (h *Handler) GetPracticeSession(c *gin.Context) {
	userID := middleware.GetUserID(c)
	role := middleware.GetUserRole(c)
	sessionID := strings.TrimSpace(c.Param("session_id"))
	if sessionID == "" {
		response.BadRequest(c, "缺少 session_id")
		return
	}
	sess, err := h.Cognitive.GetPracticeSession(c.Request.Context(), userID, role, sessionID)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.OK(c, sess)
}

func (h *Handler) SubmitPracticeItem(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req service.SubmitPracticeItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "提交作答参数格式错误")
		return
	}
	if req.QuestionID == 0 {
		response.BadRequest(c, "缺少 question_id")
		return
	}
	res, err := h.Cognitive.SubmitPracticeItem(c.Request.Context(), userID, req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, res)
}

func (h *Handler) FinishPractice(c *gin.Context) {
	userID := middleware.GetUserID(c)
	sessionID := strings.TrimSpace(c.Param("session_id"))
	if sessionID == "" {
		response.BadRequest(c, "缺少 session_id")
		return
	}
	res, err := h.Cognitive.FinishPracticeSession(c.Request.Context(), userID, sessionID)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetMemoryOverview(c *gin.Context) {
	userID := middleware.GetUserID(c)
	overview, err := h.Cognitive.BuildMemoryOverview(c.Request.Context(), userID, false)
	if err != nil {
		response.InternalError(c, "加载记忆巩固引擎数据失败: "+err.Error())
		return
	}
	response.OK(c, overview)
}

func (h *Handler) RefreshAIMemoryPlan(c *gin.Context) {
	userID := middleware.GetUserID(c)
	overview, err := h.Cognitive.BuildMemoryOverview(c.Request.Context(), userID, true)
	if err != nil {
		response.InternalError(c, "生成个性化 AI 记忆规划失败: "+err.Error())
		return
	}
	response.OK(c, overview.AIScheduleAdvice)
}
