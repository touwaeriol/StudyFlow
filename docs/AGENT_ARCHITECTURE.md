# StudyFlow 自建双协议 AI Agent 与领域工具箱架构契约 (v2.0)

## 1. 设计目标
在 StudyFlow 中构建一套**纯 Go 原生自研的多步工具调用（ReAct / Tool-Calling）AI Agent 引擎**，无需依赖臃肿第三方 Agent 框架，原生兼容：
1. **OpenAI 协议 (`provider = "openai"`)**：标准 `/v1/chat/completions` `tools` + `tool_calls` + `role: "tool"` 多轮闭环（兼容 OpenAI GPT-4o/4.1/o4-mini、DeepSeek-V3/R1、通义千问 Qwen、OpenRouter、New-API 等）。
2. **Anthropic 协议 (`provider = "anthropic"`)**：原生 `/v1/messages` `system` + `tools (input_schema)` + `stop_reason: "tool_use"` + `tool_use / tool_result` 多轮闭环（兼容官方 Claude Sonnet 4.5 / Claude 3.7 Sonnet / Claude Opus 4，以及 `claude-messages-bridge` / `new-api` 等支持 `x-api-key` 或 `Bearer` 的网关）。
3. **内置认知规划回退驱动 (`builtin` fallback)**：当尚未填入外部 API Key 时，内置自主规划器同样通过真实 `ToolRegistry` 逐步调用数据库与记忆引擎工具，输出完整的工具调用轨迹（Tool Trace）、结构化 Markdown+KaTeX 诊断报告及可一键开练的靶向训练包卡片，确保开箱即用；一旦在管理后台配置 API Key，立即走真实 OpenAI / Anthropic 多步自主 Agent 循环。

---

## 2. 系统配置与数据模型扩展

### 2.1 `SystemSetting` 新增字段（GORM AutoMigrate 向后兼容）
- `AIProvider` (`ai_provider`, `string`, default `"openai"`): `"openai"` | `"anthropic"`
- `AIAnthropicVersion` (`ai_anthropic_version`, `string`, default `"2023-06-01"`)
- `AIAuthMode` (`ai_auth_mode`, `string`, default `"auto"`): `"auto"` | `"x-api-key"` | `"bearer"`
  - `openai`: `Authorization: Bearer <key>`
  - `anthropic`: `"auto"` / `"x-api-key"` 发送 `x-api-key: <key>` + `anthropic-version`；`"bearer"` 同时发送 `Authorization: Bearer <key>` + `x-api-key: <key>` + `anthropic-version`（完美兼容各类 Claude 代理网关！）
- `AIMaxToolSteps` (`ai_max_tool_steps`, `int`, default `6`, 范围 `1..12`)
- `AITemperature` (`ai_temperature`, `float64`, default `0.3`)

### 2.2 Agent 会话持久化模型 (`AgentConversation` & `AgentMessage`)
- `AgentConversation`:
  - `ID uint`
  - `UserID uint` (会话发起人)
  - `TargetUserID uint` (管理员透视某学生时可指定，学生端恒等于 `UserID`)
  - `MistakeID uint` (单道错题深度拆解时关联)
  - `Scene string` (`"coach_chat"` | `"mistake_diagnosis"` | `"profile_audit"` | `"custom_mission"` | `"memory_plan"` | `"admin_student_insight"` | `"admin_cohort_audit"`)
  - `Title string`
  - `ProviderUsed string` (`"openai"` | `"anthropic"` | `"builtin"`)
  - `ModelUsed string`
  - `MessageCount int`
  - `CreatedAt`, `UpdatedAt`
- `AgentMessage`:
  - `ID uint`
  - `ConversationID uint`
  - `Role string` (`"user"` | `"assistant"`)
  - `Content string` (Markdown + `$LaTeX$`)
  - `ToolCallsJSON string` (`[]AgentToolCallStepDTO` 序列化)
  - `ActionCardsJSON string` (`[]AgentActionCardDTO` 序列化)
  - `Provider string`
  - `Model string`
  - `LatencyMs int64`
  - `CreatedAt`

---

## 3. 十大自建领域工具注册表 (`backend/internal/agent/tools.go`)

每个工具具备：`Name`, `DisplayName`, `Category`, `Scope` (`"student"` = 学生与管理员均可用；`"admin"` = 仅管理员可用), `IsAction` (`bool`), `Description`, `InputSchema` (标准 JSON Schema Object), `Handler func(ctx, execCtx, rawArgs) (ToolOutput, error)`。

1. **`get_student_learning_profile`** (`获取三维学情与掌握度画像`, `student`)
   - Input: `{ "target_user_id"?: integer }` (学生角色强制使用自身 ID；管理员可传任意学生 ID)
   - Output: 学生基本信息、三科掌握度与正确率、近7天 vs 前7天正确率变化、待攻克/已攻克错题数、今日待巩固记忆项数。
2. **`query_error_cause_clusters`** (`聚类高频错因与优先突击队列`, `student`)
   - Input: `{ "subject"?: string, "top_k"?: integer, "target_user_id"?: integer }`
   - Output: 高频错因簇占比排行、Top 优先练习清单项（含 `priority_score`、连对进度、错因诊断建议）。
3. **`list_student_mistakes`** (`检索错题本明细与反思记录`, `student`)
   - Input: `{ "subject"?: string, "status"?: "unconquered"|"conquered"|"", "error_tag_code"?: string, "keyword"?: string, "limit"?: integer, "target_user_id"?: integer }`
   - Output: 匹配的错题列表（ID、学科、题干摘要、学生错解、标准答案、`why_wrong` 反思、错因标签、记忆等级 `L0-L5`）。
4. **`inspect_mistake_deep_context`** (`深度透视单道错题与作答轨迹`, `student`)
   - Input: `{ "mistake_id": integer }`
   - Output: 该错题完整题干、选项、标准答案、名师解析、30秒巩固口诀、学生错答与反思、知识点公式与避坑提示、历次练习记录，以及 3 道同知识点/同错因候选北京真题。
5. **`search_beijing_exam_questions`** (`检索北京初二名校真题库`, `student`)
   - Input: `{ "subject"?: string, "knowledge_point_code"?: string, "error_tag_code"?: string, "question_type"?: string, "keyword"?: string, "difficulty"?: integer, "limit"?: integer }`
   - Output: 从 21 套试卷 144 道真题中精准检索出的候选真题（`question_id`, `code`, `subject`, `question_type`, `stem`, `options`, `answer`, `consolidation_tip`, `source_paper_title`, `difficulty`）。
6. **`inspect_memory_consolidation_curve`** (`诊断L0-L5记忆留存曲线与逾期项`, `student`)
   - Input: `{ "target_user_id"?: integer }`
   - Output: L0–L5 各级分布、今日到期/逾期记忆项明细、各错因标签的衰减系数与推荐复习间隔。
7. **`enrich_mistake_diagnosis_note`** (`写入AI错因批注与标签补全`, `student`, `is_action: true`)
   - Input: `{ "mistake_id": integer, "ai_diagnosis_note": string, "add_error_tag_codes"?: string[] }`
   - Action: 将 AI 提炼的核心思维断层小结追加/更新到错题的诊断备注（或 `reverify_note` / `why_wrong` 补充说明，不覆盖学生原话而是优雅附加 `\n【AI诊断批注】...` 若尚未包含）并补全关联错因标签，同时返回 `AgentActionCardDTO` (`type: "mistake_enriched"`).
8. **`create_agent_practice_mission`** (`组装AI定制北京真题靶向训练包`, `student`, `is_action: true`)
   - Input: `{ "title": string, "subject"?: string, "reason_banner": string, "question_ids": integer[] }`
   - Action: 校验 `question_ids`（若为空或不足，自动按 `subject` 补齐 3 道高匹配真题），为目标学生创建真实 `PracticeSession`（`SessionID: "ps_agent_..."`, `Mode: "agent_mission"`）写入 DB 与 Valkey，并生成 `AgentActionCardDTO` (`type: "practice_mission"`, `session_id`, `title`, `subject`, `question_count`, `reason_banner`)！前端渲染一键跳转按钮 `/practice?session_id=ps_agent_...`。
9. **`get_cohort_teaching_overview`** (`获取全站/全班学情教研统计快照`, `admin`)
   - Input: `{ "days"?: integer }`
   - Output: 全站学生总数、活跃率、总攻克率、三科薄弱排行、共性高频错因 Top 榜、各学生近期正确率对比。
10. **`send_companion_encouragement`** (`推送家庭/教研伴学鼓励寄语`, `admin`, `is_action: true`)
    - Input: `{ "target_user_id": integer, "note": string, "author"?: string }`
    - Action: 更新目标学生工作台顶部的 `parent_note` 与 `parent_note_author`，返回 `AgentActionCardDTO` (`type: "encouragement_sent"`).

---

## 4. HTTP & SSE 接口契约

### 4.1 Casbin 权限补充
- `student` 角色新增策略：`("student", "/api/v1/agent/*", "*")`
- `admin` 角色原有 `("admin", "/api/v1/*", "*")` 自动覆盖全部 `/api/v1/agent/*` 与 `/api/v1/admin/ai/*`。

### 4.2 Agent 接口 (`/api/v1/agent`)
- `GET /api/v1/agent/tools`
  -> `{ "provider": "openai"|"anthropic"|"builtin", "configured_provider": "openai"|"anthropic", "model": "...", "live_llm_configured": false, "max_tool_steps": 6, "tools": AgentToolMetaDTO[] }`
- `GET /api/v1/agent/sessions?scene=&mistake_id=&target_user_id=`
  -> `AgentConversationDTO[]`
- `GET /api/v1/agent/sessions/:id`
  -> `{ "session": AgentConversationDTO, "messages": AgentMessageDTO[] }`
- `DELETE /api/v1/agent/sessions/:id`
  -> `{ "deleted": true }`
- `POST /api/v1/agent/run` (同步返回完整一轮对话结果)
  - Body: `{ "session_id"?: number, "scene"?: string, "prompt": string, "mistake_id"?: number, "target_user_id"?: number }`
  - Response: `{ "session": AgentConversationDTO, "message": AgentMessageDTO }`
- `POST /api/v1/agent/stream` (SSE 实时流式推送 `Content-Type: text/event-stream`)
  - Body 同 `/api/v1/agent/run`
  - SSE 标准帧格式 (`event: <name>\ndata: <json>\n\n`):
    - `event: session` -> `{"session_id": 1, "title": "...", "provider": "anthropic", "model": "..."}`
    - `event: tool_start` -> `{"call_id": "c1", "step": 1, "tool_name": "...", "display_name": "...", "arguments": {...}}`
    - `event: tool_end` -> `{"call_id": "c1", "step": 1, "tool_name": "...", "display_name": "...", "duration_ms": 8, "is_error": false, "summary": "...", "result_preview": "..."}`
    - `event: action_card` -> `AgentActionCardDTO`
    - `event: delta` -> `{"content": "..."}`
    - `event: done` -> `{"session": AgentConversationDTO, "message": AgentMessageDTO}`
    - `event: error` -> `{"message": "..."}`

### 4.3 定制训练包加载接口
- `GET /api/v1/practice/session/:session_id`
  -> 返回 `PracticeSessionDTO`（供前端 `/practice?session_id=ps_agent_...` 直接加载 Agent 组好的真题训练包开练！）

### 4.4 管理后台 AI 连通性与工具调用实测接口
- `POST /api/v1/admin/ai/test-connection`
  - Body (可选覆盖当前未保存表单项): `{ "ai_provider"?: string, "ai_base_url"?: string, "ai_model"?: string, "ai_api_key"?: string, "ai_anthropic_version"?: string, "ai_auth_mode"?: string }`
  - 使用传入参数（若 `ai_api_key` 为空或含 `****` 则读取数据库已存 `AIAPIKey`）向目标 OpenAI 或 Anthropic 端点发起一次真实的带迷你工具定义 (`ping_studyflow_diagnostics`) 的探测请求！
  - Response (`AIConnectionTestResultDTO`):
    ```json
    {
      "ok": true,
      "provider": "anthropic",
      "endpoint_url": "https://api.anthropic.com/v1/messages",
      "model_echo": "claude-sonnet-4-5-20250929",
      "tool_call_verified": true,
      "latency_ms": 642,
      "reply_preview": "StudyFlow AI Agent 连通性与 Tool-Calling 协议握手成功！",
      "error_detail": ""
    }
    ```
