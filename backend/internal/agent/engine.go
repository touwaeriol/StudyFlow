package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"gorm.io/gorm"
)

type AgentEngine struct {
	DB        *gorm.DB
	Valkey    *infra.ValkeyStore
	Cognitive *service.CognitiveService
	Registry  *ToolRegistry
}

func NewAgentEngine(db *gorm.DB, vk *infra.ValkeyStore, cog *service.CognitiveService) *AgentEngine {
	return &AgentEngine{
		DB:        db,
		Valkey:    vk,
		Cognitive: cog,
		Registry:  BuildDomainToolRegistry(db, vk, cog),
	}
}

func (e *AgentEngine) GetToolsOverview(callerRole string) dto.AgentToolsOverviewDTO {
	st := e.Cognitive.GetOrInitSettings()
	cfgProvider := normalizeProviderName(st.AIProvider)
	liveConfigured := st.AIEnabled && strings.TrimSpace(st.AIAPIKey) != ""

	activeProvider := "builtin"
	activeModel := BuiltinPlannerModelName
	if liveConfigured {
		activeProvider = cfgProvider
		activeModel = strings.TrimSpace(st.AIModel)
		if activeModel == "" {
			if cfgProvider == "anthropic" {
				activeModel = "claude-sonnet-4-5-20250929"
			} else {
				activeModel = "gpt-4o-mini"
			}
		}
	}

	maxSteps := st.AIMaxToolSteps
	if maxSteps < 1 || maxSteps > 12 {
		maxSteps = 6
	}

	return dto.AgentToolsOverviewDTO{
		Provider:           activeProvider,
		ConfiguredProvider: cfgProvider,
		Model:              activeModel,
		LiveLLMConfigured:  liveConfigured,
		MaxToolSteps:       maxSteps,
		Tools:              e.Registry.ListMetaForRole(callerRole),
	}
}

func (e *AgentEngine) ListConversations(userID uint, scene string, mistakeID, targetUserID uint) ([]dto.AgentConversationDTO, error) {
	q := e.DB.Model(&model.AgentConversation{}).Where("user_id = ?", userID)
	if strings.TrimSpace(scene) != "" {
		q = q.Where("scene = ?", strings.TrimSpace(scene))
	}
	if mistakeID > 0 {
		q = q.Where("mistake_id = ?", mistakeID)
	}
	if targetUserID > 0 {
		q = q.Where("target_user_id = ?", targetUserID)
	}
	var rows []model.AgentConversation
	if err := q.Order("updated_at DESC, id DESC").Limit(40).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.AgentConversationDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toConversationDTO(r))
	}
	return out, nil
}

func (e *AgentEngine) GetConversationDetail(userID uint, callerRole string, convID uint) (dto.AgentConversationDTO, []dto.AgentMessageDTO, error) {
	var conv model.AgentConversation
	if err := e.DB.First(&conv, convID).Error; err != nil {
		return dto.AgentConversationDTO{}, nil, fmt.Errorf("未找到该 Agent 会话")
	}
	if callerRole != "admin" && conv.UserID != userID {
		return dto.AgentConversationDTO{}, nil, fmt.Errorf("无权访问该 Agent 会话")
	}
	var msgs []model.AgentMessage
	_ = e.DB.Where("conversation_id = ?", conv.ID).Order("id ASC").Find(&msgs).Error
	mDTOs := make([]dto.AgentMessageDTO, 0, len(msgs))
	for _, m := range msgs {
		mDTOs = append(mDTOs, toMessageDTO(m))
	}
	return toConversationDTO(conv), mDTOs, nil
}

func (e *AgentEngine) DeleteConversation(userID uint, callerRole string, convID uint) error {
	var conv model.AgentConversation
	if err := e.DB.First(&conv, convID).Error; err != nil {
		return fmt.Errorf("未找到该会话")
	}
	if callerRole != "admin" && conv.UserID != userID {
		return fmt.Errorf("无权删除该会话")
	}
	_ = e.DB.Where("conversation_id = ?", conv.ID).Delete(&model.AgentMessage{}).Error
	return e.DB.Delete(&conv).Error
}

type SessionReadyInfo struct {
	SessionID uint   `json:"session_id"`
	Title     string `json:"title"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
}

func (e *AgentEngine) Run(
	ctx context.Context,
	callerID uint,
	callerRole string,
	req dto.AgentRunRequestDTO,
	onSessionReady func(SessionReadyInfo),
	hooks StreamHooks,
) (dto.AgentRunResponseDTO, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" && len(req.Attachments) == 0 {
		return dto.AgentRunResponseDTO{}, fmt.Errorf("提问内容 (prompt) 与上传附件不能同时为空")
	}
	if prompt == "" && len(req.Attachments) > 0 {
		prompt = "请帮我识别并深度分析上传的图片/文件内容；如果是题目或错题，请给出详细解析、易错点提示及巩固建议。"
	}

	uploadRoot := ResolveUploadRootDir(e.Cognitive.Cfg.UploadDir)
	hydratedAtts, docContext, visionImages, uploadedImgURLs := ResolveTurnAttachments(uploadRoot, req.Attachments)

	scene := strings.TrimSpace(req.Scene)
	if scene == "" {
		scene = "coach_chat"
	}

	effectiveTargetID := callerID
	if callerRole == "admin" {
		if req.TargetUserID > 0 {
			effectiveTargetID = req.TargetUserID
		} else {
			var firstStudent model.User
			if err := e.DB.Where("role = ?", "student").Order("id ASC").First(&firstStudent).Error; err == nil {
				effectiveTargetID = firstStudent.ID
			}
		}
	}

	st := e.Cognitive.GetOrInitSettings()
	cfgProvider := normalizeProviderName(st.AIProvider)
	liveConfigured := st.AIEnabled && strings.TrimSpace(st.AIAPIKey) != ""
	expectedProvider := "builtin"
	expectedModel := BuiltinPlannerModelName
	if liveConfigured {
		expectedProvider = cfgProvider
		expectedModel = strings.TrimSpace(st.AIModel)
		if expectedModel == "" {
			if cfgProvider == "anthropic" {
				expectedModel = "claude-sonnet-4-5-20250929"
			} else {
				expectedModel = "gpt-4o-mini"
			}
		}
	}

	// Load or create AgentConversation
	var conv model.AgentConversation
	if req.SessionID > 0 {
		if err := e.DB.First(&conv, req.SessionID).Error; err != nil {
			return dto.AgentRunResponseDTO{}, fmt.Errorf("未找到指定的会话 (session_id=%d)", req.SessionID)
		}
		if callerRole != "admin" && conv.UserID != callerID {
			return dto.AgentRunResponseDTO{}, fmt.Errorf("无权继续他人的会话")
		}
		if req.MistakeID > 0 && conv.MistakeID == 0 {
			conv.MistakeID = req.MistakeID
		}
		if callerRole == "admin" && req.TargetUserID > 0 {
			conv.TargetUserID = req.TargetUserID
			effectiveTargetID = req.TargetUserID
		} else if conv.TargetUserID > 0 && callerRole == "admin" {
			effectiveTargetID = conv.TargetUserID
		}
	} else {
		conv = model.AgentConversation{
			UserID:       callerID,
			TargetUserID: effectiveTargetID,
			MistakeID:    req.MistakeID,
			Scene:        scene,
			Title:        buildConversationTitle(scene, prompt),
			ProviderUsed: expectedProvider,
			ModelUsed:    expectedModel,
			MessageCount: 0,
		}
		if err := e.DB.Create(&conv).Error; err != nil {
			return dto.AgentRunResponseDTO{}, fmt.Errorf("创建会话失败: %w", err)
		}
	}

	if onSessionReady != nil {
		onSessionReady(SessionReadyInfo{
			SessionID: conv.ID,
			Title:     conv.Title,
			Provider:  expectedProvider,
			Model:     expectedModel,
		})
	}

	// Load recent conversation history BEFORE appending current user message
	var prevMsgs []model.AgentMessage
	_ = e.DB.Where("conversation_id = ?", conv.ID).Order("id DESC").Limit(10).Find(&prevMsgs).Error
	history := make([]AgentTurnMessage, 0, len(prevMsgs))
	for i := len(prevMsgs) - 1; i >= 0; i-- {
		history = append(history, AgentTurnMessage{
			Role:    prevMsgs[i].Role,
			Content: prevMsgs[i].Content,
		})
	}

	// Save current user message (with serialized attachments metadata)
	attsJSON, _ := json.Marshal(nonNilSlice(hydratedAtts))
	userMsg := model.AgentMessage{
		ConversationID:  conv.ID,
		Role:            "user",
		Content:         prompt,
		AttachmentsJSON: string(attsJSON),
		ToolCallsJSON:   "[]",
		ActionCardsJSON: "[]",
	}
	if err := e.DB.Create(&userMsg).Error; err != nil {
		return dto.AgentRunResponseDTO{}, fmt.Errorf("保存用户消息失败: %w", err)
	}

	execCtx := ExecContext{
		CallerUserID:          callerID,
		CallerRole:            callerRole,
		EffectiveTargetUserID: effectiveTargetID,
		MistakeID:             firstPositiveUint(req.MistakeID, conv.MistakeID),
		Scene:                 firstNonEmptyStr(req.Scene, conv.Scene),
		UploadedImageURLs:     uploadedImgURLs,
	}

	augmentedPrompt := prompt
	if len(uploadedImgURLs) > 0 {
		augmentedPrompt += fmt.Sprintf("\n\n[系统提示：本轮用户附带的图片资源 URL 为 %s；若需调用 record_mistake_to_notebook 录入错题本，请传入 image_urls]",
			strings.Join(uploadedImgURLs, ", "))
	}
	if docContext != "" {
		augmentedPrompt += docContext
	}

	systemPrompt := e.buildSystemPrompt(callerRole, execCtx)
	start := time.Now()

	var runRes ProviderRunResult
	var runErr error

	if !liveConfigured {
		runRes, runErr = runBuiltinPlanner(ctx, prompt, hydratedAtts, docContext, execCtx, e.Registry, hooks)
	} else if cfgProvider == "anthropic" {
		runRes, runErr = runAnthropicProvider(ctx, st, systemPrompt, history, augmentedPrompt, visionImages, execCtx, e.Registry, hooks)
	} else {
		runRes, runErr = runOpenAIProvider(ctx, st, systemPrompt, history, augmentedPrompt, visionImages, execCtx, e.Registry, hooks)
	}

	if runErr != nil {
		return dto.AgentRunResponseDTO{}, runErr
	}

	latencyMs := maxInt64(1, time.Since(start).Milliseconds())
	stepsJSON, _ := json.Marshal(nonNilSlice(runRes.ToolSteps))
	cardsJSON, _ := json.Marshal(nonNilSlice(runRes.ActionCards))

	assistantMsg := model.AgentMessage{
		ConversationID:  conv.ID,
		Role:            "assistant",
		Content:         runRes.Content,
		AttachmentsJSON: "[]",
		ToolCallsJSON:   string(stepsJSON),
		ActionCardsJSON: string(cardsJSON),
		Provider:        runRes.Provider,
		Model:           runRes.Model,
		LatencyMs:       latencyMs,
	}
	if err := e.DB.Create(&assistantMsg).Error; err != nil {
		return dto.AgentRunResponseDTO{}, fmt.Errorf("保存 AI 回复消息失败: %w", err)
	}

	var msgCnt int64
	e.DB.Model(&model.AgentMessage{}).Where("conversation_id = ?", conv.ID).Count(&msgCnt)
	conv.ProviderUsed = runRes.Provider
	conv.ModelUsed = runRes.Model
	conv.MessageCount = int(msgCnt)
	conv.UpdatedAt = time.Now()
	_ = e.DB.Save(&conv).Error

	return dto.AgentRunResponseDTO{
		Session: toConversationDTO(conv),
		Message: toMessageDTO(assistantMsg),
	}, nil
}

type TestConnectionOverride struct {
	AIProvider         *string `json:"ai_provider"`
	AIBaseURL          *string `json:"ai_base_url"`
	AIModel            *string `json:"ai_model"`
	AIAPIKey           *string `json:"ai_api_key"`
	AIAnthropicVersion *string `json:"ai_anthropic_version"`
	AIAuthMode         *string `json:"ai_auth_mode"`
}

func (e *AgentEngine) TestConnection(ctx context.Context, ov TestConnectionOverride) dto.AIConnectionTestResultDTO {
	st := e.Cognitive.GetOrInitSettings()
	if ov.AIProvider != nil && strings.TrimSpace(*ov.AIProvider) != "" {
		st.AIProvider = normalizeProviderName(*ov.AIProvider)
	}
	if ov.AIBaseURL != nil && strings.TrimSpace(*ov.AIBaseURL) != "" {
		st.AIBaseURL = strings.TrimSpace(*ov.AIBaseURL)
	}
	if ov.AIModel != nil && strings.TrimSpace(*ov.AIModel) != "" {
		st.AIModel = strings.TrimSpace(*ov.AIModel)
	}
	if ov.AIAPIKey != nil {
		candidate := strings.TrimSpace(*ov.AIAPIKey)
		if candidate != "" && !strings.Contains(candidate, "****") {
			st.AIAPIKey = candidate
		}
	}
	if ov.AIAnthropicVersion != nil && strings.TrimSpace(*ov.AIAnthropicVersion) != "" {
		st.AIAnthropicVersion = strings.TrimSpace(*ov.AIAnthropicVersion)
	}
	if ov.AIAuthMode != nil && strings.TrimSpace(*ov.AIAuthMode) != "" {
		st.AIAuthMode = strings.ToLower(strings.TrimSpace(*ov.AIAuthMode))
	}

	if normalizeProviderName(st.AIProvider) == "anthropic" {
		return testAnthropicConnection(ctx, st)
	}
	return testOpenAIConnection(ctx, st)
}

func (e *AgentEngine) buildSystemPrompt(callerRole string, execCtx ExecContext) string {
	var b strings.Builder
	b.WriteString("你是 StudyFlow（智学流）的首席认知科学 AI 伴学教练与北京初中名校教研导师。\n")
	b.WriteString("辅导对象是北京初二（八年级上册）学生，主攻【物理】（透镜及其应用、物态变化、光现象、质量与密度、机械运动）、【数学】（分式与分式方程、因式分解、乘法公式、全等三角形、轴对称）与【语文】（古诗文情景默写、文言实词虚词与翻译、散文赏析）。\n\n")
	b.WriteString("【核心工作准则】\n")
	b.WriteString("1. **先查证再诊断（ReAct 工具驱动）**：绝不凭空猜测学生数据！回答学情、错题、记忆计划或定制训练前，必须主动调用注册工具（如 get_student_learning_profile、query_error_cause_clusters、inspect_mistake_deep_context、search_beijing_exam_questions 等）获取真实数据库证据。\n")
	b.WriteString("2. **主动形成行动闭环与多模态识题**：\n")
	b.WriteString("   - 当用户上传了错题照片、几何/光路图、PDF/Word 试卷或表格时，仔细识别图像中的题干、公式、图形细节及学生手写痕迹，或精读已解析出的文档内容；若用户希望将图片/文档中的错题收入错题本（或发现明显错解），主动调用 `record_mistake_to_notebook` 结构化录入错题本（完整提取 `$LaTeX$` 题干、选项、标准答案、解析并附带 `image_urls`）！\n")
	b.WriteString("   - 当拆解已有错题（mistake_id > 0）时，先调用 `inspect_mistake_deep_context`，再用 `enrich_mistake_diagnosis_note` 写入精炼思维断层批注，并检索同考点真题调用 `create_agent_practice_mission` 生成变式训练包！\n")
	b.WriteString("   - 当学生请求推题/定制训练或存在高优未攻克错题时，先 `search_beijing_exam_questions` 拿到真实 `question_ids`，再调用 `create_agent_practice_mission` 生成可一键开练的训练卡片！\n")
	b.WriteString("3. **排版与数学公式规范**：使用清晰美观的中文 Markdown 分点阐述，所有数学/物理公式使用标准 LaTeX 语法（行内 `$...$`，独立公式 `$$...$$`）。语气温暖正向、零羞辱感、直击考点本质。\n")

	if callerRole == "admin" {
		b.WriteString(fmt.Sprintf("4. **当前身份**：教研管理员/家长端（当前默认聚焦目标学生 user_id=%d，场景=%s）。你可调用全部 11 项工具（含 get_cohort_teaching_overview、send_companion_encouragement 与 record_mistake_to_notebook）。\n",
			execCtx.EffectiveTargetUserID, execCtx.Scene))
	} else {
		b.WriteString(fmt.Sprintf("4. **当前身份**：学生端（user_id=%d，场景=%s", execCtx.CallerUserID, execCtx.Scene))
		if execCtx.MistakeID > 0 {
			b.WriteString(fmt.Sprintf("，当前聚焦错题 mistake_id=%d", execCtx.MistakeID))
		}
		b.WriteString("）。\n")
	}
	return b.String()
}

func normalizeProviderName(p string) string {
	if strings.EqualFold(strings.TrimSpace(p), "anthropic") {
		return "anthropic"
	}
	return "openai"
}

func buildConversationTitle(scene, prompt string) string {
	clean := strings.TrimSpace(strings.ReplaceAll(prompt, "\n", " "))
	if clean != "" {
		return TruncateRunes(clean, 26)
	}
	switch scene {
	case "mistake_diagnosis":
		return "单道错题深度认知拆解"
	case "custom_mission":
		return "AI 北京真题靶向组卷"
	case "memory_plan":
		return "艾宾浩斯×FSRS 记忆规划"
	case "admin_cohort_audit":
		return "全班学情教研诊断"
	case "admin_student_insight":
		return "学生 360° 学情伴学透视"
	default:
		return "AI 认知伴学教练对话"
	}
}

func toConversationDTO(c model.AgentConversation) dto.AgentConversationDTO {
	return dto.AgentConversationDTO{
		ID:           c.ID,
		UserID:       c.UserID,
		TargetUserID: c.TargetUserID,
		MistakeID:    c.MistakeID,
		Scene:        c.Scene,
		Title:        c.Title,
		ProviderUsed: c.ProviderUsed,
		ModelUsed:    c.ModelUsed,
		MessageCount: c.MessageCount,
		CreatedAt:    c.CreatedAt.Format(time.RFC3339),
		UpdatedAt:    c.UpdatedAt.Format(time.RFC3339),
	}
}

func toMessageDTO(m model.AgentMessage) dto.AgentMessageDTO {
	atts := []dto.AgentAttachmentDTO{}
	if m.AttachmentsJSON != "" {
		_ = json.Unmarshal([]byte(m.AttachmentsJSON), &atts)
	}
	if atts == nil {
		atts = []dto.AgentAttachmentDTO{}
	}
	steps := []dto.AgentToolCallStepDTO{}
	if m.ToolCallsJSON != "" {
		_ = json.Unmarshal([]byte(m.ToolCallsJSON), &steps)
	}
	if steps == nil {
		steps = []dto.AgentToolCallStepDTO{}
	}
	cards := []dto.AgentActionCardDTO{}
	if m.ActionCardsJSON != "" {
		_ = json.Unmarshal([]byte(m.ActionCardsJSON), &cards)
	}
	if cards == nil {
		cards = []dto.AgentActionCardDTO{}
	}
	return dto.AgentMessageDTO{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		Role:           m.Role,
		Content:        m.Content,
		Attachments:    atts,
		ToolCalls:      steps,
		ActionCards:    cards,
		Provider:       m.Provider,
		Model:          m.Model,
		LatencyMs:      m.LatencyMs,
		CreatedAt:      m.CreatedAt.Format(time.RFC3339),
	}
}

func firstPositiveUint(vals ...uint) uint {
	for _, v := range vals {
		if v > 0 {
			return v
		}
	}
	return 0
}

func nonNilSlice[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}
