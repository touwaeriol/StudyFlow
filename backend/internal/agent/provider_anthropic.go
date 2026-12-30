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

type anthropicContentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type anthropicResponse struct {
	ID         string                  `json:"id"`
	Model      string                  `json:"model"`
	Role       string                  `json:"role"`
	StopReason string                  `json:"stop_reason"`
	Content    []anthropicContentBlock `json:"content"`
	Error      *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func applyAnthropicHeaders(req *http.Request, st model.SystemSetting) {
	apiKey := strings.TrimSpace(st.AIAPIKey)
	ver := strings.TrimSpace(st.AIAnthropicVersion)
	if ver == "" {
		ver = "2023-06-01"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", ver)
	req.Header.Set("x-api-key", apiKey)
	if strings.EqualFold(strings.TrimSpace(st.AIAuthMode), "bearer") {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
}

func isAnthropicSupportedImageMime(m string) bool {
	switch m {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func buildAnthropicAlternatingMessages(history []AgentTurnMessage, userPrompt string, visionImages []VisionImageInput) []map[string]any {
	type pair struct {
		role string
		text string
	}
	cleaned := make([]pair, 0, len(history)+1)
	for _, h := range history {
		txt := strings.TrimSpace(h.Content)
		if txt == "" {
			continue
		}
		r := "user"
		if h.Role == "assistant" {
			r = "assistant"
		}
		if len(cleaned) == 0 && r != "user" {
			// Anthropic requires the first message to be role="user"
			continue
		}
		if len(cleaned) > 0 && cleaned[len(cleaned)-1].role == r {
			cleaned[len(cleaned)-1].text += "\n\n" + txt
		} else {
			cleaned = append(cleaned, pair{role: r, text: txt})
		}
	}

	if len(cleaned) > 0 && cleaned[len(cleaned)-1].role == "user" {
		cleaned[len(cleaned)-1].text += "\n\n" + userPrompt
	} else {
		cleaned = append(cleaned, pair{role: "user", text: userPrompt})
	}

	validImgBlocks := make([]map[string]any, 0, len(visionImages))
	for _, img := range visionImages {
		if isAnthropicSupportedImageMime(img.MimeType) && img.Base64Data != "" {
			validImgBlocks = append(validImgBlocks, map[string]any{
				"type": "image",
				"source": map[string]any{
					"type":       "base64",
					"media_type": img.MimeType,
					"data":       img.Base64Data,
				},
			})
		}
	}

	msgs := make([]map[string]any, 0, len(cleaned)+8)
	for idx, c := range cleaned {
		isLastUser := idx == len(cleaned)-1 && c.role == "user"
		if isLastUser && len(validImgBlocks) > 0 {
			blocks := append([]map[string]any{}, validImgBlocks...)
			blocks = append(blocks, map[string]any{
				"type": "text",
				"text": c.text,
			})
			msgs = append(msgs, map[string]any{
				"role":    "user",
				"content": blocks,
			})
		} else {
			msgs = append(msgs, map[string]any{
				"role":    c.role,
				"content": c.text,
			})
		}
	}
	return msgs
}

func runAnthropicProvider(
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
	endpoint := NormalizeAnthropicEndpoint(st.AIBaseURL)
	modelName := strings.TrimSpace(st.AIModel)
	if modelName == "" {
		modelName = "claude-sonnet-4-5-20250929"
	}
	maxSteps := st.AIMaxToolSteps
	if maxSteps < 1 || maxSteps > 12 {
		maxSteps = 6
	}
	temp := st.AITemperature
	if temp < 0 || temp > 1 {
		temp = 0.3
	}

	messages := buildAnthropicAlternatingMessages(history, userPrompt, visionImages)

	roleTools := registry.ListForRole(execCtx.CallerRole)
	anthTools := make([]map[string]any, 0, len(roleTools))
	for _, t := range roleTools {
		anthTools = append(anthTools, map[string]any{
			"name":         t.Name,
			"description":  t.Description,
			"input_schema": t.InputSchema,
		})
	}

	httpClient := &http.Client{Timeout: 65 * time.Second}
	allSteps := make([]dto.AgentToolCallStepDTO, 0)
	allCards := make([]dto.AgentActionCardDTO, 0)
	stepCounter := 0
	echoModel := modelName

	for round := 0; round <= maxSteps; round++ {
		payload := map[string]any{
			"model":       modelName,
			"system":      systemPrompt,
			"max_tokens":  4096,
			"temperature": temp,
			"messages":    messages,
		}
		if round < maxSteps && len(anthTools) > 0 {
			payload["tools"] = anthTools
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return ProviderRunResult{}, fmt.Errorf("序列化 Anthropic 请求失败: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return ProviderRunResult{}, fmt.Errorf("构建 Anthropic 请求失败: %w", err)
		}
		applyAnthropicHeaders(req, st)

		resp, err := httpClient.Do(req)
		if err != nil {
			return ProviderRunResult{}, fmt.Errorf("调用 Anthropic 接口 (%s) 网络异常: %w", endpoint, err)
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()

		var parsed anthropicResponse
		_ = json.Unmarshal(rawResp, &parsed)

		if resp.StatusCode >= 300 {
			errMsg := strings.TrimSpace(string(rawResp))
			if parsed.Error != nil && parsed.Error.Message != "" {
				errMsg = parsed.Error.Message
			}
			return ProviderRunResult{}, fmt.Errorf("Anthropic 接口返回 HTTP %d: %s", resp.StatusCode, TruncateRunes(errMsg, 260))
		}
		if parsed.Model != "" {
			echoModel = parsed.Model
		}

		var textBuilder strings.Builder
		toolUses := make([]anthropicContentBlock, 0)
		assistantBlocks := make([]map[string]any, 0, len(parsed.Content))

		for _, blk := range parsed.Content {
			switch blk.Type {
			case "text":
				if blk.Text != "" {
					if textBuilder.Len() > 0 {
						textBuilder.WriteString("\n")
					}
					textBuilder.WriteString(blk.Text)
					assistantBlocks = append(assistantBlocks, map[string]any{
						"type": "text",
						"text": blk.Text,
					})
				}
			case "tool_use":
				toolUses = append(toolUses, blk)
				inputObj := map[string]any{}
				if len(bytes.TrimSpace(blk.Input)) > 0 && string(bytes.TrimSpace(blk.Input)) != "null" {
					_ = json.Unmarshal(blk.Input, &inputObj)
				}
				assistantBlocks = append(assistantBlocks, map[string]any{
					"type":  "tool_use",
					"id":    blk.ID,
					"name":  blk.Name,
					"input": inputObj,
				})
			}
		}

		finalText := strings.TrimSpace(textBuilder.String())
		if len(toolUses) == 0 || round == maxSteps {
			if finalText == "" {
				finalText = "已完成全部学情工具检索与闭环操作，请查看上方工具轨迹与行动卡片。"
			}
			EmitDeltaChunks(finalText, hooks)
			return ProviderRunResult{
				Content:     finalText,
				Provider:    "anthropic",
				Model:       echoModel,
				ToolSteps:   allSteps,
				ActionCards: allCards,
			}, nil
		}

		// Preserve assistant message blocks (text + tool_use)
		messages = append(messages, map[string]any{
			"role":    "assistant",
			"content": assistantBlocks,
		})

		// Execute all tool_use blocks and pack ONE user message containing all tool_result blocks
		toolResultBlocks := make([]map[string]any, 0, len(toolUses))
		for _, tu := range toolUses {
			stepCounter++
			callID := strings.TrimSpace(tu.ID)
			if callID == "" {
				callID = fmt.Sprintf("toolu_%d", stepCounter)
			}
			argsRaw := tu.Input
			if len(bytes.TrimSpace(argsRaw)) == 0 {
				argsRaw = json.RawMessage(`{}`)
			}
			resultJSON, stepDTO, card := registry.Execute(ctx, execCtx, stepCounter, callID, tu.Name, argsRaw, hooks)
			allSteps = append(allSteps, stepDTO)
			if card != nil {
				allCards = append(allCards, *card)
			}

			toolResultBlocks = append(toolResultBlocks, map[string]any{
				"type":        "tool_result",
				"tool_use_id": callID,
				"content":     resultJSON,
				"is_error":    stepDTO.IsError,
			})
		}

		messages = append(messages, map[string]any{
			"role":    "user",
			"content": toolResultBlocks,
		})
	}

	return ProviderRunResult{
		Content:     "已完成工具链分析。",
		Provider:    "anthropic",
		Model:       echoModel,
		ToolSteps:   allSteps,
		ActionCards: allCards,
	}, nil
}

func testAnthropicConnection(ctx context.Context, st model.SystemSetting) dto.AIConnectionTestResultDTO {
	endpoint := NormalizeAnthropicEndpoint(st.AIBaseURL)
	apiKey := strings.TrimSpace(st.AIAPIKey)
	modelName := strings.TrimSpace(st.AIModel)
	if modelName == "" {
		modelName = "claude-sonnet-4-5-20250929"
	}

	if apiKey == "" {
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "anthropic",
			EndpointURL: endpoint,
			ModelEcho:   modelName,
			ErrorDetail: "尚未填写 Anthropic API Key，请输入有效密钥后再测试连通性",
		}
	}

	probePayload := map[string]any{
		"model":      modelName,
		"system":     "You are StudyFlow cognitive diagnostic probe. Always invoke ping_studyflow_diagnostics tool when available.",
		"max_tokens": 256,
		"messages": []map[string]any{
			{"role": "user", "content": "请立即调用 ping_studyflow_diagnostics 工具（参数 probe='studyflow-v2'）验证 Anthropic Messages Tool-Use 协议。"},
		},
		"tools": []map[string]any{
			{
				"name":        "ping_studyflow_diagnostics",
				"description": "Verify StudyFlow Anthropic tool_use protocol handshake",
				"input_schema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"probe": map[string]any{"type": "string", "description": "Probe identifier"},
					},
				},
			},
		},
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
			Provider:    "anthropic",
			EndpointURL: endpoint,
			ErrorDetail: err.Error(),
		}
	}
	applyAnthropicHeaders(req, st)

	resp, err := http.DefaultClient.Do(req)
	latency := maxInt64(1, time.Since(start).Milliseconds())
	if err != nil {
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "anthropic",
			EndpointURL: endpoint,
			LatencyMs:   latency,
			ErrorDetail: "网络连接失败: " + err.Error(),
		}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<19))
	resp.Body.Close()

	var parsed anthropicResponse
	_ = json.Unmarshal(raw, &parsed)
	if resp.StatusCode >= 300 {
		errMsg := strings.TrimSpace(string(raw))
		if parsed.Error != nil && parsed.Error.Message != "" {
			errMsg = parsed.Error.Message
		}
		return dto.AIConnectionTestResultDTO{
			OK:          false,
			Provider:    "anthropic",
			EndpointURL: endpoint,
			LatencyMs:   latency,
			ErrorDetail: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, TruncateRunes(errMsg, 220)),
		}
	}

	echoModel := parsed.Model
	if echoModel == "" {
		echoModel = modelName
	}

	toolVerified := false
	toolName := ""
	var textParts []string
	for _, blk := range parsed.Content {
		if blk.Type == "tool_use" {
			toolVerified = true
			toolName = blk.Name
		} else if blk.Type == "text" && strings.TrimSpace(blk.Text) != "" {
			textParts = append(textParts, strings.TrimSpace(blk.Text))
		}
	}

	preview := strings.Join(textParts, " ")
	if toolVerified {
		preview = fmt.Sprintf("StudyFlow Anthropic Messages (/v1/messages) 握手与 Tool-Use 实测成功！（已触发 %s）", toolName)
	} else if preview == "" {
		preview = "StudyFlow Anthropic Messages 端点连通成功！"
	}

	return dto.AIConnectionTestResultDTO{
		OK:               true,
		Provider:         "anthropic",
		EndpointURL:      endpoint,
		ModelEcho:        echoModel,
		ToolCallVerified: toolVerified,
		LatencyMs:        latency,
		ReplyPreview:     TruncateRunes(preview, 180),
	}
}
