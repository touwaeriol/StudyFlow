package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/agent"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/middleware"
	"github.com/touwaeriol/StudyFlow/backend/internal/pkg/response"
)

func (h *Handler) GetAgentTools(c *gin.Context) {
	role := middleware.GetUserRole(c)
	response.OK(c, h.Agent.GetToolsOverview(role))
}

func (h *Handler) UploadAgentFiles(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		response.BadRequest(c, "解析上传文件表单失败: "+err.Error())
		return
	}
	var fileHeaders []*multipart.FileHeader
	if c.Request.MultipartForm != nil {
		fileHeaders = append(fileHeaders, c.Request.MultipartForm.File["files"]...)
		fileHeaders = append(fileHeaders, c.Request.MultipartForm.File["file"]...)
	}
	if len(fileHeaders) == 0 {
		response.BadRequest(c, "请选择至少一个图片或文档文件上传")
		return
	}
	if len(fileHeaders) > 10 {
		response.BadRequest(c, "单次最多支持同时上传 10 个文件")
		return
	}

	uploadRoot := agent.ResolveUploadRootDir(h.Cfg.UploadDir)
	results := make([]dto.AgentAttachmentDTO, 0, len(fileHeaders))

	for _, fh := range fileHeaders {
		if fh.Size > agent.MaxUploadFileBytes {
			response.BadRequest(c, fmt.Sprintf("文件《%s》超过 25MB 限制", fh.Filename))
			return
		}
		f, err := fh.Open()
		if err != nil {
			response.BadRequest(c, fmt.Sprintf("读取文件《%s》失败", fh.Filename))
			return
		}
		raw, rErr := io.ReadAll(io.LimitReader(f, agent.MaxUploadFileBytes+1))
		f.Close()
		if rErr != nil {
			response.BadRequest(c, fmt.Sprintf("读取文件《%s》异常: %v", fh.Filename, rErr))
			return
		}
		if len(raw) > agent.MaxUploadFileBytes {
			response.BadRequest(c, fmt.Sprintf("文件《%s》超过 25MB 限制", fh.Filename))
			return
		}
		att, pErr := agent.ProcessUploadedFile(c.Request.Context(), uploadRoot, fh.Filename, fh.Header.Get("Content-Type"), raw)
		if pErr != nil {
			response.BadRequest(c, pErr.Error())
			return
		}
		results = append(results, att)
	}

	response.OK(c, results)
}

func (h *Handler) ListAgentSessions(c *gin.Context) {
	userID := middleware.GetUserID(c)
	scene := strings.TrimSpace(c.Query("scene"))
	mistakeID, _ := strconv.ParseUint(c.Query("mistake_id"), 10, 64)
	targetUserID, _ := strconv.ParseUint(c.Query("target_user_id"), 10, 64)

	list, err := h.Agent.ListConversations(userID, scene, uint(mistakeID), uint(targetUserID))
	if err != nil {
		response.InternalError(c, "查询 AI 会话列表失败: "+err.Error())
		return
	}
	response.OK(c, list)
}

func (h *Handler) GetAgentSessionDetail(c *gin.Context) {
	userID := middleware.GetUserID(c)
	role := middleware.GetUserRole(c)
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的会话 ID")
		return
	}
	conv, msgs, err := h.Agent.GetConversationDetail(userID, role, id)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.OK(c, gin.H{
		"session":  conv,
		"messages": msgs,
	})
}

func (h *Handler) DeleteAgentSession(c *gin.Context) {
	userID := middleware.GetUserID(c)
	role := middleware.GetUserRole(c)
	id, ok := parseUintParam(c, "id")
	if !ok {
		response.BadRequest(c, "无效的会话 ID")
		return
	}
	if err := h.Agent.DeleteConversation(userID, role, id); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) RunAgent(c *gin.Context) {
	userID := middleware.GetUserID(c)
	role := middleware.GetUserRole(c)

	var req dto.AgentRunRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Agent 请求参数格式错误")
		return
	}
	if strings.TrimSpace(req.Prompt) == "" && len(req.Attachments) == 0 {
		response.BadRequest(c, "请输入提问指令或上传待分析的图片/文档")
		return
	}

	res, err := h.Agent.Run(c.Request.Context(), userID, role, req, nil, agent.StreamHooks{})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, res)
}

func (h *Handler) StreamAgent(c *gin.Context) {
	userID := middleware.GetUserID(c)
	role := middleware.GetUserRole(c)

	var req dto.AgentRunRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Agent 请求参数格式错误")
		return
	}
	if strings.TrimSpace(req.Prompt) == "" && len(req.Attachments) == 0 {
		response.BadRequest(c, "请输入提问指令或上传待分析的图片/文档")
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Writer.Header().Set("Cache-Control", "no-cache, no-transform")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	flusher, canFlush := c.Writer.(http.Flusher)
	var writeMu sync.Mutex

	sendEvent := func(eventName string, payload any) {
		b, err := json.Marshal(payload)
		if err != nil {
			return
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", eventName, string(b))
		if canFlush {
			flusher.Flush()
		}
	}

	hooks := agent.StreamHooks{
		OnToolStart: func(ev agent.ToolStartEvent) {
			sendEvent("tool_start", ev)
		},
		OnToolEnd: func(step dto.AgentToolCallStepDTO) {
			sendEvent("tool_end", step)
		},
		OnActionCard: func(card dto.AgentActionCardDTO) {
			sendEvent("action_card", card)
		},
		OnDelta: func(chunk string) {
			sendEvent("delta", map[string]string{"content": chunk})
		},
	}

	onSession := func(info agent.SessionReadyInfo) {
		sendEvent("session", info)
	}

	res, err := h.Agent.Run(c.Request.Context(), userID, role, req, onSession, hooks)
	if err != nil {
		sendEvent("error", map[string]string{"message": err.Error()})
		return
	}
	sendEvent("done", res)
}
