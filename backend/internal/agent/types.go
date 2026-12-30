package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
)

type ExecContext struct {
	CallerUserID          uint
	CallerRole            string // "student" | "admin"
	EffectiveTargetUserID uint
	MistakeID             uint
	Scene                 string
	UploadedImageURLs     []string
}

type ToolStartEvent struct {
	CallID      string         `json:"call_id"`
	Step        int            `json:"step"`
	ToolName    string         `json:"tool_name"`
	DisplayName string         `json:"display_name"`
	Arguments   map[string]any `json:"arguments"`
}

type StreamHooks struct {
	OnToolStart  func(ev ToolStartEvent)
	OnToolEnd    func(step dto.AgentToolCallStepDTO)
	OnActionCard func(card dto.AgentActionCardDTO)
	OnDelta      func(chunk string)
}

type ToolOutput struct {
	Data       any
	Summary    string
	ActionCard *dto.AgentActionCardDTO
}

type ToolHandlerFunc func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error)

type ToolDefinition struct {
	Name        string
	DisplayName string
	Category    string
	Scope       string // "student" | "admin"
	IsAction    bool
	Description string
	InputSchema map[string]any
	Handler     ToolHandlerFunc
}

type AgentTurnMessage struct {
	Role    string
	Content string
}

type ProviderRunResult struct {
	Content     string
	Provider    string
	Model       string
	ToolSteps   []dto.AgentToolCallStepDTO
	ActionCards []dto.AgentActionCardDTO
}

type ToolRegistry struct {
	ordered []ToolDefinition
	byName  map[string]ToolDefinition
}

func NewToolRegistry(defs []ToolDefinition) *ToolRegistry {
	byName := make(map[string]ToolDefinition, len(defs))
	for _, d := range defs {
		byName[d.Name] = d
	}
	return &ToolRegistry{
		ordered: defs,
		byName:  byName,
	}
}

func (r *ToolRegistry) ListForRole(role string) []ToolDefinition {
	out := make([]ToolDefinition, 0, len(r.ordered))
	for _, t := range r.ordered {
		if t.Scope == "admin" && role != "admin" {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (r *ToolRegistry) ListMetaForRole(role string) []dto.AgentToolMetaDTO {
	defs := r.ListForRole(role)
	out := make([]dto.AgentToolMetaDTO, 0, len(defs))
	for _, d := range defs {
		out = append(out, dto.AgentToolMetaDTO{
			Name:        d.Name,
			DisplayName: d.DisplayName,
			Category:    d.Category,
			Scope:       d.Scope,
			IsAction:    d.IsAction,
			Description: d.Description,
			InputSchema: d.InputSchema,
		})
	}
	return out
}

func (r *ToolRegistry) Execute(
	ctx context.Context,
	execCtx ExecContext,
	stepNum int,
	callID string,
	toolName string,
	rawArgs json.RawMessage,
	hooks StreamHooks,
) (string, dto.AgentToolCallStepDTO, *dto.AgentActionCardDTO) {
	if callID == "" {
		callID = fmt.Sprintf("call_%d", stepNum)
	}
	parsedArgs := map[string]any{}
	trimmedArgs := strings.TrimSpace(string(rawArgs))
	if trimmedArgs != "" && trimmedArgs != "null" {
		_ = json.Unmarshal(rawArgs, &parsedArgs)
	} else {
		rawArgs = json.RawMessage(`{}`)
	}

	def, exists := r.byName[toolName]
	displayName := toolName
	if exists && def.DisplayName != "" {
		displayName = def.DisplayName
	}

	if hooks.OnToolStart != nil {
		hooks.OnToolStart(ToolStartEvent{
			CallID:      callID,
			Step:        stepNum,
			ToolName:    toolName,
			DisplayName: displayName,
			Arguments:   parsedArgs,
		})
	}

	start := time.Now()
	var stepDTO dto.AgentToolCallStepDTO
	stepDTO.CallID = callID
	stepDTO.Step = stepNum
	stepDTO.ToolName = toolName
	stepDTO.DisplayName = displayName
	stepDTO.Arguments = parsedArgs

	if !exists {
		errPayload, _ := json.Marshal(map[string]any{"error": "未知工具: " + toolName})
		stepDTO.DurationMs = maxInt64(1, time.Since(start).Milliseconds())
		stepDTO.IsError = true
		stepDTO.Summary = "调用了未注册的工具: " + toolName
		stepDTO.ResultPreview = string(errPayload)
		if hooks.OnToolEnd != nil {
			hooks.OnToolEnd(stepDTO)
		}
		return string(errPayload), stepDTO, nil
	}

	if def.Scope == "admin" && execCtx.CallerRole != "admin" {
		msg := fmt.Sprintf("权限拒绝：工具 %s 仅限教研管理员(admin)调用", toolName)
		errPayload, _ := json.Marshal(map[string]any{"error": msg})
		stepDTO.DurationMs = maxInt64(1, time.Since(start).Milliseconds())
		stepDTO.IsError = true
		stepDTO.Summary = msg
		stepDTO.ResultPreview = string(errPayload)
		if hooks.OnToolEnd != nil {
			hooks.OnToolEnd(stepDTO)
		}
		return string(errPayload), stepDTO, nil
	}

	out, err := def.Handler(ctx, execCtx, rawArgs)
	elapsedMs := maxInt64(1, time.Since(start).Milliseconds())
	stepDTO.DurationMs = elapsedMs

	if err != nil {
		errPayload, _ := json.Marshal(map[string]any{"error": err.Error()})
		stepDTO.IsError = true
		stepDTO.Summary = "执行异常: " + err.Error()
		stepDTO.ResultPreview = TruncateRunes(string(errPayload), 240)
		if hooks.OnToolEnd != nil {
			hooks.OnToolEnd(stepDTO)
		}
		return string(errPayload), stepDTO, nil
	}

	resultBytes, mErr := json.Marshal(out.Data)
	if mErr != nil {
		resultBytes = []byte(`{"ok":true}`)
	}
	resultStr := string(resultBytes)
	stepDTO.IsError = false
	stepDTO.Summary = out.Summary
	if stepDTO.Summary == "" {
		stepDTO.Summary = fmt.Sprintf("%s 执行完成", displayName)
	}
	stepDTO.ResultPreview = TruncateRunes(resultStr, 260)

	if hooks.OnToolEnd != nil {
		hooks.OnToolEnd(stepDTO)
	}
	if out.ActionCard != nil && hooks.OnActionCard != nil {
		hooks.OnActionCard(*out.ActionCard)
	}

	return resultStr, stepDTO, out.ActionCard
}

func NormalizeOpenAIEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "https://api.openai.com/v1/chat/completions"
	}
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") ||
		strings.HasSuffix(base, "/compatible-mode/v1") ||
		strings.HasSuffix(base, "/v1beta/openai") ||
		strings.HasSuffix(base, "/api/paas/v4") ||
		strings.HasSuffix(base, "/api/v3") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func NormalizeAnthropicEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "https://api.anthropic.com/v1/messages"
	}
	if strings.HasSuffix(base, "/messages") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/messages"
	}
	return base + "/v1/messages"
}

func EmitDeltaChunks(text string, hooks StreamHooks) {
	if hooks.OnDelta == nil || text == "" {
		return
	}
	runes := []rune(text)
	const chunkSize = 28
	for i := 0; i < len(runes); i += chunkSize {
		end := i + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		hooks.OnDelta(string(runes[i:end]))
	}
}

func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "..."
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
