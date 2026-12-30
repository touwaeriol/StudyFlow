package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
)

type oaiToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaiResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Role      string          `json:"role"`
			Content   json.RawMessage `json:"content"`
			ToolCalls []oaiToolCall   `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func extractOpenAIContent(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if json.Unmarshal(trimmed, &s) == nil {
			return s
		}
	}
	if trimmed[0] == '[' {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(trimmed, &parts) == nil {
			var b strings.Builder
			for _, p := range parts {
				if p.Text != "" {
					b.WriteString(p.Text)
				}
			}
			return b.String()
		}
	}
	return ""
}

func runOpenAIProvider(
	ctx context.Context,
	st model.SystemSetting,
	systemPrompt string,
	history []AgentTurnMessage,
	userPrompt string,
	visionImages []VisionImageInput,
	execCtx ExecContext,
	registry *ToolRegistry,
	hooks StreamHooks,
) (ProviderRunResult, error) {
	endpoint := NormalizeOpenAIEndpoint(st.AIBaseURL)
	apiKey := strings.TrimSpace(st.AIAPIKey)
	modelName := strings.TrimSpace(st.AIModel)
	if modelName == "" {
		modelName = "gpt-4o-mini"
	}
	maxSteps := st.AIMaxToolSteps
	if maxSteps < 1 || maxSteps > 12 {
		maxSteps = 6
	}
	temp := st.AITemperature
	if temp < 0 || temp > 2 {
		temp = 0.3
	}

	messages := make([]map[string]any, 0, len(history)+8)
	messages = append(messages, map[string]any{
		"role":    "system",
		"content": systemPrompt,
	})
	for _, h := range history {
		if strings.TrimSpace(h.Content) == "" {
			continue
		}
		role := h.Role
		if role != "assistant" {
			role = "user"
		}
		messages = append(messages, map[string]any{
			"role":    role,
			"content": h.Content,
		})
	}
	if len(visionImages) > 0 {
		contentParts := make([]map[string]any, 0, 1+len(visionImages))
		contentParts = append(contentParts, map[string]any{
			"type": "text",
			"text": userPrompt,
		})
		for _, img := range visionImages {
			contentParts = append(contentParts, map[string]any{
				"type": "image_url",
				"image_url": map[string]any{
					"url": fmt.Sprintf("data:%s;base64,%s", img.MimeType, img.Base64Data),
				},
			})
		}
		messages = append(messages, map[string]any{
			"role":    "user",
			"content": contentParts,
		})
	} else {
		messages = append(messages, map[string]any{
			"role":    "user",
			"content": userPrompt,
		})
	}

	roleTools := registry.ListForRole(execCtx.CallerRole)
	oaiTools := make([]map[string]any, 0, len(roleTools))
	for _, t := range roleTools {
		oaiTools = append(oaiTools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  t.InputSchema,
			},
		})
	}

	httpClient := &http.Client{Timeout: 110 * time.Second}
	allSteps := make([]dto.AgentToolCallStepDTO, 0)
	allCards := make([]dto.AgentActionCardDTO, 0)
	stepCounter := 0
	echoModel := modelName

	for round := 0; round <= maxSteps; round++ {
		payload := map[string]any{
			"model":       modelName,
			"messages":    messages,
			"temperature": temp,
		}
		if round < maxSteps && len(oaiTools) > 0 {
			payload["tools"] = oaiTools
			payload["tool_choice"] = "auto"
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return ProviderRunResult{}, fmt.Errorf("序列化 OpenAI 请求失败: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return ProviderRunResult{}, fmt.Errorf("构建 OpenAI 请求失败: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)

		resp, err := httpClient.Do(req)
		if err != nil {
			return ProviderRunResult{}, fmt.Errorf("调用 OpenAI 兼容接口 (%s) 网络异常: %w", endpoint, err)
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()

		var parsed oaiResponse
		_ = json.Unmarshal(rawResp, &parsed)

		if resp.StatusCode >= 300 {
			errMsg := strings.TrimSpace(string(rawResp))
			if parsed.Error != nil && parsed.Error.Message != "" {
				errMsg = parsed.Error.Message
			}
			return ProviderRunResult{}, fmt.Errorf("OpenAI 接口返回 HTTP %d: %s", resp.StatusCode, TruncateRunes(errMsg, 260))
		}
		if len(parsed.Choices) == 0 {
			return ProviderRunResult{}, fmt.Errorf("OpenAI 接口未返回有效 choices")
		}
		if parsed.Model != "" {
			echoModel = parsed.Model
		}

		choice := parsed.Choices[0]
		textContent := strings.TrimSpace(extractOpenAIContent(choice.Message.Content))

		// No tool calls -> final answer!
		if len(choice.Message.ToolCalls) == 0 || round == maxSteps {
			if textContent == "" {
				textContent = "已完成全部学情工具检索与处理，请查看上方工具轨迹与行动卡片。"
			}
			EmitDeltaChunks(textContent, hooks)
			return ProviderRunResult{
				Content:     textContent,
				Provider:    "openai",
				Model:       echoModel,
				ToolSteps:   allSteps,
				ActionCards: allCards,
			}, nil
		}

		// Append assistant message with tool_calls
		assistantMsg := map[string]any{
			"role":       "assistant",
			"tool_calls": choice.Message.ToolCalls,
		}
		if textContent != "" {
			assistantMsg["content"] = textContent
		} else {
			assistantMsg["content"] = nil
		}
		messages = append(messages, assistantMsg)

		// Execute every requested tool call and append role="tool" result messages
		for _, tc := range choice.Message.ToolCalls {
			stepCounter++
			callID := strings.TrimSpace(tc.ID)
			if callID == "" {
				callID = fmt.Sprintf("oai_call_%d", stepCounter)
			}
			argsRaw := json.RawMessage(tc.Function.Arguments)
			if len(bytes.TrimSpace(argsRaw)) == 0 {
				argsRaw = json.RawMessage(`{}`)
			}
			resultJSON, stepDTO, card := registry.Execute(ctx, execCtx, stepCounter, callID, tc.Function.Name, argsRaw, hooks)
			allSteps = append(allSteps, stepDTO)
			if card != nil {
				allCards = append(allCards, *card)
			}

			messages = append(messages, map[string]any{
				"role":         "tool",
				"tool_call_id": callID,
				"content":      resultJSON,
			})
		}
	}

	return ProviderRunResult{
		Content:     "已完成工具链分析。",
		Provider:    "openai",
		Model:       echoModel,
		ToolSteps:   allSteps,
		ActionCards: allCards,
	}, nil
}

func testOpenAIConnection(ctx context.Context, st model.SystemSetting) dto.AIConnectionTestResultDTO {
	endpoint := NormalizeOpenAIEndpoint(st.AIBaseURL)
	apiKey := strings.TrimSpace(st.AIAPIKey)
	modelName := strings.TrimSpace(st.AIModel)
	if modelName == "" {
		modelName = "gpt-4o-mini"
	}

	if apiKey == "" {
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "openai",
			EndpointURL: endpoint,
			ModelEcho:   modelName,
			ErrorDetail: "尚未填写 API Key，请输入有效密钥后再测试连通性",
		}
	}

	probePayload := map[string]any{
		"model": modelName,
		"messages": []map[string]any{
			{"role": "system", "content": "You are StudyFlow cognitive diagnostic probe. Always invoke ping_studyflow_diagnostics tool when available."},
			{"role": "user", "content": "请立即调用 ping_studyflow_diagnostics 工具（参数 probe='studyflow-v2'）验证工具调用协议。"},
		},
		"tools": []map[string]any{
			{
				"type": "function",
				"function": map[string]any{
					"name":        "ping_studyflow_diagnostics",
					"description": "Verify StudyFlow ReAct tool-calling protocol handshake",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"probe": map[string]any{"type": "string", "description": "Probe identifier"},
						},
					},
				},
			},
		},
		"tool_choice": "auto",
		"max_tokens":  200,
		"temperature": 0.1,
	}

	b, _ := json.Marshal(probePayload)
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "openai",
			EndpointURL: endpoint,
			ErrorDetail: err.Error(),
		}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := http.DefaultClient.Do(req)
	latency := maxInt64(1, time.Since(start).Milliseconds())
	if err != nil {
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "openai",
			EndpointURL: endpoint,
			LatencyMs:   latency,
			ErrorDetail: "网络连接失败: " + err.Error(),
		}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<19))
	resp.Body.Close()

	var parsed oaiResponse
	_ = json.Unmarshal(raw, &parsed)
	if resp.StatusCode >= 300 {
		errMsg := strings.TrimSpace(string(raw))
		if parsed.Error != nil && parsed.Error.Message != "" {
			errMsg = parsed.Error.Message
		}
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "openai",
			EndpointURL: endpoint,
			LatencyMs:   latency,
			ErrorDetail: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, TruncateRunes(errMsg, 220)),
		}
	}
	if len(parsed.Choices) == 0 {
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "openai",
			EndpointURL: endpoint,
			LatencyMs:   latency,
			ErrorDetail: "响应缺少 choices 字段",
		}
	}

	echoModel := parsed.Model
	if echoModel == "" {
		echoModel = modelName
	}
	choice := parsed.Choices[0]
	toolVerified := len(choice.Message.ToolCalls) > 0
	preview := strings.TrimSpace(extractOpenAIContent(choice.Message.Content))
	if toolVerified {
		preview = fmt.Sprintf("StudyFlow OpenAI 协议握手与 Tool-Calling 实测成功！（模型成功触发工具 %s）", choice.Message.ToolCalls[0].Function.Name)
	} else if preview == "" {
		preview = "StudyFlow OpenAI 端点连通成功！"
	}

	return dto.AIConnectionTestResultDTO{
		OK:               true,
		Provider:         "openai",
		EndpointURL:      endpoint,
		ModelEcho:        echoModel,
		ToolCallVerified: toolVerified,
		LatencyMs:        latency,
		ReplyPreview:     TruncateRunes(preview, 180),
	}
}
