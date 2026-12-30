<script setup lang="ts">
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Plus,
  Delete,
  ArrowDown,
  ArrowRight,
  Right,
  Loading,
  CircleCheckFilled,
  CircleCloseFilled,
  CopyDocument,
  RefreshRight,
} from '@element-plus/icons-vue'
import { agentApi } from '@/api'
import type {
  AgentActionCardDTO,
  AgentAttachmentDTO,
  AgentConversationDTO,
  AgentToolCallStepDTO,
} from '@/types/api'
import AgentMarkdown from '@/components/common/AgentMarkdown.vue'
import RichChatComposer from '@/components/common/RichChatComposer.vue'
import AttachmentGallery from '@/components/common/AttachmentGallery.vue'

export interface TargetStudentBrief {
  id: number
  nickname: string
  username?: string
  grade?: string
}

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    targetUser?: TargetStudentBrief | null
  }>(),
  {
    targetUser: null,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'actionTriggered', card: AgentActionCardDTO): void
  (e: 'encouragementSent'): void
}>()

const router = useRouter()

interface UiToolStep extends AgentToolCallStepDTO {
  running?: boolean
  expanded?: boolean
}

interface UiChatMessage {
  localId: string
  role: 'user' | 'assistant'
  content: string
  attachments: AgentAttachmentDTO[]
  tool_calls: UiToolStep[]
  action_cards: AgentActionCardDTO[]
  provider?: string
  model?: string
  latency_ms?: number
  streaming?: boolean
  error?: string
}

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const currentScene = computed<'admin_student_insight' | 'admin_cohort_audit'>(() =>
  props.targetUser ? 'admin_student_insight' : 'admin_cohort_audit'
)

const quickPresets = computed(() => {
  if (props.targetUser) {
    const name = props.targetUser.nickname || props.targetUser.username || '该学生'
    return [
      {
        label: '📊 生成该生本周学情诊断周报与薄弱点处方',
        prompt: `请调用工具全面获取学生「${name}」（ID: ${props.targetUser.id}）的三维学情掌握度、高频错因聚类、近期错题反思及 L0-L5 记忆巩固分布，为家长与老师生成一份结构化《本周学情深度诊断周报与提分处方》。`,
      },
      {
        label: '💌 让 AI 结合近期进步自动撰写并推送一条暖心伴学寄语',
        prompt: `请先查询学生「${name}」（ID: ${props.targetUser.id}）近期的连续打卡、已攻克错题与薄弱突破点，提炼出具体闪光点，撰写一条温暖真挚、不空洞的家庭伴学鼓励寄语，并直接调用 send_companion_encouragement 工具推送到该生的学习工作台！`,
      },
      {
        label: '🎯 为该生组装一套期末高频错因靶向真题包',
        prompt: `请分析学生「${name}」（ID: ${props.targetUser.id}）当前排名最高的高频错因与优先练习考点，从北京初二名校真题库中检索高匹配度真题，并调用 create_agent_practice_mission 工具为该生组装一套期末靶向攻克训练包！`,
      },
    ]
  }
  return [
    {
      label: '🔬 全站/全班共性高频错因教研诊断与讲评重点建议',
      prompt:
        '请调用全站教研统计工具与真题检索工具，深度剖析近 14 天全班/全站学生的共性高频错因分布、物理/数学/语文三科易错重灾区，并给出下周课堂重点讲评建议与典型北京真题示范。',
    },
    {
      label: '📈 三科学情掌握度与 L0-L5 记忆巩固健康度督学报告',
      prompt:
        '请获取全站学情教研统计快照与记忆留存数据，生成一份《三科学情掌握度与艾宾浩斯 L0-L5 记忆巩固健康度督学报告》，指出哪些学生亟需督学干预或正向激励。',
    },
  ]
})

const sessions = ref<AgentConversationDTO[]>([])
const loadingSessions = ref(false)
const loadingHistory = ref(false)
const activeSessionId = ref<number | undefined>(undefined)
const activeSessionTitle = ref('')
const messages = ref<UiChatMessage[]>([])

const inputText = ref('')
const pendingAttachments = ref<AgentAttachmentDTO[]>([])
const streaming = ref(false)
const isDrawerDragOver = ref(false)

const chatScrollRef = ref<HTMLDivElement | null>(null)
const composerRef = ref<InstanceType<typeof RichChatComposer> | null>(null)

let abortController: AbortController | null = null

function scrollToBottom() {
  nextTick(() => {
    const el = chatScrollRef.value
    if (el) {
      el.scrollTop = el.scrollHeight
    }
  })
}

function providerLabel(provider?: string): string {
  if (provider === 'anthropic') return '🟣 Anthropic Messages'
  if (provider === 'openai') return '🟢 OpenAI Tool-Calling'
  if (provider === 'builtin') return '🧠 内置认知 Agent 规划器'
  return provider || 'AI Agent'
}

async function fetchSessionList() {
  loadingSessions.value = true
  try {
    sessions.value =
      (await agentApi.listSessions({
        scene: currentScene.value,
        target_user_id: props.targetUser?.id,
      })) || []
  } catch {
    sessions.value = []
  } finally {
    loadingSessions.value = false
  }
}

function startNewConversation() {
  stopStreaming()
  activeSessionId.value = undefined
  activeSessionTitle.value = ''
  messages.value = []
  inputText.value = ''
  pendingAttachments.value = []
}

async function selectConversation(conv: AgentConversationDTO) {
  if (streaming.value) stopStreaming()
  activeSessionId.value = conv.id
  activeSessionTitle.value = conv.title
  loadingHistory.value = true
  try {
    const res = await agentApi.getSession(conv.id)
    activeSessionTitle.value = res.session.title
    messages.value = (res.messages || []).map((m) => ({
      localId: `hist_${m.id}`,
      role: m.role,
      content: m.content || '',
      attachments: m.attachments || [],
      tool_calls: (m.tool_calls || []).map((tc) => ({
        ...tc,
        running: false,
        expanded: false,
      })),
      action_cards: m.action_cards || [],
      provider: m.provider,
      model: m.model,
      latency_ms: m.latency_ms,
      streaming: false,
    }))
    scrollToBottom()
  } finally {
    loadingHistory.value = false
  }
}

async function removeConversation(conv: AgentConversationDTO) {
  try {
    await agentApi.deleteSession(conv.id)
    sessions.value = sessions.value.filter((s) => s.id !== conv.id)
    if (activeSessionId.value === conv.id) {
      startNewConversation()
    }
    ElMessage.success('历史对话已清理')
  } catch {
    // handled by request interceptor
  }
}

function stopStreaming() {
  if (abortController) {
    abortController.abort()
    abortController = null
  }
  streaming.value = false
}

function buildDefaultAttachmentPrompt(): string {
  if (props.targetUser) {
    const name = props.targetUser.nickname || props.targetUser.username || '该学生'
    return `请结合我上传的错题截图或试卷文档，深入剖析学生「${name}」（ID: ${props.targetUser.id}）的错因与薄弱考点，必要时可调用工具收录错题或推荐同类北京真题。`
  }
  return '请识别并解析上传的试卷截图、错题照片或学情表格文档，提炼核心考点、典型易错陷阱与教研讲评建议。'
}

function handleSendClick() {
  void sendPrompt()
}

async function sendPrompt(
  customText?: string,
  customAttachments?: AgentAttachmentDTO[]
) {
  if (streaming.value) return

  const isFromComposer = customText === undefined && customAttachments === undefined
  const rawText = (customText ?? inputText.value).trim()
  const attsToSend = customAttachments
    ? [...customAttachments]
    : isFromComposer
    ? [...pendingAttachments.value]
    : []

  if (!rawText && attsToSend.length === 0) return

  const effectivePrompt = rawText || buildDefaultAttachmentPrompt()

  if (isFromComposer) {
    inputText.value = ''
    pendingAttachments.value = []
  }

  const userMsg: UiChatMessage = {
    localId: `u_${Date.now()}`,
    role: 'user',
    content: effectivePrompt,
    attachments: attsToSend,
    tool_calls: [],
    action_cards: [],
  }

  const assistantMsg = ref<UiChatMessage>({
    localId: `a_${Date.now() + 1}`,
    role: 'assistant',
    content: '',
    attachments: [],
    tool_calls: [],
    action_cards: [],
    streaming: true,
  })

  messages.value.push(userMsg, assistantMsg.value)
  scrollToBottom()

  streaming.value = true
  abortController = new AbortController()
  const startedAt = Date.now()

  try {
    await agentApi.stream(
      {
        session_id: activeSessionId.value,
        scene: currentScene.value,
        prompt: effectivePrompt,
        attachments: attsToSend.length > 0 ? attsToSend : undefined,
        target_user_id: props.targetUser?.id,
      },
      {
        onSession: (info) => {
          activeSessionId.value = info.session_id
          activeSessionTitle.value = info.title
          assistantMsg.value.provider = info.provider
          assistantMsg.value.model = info.model
        },
        onToolStart: (step) => {
          const existing = assistantMsg.value.tool_calls.find(
            (t) => t.call_id === step.call_id
          )
          if (!existing) {
            assistantMsg.value.tool_calls.push({
              call_id: step.call_id,
              step: step.step,
              tool_name: step.tool_name,
              display_name: step.display_name || step.tool_name,
              arguments: step.arguments || {},
              duration_ms: 0,
              is_error: false,
              summary: '正在执行领域工具查询与推理...',
              running: true,
              expanded: false,
            })
          }
          scrollToBottom()
        },
        onToolEnd: (step) => {
          const idx = assistantMsg.value.tool_calls.findIndex(
            (t) => t.call_id === step.call_id
          )
          if (idx >= 0) {
            const prevExpanded = assistantMsg.value.tool_calls[idx].expanded
            assistantMsg.value.tool_calls[idx] = {
              ...assistantMsg.value.tool_calls[idx],
              ...step,
              running: false,
              expanded: prevExpanded,
            }
          } else {
            assistantMsg.value.tool_calls.push({
              ...step,
              running: false,
              expanded: false,
            })
          }
          scrollToBottom()
        },
        onActionCard: (card) => {
          assistantMsg.value.action_cards.push(card)
          emit('actionTriggered', card)
          if (card.type === 'encouragement_sent') {
            emit('encouragementSent')
            ElMessage.success('💌 AI 伴学鼓励寄语已实时同步至学生学习工作台！')
          } else if (card.type === 'mistake_recorded') {
            emit('encouragementSent')
            ElMessage.success('📓 错题已自动结构化录入错题本并加入优先攻坚队列！')
          }
          scrollToBottom()
        },
        onDelta: (chunk) => {
          assistantMsg.value.content += chunk
          scrollToBottom()
        },
        onDone: (finalData) => {
          assistantMsg.value.streaming = false
          if (finalData?.session?.id) {
            activeSessionId.value = finalData.session.id
            activeSessionTitle.value = finalData.session.title
          }
          if (finalData?.message) {
            if (finalData.message.content && !assistantMsg.value.content) {
              assistantMsg.value.content = finalData.message.content
            }
            assistantMsg.value.provider =
              finalData.message.provider || assistantMsg.value.provider
            assistantMsg.value.model =
              finalData.message.model || assistantMsg.value.model
            assistantMsg.value.latency_ms =
              finalData.message.latency_ms || Date.now() - startedAt
            if (
              !assistantMsg.value.tool_calls.length &&
              finalData.message.tool_calls?.length
            ) {
              assistantMsg.value.tool_calls = finalData.message.tool_calls.map((tc) => ({
                ...tc,
                running: false,
                expanded: false,
              }))
            }
            if (
              !assistantMsg.value.action_cards.length &&
              finalData.message.action_cards?.length
            ) {
              assistantMsg.value.action_cards = finalData.message.action_cards
            }
          }
          fetchSessionList()
          scrollToBottom()
        },
        onError: (errMsg) => {
          assistantMsg.value.streaming = false
          assistantMsg.value.error = errMsg
        },
      },
      abortController.signal
    )
  } catch (err: unknown) {
    assistantMsg.value.streaming = false
    const isAbort = err instanceof DOMException && err.name === 'AbortError'
    if (isAbort) {
      if (!assistantMsg.value.content) {
        assistantMsg.value.content = '*(已手动停止本次 Agent 推理)*'
      }
    } else if (!assistantMsg.value.error) {
      assistantMsg.value.error =
        err instanceof Error ? err.message : 'Agent 流式连接异常中断'
    }
  } finally {
    assistantMsg.value.streaming = false
    streaming.value = false
    abortController = null
  }
}

async function copyReportMarkdown(markdownText: string) {
  const clean = (markdownText || '').trim()
  if (!clean) {
    ElMessage.warning('当前报告暂无可复制内容')
    return
  }
  try {
    await navigator.clipboard.writeText(clean)
    ElMessage.success('📋 诊断报告 Markdown 已复制到剪贴板')
  } catch {
    const ta = document.createElement('textarea')
    ta.value = clean
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    document.body.removeChild(ta)
    ElMessage.success('📋 诊断报告 Markdown 已复制到剪贴板')
  }
}

function regenerateAssistantMessage(assistantIdx: number) {
  if (streaming.value) return
  let targetUserIdx = -1
  for (let i = assistantIdx - 1; i >= 0; i--) {
    if (messages.value[i].role === 'user') {
      targetUserIdx = i
      break
    }
  }
  if (targetUserIdx === -1) {
    ElMessage.warning('未找到对应的提问指令，无法重新生成')
    return
  }
  const prevUserMsg = messages.value[targetUserIdx]
  const savedPrompt = prevUserMsg.content
  const savedAtts = [...(prevUserMsg.attachments || [])]

  // If regenerating the latest turn pair, replace it cleanly in place
  if (assistantIdx === messages.value.length - 1 && targetUserIdx === assistantIdx - 1) {
    messages.value.splice(targetUserIdx, 2)
  }
  void sendPrompt(savedPrompt, savedAtts)
}

// Full-drawer Drag & Drop + Global Paste Delegation to RichChatComposer
function handleWorkspaceDragOver(e: DragEvent) {
  const target = e.target as HTMLElement | null
  if (target?.closest?.('.sf-rich-composer')) {
    isDrawerDragOver.value = false
    return
  }
  if (e.dataTransfer?.types?.includes('Files')) {
    isDrawerDragOver.value = true
  }
}

function handleWorkspaceDragLeave(e: DragEvent) {
  const current = e.currentTarget as HTMLElement | null
  const related = e.relatedTarget as Node | null
  if (!current || !related || !current.contains(related)) {
    isDrawerDragOver.value = false
  }
}

function handleWorkspaceDrop(e: DragEvent) {
  isDrawerDragOver.value = false
  const target = e.target as HTMLElement | null
  if (target?.closest?.('.sf-rich-composer')) {
    return
  }
  const files = e.dataTransfer?.files ? Array.from(e.dataTransfer.files) : []
  if (files.length > 0) {
    void composerRef.value?.uploadExternalFiles(files)
  }
}

function handleWorkspacePaste(e: ClipboardEvent) {
  const target = e.target as HTMLElement | null
  if (
    target?.closest?.('.sf-rich-composer') ||
    target?.tagName === 'INPUT' ||
    target?.tagName === 'TEXTAREA'
  ) {
    return
  }
  const cd = e.clipboardData
  if (!cd) return
  const collected: File[] = []
  if (cd.items && cd.items.length > 0) {
    for (let i = 0; i < cd.items.length; i++) {
      if (cd.items[i].kind === 'file') {
        const f = cd.items[i].getAsFile()
        if (f) collected.push(f)
      }
    }
  }
  if (collected.length === 0 && cd.files && cd.files.length > 0) {
    for (let i = 0; i < cd.files.length; i++) {
      collected.push(cd.files[i])
    }
  }
  if (collected.length > 0) {
    e.preventDefault()
    void composerRef.value?.uploadExternalFiles(collected)
  }
}

function goPracticeMission(sessionId?: string) {
  if (!sessionId) return
  visible.value = false
  router.push({ path: '/practice', query: { session_id: sessionId } })
}

function goMistakeNotebook() {
  visible.value = false
  router.push('/mistakes')
}

function formatJson(obj: unknown): string {
  try {
    return JSON.stringify(obj || {}, null, 2)
  } catch {
    return String(obj)
  }
}

watch(
  () => [props.modelValue, props.targetUser?.id],
  ([open]) => {
    if (open) {
      startNewConversation()
      fetchSessionList()
    } else {
      stopStreaming()
    }
  }
)

onBeforeUnmount(() => {
  stopStreaming()
})
</script>

<template>
  <el-drawer
    v-model="visible"
    size="940px"
    append-to-body
    destroy-on-close
    class="admin-agent-drawer"
  >
    <template #header>
      <div class="agent-drawer-header">
        <div class="agent-brand">
          <div class="agent-orb">🤖</div>
          <div>
            <div class="agent-title-row">
              <span class="agent-title">
                {{
                  targetUser
                    ? `AI 学情周报与个体伴学 Agent · ${targetUser.nickname}`
                    : 'AI 全站教研督学与共性错因诊断 Agent'
                }}
              </span>
              <el-tag
                size="small"
                :type="targetUser ? 'primary' : 'warning'"
                effect="dark"
              >
                {{ targetUser ? '个体 360° 伴学模式' : '全站教研督学模式' }}
              </el-tag>
            </div>
            <div class="agent-sub">
              多模态视觉/文档解析 + 多步 Tool-Calling 推理引擎 · 支持 Ctrl+V 粘贴试卷截图或拖拽上传 Word / PDF / Excel
            </div>
          </div>
        </div>

        <el-button
          size="small"
          plain
          :icon="Plus"
          @click="startNewConversation"
        >
          新诊断会话
        </el-button>
      </div>
    </template>

    <div
      class="agent-workspace"
      @dragover.prevent="handleWorkspaceDragOver"
      @dragleave.prevent="handleWorkspaceDragLeave"
      @drop.prevent="handleWorkspaceDrop"
      @paste="handleWorkspacePaste"
    >
      <!-- Full-Drawer Drag & Drop Mask -->
      <div v-if="isDrawerDragOver" class="drawer-drop-overlay">
        <div class="drop-overlay-box">
          <div class="drop-emoji">📥</div>
          <div class="drop-title">松开鼠标，将试卷截图或文档送入 AI 教研督学 Agent</div>
          <div class="drop-sub">支持错题照片、Word 试卷 (.docx)、PDF、成绩表 (.xlsx/.csv) 与文本资料</div>
        </div>
      </div>

      <!-- Top Recent Sessions Strip -->
      <div v-if="sessions.length > 0" class="sessions-strip">
        <span class="strip-label">最近会话：</span>
        <div class="session-pills">
          <div
            v-for="conv in sessions.slice(0, 6)"
            :key="conv.id"
            class="session-pill"
            :class="{ active: activeSessionId === conv.id }"
            @click="selectConversation(conv)"
          >
            <span class="sp-title">{{ conv.title || `会话 #${conv.id}` }}</span>
            <el-icon
              class="sp-del"
              title="删除会话"
              @click.stop="removeConversation(conv)"
            >
              <Delete />
            </el-icon>
          </div>
        </div>
      </div>

      <!-- Main Scrollable Chat & Tool Trace Timeline -->
      <div ref="chatScrollRef" v-loading="loadingHistory" class="chat-timeline">
        <!-- Empty Welcome Hero with One-Click Presets -->
        <div v-if="messages.length === 0" class="welcome-box">
          <div class="welcome-badge">
            {{
              targetUser
                ? `👨‍🎓 当前锁定学生：${targetUser.nickname} (${targetUser.grade || '初二'})`
                : '🔬 当前范围：全站学生学情、21套京考真题与记忆巩固大盘'
            }}
          </div>
          <h3 class="welcome-heading">
            {{
              targetUser
                ? '一键生成个体学情诊断周报、粘贴试卷错题自动入库，或推送伴学寄语'
                : '自主调用教研统计与多模态文档解析工具，洞察全班共性失分重灾区'
            }}
          </h3>
          <p class="welcome-desc">
            💡 支持直接 <b>Ctrl+V 粘贴学生考卷截图</b> 或 <b>拖拽 .docx / .pdf / .xlsx 成绩单</b> 到抽屉任意位置，或点击下方快捷指令卡片：
          </p>

          <div class="welcome-presets">
            <button
              v-for="(preset, idx) in quickPresets"
              :key="idx"
              type="button"
              class="welcome-preset-card"
              @click="sendPrompt(preset.prompt)"
            >
              <span class="wp-title">{{ preset.label }}</span>
              <span class="wp-desc">{{ preset.prompt }}</span>
              <span class="wp-go">
                立即启动多步工具推理 <el-icon><Right /></el-icon>
              </span>
            </button>
          </div>
        </div>

        <!-- Multi-Turn Conversation Messages -->
        <div
          v-for="(msg, msgIdx) in messages"
          :key="msg.localId"
          class="msg-row"
          :class="msg.role"
        >
          <template v-if="msg.role === 'user'">
            <div class="user-bubble">
              <AttachmentGallery
                v-if="msg.attachments && msg.attachments.length > 0"
                :attachments="msg.attachments"
                compact
                invert-theme
              />
              <div v-if="msg.content" class="user-bubble-text">{{ msg.content }}</div>
            </div>
          </template>

          <template v-else>
            <div class="assistant-card">
              <!-- Assistant Meta Bar -->
              <div class="asst-meta-bar">
                <div class="asst-badges">
                  <span class="provider-pill">{{ providerLabel(msg.provider) }}</span>
                  <code v-if="msg.model" class="model-pill">{{ msg.model }}</code>
                  <span v-if="msg.tool_calls.length" class="tools-count-pill">
                    🛠️ 调用 {{ msg.tool_calls.length }} 步领域工具
                  </span>
                </div>
                <span v-if="msg.latency_ms" class="latency-txt">
                  耗时 {{ (msg.latency_ms / 1000).toFixed(2) }}s
                </span>
              </div>

              <!-- Live Multi-Step Tool-Calling Execution Trace -->
              <div v-if="msg.tool_calls.length > 0" class="tool-trace-box">
                <div class="trace-header">
                  <span>⚡ Tool-Calling 多步自主工具执行轨迹</span>
                </div>
                <div
                  v-for="tc in msg.tool_calls"
                  :key="tc.call_id"
                  class="trace-step"
                  :class="{ running: tc.running, error: tc.is_error }"
                >
                  <div
                    class="trace-step-main"
                    @click="tc.expanded = !tc.expanded"
                  >
                    <div class="trace-left">
                      <el-icon v-if="tc.running" class="spin-icon"><Loading /></el-icon>
                      <el-icon v-else-if="tc.is_error" class="err-icon">
                        <CircleCloseFilled />
                      </el-icon>
                      <el-icon v-else class="ok-icon"><CircleCheckFilled /></el-icon>

                      <span class="step-idx">Step {{ tc.step }}</span>
                      <strong class="step-title">{{ tc.display_name || tc.tool_name }}</strong>
                      <code class="step-fn">{{ tc.tool_name }}</code>
                    </div>

                    <div class="trace-right">
                      <span class="step-summary">{{ tc.summary }}</span>
                      <span v-if="!tc.running" class="step-ms">{{ tc.duration_ms }}ms</span>
                      <el-icon class="expand-icon">
                        <ArrowDown v-if="tc.expanded" />
                        <ArrowRight v-else />
                      </el-icon>
                    </div>
                  </div>

                  <div v-if="tc.expanded" class="trace-step-detail">
                    <div class="detail-col">
                      <div class="detail-lbl">输入参数 (Arguments)：</div>
                      <pre class="detail-pre">{{ formatJson(tc.arguments) }}</pre>
                    </div>
                    <div v-if="tc.result_preview" class="detail-col">
                      <div class="detail-lbl">返回快照 (Result Preview)：</div>
                      <pre class="detail-pre">{{ tc.result_preview }}</pre>
                    </div>
                  </div>
                </div>
              </div>

              <!-- Action Cards (Encouragement / Practice Mission / Mistake Enriched / Mistake Recorded) -->
              <div v-if="msg.action_cards.length > 0" class="action-cards-stack">
                <div
                  v-for="(card, cIdx) in msg.action_cards"
                  :key="cIdx"
                  class="action-card"
                  :class="card.type"
                >
                  <div class="ac-main">
                    <div class="ac-badge-row">
                      <span v-if="card.type === 'encouragement_sent'" class="ac-tag warm">
                        💌 伴学鼓励寄语已实时送达
                      </span>
                      <span v-else-if="card.type === 'practice_mission'" class="ac-tag mission">
                        🎯 AI 靶向北京真题训练包已生成
                      </span>
                      <span v-else-if="card.type === 'mistake_recorded'" class="ac-tag recorded">
                        📓 新错题已自动结构化录入错题本
                      </span>
                      <span v-else class="ac-tag note">
                        📝 AI 错因诊断批注已写入
                      </span>

                      <el-tag v-if="card.subject" size="small" effect="plain">
                        {{ card.subject }}
                      </el-tag>
                      <el-tag
                        v-if="card.mistake_id"
                        size="small"
                        type="danger"
                        effect="light"
                      >
                        错题 #{{ card.mistake_id }}
                      </el-tag>
                      <el-tag
                        v-if="card.question_count"
                        size="small"
                        type="success"
                        effect="light"
                      >
                        共 {{ card.question_count }} 道真题
                      </el-tag>
                    </div>
                    <div class="ac-title">{{ card.title }}</div>
                    <div
                      v-if="card.description || card.reason_banner"
                      class="ac-desc"
                    >
                      {{ card.description || card.reason_banner }}
                    </div>
                  </div>

                  <el-button
                    v-if="card.type === 'practice_mission' && card.session_id"
                    type="primary"
                    size="small"
                    @click="goPracticeMission(card.session_id)"
                  >
                    🎓 预览训练包
                  </el-button>
                  <el-button
                    v-else-if="card.type === 'mistake_recorded'"
                    type="danger"
                    plain
                    size="small"
                    @click="goMistakeNotebook"
                  >
                    📓 查看错题本
                  </el-button>
                </div>
              </div>

              <!-- Markdown + KaTeX Diagnostic Report Content -->
              <div v-if="msg.content" class="asst-markdown">
                <AgentMarkdown :content="msg.content" />
                <span v-if="msg.streaming" class="typing-cursor" />
              </div>
              <div v-else-if="msg.streaming" class="thinking-placeholder">
                <el-icon class="spin-icon"><Loading /></el-icon>
                <span>Agent 正在综合工具返回数据与附件内容撰写深度教研诊断报告...</span>
              </div>

              <el-alert
                v-if="msg.error"
                :title="msg.error"
                type="error"
                show-icon
                :closable="false"
                style="margin-top: 10px"
              />

              <!-- Completed Assistant Message Action Footer: Copy & Regenerate -->
              <div v-if="!msg.streaming" class="asst-footer-actions">
                <el-button
                  v-if="msg.content"
                  size="small"
                  text
                  :icon="CopyDocument"
                  @click="copyReportMarkdown(msg.content)"
                >
                  📋 复制报告
                </el-button>
                <el-button
                  size="small"
                  text
                  type="primary"
                  :disabled="streaming"
                  :icon="RefreshRight"
                  @click="regenerateAssistantMessage(msgIdx)"
                >
                  🔄 重新生成
                </el-button>
              </div>
            </div>
          </template>
        </div>
      </div>

      <!-- Bottom Quick Chips + Multimodal RichChatComposer -->
      <div class="composer-area">
        <div v-if="messages.length > 0" class="mini-presets">
          <button
            v-for="(preset, idx) in quickPresets"
            :key="idx"
            type="button"
            class="mini-chip"
            :disabled="streaming"
            @click="sendPrompt(preset.prompt)"
          >
            {{ preset.label }}
          </button>
        </div>

        <RichChatComposer
          ref="composerRef"
          v-model="inputText"
          v-model:attachments="pendingAttachments"
          compact
          :streaming="streaming"
          send-label="发送诊断"
          :placeholder="
            targetUser
              ? `支持 Ctrl+V 粘贴试卷截图/拖拽文档，或追问 ${targetUser.nickname} 的薄弱点与伴学建议 (Enter 发送)...`
              : '支持 Ctrl+V 粘贴考卷图片、拖拽上传 .docx/.pdf/.xlsx 成绩单，或输入教研诊断指令 (Enter 发送)...'
          "
          @send="handleSendClick"
          @stop="stopStreaming"
        />
      </div>
    </div>
  </el-drawer>
</template>

<style scoped>
.agent-drawer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
}

.agent-brand {
  display: flex;
  align-items: center;
  gap: 12px;
}

.agent-orb {
  width: 42px;
  height: 42px;
  border-radius: 13px;
  background: linear-gradient(135deg, #4f46e5 0%, #7c3aed 55%, #ec4899 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 22px;
  box-shadow: 0 6px 16px rgba(99, 102, 241, 0.32);
  flex-shrink: 0;
}

.agent-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.agent-title {
  font-size: 16.5px;
  font-weight: 800;
  color: #0f172a;
}

.agent-sub {
  font-size: 12px;
  color: #64748b;
  margin-top: 3px;
}

.agent-workspace {
  position: relative;
  display: flex;
  flex-direction: column;
  height: calc(100vh - 108px);
  gap: 10px;
}

.drawer-drop-overlay {
  position: absolute;
  inset: 0;
  z-index: 35;
  background: rgba(238, 242, 255, 0.92);
  border: 2.5px dashed #4f46e5;
  border-radius: 16px;
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
  backdrop-filter: blur(3px);
}

.drop-overlay-box {
  text-align: center;
  padding: 24px 32px;
}

.drop-emoji {
  font-size: 40px;
  margin-bottom: 8px;
}

.drop-title {
  font-size: 16px;
  font-weight: 800;
  color: #1e1b4b;
}

.drop-sub {
  font-size: 12.5px;
  color: #4338ca;
  margin-top: 5px;
}

.sessions-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 11px;
  flex-shrink: 0;
}

.strip-label {
  font-size: 11.5px;
  font-weight: 700;
  color: #64748b;
  white-space: nowrap;
}

.session-pills {
  display: flex;
  align-items: center;
  gap: 6px;
  overflow-x: auto;
  flex: 1;
}

.session-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 999px;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  font-size: 12px;
  color: #334155;
  cursor: pointer;
  white-space: nowrap;
  transition: all 0.15s ease;
}

.session-pill.active {
  background: #eef2ff;
  border-color: #6366f1;
  color: #4338ca;
  font-weight: 700;
}

.sp-title {
  max-width: 170px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sp-del {
  font-size: 12px;
  color: #94a3b8;
}

.sp-del:hover {
  color: #ef4444;
}

.chat-timeline {
  flex: 1;
  overflow-y: auto;
  padding: 8px 6px 14px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.welcome-box {
  background: linear-gradient(145deg, #f8fafc 0%, #eef2ff 100%);
  border: 1px solid #c7d2fe;
  border-radius: 16px;
  padding: 22px;
}

.welcome-badge {
  display: inline-block;
  font-size: 12px;
  font-weight: 700;
  color: #4338ca;
  background: #e0e7ff;
  padding: 4px 12px;
  border-radius: 999px;
  margin-bottom: 10px;
}

.welcome-heading {
  margin: 0;
  font-size: 17px;
  font-weight: 800;
  color: #0f172a;
}

.welcome-desc {
  margin: 6px 0 16px;
  font-size: 13px;
  color: #475569;
  line-height: 1.55;
}

.welcome-presets {
  display: grid;
  grid-template-columns: 1fr;
  gap: 11px;
}

.welcome-preset-card {
  text-align: left;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  border-radius: 13px;
  padding: 14px 16px;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 6px;
  transition: all 0.18s ease;
}

.welcome-preset-card:hover {
  border-color: #6366f1;
  box-shadow: 0 8px 20px -6px rgba(79, 70, 229, 0.22);
  transform: translateY(-1px);
}

.wp-title {
  font-size: 14.5px;
  font-weight: 800;
  color: #1e1b4b;
}

.wp-desc {
  font-size: 12.5px;
  color: #64748b;
  line-height: 1.5;
}

.wp-go {
  font-size: 12px;
  font-weight: 700;
  color: #4f46e5;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.msg-row {
  display: flex;
}

.msg-row.user {
  justify-content: flex-end;
}

.user-bubble {
  max-width: 82%;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  color: #ffffff;
  padding: 11px 15px;
  border-radius: 15px 15px 3px 15px;
  font-size: 13.5px;
  line-height: 1.6;
  box-shadow: 0 4px 12px rgba(79, 70, 229, 0.22);
}

.user-bubble-text {
  white-space: pre-wrap;
  word-break: break-word;
}

.assistant-card {
  width: 100%;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  border-radius: 15px;
  padding: 15px 18px 12px;
  box-shadow: 0 4px 16px rgba(15, 23, 42, 0.04);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.asst-meta-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-bottom: 8px;
  border-bottom: 1px dashed #e2e8f0;
}

.asst-badges {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}

.provider-pill {
  font-size: 11.5px;
  font-weight: 700;
  color: #4338ca;
  background: #eef2ff;
  padding: 2px 9px;
  border-radius: 999px;
}

.model-pill {
  font-size: 11px;
  background: #f1f5f9;
  color: #334155;
  padding: 2px 7px;
  border-radius: 6px;
}

.tools-count-pill {
  font-size: 11px;
  font-weight: 700;
  color: #0369a1;
  background: #e0f2fe;
  padding: 2px 8px;
  border-radius: 999px;
}

.latency-txt {
  font-size: 11.5px;
  color: #94a3b8;
}

.tool-trace-box {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 11px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.trace-header {
  font-size: 11.5px;
  font-weight: 800;
  color: #475569;
}

.trace-step {
  background: #ffffff;
  border: 1px solid #e2e8f0;
  border-radius: 9px;
  overflow: hidden;
}

.trace-step.running {
  border-color: #818cf8;
}

.trace-step.error {
  border-color: #fca5a5;
}

.trace-step-main {
  padding: 8px 11px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  cursor: pointer;
  font-size: 12px;
}

.trace-left {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-shrink: 0;
}

.ok-icon {
  color: #10b981;
  font-size: 15px;
}

.err-icon {
  color: #ef4444;
  font-size: 15px;
}

.spin-icon {
  color: #4f46e5;
  animation: sf-spin 1s linear infinite;
}

@keyframes sf-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.step-idx {
  font-size: 11px;
  font-weight: 700;
  color: #6366f1;
  background: #eef2ff;
  padding: 1px 6px;
  border-radius: 5px;
}

.step-title {
  color: #0f172a;
}

.step-fn {
  font-size: 11px;
  color: #64748b;
}

.trace-right {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.step-summary {
  color: #475569;
  font-size: 11.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 310px;
}

.step-ms {
  font-size: 11px;
  font-weight: 700;
  color: #059669;
  background: #ecfdf5;
  padding: 1px 6px;
  border-radius: 5px;
}

.expand-icon {
  color: #94a3b8;
}

.trace-step-detail {
  border-top: 1px dashed #e2e8f0;
  background: #0f172a;
  color: #e2e8f0;
  padding: 9px 12px;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.detail-lbl {
  font-size: 11px;
  color: #94a3b8;
  margin-bottom: 4px;
}

.detail-pre {
  margin: 0;
  font-size: 11px;
  font-family: Consolas, monospace;
  white-space: pre-wrap;
  word-break: break-all;
  max-height: 120px;
  overflow-y: auto;
}

.action-cards-stack {
  display: flex;
  flex-direction: column;
  gap: 9px;
}

.action-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 15px;
  border-radius: 12px;
  border: 1px solid #cbd5e1;
}

.action-card.encouragement_sent {
  background: linear-gradient(135deg, #fffbeb 0%, #fef3c7 100%);
  border-color: #fcd34d;
}

.action-card.practice_mission {
  background: linear-gradient(135deg, #ecfdf5 0%, #e0f2fe 100%);
  border-color: #6ee7b7;
}

.action-card.mistake_enriched {
  background: #f5f3ff;
  border-color: #c4b5fd;
}

.action-card.mistake_recorded {
  background: linear-gradient(135deg, #fff1f2 0%, #fef2f2 100%);
  border-color: #fda4af;
}

.ac-badge-row {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 4px;
  flex-wrap: wrap;
}

.ac-tag {
  font-size: 11.5px;
  font-weight: 800;
}

.ac-tag.warm {
  color: #b45309;
}

.ac-tag.mission {
  color: #047857;
}

.ac-tag.recorded {
  color: #be123c;
}

.ac-tag.note {
  color: #5b21b6;
}

.ac-title {
  font-size: 13.5px;
  font-weight: 800;
  color: #0f172a;
}

.ac-desc {
  font-size: 12px;
  color: #475569;
  margin-top: 2px;
}

.thinking-placeholder {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: #64748b;
  padding: 8px 0;
}

.typing-cursor {
  display: inline-block;
  width: 7px;
  height: 15px;
  background: #4f46e5;
  margin-left: 4px;
  vertical-align: middle;
  animation: sf-blink 0.9s infinite;
}

@keyframes sf-blink {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0;
  }
}

.asst-footer-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  padding-top: 6px;
  border-top: 1px dashed #f1f5f9;
}

.composer-area {
  border-top: 1px solid #e2e8f0;
  padding-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 7px;
  flex-shrink: 0;
}

.mini-presets {
  display: flex;
  gap: 7px;
  overflow-x: auto;
  padding-bottom: 2px;
}

.mini-chip {
  border: 1px solid #c7d2fe;
  background: #eef2ff;
  color: #4338ca;
  border-radius: 999px;
  padding: 4px 11px;
  font-size: 11.5px;
  font-weight: 700;
  cursor: pointer;
  white-space: nowrap;
}

.mini-chip:hover:not(:disabled) {
  background: #e0e7ff;
}

.mini-chip:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

@media (max-width: 760px) {
  .trace-step-detail {
    grid-template-columns: 1fr;
  }
}
</style>
