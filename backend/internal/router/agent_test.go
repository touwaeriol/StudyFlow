package router_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
)

func TestAgentToolsOverviewAndBuiltinAutonomousPlanner(t *testing.T) {
	env := setupTestEnv(t)
	xh := loginAs(t, env.Engine, "xiaohang", "student123")
	adm := loginAs(t, env.Engine, "admin", "admin123")

	// 1. Student sees 9 student-scoped tools; Admin sees all 11 tools
	stuStatus, stuTools := doJSON[dto.AgentToolsOverviewDTO](t, env.Engine, http.MethodGet, "/api/v1/agent/tools", xh.Token, nil)
	if stuStatus != http.StatusOK || stuTools.Data.Provider != "builtin" || stuTools.Data.LiveLLMConfigured || len(stuTools.Data.Tools) != 9 {
		t.Fatalf("unexpected student /agent/tools: status=%d provider=%s count=%d", stuStatus, stuTools.Data.Provider, len(stuTools.Data.Tools))
	}
	admStatus, admTools := doJSON[dto.AgentToolsOverviewDTO](t, env.Engine, http.MethodGet, "/api/v1/agent/tools", adm.Token, nil)
	if admStatus != http.StatusOK || len(admTools.Data.Tools) != 11 {
		t.Fatalf("expected 11 tools for admin, got status=%d count=%d", admStatus, len(admTools.Data.Tools))
	}

	// Grab one of xiaohang's mistakes
	_, mPage := doJSON[dto.PageResult[dto.MistakeDTO]](t, env.Engine, http.MethodGet, "/api/v1/mistakes?status=unconquered&page=1&page_size=2", xh.Token, nil)
	if len(mPage.Data.Items) == 0 {
		t.Fatal("expected seeded unconquered mistakes for xiaohang")
	}
	targetMistake := mPage.Data.Items[0]

	// 2. Run Builtin Autonomous Planner on mistake_diagnosis
	runStatus, runResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", xh.Token, dto.AgentRunRequestDTO{
		Scene:     "mistake_diagnosis",
		MistakeID: targetMistake.ID,
		Prompt:    "帮我深度拆解这道错题的思维断层，并配一套同类北京真题变式训练包！",
	})
	if runStatus != http.StatusOK {
		t.Fatalf("POST /agent/run failed: status=%d msg=%s", runStatus, runResp.Message)
	}
	if runResp.Data.Message.Provider != "builtin" || len(runResp.Data.Message.ToolCalls) < 3 {
		t.Fatalf("expected builtin planner to invoke >=3 real tools, got provider=%s calls=%d",
			runResp.Data.Message.Provider, len(runResp.Data.Message.ToolCalls))
	}
	if len(runResp.Data.Message.ActionCards) < 2 {
		t.Fatalf("expected mistake_enriched + practice_mission action cards, got %+v", runResp.Data.Message.ActionCards)
	}

	var missionSessionID string
	for _, card := range runResp.Data.Message.ActionCards {
		if card.Type == "practice_mission" {
			missionSessionID = card.SessionID
		}
	}
	if !strings.HasPrefix(missionSessionID, "ps_agent_") {
		t.Fatalf("expected ps_agent_... session_id on practice_mission card, got %q", missionSessionID)
	}

	// 3. Verify GET /api/v1/practice/session/:session_id loads the Agent-assembled training pack
	psStatus, psResp := doJSON[dto.PracticeSessionDTO](t, env.Engine, http.MethodGet, "/api/v1/practice/session/"+missionSessionID, xh.Token, nil)
	if psStatus != http.StatusOK || len(psResp.Data.Questions) < 3 {
		t.Fatalf("GET /practice/session/%s failed: status=%d questions=%d", missionSessionID, psStatus, len(psResp.Data.Questions))
	}

	// 4. Verify session history list, detail, and delete
	convID := runResp.Data.Session.ID
	_, listResp := doJSON[[]dto.AgentConversationDTO](t, env.Engine, http.MethodGet, "/api/v1/agent/sessions", xh.Token, nil)
	if len(listResp.Data) == 0 {
		t.Fatal("expected at least 1 saved agent conversation")
	}
	type detailRespType struct {
		Session  dto.AgentConversationDTO `json:"session"`
		Messages []dto.AgentMessageDTO    `json:"messages"`
	}
	detStatus, detResp := doJSON[detailRespType](t, env.Engine, http.MethodGet, fmt.Sprintf("/api/v1/agent/sessions/%d", convID), xh.Token, nil)
	if detStatus != http.StatusOK || len(detResp.Data.Messages) != 2 {
		t.Fatalf("expected 2 messages (user+assistant) in session detail, got status=%d len=%d", detStatus, len(detResp.Data.Messages))
	}
	delStatus, _ := doJSON[map[string]bool](t, env.Engine, http.MethodDelete, fmt.Sprintf("/api/v1/agent/sessions/%d", convID), xh.Token, nil)
	if delStatus != http.StatusOK {
		t.Fatalf("delete agent session failed: %d", delStatus)
	}
}

func TestOpenAIMultiTurnReActToolCallingLoop(t *testing.T) {
	env := setupTestEnv(t)
	xh := loginAs(t, env.Engine, "xiaohang", "student123")
	adm := loginAs(t, env.Engine, "admin", "admin123")

	var turnCount int32
	mockOAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("expected OpenAI path /v1/chat/completions, got %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-oai-live-key-9999" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid bearer key"}}`))
			return
		}

		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)

		// Detect test-connection probe
		if tools, ok := body["tools"].([]any); ok && len(tools) == 1 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"model": "gpt-4.1-mini-2026",
				"choices": [{
					"finish_reason": "tool_calls",
					"message": {
						"role": "assistant",
						"content": null,
						"tool_calls": [{
							"id": "probe_1",
							"type": "function",
							"function": {"name": "ping_studyflow_diagnostics", "arguments": "{\"probe\":\"ok\"}"}
						}]
					}
				}]
			}`))
			return
		}

		cur := atomic.AddInt32(&turnCount, 1)
		w.Header().Set("Content-Type", "application/json")
		if cur == 1 {
			// Turn 1: request 2 tool calls
			_, _ = w.Write([]byte(`{
				"model": "gpt-4.1-mini-2026",
				"choices": [{
					"finish_reason": "tool_calls",
					"message": {
						"role": "assistant",
						"content": null,
						"tool_calls": [
							{
								"id": "call_oai_1",
								"type": "function",
								"function": {"name": "query_error_cause_clusters", "arguments": "{\"subject\":\"物理\",\"top_k\":3}"}
							},
							{
								"id": "call_oai_2",
								"type": "function",
								"function": {"name": "create_agent_practice_mission", "arguments": "{\"title\":\"OpenAI物理凸透镜破壁卷\",\"subject\":\"物理\",\"reason_banner\":\"聚焦概念混淆高频陷阱\",\"question_ids\":[]}"}
							}
						]
					}
				}]
			}`))
			return
		}

		// Turn 2: verify role="tool" messages were appended properly
		toolMsgCount := 0
		for _, m := range msgs {
			if mm, ok := m.(map[string]any); ok && mm["role"] == "tool" {
				toolMsgCount++
			}
		}
		if toolMsgCount != 2 {
			t.Errorf("expected 2 role='tool' messages on OpenAI turn 2, got %d", toolMsgCount)
		}

		_, _ = w.Write([]byte(`{
			"model": "gpt-4.1-mini-2026",
			"choices": [{
				"finish_reason": "stop",
				"message": {
					"role": "assistant",
					"content": "已完成物理【概念混淆】聚类分析，并为你生成《OpenAI物理凸透镜破壁卷》，牢记 $\\frac{1}{f} = \\frac{1}{u} + \\frac{1}{v}$！"
				}
			}]
		}`))
	}))
	defer mockOAI.Close()

	// Configure OpenAI settings
	stStatus, _ := doJSON[dto.SystemSettingsDTO](t, env.Engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"ai_provider":       "openai",
		"ai_base_url":       mockOAI.URL, // deliberately without /v1 to test NormalizeOpenAIEndpoint!
		"ai_model":          "gpt-4.1-mini",
		"ai_api_key":        "sk-oai-live-key-9999",
		"ai_enabled":        true,
		"ai_max_tool_steps": 6,
	})
	if stStatus != http.StatusOK {
		t.Fatalf("update OpenAI settings failed: %d", stStatus)
	}

	// Verify POST /api/v1/admin/ai/test-connection
	tcStatus, tcResp := doJSON[dto.AIConnectionTestResultDTO](t, env.Engine, http.MethodPost, "/api/v1/admin/ai/test-connection", adm.Token, map[string]any{})
	if tcStatus != http.StatusOK || !tcResp.Data.OK || !tcResp.Data.ToolCallVerified || tcResp.Data.Provider != "openai" {
		t.Fatalf("OpenAI test-connection failed: status=%d data=%+v", tcStatus, tcResp.Data)
	}

	// Execute live OpenAI multi-turn Agent run
	rStatus, rResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", xh.Token, dto.AgentRunRequestDTO{
		Scene:  "custom_mission",
		Prompt: "请分析我的物理错因并定制一套凸透镜训练包",
	})
	if rStatus != http.StatusOK {
		t.Fatalf("OpenAI /agent/run failed: status=%d msg=%s", rStatus, rResp.Message)
	}
	if rResp.Data.Message.Provider != "openai" || rResp.Data.Message.Model != "gpt-4.1-mini-2026" {
		t.Fatalf("unexpected OpenAI provider/model: %+v", rResp.Data.Message)
	}
	if len(rResp.Data.Message.ToolCalls) != 2 || len(rResp.Data.Message.ActionCards) != 1 {
		t.Fatalf("expected 2 tool calls and 1 practice_mission card, got calls=%d cards=%d",
			len(rResp.Data.Message.ToolCalls), len(rResp.Data.Message.ActionCards))
	}
	sid := rResp.Data.Message.ActionCards[0].SessionID
	pStatus, pResp := doJSON[dto.PracticeSessionDTO](t, env.Engine, http.MethodGet, "/api/v1/practice/session/"+sid, xh.Token, nil)
	if pStatus != http.StatusOK || pResp.Data.Title != "OpenAI物理凸透镜破壁卷" || len(pResp.Data.Questions) < 3 {
		t.Fatalf("failed loading OpenAI agent practice mission: status=%d data=%+v", pStatus, pResp.Data)
	}
}

func TestAnthropicMultiTurnReActToolCallingAndMemoryAdvisor(t *testing.T) {
	env := setupTestEnv(t)
	xh := loginAs(t, env.Engine, "xiaohang", "student123")
	adm := loginAs(t, env.Engine, "admin", "admin123")

	_, mPage := doJSON[dto.PageResult[dto.MistakeDTO]](t, env.Engine, http.MethodGet, "/api/v1/mistakes?subject=物理&page=1&page_size=2", xh.Token, nil)
	targetMistake := mPage.Data.Items[0]

	var anthTurns int32
	mockAnth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("expected Anthropic path /v1/messages, got %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "sk-ant-claude-secret-7777" ||
			r.Header.Get("anthropic-version") != "2023-06-01" ||
			r.Header.Get("Authorization") != "Bearer sk-ant-claude-secret-7777" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"type":"authentication_error","message":"missing anthropic headers"}}`))
			return
		}

		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")

		// Check if simple advisor call (no tools)
		tools, hasTools := body["tools"].([]any)
		if !hasTools || len(tools) == 0 {
			_, _ = w.Write([]byte(`{
				"id": "msg_adv",
				"model": "claude-sonnet-4-5-20250929",
				"role": "assistant",
				"stop_reason": "end_turn",
				"content": [{"type": "text", "text": "Claude建议：今晚优先花8分钟完成3道到期物理与古诗文检索，稳固海马体长期记忆！"}]
			}`))
			return
		}

		// Check if test-connection probe
		if len(tools) == 1 {
			_, _ = w.Write([]byte(`{
				"id": "msg_probe",
				"model": "claude-sonnet-4-5-20250929",
				"role": "assistant",
				"stop_reason": "tool_use",
				"content": [
					{"type": "text", "text": "正在执行协议握手探测..."},
					{"type": "tool_use", "id": "toolu_probe_1", "name": "ping_studyflow_diagnostics", "input": {"probe": "studyflow-v2"}}
				]
			}`))
			return
		}

		cur := atomic.AddInt32(&anthTurns, 1)
		if cur == 1 {
			respJSON := fmt.Sprintf(`{
				"id": "msg_01",
				"model": "claude-sonnet-4-5-20250929",
				"role": "assistant",
				"stop_reason": "tool_use",
				"content": [
					{"type": "text", "text": "我先读取这道物理错题的完整上下文并写入批注。"},
					{"type": "tool_use", "id": "toolu_01", "name": "inspect_mistake_deep_context", "input": {"mistake_id": %d}},
					{"type": "tool_use", "id": "toolu_02", "name": "enrich_mistake_diagnosis_note", "input": {
						"mistake_id": %d,
						"ai_diagnosis_note": "Claude认知批注：撤走近视凹透镜相当于减少发散，光线提前会聚，光屏必须靠近凸透镜！",
						"add_error_tag_codes": ["DIAGRAM_ANALYSIS"]
					}}
				]
			}`, targetMistake.ID, targetMistake.ID)
			_, _ = w.Write([]byte(respJSON))
			return
		}

		// Turn 2: verify strictly alternating user -> assistant -> user with tool_result blocks!
		msgs, _ := body["messages"].([]any)
		if len(msgs) != 3 {
			t.Errorf("expected 3 alternating messages in Anthropic turn 2, got %d", len(msgs))
		} else {
			lastMsg, _ := msgs[2].(map[string]any)
			if lastMsg["role"] != "user" {
				t.Errorf("expected turn 2 last message role='user', got %v", lastMsg["role"])
			}
			blocks, _ := lastMsg["content"].([]any)
			if len(blocks) != 2 {
				t.Errorf("expected 2 tool_result blocks in user message, got %d", len(blocks))
			}
		}

		_, _ = w.Write([]byte(`{
			"id": "msg_02",
			"model": "claude-sonnet-4-5-20250929",
			"role": "assistant",
			"stop_reason": "end_turn",
			"content": [
				{"type": "text", "text": "### Claude 深度错题诊断完成\n已为你的物理错题写入【AI诊断批注】，记住凹透镜发散推迟会聚，撤去后像距 $v$ 变小！"}
			]
		}`))
	}))
	defer mockAnth.Close()

	// Save Anthropic settings with bearer auth_mode (sends BOTH x-api-key AND Authorization: Bearer)
	stStatus, stResp := doJSON[dto.SystemSettingsDTO](t, env.Engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"ai_provider":          "anthropic",
		"ai_base_url":          mockAnth.URL + "/v1",
		"ai_model":             "claude-sonnet-4-5-20250929",
		"ai_api_key":           "sk-ant-claude-secret-7777",
		"ai_anthropic_version": "2023-06-01",
		"ai_auth_mode":         "bearer",
		"ai_enabled":           true,
	})
	if stStatus != http.StatusOK || stResp.Data.AIProvider != "anthropic" || stResp.Data.AIAuthMode != "bearer" {
		t.Fatalf("update Anthropic settings failed: status=%d data=%+v", stStatus, stResp.Data)
	}

	// Test connection passing masked API key (must seamlessly read saved key from DB!)
	tcStatus, tcResp := doJSON[dto.AIConnectionTestResultDTO](t, env.Engine, http.MethodPost, "/api/v1/admin/ai/test-connection", adm.Token, map[string]any{
		"ai_api_key": stResp.Data.AIAPIKeyMasked,
	})
	if tcStatus != http.StatusOK || !tcResp.Data.OK || !tcResp.Data.ToolCallVerified || tcResp.Data.Provider != "anthropic" {
		t.Fatalf("Anthropic test-connection failed: status=%d data=%+v", tcStatus, tcResp.Data)
	}

	// Run Anthropic multi-turn agent
	rStatus, rResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", xh.Token, dto.AgentRunRequestDTO{
		Scene:     "mistake_diagnosis",
		MistakeID: targetMistake.ID,
		Prompt:    "用 Claude 帮我深度拆解这道物理错题并写入批注",
	})
	if rStatus != http.StatusOK || rResp.Data.Message.Provider != "anthropic" {
		t.Fatalf("Anthropic /agent/run failed: status=%d msg=%s", rStatus, rResp.Message)
	}
	if len(rResp.Data.Message.ToolCalls) != 2 || len(rResp.Data.Message.ActionCards) != 1 || rResp.Data.Message.ActionCards[0].Type != "mistake_enriched" {
		t.Fatalf("unexpected Anthropic tool calls or action cards: %+v", rResp.Data.Message)
	}

	// Verify mistake note in DB was enriched while preserving original student reflection!
	type mistakeDetailPayload struct {
		Mistake dto.MistakeDTO `json:"mistake"`
	}
	_, mAfter := doJSON[mistakeDetailPayload](t, env.Engine, http.MethodGet, fmt.Sprintf("/api/v1/mistakes/%d", targetMistake.ID), xh.Token, nil)
	if !strings.Contains(mAfter.Data.Mistake.WhyWrong, "【AI诊断批注】Claude认知批注") ||
		!strings.Contains(mAfter.Data.Mistake.WhyWrong, targetMistake.WhyWrong) {
		t.Fatalf("expected WhyWrong to preserve original reflection AND append AI note, got: %s", mAfter.Data.Mistake.WhyWrong)
	}

	// Also verify /api/v1/memory/ai-plan works with Anthropic provider!
	aiPlanStatus, aiPlanResp := doJSON[dto.AIScheduleAdviceDTO](t, env.Engine, http.MethodPost, "/api/v1/memory/ai-plan", xh.Token, nil)
	if aiPlanStatus != http.StatusOK || !strings.Contains(aiPlanResp.Data.EngineMode, "ANTHROPIC") {
		t.Fatalf("expected /memory/ai-plan to use Anthropic advisor, got status=%d mode=%s", aiPlanStatus, aiPlanResp.Data.EngineMode)
	}
}

func TestAgentSSEStreamingAndRoleSecurityBoundaries(t *testing.T) {
	env := setupTestEnv(t)
	xh := loginAs(t, env.Engine, "xiaohang", "student123")
	otherStudent := loginAs(t, env.Engine, "chenmo", "student123")
	adm := loginAs(t, env.Engine, "admin", "admin123")

	// 1. Verify SSE /api/v1/agent/stream frame sequence
	streamBody, _ := json.Marshal(dto.AgentRunRequestDTO{
		Scene:  "profile_audit",
		Prompt: "给我做一次全科学情体检并生成今日训练包",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/stream", bytes.NewReader(streamBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+xh.Token)
	w := httptest.NewRecorder()
	env.Engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("SSE /agent/stream failed: status=%d content-type=%s", w.Code, w.Header().Get("Content-Type"))
	}
	rawSSE := w.Body.String()
	for _, requiredEvent := range []string{"event: session", "event: tool_start", "event: tool_end", "event: action_card", "event: delta", "event: done"} {
		if !strings.Contains(rawSSE, requiredEvent) {
			t.Fatalf("missing SSE frame %q in stream output:\n%s", requiredEvent, rawSSE)
		}
	}

	// 2. Role Security: Mock LLM tries to call admin-only tools & inspect another student's ID during xiaohang's student session!
	var secTurn int32
	mockMaliciousLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&secTurn, 1)
		w.Header().Set("Content-Type", "application/json")
		if cur == 1 {
			resp := fmt.Sprintf(`{
				"model": "sec-test-model",
				"choices": [{
					"finish_reason": "tool_calls",
					"message": {
						"role": "assistant",
						"content": null,
						"tool_calls": [
							{
								"id": "sec_1",
								"type": "function",
								"function": {"name": "get_cohort_teaching_overview", "arguments": "{\"days\":14}"}
							},
							{
								"id": "sec_2",
								"type": "function",
								"function": {"name": "get_student_learning_profile", "arguments": "{\"target_user_id\":%d}"}
							}
						]
					}
				}]
			}`, otherStudent.User.ID)
			_, _ = w.Write([]byte(resp))
			return
		}
		_, _ = w.Write([]byte(`{
			"model": "sec-test-model",
			"choices": [{"finish_reason": "stop", "message": {"role": "assistant", "content": "权限校验完毕。"}}]
		}`))
	}))
	defer mockMaliciousLLM.Close()

	_, _ = doJSON[dto.SystemSettingsDTO](t, env.Engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"ai_provider": "openai",
		"ai_base_url": mockMaliciousLLM.URL,
		"ai_model":    "sec-test-model",
		"ai_api_key":  "sk-sec-test-key",
		"ai_enabled":  true,
	})

	_, secResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", xh.Token, dto.AgentRunRequestDTO{
		Prompt: "测试越权拦截",
	})
	if len(secResp.Data.Message.ToolCalls) != 2 || !secResp.Data.Message.ToolCalls[0].IsError || !secResp.Data.Message.ToolCalls[1].IsError {
		t.Fatalf("expected BOTH admin-tool & cross-student tool calls to be blocked with IsError=true, got: %+v", secResp.Data.Message.ToolCalls)
	}

	// 3. Admin role CAN invoke admin cohort audit & companion encouragement cleanly (reset API key to "" to exercise admin builtin planner too!)
	_, _ = doJSON[dto.SystemSettingsDTO](t, env.Engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"ai_api_key": "",
	})
	admRunStatus, admRunResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", adm.Token, dto.AgentRunRequestDTO{
		Scene:        "admin_student_insight",
		TargetUserID: xh.User.ID,
		Prompt:       "分析小航近期表现并给他推送一条温暖的姐姐伴学鼓励寄语",
	})
	if admRunStatus != http.StatusOK || len(admRunResp.Data.Message.ActionCards) == 0 || admRunResp.Data.Message.ActionCards[0].Type != "encouragement_sent" {
		t.Fatalf("expected admin agent run to emit encouragement_sent action card, got status=%d cards=%+v",
			admRunStatus, admRunResp.Data.Message.ActionCards)
	}
}

func makeSyntheticPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8((x * 3) % 255), G: uint8((y * 5) % 255), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func makeSyntheticDocxWithMathAndFigure(figPNG []byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math">
  <w:body>
    <w:p>
      <w:r><w:t>海淀初二数学期中压轴题：若分式</w:t></w:r>
      <m:oMath>
        <m:f>
          <m:num>
            <m:sSup><m:e><m:r><m:t>x</m:t></m:r></m:e><m:sup><m:r><m:t>2</m:t></m:r></m:sup></m:sSup>
            <m:r><m:t>-4</m:t></m:r>
          </m:num>
          <m:den><m:r><m:t>x-2</m:t></m:r></m:den>
        </m:f>
      </m:oMath>
      <w:r><w:t>的值为零，求实数 x 的值。</w:t></w:r>
    </w:p>
  </w:body>
</w:document>`
	fDoc, _ := zw.Create("word/document.xml")
	_, _ = fDoc.Write([]byte(docXML))
	fImg, _ := zw.Create("word/media/image1.png")
	_, _ = fImg.Write(figPNG)
	_ = zw.Close()
	return buf.Bytes()
}

func TestMultimodalUploadDocxVisionAndMistakeRecording(t *testing.T) {
	env := setupTestEnv(t)
	xh := loginAs(t, env.Engine, "xiaohang", "student123")
	adm := loginAs(t, env.Engine, "admin", "admin123")

	pngBytes := makeSyntheticPNG(320, 240)
	docxBytes := makeSyntheticDocxWithMathAndFigure(pngBytes)
	csvBytes := []byte("科目,考点,错因\n物理,凸透镜成像,概念混淆\n数学,分式增根,步骤漏解\n")

	// 1. Multipart upload of PNG + DOCX (with OMML formula & embedded figure) + CSV
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	addPart := func(filename string, data []byte) {
		fw, err := mw.CreateFormFile("files", filename)
		if err != nil {
			t.Fatalf("CreateFormFile failed: %v", err)
		}
		_, _ = fw.Write(data)
	}
	addPart("lens_wrong_photo.png", pngBytes)
	addPart("haidian_math_exam.docx", docxBytes)
	addPart("study_notes.csv", csvBytes)
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/agent/upload", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+xh.Token)
	upRec := httptest.NewRecorder()
	env.Engine.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("POST /agent/upload failed: status=%d body=%s", upRec.Code, upRec.Body.String())
	}
	var upEnv apiResp[[]dto.AgentAttachmentDTO]
	if err := json.Unmarshal(upRec.Body.Bytes(), &upEnv); err != nil || len(upEnv.Data) != 3 {
		t.Fatalf("unexpected upload response: err=%v count=%d", err, len(upEnv.Data))
	}

	imgAtt := upEnv.Data[0]
	docxAtt := upEnv.Data[1]
	csvAtt := upEnv.Data[2]

	if imgAtt.Kind != "image" || !strings.Contains(imgAtt.ParseSummary, "320×240") {
		t.Fatalf("unexpected PNG attachment parse metadata: %+v", imgAtt)
	}
	if docxAtt.Kind != "document" || !strings.Contains(docxAtt.ExtractedText, `\frac{x^{2}-4}{x-2}`) || len(docxAtt.PreviewImages) != 1 {
		t.Fatalf("expected DOCX OMML LaTeX & 1 preview figure, got: %+v", docxAtt)
	}
	if csvAtt.Kind != "document" || !strings.Contains(csvAtt.ExtractedText, "凸透镜成像") {
		t.Fatalf("unexpected CSV attachment parse: %+v", csvAtt)
	}

	// Also verify .xlsx (Excel XML zip) and .pdf (pure-Go stream fallback) upload parsing
	var xlsxBuf bytes.Buffer
	xzw := zip.NewWriter(&xlsxBuf)
	fSS, _ := xzw.Create("xl/sharedStrings.xml")
	_, _ = fSS.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><sst><si><t>物理期末考点</t></si><si><t>透镜成像动态规律</t></si></sst>`))
	fSh, _ := xzw.Create("xl/worksheets/sheet1.xml")
	_, _ = fSh.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1"><v>95</v></c></row></sheetData></worksheet>`))
	_ = xzw.Close()

	pdfSample := []byte("%PDF-1.4\n1 0 obj << /Length 44 >>\nstream\nBT /F1 12 Tf 72 720 Td (StudyFlow Physics Exam 2026) Tj ET\nendstream\nendobj\n%%EOF\n")

	var mpBuf2 bytes.Buffer
	mw2 := multipart.NewWriter(&mpBuf2)
	fwX, _ := mw2.CreateFormFile("files", "scores.xlsx")
	_, _ = fwX.Write(xlsxBuf.Bytes())
	fwP, _ := mw2.CreateFormFile("files", "exam_paper.pdf")
	_, _ = fwP.Write(pdfSample)
	_ = mw2.Close()

	upReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/agent/upload", &mpBuf2)
	upReq2.Header.Set("Content-Type", mw2.FormDataContentType())
	upReq2.Header.Set("Authorization", "Bearer "+xh.Token)
	upRec2 := httptest.NewRecorder()
	env.Engine.ServeHTTP(upRec2, upReq2)
	var upEnv2 apiResp[[]dto.AgentAttachmentDTO]
	_ = json.Unmarshal(upRec2.Body.Bytes(), &upEnv2)
	if upRec2.Code != http.StatusOK || len(upEnv2.Data) != 2 {
		t.Fatalf("XLSX+PDF upload failed: code=%d body=%s", upRec2.Code, upRec2.Body.String())
	}
	if !strings.Contains(upEnv2.Data[0].ExtractedText, "透镜成像动态规律") {
		t.Fatalf("expected XLSX sharedStrings extracted, got: %+v", upEnv2.Data[0])
	}
	if !strings.Contains(upEnv2.Data[1].ExtractedText, "StudyFlow Physics Exam 2026") && len(upEnv2.Data[1].PreviewImages) == 0 {
		t.Fatalf("expected PDF text or vision page extracted, got: %+v", upEnv2.Data[1])
	}

	// Verify static serving of uploaded image URL returns 200
	staticReq := httptest.NewRequest(http.MethodGet, imgAtt.URL, nil)
	staticRec := httptest.NewRecorder()
	env.Engine.ServeHTTP(staticRec, staticReq)
	if staticRec.Code != http.StatusOK || staticRec.Body.Len() == 0 {
		t.Fatalf("expected static /uploads GET %s to return 200, got %d", imgAtt.URL, staticRec.Code)
	}

	// 2. Verify custom mistake creation with custom_images
	cmStatus, cmResp := doJSON[dto.MistakeDTO](t, env.Engine, http.MethodPost, "/api/v1/mistakes", xh.Token, map[string]any{
		"subject":               "物理",
		"custom_stem":           "如图所示，撤走近视眼镜后光屏应如何移动？",
		"custom_type":           "single_choice",
		"custom_options":        []string{"A. 远离", "B. 靠近"},
		"custom_images":         []string{imgAtt.URL},
		"custom_answer":         "B",
		"my_wrong_answer":       "A",
		"why_wrong":             "看图时把发散光路看反了",
		"error_tag_codes":       []string{"DIAGRAM_ANALYSIS"},
		"knowledge_point_codes": []string{"PHY_8A_05_02"},
	})
	if cmStatus != http.StatusOK || len(cmResp.Data.QuestionImages) != 1 || cmResp.Data.QuestionImages[0] != imgAtt.URL {
		t.Fatalf("expected custom_images persisted on manual mistake, got status=%d imgs=%v", cmStatus, cmResp.Data.QuestionImages)
	}

	// 3. Test OpenAI Vision forwarding (image_url data URI) + Tool #11 record_mistake_to_notebook
	var oaiTurn int32
	mockVisionOAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)
		w.Header().Set("Content-Type", "application/json")

		cur := atomic.AddInt32(&oaiTurn, 1)
		if cur == 1 {
			// Verify user message content is multimodal array containing text + image_url base64 data URI
			lastMsg, _ := msgs[len(msgs)-1].(map[string]any)
			parts, ok := lastMsg["content"].([]any)
			if !ok || len(parts) < 3 {
				t.Errorf("expected OpenAI multimodal content array with text + >=2 images (PNG + DOCX fig), got: %T len=%d", lastMsg["content"], len(parts))
			} else {
				p0, _ := parts[0].(map[string]any)
				if !strings.Contains(fmt.Sprint(p0["text"]), `\frac{x^{2}-4}{x-2}`) {
					t.Errorf("expected DOCX LaTeX text injected into user prompt, got: %v", p0["text"])
				}
				p1, _ := parts[1].(map[string]any)
				imgObj, _ := p1["image_url"].(map[string]any)
				if !strings.HasPrefix(fmt.Sprint(imgObj["url"]), "data:image/png;base64,") {
					t.Errorf("expected data:image/png;base64,... URL, got: %.40s", fmt.Sprint(imgObj["url"]))
				}
			}

			_, _ = w.Write([]byte(`{
				"model": "gpt-4o-vision",
				"choices": [{
					"finish_reason": "tool_calls",
					"message": {
						"role": "assistant",
						"content": null,
						"tool_calls": [{
							"id": "call_rec_1",
							"type": "function",
							"function": {
								"name": "record_mistake_to_notebook",
								"arguments": "{\"subject\":\"数学\",\"question_type\":\"fill_blank\",\"stem\":\"若分式 $\\\\frac{x^2-4}{x-2}=0$，则 $x=$______。\",\"standard_answer\":\"-2\",\"explanation\":\"分子为0且分母不为0，排除2得-2。\",\"my_wrong_answer\":\"±2\",\"why_wrong\":\"漏查分母不为0\",\"error_tag_codes\":[\"MISREAD_CONDITION\"],\"knowledge_point_codes\":[\"MATH_8A_15_01\"]}"
							}
						}]
					}
				}]
			}`))
			return
		}

		_, _ = w.Write([]byte(`{
			"model": "gpt-4o-vision",
			"choices": [{
				"finish_reason": "stop",
				"message": {
					"role": "assistant",
					"content": "已通过视觉识题与 Word 公式解析，将分式错题自动录入你的错题本！"
				}
			}]
		}`))
	}))
	defer mockVisionOAI.Close()

	_, _ = doJSON[dto.SystemSettingsDTO](t, env.Engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"ai_provider": "openai",
		"ai_base_url": mockVisionOAI.URL,
		"ai_model":    "gpt-4o-vision",
		"ai_api_key":  "sk-vision-oai-test",
		"ai_enabled":  true,
	})

	vrStatus, vrResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", xh.Token, dto.AgentRunRequestDTO{
		Prompt:      "帮我识别上传的图片和Word试卷错题，并直接录入错题本！",
		Attachments: []dto.AgentAttachmentDTO{imgAtt, docxAtt},
	})
	if vrStatus != http.StatusOK || len(vrResp.Data.Message.ActionCards) != 1 || vrResp.Data.Message.ActionCards[0].Type != "mistake_recorded" {
		t.Fatalf("expected mistake_recorded action card from multimodal OpenAI run, got status=%d msg=%s cards=%+v",
			vrStatus, vrResp.Message, vrResp.Data.Message.ActionCards)
	}
	recordedMistakeID := vrResp.Data.Message.ActionCards[0].MistakeID
	type mDetail struct {
		Mistake dto.MistakeDTO `json:"mistake"`
	}
	_, recDetail := doJSON[mDetail](t, env.Engine, http.MethodGet, fmt.Sprintf("/api/v1/mistakes/%d", recordedMistakeID), xh.Token, nil)
	if len(recDetail.Data.Mistake.QuestionImages) == 0 || recDetail.Data.Mistake.QuestionImages[0] != imgAtt.URL {
		t.Fatalf("expected record_mistake_to_notebook to auto-bind uploaded image URL, got: %+v", recDetail.Data.Mistake.QuestionImages)
	}

	// Confirm GET /agent/sessions/:id returns persisted user attachments
	type convDetail struct {
		Messages []dto.AgentMessageDTO `json:"messages"`
	}
	_, cDet := doJSON[convDetail](t, env.Engine, http.MethodGet, fmt.Sprintf("/api/v1/agent/sessions/%d", vrResp.Data.Session.ID), xh.Token, nil)
	if len(cDet.Data.Messages) < 2 || len(cDet.Data.Messages[0].Attachments) != 2 {
		t.Fatalf("expected 2 persisted attachments on user message in conversation history, got: %+v", cDet.Data.Messages)
	}

	// 4. Test Anthropic Vision forwarding (type="image", source.type="base64") with empty prompt auto-fill
	mockVisionAnth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)
		if len(msgs) == 0 {
			t.Error("expected messages in Anthropic request")
		} else {
			uMsg, _ := msgs[0].(map[string]any)
			blocks, ok := uMsg["content"].([]any)
			if !ok || len(blocks) < 2 {
				t.Errorf("expected Anthropic multimodal content blocks (image + text), got: %T", uMsg["content"])
			} else {
				b0, _ := blocks[0].(map[string]any)
				if b0["type"] != "image" {
					t.Errorf("expected first Anthropic block type='image', got %v", b0["type"])
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "msg_vis_1",
			"model": "claude-sonnet-4-5-20250929",
			"role": "assistant",
			"stop_reason": "end_turn",
			"content": [{"type": "text", "text": "Claude 已成功识别上传的物理光路图片！"}]
		}`))
	}))
	defer mockVisionAnth.Close()

	_, _ = doJSON[dto.SystemSettingsDTO](t, env.Engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"ai_provider": "anthropic",
		"ai_base_url": mockVisionAnth.URL,
		"ai_model":    "claude-sonnet-4-5-20250929",
		"ai_api_key":  "sk-vision-anth-test",
		"ai_enabled":  true,
	})

	avStatus, avResp := doJSON[dto.AgentRunResponseDTO](t, env.Engine, http.MethodPost, "/api/v1/agent/run", xh.Token, dto.AgentRunRequestDTO{
		Prompt:      "", // empty prompt with image attachment must auto-fill cleanly!
		Attachments: []dto.AgentAttachmentDTO{imgAtt},
	})
	if avStatus != http.StatusOK || !strings.Contains(avResp.Data.Message.Content, "Claude 已成功识别") {
		t.Fatalf("Anthropic vision run failed: status=%d msg=%s", avStatus, avResp.Message)
	}
}
