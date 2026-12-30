package router_test

import (
	"bytes"
	"encoding/json"
	"fmt"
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

	// 1. Student sees 8 student-scoped tools; Admin sees all 10 tools
	stuStatus, stuTools := doJSON[dto.AgentToolsOverviewDTO](t, env.Engine, http.MethodGet, "/api/v1/agent/tools", xh.Token, nil)
	if stuStatus != http.StatusOK || stuTools.Data.Provider != "builtin" || stuTools.Data.LiveLLMConfigured || len(stuTools.Data.Tools) != 8 {
		t.Fatalf("unexpected student /agent/tools: status=%d provider=%s count=%d", stuStatus, stuTools.Data.Provider, len(stuTools.Data.Tools))
	}
	admStatus, admTools := doJSON[dto.AgentToolsOverviewDTO](t, env.Engine, http.MethodGet, "/api/v1/agent/tools", adm.Token, nil)
	if admStatus != http.StatusOK || len(admTools.Data.Tools) != 10 {
		t.Fatalf("expected 10 tools for admin, got status=%d count=%d", admStatus, len(admTools.Data.Tools))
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
