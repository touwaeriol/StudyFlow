<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Plus,
  Delete,
  ArrowDown,
  ArrowRight,
  Cpu,
  MagicStick,
  Aim,
  Compass,
  ChatDotRound,
  CopyDocument,
  RefreshRight,
} from '@element-plus/icons-vue'
import { agentApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type {
  AgentActionCardDTO,
  AgentAttachmentDTO,
  AgentConversationDTO,
  AgentMessageDTO,
  AgentRunRequestDTO,
  AgentToolsOverviewDTO,
} from '@/types/api'
import AgentMarkdown from '@/components/common/AgentMarkdown.vue'
import RichChatComposer from '@/components/common/RichChatComposer.vue'
import AttachmentGallery from '@/components/common/AttachmentGallery.vue'
import AgentTracePanel, { type TraceStepView } from '@/components/student/AgentTracePanel.vue'
import AgentActionCards from '@/components/student/AgentActionCards.vue'
import {
  formatDateShort,
  getAgentSceneMeta,
  getProviderLabel,
} from '@/components/student/uiHelpers'

type AgentScene = NonNullable<AgentRunRequestDTO['scene']>

interface StudioBubble {
  id: string | number
  role: 'user' | 'assistant'
  content: string
  attachments?: AgentAttachmentDTO[]
  tool_calls: TraceStepView[]
  action_cards: AgentActionCardDTO[]
  provider?: string
  model?: string
  latency_ms?: number
  streaming?: boolean
}

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

// Sidebar state
const sessionsLoading = ref(false)
const sessions = ref<AgentConversationDTO[]>([])
const toolsOverview = ref<AgentToolsOverviewDTO | null>(null)
const toolboxExpanded = ref(true)

// Active conversation state
const loadingMessages = ref(false)
const currentSessionId = ref<number | undefined>(undefined)
const currentTitle = ref('AI 伴学诊断 Agent 工作台')
const currentScene = ref<AgentScene>('coach_chat')
const currentMistakeId = ref<number | undefined>(undefined)
const messages = ref<StudioBubble[]>([])

// Streaming & Composer
const streaming = ref(false)
const inputPrompt = ref('')
const pendingAttachments = ref<AgentAttachmentDTO[]>([])
const composerRef = ref<InstanceType<typeof RichChatComposer> | null>(null)
const isStageDragOver = ref(false)
const chatViewportRef = ref<HTMLDivElement | null>(null)
let abortCtrl: AbortController | null = null

const smartMissions: {
  key: string
  scene: AgentScene
  title: string
  subtitle: string
  tag: string
  accent: string
  bg: string
  icon: typeof Compass
  prompt: string
}[] = [
  {
    key: 'profile_audit',
    scene: 'profile_audit',
    title: '🔬 全科学情深度体检与提分路线图',
    subtitle: '自主调用三维学情画像、高频错因聚类与记忆留存工具，生成本周破壁路线图',
    tag: '全景体检',
    accent: '#4F46E5',
    bg: 'linear-gradient(135deg, #EEF2FF 0%, #F5F3FF 100%)',
    icon: Compass,
    prompt:
      '请调用学情画像、高频错因聚类和记忆曲线工具，为我做一次全科学情深度体检，并给出本周提分优先级路线图。',
  },
  {
    key: 'custom_mission',
    scene: 'custom_mission',
    title: '🎯 头号高频错因 · AI 自动组卷突击',
    subtitle: '锁定当前排名第 1 的薄弱错因簇，从 21 套北京名校真题库检索变式题一键组包',
    tag: '真题组包',
    accent: '#059669',
    bg: 'linear-gradient(135deg, #ECFDF5 0%, #F0FDF4 100%)',
    icon: Aim,
    prompt:
      '请查询我当前排名第一的高频错因簇，从北京初二真题库检索最匹配的3~5道变式真题，直接帮我组装一套靶向训练包！',
  },
  {
    key: 'memory_plan',
    scene: 'memory_plan',
    title: '🧠 艾宾浩斯 L0-L5 记忆防遗忘排期',
    subtitle: '诊断 L0–L5 记忆金字塔与今日到期巩固项，定制每天 15 分钟内抗遗忘计划',
    tag: '记忆科学',
    accent: '#0284C7',
    bg: 'linear-gradient(135deg, #E0F2FE 0%, #F0F9FF 100%)',
    icon: Cpu,
    prompt:
      '请诊断我的 L0-L5 记忆留存分布与今日到期巩固项，结合我的高频错因给出每天15分钟内的科学巩固频次计划。',
  },
  {
    key: 'coach_chat',
    scene: 'coach_chat',
    title: '💡 物理/数学/语文难点苏格拉底答疑',
    subtitle: '结合你的真实错题本记录，用正反例对比法帮你彻底打通物理透镜与数学分式易混点',
    tag: '启发答疑',
    accent: '#D97706',
    bg: 'linear-gradient(135deg, #FEF3C7 0%, #FFFBEB 100%)',
    icon: ChatDotRound,
    prompt:
      '请检索我在物理凸透镜和数学分式上的错题记录，用通俗易懂的对比法帮我彻底理清这两个核心易混点。',
  },
]

const studentTools = computed(() => {
  const all = toolsOverview.value?.tools || []
  return all.filter((t) => t.scope === 'student')
})

const engineTagInfo = computed(() => {
  const p = toolsOverview.value?.provider || 'builtin'
  if (p === 'anthropic') {
    return {
      label: '🟣 Anthropic Claude 原生引擎',
      color: '#6D28D9',
      bg: '#F5F3FF',
      border: '#DDD6FE',
    }
  }
  if (p === 'openai') {
    return {
      label: '🟢 OpenAI Tool-Calling 引擎',
      color: '#047857',
      bg: '#ECFDF5',
      border: '#A7F3D0',
    }
  }
  return {
    label: '⚡ 内置认知规划引擎 (开箱即用)',
    color: '#4338CA',
    bg: '#EEF2FF',
    border: '#C7D2FE',
  }
})

async function scrollToBottom() {
  await nextTick()
  if (chatViewportRef.value) {
    chatViewportRef.value.scrollTop = chatViewportRef.value.scrollHeight
  }
}

function mapDtoToBubble(m: AgentMessageDTO): StudioBubble {
  return {
    id: m.id,
    role: m.role,
    content: m.content || '',
    attachments: m.attachments || [],
    tool_calls: (m.tool_calls || []).map((t) => ({ ...t, running: false })),
    action_cards: m.action_cards || [],
    provider: m.provider,
    model: m.model,
    latency_ms: m.latency_ms,
    streaming: false,
  }
}

async function loadToolsAndSessions() {
  sessionsLoading.value = true
  try {
    const [toolsRes, sessionsRes] = await Promise.all([
      agentApi.getTools(),
      agentApi.listSessions(),
    ])
    toolsOverview.value = toolsRes
    sessions.value = sessionsRes || []
  } finally {
    sessionsLoading.value = false
  }
}

async function refreshSessionsOnly() {
  try {
    sessions.value = (await agentApi.listSessions()) || []
  } catch {
    // ignore background refresh error
  }
}

async function selectConversation(sess: AgentConversationDTO) {
  if (streaming.value) {
    stopStreaming()
  }
  loadingMessages.value = true
  currentSessionId.value = sess.id
  currentTitle.value = sess.title || 'AI 诊断会话'
  currentScene.value = (sess.scene as AgentScene) || 'coach_chat'
  currentMistakeId.value = sess.mistake_id || undefined
  try {
    const res = await agentApi.getSession(sess.id)
    messages.value = (res.messages || []).map(mapDtoToBubble)
    await scrollToBottom()
  } finally {
    loadingMessages.value = false
  }
}

async function handleDeleteSession(id: number) {
  await agentApi.deleteSession(id)
  sessions.value = sessions.value.filter((s) => s.id !== id)
  if (currentSessionId.value === id) {
    startNewConversation()
  }
  ElMessage.success('已删除该条会话记录')
}

function startNewConversation() {
  stopStreaming()
  currentSessionId.value = undefined
  currentTitle.value = 'AI 伴学诊断 Agent 工作台'
  currentScene.value = 'coach_chat'
  currentMistakeId.value = undefined
  messages.value = []
  pendingAttachments.value = []
}

function stopStreaming() {
  if (abortCtrl) {
    abortCtrl.abort()
    abortCtrl = null
  }
  streaming.value = false
}

async function runAgentStream(options: {
  prompt: string
  attachments?: AgentAttachmentDTO[]
  scene?: AgentScene
  mistakeId?: number
  freshSession?: boolean
}) {
  const atts = options.attachments ? [...options.attachments] : []
  let promptText = options.prompt.trim()
  if ((!promptText && atts.length === 0) || streaming.value) return

  if (!promptText && atts.length > 0) {
    promptText =
      '请帮我识别并深度分析上传的图片/文件内容；如果是题目或错题，请给出详细解析、错因诊断及巩固建议。'
  }

  if (options.freshSession) {
    currentSessionId.value = undefined
    messages.value = []
  }
  if (options.scene) {
    currentScene.value = options.scene
  }
  if (options.mistakeId !== undefined) {
    currentMistakeId.value = options.mistakeId || undefined
  }

  messages.value.push({
    id: `user-${Date.now()}`,
    role: 'user',
    content: promptText,
    attachments: atts,
    tool_calls: [],
    action_cards: [],
  })

  const assistantMsg: StudioBubble = {
    id: `agent-${Date.now()}`,
    role: 'assistant',
    content: '',
    tool_calls: [],
    action_cards: [],
    streaming: true,
  }
  messages.value.push(assistantMsg)
  const liveAssistant = messages.value[messages.value.length - 1]

  streaming.value = true
  abortCtrl = new AbortController()
  const startedAt = Date.now()
  await scrollToBottom()

  try {
    await agentApi.stream(
      {
        session_id: currentSessionId.value,
        scene: currentScene.value,
        prompt: promptText,
        attachments: atts.length > 0 ? atts : undefined,
        mistake_id: currentMistakeId.value,
      },
      {
        onSession: (info) => {
          currentSessionId.value = info.session_id
          if (info.title) currentTitle.value = info.title
          liveAssistant.provider = info.provider
          liveAssistant.model = info.model
        },
        onToolStart: (step) => {
          liveAssistant.tool_calls.push({
            call_id: step.call_id,
            step: step.step,
            tool_name: step.tool_name,
            display_name: step.display_name,
            arguments: step.arguments || {},
            duration_ms: 0,
            is_error: false,
            summary: '',
            running: true,
          })
          scrollToBottom()
        },
        onToolEnd: (step) => {
          const idx = liveAssistant.tool_calls.findIndex(
            (t) => t.call_id === step.call_id || t.step === step.step
          )
          if (idx >= 0) {
            liveAssistant.tool_calls[idx] = { ...step, running: false }
          } else {
            liveAssistant.tool_calls.push({ ...step, running: false })
          }
          scrollToBottom()
        },
        onActionCard: (card) => {
          liveAssistant.action_cards.push(card)
          authStore.refreshProfile()
          scrollToBottom()
        },
        onDelta: (chunk) => {
          liveAssistant.content += chunk
          scrollToBottom()
        },
        onDone: (finalData) => {
          currentSessionId.value = finalData.session.id
          currentTitle.value = finalData.session.title || currentTitle.value
          liveAssistant.streaming = false
          liveAssistant.latency_ms =
            finalData.message?.latency_ms || Date.now() - startedAt
          if (finalData.message) {
            if (!liveAssistant.content && finalData.message.content) {
              liveAssistant.content = finalData.message.content
            }
            if (finalData.message.tool_calls?.length) {
              liveAssistant.tool_calls = finalData.message.tool_calls.map((t) => ({
                ...t,
                running: false,
              }))
            }
            if (finalData.message.action_cards?.length && !liveAssistant.action_cards.length) {
              liveAssistant.action_cards = finalData.message.action_cards
            }
            liveAssistant.provider = finalData.message.provider
            liveAssistant.model = finalData.message.model
          }
          refreshSessionsOnly()
          scrollToBottom()
        },
        onError: (errMsg) => {
          ElMessage.error(errMsg)
          if (!liveAssistant.content) {
            liveAssistant.content = `> ⚠️ Agent 执行遇到异常：${errMsg}`
          }
        },
      },
      abortCtrl.signal
    )
  } catch (err: unknown) {
    const isAbort = err instanceof DOMException && err.name === 'AbortError'
    if (isAbort && !liveAssistant.content) {
      liveAssistant.content = '_已停止本次 AI 生成。_'
    }
  } finally {
    liveAssistant.streaming = false
    liveAssistant.tool_calls.forEach((t) => {
      t.running = false
    })
    streaming.value = false
    abortCtrl = null
  }
}

function handleMissionClick(m: (typeof smartMissions)[number]) {
  runAgentStream({
    prompt: m.prompt,
    scene: m.scene,
    freshSession: true,
  })
}

function handleSendInput() {
  const text = inputPrompt.value.trim()
  const atts = [...pendingAttachments.value]
  if ((!text && atts.length === 0) || streaming.value) return
  inputPrompt.value = ''
  pendingAttachments.value = []
  runAgentStream({ prompt: text, attachments: atts })
}

function handlePhotoMistakeChip() {
  if (streaming.value) return
  const photoPrompt =
    '请识别我上传的错题图片/文档，详细拆解为什么错、给出核心公式避坑口诀，并调用工具将错题录入我的错题本，再推3道北京同类真题！'
  if (pendingAttachments.value.length > 0) {
    const atts = [...pendingAttachments.value]
    inputPrompt.value = ''
    pendingAttachments.value = []
    runAgentStream({
      scene: 'mistake_diagnosis',
      prompt: photoPrompt,
      attachments: atts,
    })
  } else {
    inputPrompt.value = photoPrompt
    ElMessage.info('现在直接按 Ctrl+V 粘贴截图或点击上传图片/试卷即可发送！')
  }
}

async function copyMessageContent(text: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('回复内容已复制')
  } catch {
    ElMessage.warning('复制失败，请手动选中文字复制')
  }
}

function regenerateAssistantReply(assistantIndex: number) {
  if (streaming.value) return
  for (let i = assistantIndex - 1; i >= 0; i--) {
    const prev = messages.value[i]
    if (prev && prev.role === 'user') {
      runAgentStream({
        prompt: prev.content,
        attachments: prev.attachments,
      })
      return
    }
  }
}

function handleStageDragOver(e: DragEvent) {
  if (e.dataTransfer?.types?.includes('Files')) {
    isStageDragOver.value = true
  }
}

function handleStageDragLeave(e: DragEvent) {
  const currentTarget = e.currentTarget as HTMLElement | null
  const related = e.relatedTarget as Node | null
  if (currentTarget && related && currentTarget.contains(related)) {
    return
  }
  isStageDragOver.value = false
}

function handleStageDrop(e: DragEvent) {
  isStageDragOver.value = false
  const targetEl = e.target as HTMLElement | null
  if (targetEl?.closest?.('.sf-rich-composer')) {
    // RichChatComposer handles drops onto itself directly
    return
  }
  const files = e.dataTransfer?.files ? Array.from(e.dataTransfer.files) : []
  if (files.length > 0) {
    void composerRef.value?.uploadExternalFiles(files)
  }
}

function checkRouteAutoLaunch() {
  const q = route.query
  const qMistakeId = q.mistake_id ? Number(q.mistake_id) : 0
  const qScene = (q.scene as AgentScene) || ''
  const qPrompt = typeof q.prompt === 'string' ? q.prompt.trim() : ''

  if (!qMistakeId && !qScene && !qPrompt) return

  // Clear route query so browser refresh does not duplicate stream
  router.replace({ path: '/ai-coach', query: {} })

  if (qMistakeId > 0) {
    runAgentStream({
      scene: 'mistake_diagnosis',
      mistakeId: qMistakeId,
      freshSession: true,
      prompt:
        qPrompt ||
        `请调用单题深度透视工具剖析错题 #${qMistakeId} 的思维断层，提炼30秒避坑口诀，并为我检索组装3道同类北京初二变式真题包！`,
    })
    return
  }

  const matchedMission = smartMissions.find((m) => m.scene === qScene)
  runAgentStream({
    scene: qScene || 'coach_chat',
    freshSession: true,
    prompt: qPrompt || matchedMission?.prompt || smartMissions[0].prompt,
  })
}

watch(
  () => route.fullPath,
  () => {
    if (route.path === '/ai-coach' && Object.keys(route.query).length > 0) {
      checkRouteAutoLaunch()
    }
  }
)

onMounted(async () => {
  await loadToolsAndSessions()
  checkRouteAutoLaunch()
})

onBeforeUnmount(() => {
  stopStreaming()
})
</script>

<template>
  <div class="ai-studio-layout">
    <!-- ==================== LEFT SIDEBAR ==================== -->
    <aside class="studio-sidebar sf-card">
      <el-button
        type="primary"
        size="large"
        class="new-session-btn"
        :icon="Plus"
        @click="startNewConversation"
      >
        新建 AI 诊断会话
      </el-button>

      <!-- Recent Sessions List -->
      <div class="sessions-block">
        <div class="block-label">最近诊断会话 ({{ sessions.length }})</div>

        <div v-loading="sessionsLoading" class="sessions-scroll">
          <div v-if="!sessionsLoading && sessions.length === 0" class="sidebar-empty">
            暂无历史会话，点击右侧一键任务开启首次 AI 深度诊断吧！
          </div>

          <div
            v-for="sess in sessions"
            :key="sess.id"
            class="sess-item"
            :class="{ 'sess-item--active': currentSessionId === sess.id }"
            @click="selectConversation(sess)"
          >
            <div class="sess-item__top">
              <span
                class="sess-scene-pill"
                :style="{
                  color: getAgentSceneMeta(sess.scene).color,
                  backgroundColor: getAgentSceneMeta(sess.scene).bg,
                }"
              >
                {{ getAgentSceneMeta(sess.scene).label }}
              </span>
              <span class="sess-time">{{ formatDateShort(sess.updated_at || sess.created_at) }}</span>
            </div>

            <div class="sess-item__title">{{ sess.title || 'AI 伴学诊断对话' }}</div>

            <div class="sess-item__foot">
              <span class="sess-meta">
                {{ getProviderLabel(sess.provider_used) }} · {{ sess.message_count }} 条消息
              </span>

              <el-popconfirm
                title="删除这条 AI 会话记录？"
                width="190"
                @confirm="handleDeleteSession(sess.id)"
              >
                <template #reference>
                  <button type="button" class="sess-del-btn" @click.stop>
                    <el-icon><Delete /></el-icon>
                  </button>
                </template>
              </el-popconfirm>
            </div>
          </div>
        </div>
      </div>

      <!-- Collapsible Agent Domain Toolbox Card -->
      <div class="toolbox-card">
        <div class="toolbox-header" @click="toolboxExpanded = !toolboxExpanded">
          <div class="toolbox-header__title">
            <span>🛠️ Agent 领域工具箱</span>
            <span class="tool-cnt">{{ studentTools.length }}</span>
          </div>
          <el-icon>
            <ArrowDown v-if="toolboxExpanded" />
            <ArrowRight v-else />
          </el-icon>
        </div>

        <div class="engine-status-box">
          <div
            class="engine-pill"
            :style="{
              color: engineTagInfo.color,
              backgroundColor: engineTagInfo.bg,
              borderColor: engineTagInfo.border,
            }"
          >
            {{ engineTagInfo.label }}
          </div>
          <div v-if="toolsOverview" class="engine-model-line">
            模型：<code>{{ toolsOverview.model }}</code> · 上限 {{ toolsOverview.max_tool_steps }} 步
          </div>
        </div>

        <div v-show="toolboxExpanded" class="tools-list">
          <el-tooltip
            v-for="tool in studentTools"
            :key="tool.name"
            :content="tool.description"
            placement="right"
            :show-after="200"
          >
            <div class="tool-chip-row">
              <span
                class="tool-kind-dot"
                :class="tool.is_action ? 'tool-kind-dot--action' : 'tool-kind-dot--query'"
              >
                {{ tool.is_action ? '⚡执行' : '🔍检索' }}
              </span>
              <span class="tool-disp-name">{{ tool.display_name }}</span>
            </div>
          </el-tooltip>
        </div>
      </div>
    </aside>

    <!-- ==================== MAIN CHAT & ANALYSIS STAGE ==================== -->
    <section
      class="studio-stage sf-card"
      @dragover.prevent="handleStageDragOver"
      @dragleave="handleStageDragLeave"
      @drop.prevent="handleStageDrop"
    >
      <!-- Full-Stage Translucent Drag & Drop Banner -->
      <div v-if="isStageDragOver" class="stage-drop-banner">
        <div class="stage-drop-banner__inner">
          <div class="stage-drop-banner__icon">📥</div>
          <div class="stage-drop-banner__title">松开鼠标，将错题截图或试卷文档投喂给 AI 伴学 Agent</div>
          <div class="stage-drop-banner__sub">
            支持 PNG / JPG / WebP 错题照片、Word 试卷 (.docx)、PDF、Excel (.xlsx) 与文本文件
          </div>
        </div>
      </div>

      <!-- Top Stage Header -->
      <header class="stage-header">
        <div class="stage-header__left">
          <div class="agent-avatar-badge">🤖</div>
          <div>
            <div class="stage-title-row">
              <h2 class="stage-title">{{ currentTitle }}</h2>
              <span
                class="scene-chip"
                :style="{
                  color: getAgentSceneMeta(currentScene).color,
                  backgroundColor: getAgentSceneMeta(currentScene).bg,
                }"
              >
                {{ getAgentSceneMeta(currentScene).label }}
              </span>
            </div>
            <div class="stage-sub">
              支持实时工具链推理（ReAct）· KaTeX 数理公式排版 · 一键生成北京名校真题定制训练包
            </div>
          </div>
        </div>

        <div v-if="messages.length > 0" class="stage-header__right">
          <el-button size="small" plain @click="startNewConversation">
            返回任务舱 / 新对话
          </el-button>
        </div>
      </header>

      <!-- Scrollable Messages / Welcome Stage -->
      <div ref="chatViewportRef" v-loading="loadingMessages" class="stage-viewport">
        <!-- Welcome Hero with 4 One-Click Smart Agent Missions -->
        <div v-if="!loadingMessages && messages.length === 0" class="welcome-hero">
          <div class="welcome-hero__intro">
            <span class="welcome-pill">
              <el-icon style="vertical-align: -2px; margin-right: 4px"><MagicStick /></el-icon>
              StudyFlow 自研多步工具调用伴学 Agent
            </span>
            <h3>你好，{{ authStore.user?.nickname || '小航' }}！今天想让 AI 教练帮你攻克哪块阵地？</h3>
            <p>
              不同于普通聊天机器人，我能直接读取你的<strong>实时错题本、优先练习清单、L0–L5 记忆曲线与 21 套北京初二名校真题库</strong>，并为你现场组装可一键开练的靶向真题包！
            </p>
          </div>

          <div class="missions-grid">
            <button
              v-for="m in smartMissions"
              :key="m.key"
              type="button"
              class="mission-launch-card"
              :style="{ background: m.bg }"
              @click="handleMissionClick(m)"
            >
              <div class="mlc-top">
                <span class="mlc-tag" :style="{ color: m.accent }">{{ m.tag }}</span>
                <span class="mlc-go" :style="{ color: m.accent }">一键启动 →</span>
              </div>
              <div class="mlc-title">{{ m.title }}</div>
              <p class="mlc-desc">{{ m.subtitle }}</p>
            </button>
          </div>
        </div>

        <!-- Active Multi-Turn Streamed Messages -->
        <div v-else class="messages-stream">
          <div
            v-for="(msg, msgIdx) in messages"
            :key="msg.id"
            class="msg-row"
            :class="`msg-row--${msg.role}`"
          >
            <!-- User Message -->
            <template v-if="msg.role === 'user'">
              <div class="msg-user-wrap">
                <button
                  v-if="msg.content"
                  type="button"
                  class="user-copy-btn"
                  title="复制提问内容"
                  @click="copyMessageContent(msg.content)"
                >
                  <el-icon><CopyDocument /></el-icon>
                  <span>复制</span>
                </button>
                <div class="msg-user-card">
                  <AttachmentGallery
                    v-if="msg.attachments?.length"
                    :attachments="msg.attachments"
                    invert-theme
                    style="margin-bottom: 8px"
                  />
                  <div v-if="msg.content" class="msg-user-card__text">{{ msg.content }}</div>
                </div>
              </div>
            </template>

            <!-- Assistant Agent Message -->
            <template v-else>
              <div class="msg-agent-avatar">🤖</div>
              <div class="msg-agent-card">
                <!-- 1. Multi-step Tool Trace Trajectory -->
                <AgentTracePanel
                  :steps="msg.tool_calls"
                  :provider="msg.provider"
                  :model="msg.model"
                />

                <AttachmentGallery
                  v-if="msg.attachments?.length"
                  :attachments="msg.attachments"
                  style="margin-bottom: 10px"
                />

                <!-- 2. Markdown + KaTeX Streamed Content -->
                <div v-if="msg.content" class="msg-agent-md">
                  <AgentMarkdown :content="msg.content" />
                </div>
                <div v-else-if="msg.streaming" class="msg-thinking">
                  <span class="thinking-dot" />
                  <span>AI Agent 正在调用学情工具并推导专属提分方案...</span>
                </div>

                <!-- 3. Interactive Action Cards (Practice Mission / Mistake Enriched / Recorded) -->
                <AgentActionCards :cards="msg.action_cards" />

                <!-- Footer Metadata & Copy/Regenerate Toolbar -->
                <div v-if="!msg.streaming" class="msg-meta-foot">
                  <div class="msg-meta-foot__info">
                    <span v-if="msg.provider">驱动：{{ getProviderLabel(msg.provider) }}</span>
                    <span v-if="msg.model">模型：{{ msg.model }}</span>
                    <span v-if="msg.latency_ms">响应耗时：{{ msg.latency_ms }} ms</span>
                  </div>

                  <div class="msg-meta-foot__actions">
                    <button
                      v-if="msg.content"
                      type="button"
                      class="reply-tool-btn"
                      @click="copyMessageContent(msg.content)"
                    >
                      <el-icon><CopyDocument /></el-icon>
                      <span>复制内容</span>
                    </button>
                    <button
                      type="button"
                      class="reply-tool-btn"
                      :disabled="streaming"
                      @click="regenerateAssistantReply(msgIdx)"
                    >
                      <el-icon><RefreshRight /></el-icon>
                      <span>重新生成</span>
                    </button>
                  </div>
                </div>
              </div>
            </template>
          </div>
        </div>
      </div>

      <!-- Bottom Multi-Turn Rich Composer -->
      <footer class="stage-composer">
        <div class="quick-prompts-bar">
          <span class="qp-lbl">快捷指令：</span>
          <button
            type="button"
            class="qp-pill qp-pill--vision"
            :disabled="streaming"
            @click="handlePhotoMistakeChip"
          >
            📸 粘贴错题截图 → AI 识别拆解并收入错题本
          </button>
          <button
            type="button"
            class="qp-pill"
            :disabled="streaming"
            @click="
              runAgentStream({
                scene: 'custom_mission',
                prompt: '帮我针对物理凸透镜成像规律组一套3道北京名校真题突击包！',
              })
            "
          >
            ⚡ 组3道物理凸透镜真题包
          </button>
          <button
            type="button"
            class="qp-pill"
            :disabled="streaming"
            @click="
              runAgentStream({
                scene: 'custom_mission',
                prompt: '帮我针对数学分式化简与增根易错点组一套3道北京真题包！',
              })
            "
          >
            📐 组3道数学分式易错真题包
          </button>
          <button
            type="button"
            class="qp-pill"
            :disabled="streaming"
            @click="
              runAgentStream({
                scene: 'memory_plan',
                prompt: '查看我今天有哪些到期需要记忆保鲜的知识点？',
              })
            "
          >
            🧠 查今日到期记忆保鲜项
          </button>
        </div>

        <RichChatComposer
          ref="composerRef"
          v-model="inputPrompt"
          v-model:attachments="pendingAttachments"
          :streaming="streaming"
          send-label="发送指令"
          placeholder="直接 Ctrl+V 粘贴错题截图/Word试卷/PDF/表格，或向 AI 伴学 Agent 提问 (Enter 发送，Shift+Enter 换行)..."
          @send="handleSendInput"
          @stop="stopStreaming"
        />
      </footer>
    </section>
  </div>
</template>

<style scoped>
.ai-studio-layout {
  display: grid;
  grid-template-columns: 300px 1fr;
  gap: 18px;
  min-height: calc(100vh - 132px);
  align-items: stretch;
}

/* Sidebar */
.studio-sidebar {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  max-height: calc(100vh - 116px);
  position: sticky;
  top: 88px;
}

.new-session-btn {
  width: 100%;
  border-radius: 12px;
  font-weight: 800;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border: none;
  box-shadow: 0 8px 18px -6px rgba(79, 70, 229, 0.45);
}

.sessions-block {
  flex: 1;
  min-height: 160px;
  display: flex;
  flex-direction: column;
}

.block-label {
  font-size: 12px;
  font-weight: 800;
  color: #64748b;
  margin-bottom: 8px;
  padding: 0 4px;
}

.sessions-scroll {
  flex: 1;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding-right: 3px;
}

.sidebar-empty {
  padding: 20px 12px;
  text-align: center;
  font-size: 12px;
  line-height: 1.6;
  color: #94a3b8;
  background: #f8fafc;
  border-radius: 11px;
}

.sess-item {
  padding: 10px 12px;
  border-radius: 12px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  cursor: pointer;
  transition: all 0.16s ease;
}

.sess-item:hover {
  background: #ffffff;
  border-color: #a5b4fc;
}

.sess-item--active {
  background: #eef2ff;
  border-color: #6366f1;
}

.sess-item__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-bottom: 5px;
}

.sess-scene-pill {
  font-size: 10.5px;
  font-weight: 800;
  padding: 1px 7px;
  border-radius: 999px;
}

.sess-time {
  font-size: 10.5px;
  color: #94a3b8;
}

.sess-item__title {
  font-size: 13px;
  font-weight: 700;
  color: #0f172a;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  margin-bottom: 5px;
}

.sess-item__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.sess-meta {
  font-size: 11px;
  color: #64748b;
}

.sess-del-btn {
  border: none;
  background: transparent;
  color: #94a3b8;
  cursor: pointer;
  padding: 2px 4px;
  border-radius: 5px;
}

.sess-del-btn:hover {
  color: #ef4444;
  background: #fef2f2;
}

/* Toolbox Card */
.toolbox-card {
  padding: 12px;
  border-radius: 13px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  flex-shrink: 0;
}

.toolbox-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  cursor: pointer;
  margin-bottom: 8px;
}

.toolbox-header__title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 800;
  color: #0f172a;
}

.tool-cnt {
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 11px;
  background: #4f46e5;
  color: #ffffff;
}

.engine-status-box {
  margin-bottom: 8px;
}

.engine-pill {
  display: inline-block;
  font-size: 11.5px;
  font-weight: 800;
  padding: 3px 9px;
  border-radius: 999px;
  border: 1px solid;
}

.engine-model-line {
  font-size: 11px;
  color: #64748b;
  margin-top: 5px;
}

.engine-model-line code {
  color: #334155;
  font-weight: 700;
}

.tools-list {
  max-height: 170px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding-top: 6px;
  border-top: 1px dashed #e2e8f0;
}

.tool-chip-row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 7px;
  border-radius: 7px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  font-size: 11.5px;
  cursor: help;
}

.tool-kind-dot {
  font-size: 10px;
  font-weight: 800;
  padding: 1px 5px;
  border-radius: 5px;
  flex-shrink: 0;
}

.tool-kind-dot--query {
  background: #eef2ff;
  color: #4338ca;
}

.tool-kind-dot--action {
  background: #ecfdf5;
  color: #047857;
}

.tool-disp-name {
  color: #334155;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Main Stage */
.studio-stage {
  position: relative;
  display: flex;
  flex-direction: column;
  max-height: calc(100vh - 116px);
  overflow: hidden;
}

.stage-drop-banner {
  position: absolute;
  inset: 12px;
  z-index: 40;
  border-radius: 18px;
  border: 2.5px dashed #4f46e5;
  background: rgba(238, 242, 255, 0.92);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
}

.stage-drop-banner__inner {
  text-align: center;
  padding: 24px;
}

.stage-drop-banner__icon {
  font-size: 44px;
  margin-bottom: 8px;
}

.stage-drop-banner__title {
  font-size: 17px;
  font-weight: 850;
  color: #1e1b4b;
  margin-bottom: 6px;
}

.stage-drop-banner__sub {
  font-size: 13px;
  color: #4338ca;
}

.stage-header {
  padding: 16px 22px;
  border-bottom: 1px solid #e2e8f0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-shrink: 0;
}

.stage-header__left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.agent-avatar-badge {
  width: 42px;
  height: 42px;
  border-radius: 13px;
  background: linear-gradient(135deg, #4f46e5 0%, #10b981 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 22px;
  flex-shrink: 0;
}

.stage-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.stage-title {
  margin: 0;
  font-size: 17px;
  font-weight: 850;
  color: #0f172a;
}

.scene-chip {
  font-size: 11.5px;
  font-weight: 800;
  padding: 2px 9px;
  border-radius: 999px;
}

.stage-sub {
  font-size: 12px;
  color: #64748b;
  margin-top: 2px;
}

.stage-viewport {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 22px 24px;
}

/* Welcome Hero */
.welcome-hero {
  max-width: 860px;
  margin: 12px auto;
}

.welcome-hero__intro {
  text-align: center;
  margin-bottom: 26px;
}

.welcome-pill {
  display: inline-block;
  padding: 5px 14px;
  border-radius: 999px;
  font-size: 12.5px;
  font-weight: 800;
  background: #eef2ff;
  color: #4338ca;
  border: 1px solid #c7d2fe;
  margin-bottom: 12px;
}

.welcome-hero__intro h3 {
  margin: 0 0 10px;
  font-size: 23px;
  font-weight: 850;
  color: #0f172a;
}

.welcome-hero__intro p {
  margin: 0 auto;
  max-width: 680px;
  font-size: 14px;
  line-height: 1.7;
  color: #475569;
}

.missions-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 16px;
}

.mission-launch-card {
  padding: 20px;
  border-radius: 18px;
  border: 1px solid #cbd5e1;
  text-align: left;
  cursor: pointer;
  transition: all 0.2s ease;
}

.mission-launch-card:hover {
  transform: translateY(-3px);
  border-color: #6366f1;
  box-shadow: 0 14px 28px -10px rgba(79, 70, 229, 0.22);
}

.mlc-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.mlc-tag {
  font-size: 11.5px;
  font-weight: 800;
  background: rgba(255, 255, 255, 0.9);
  padding: 3px 10px;
  border-radius: 999px;
}

.mlc-go {
  font-size: 12.5px;
  font-weight: 800;
}

.mlc-title {
  font-size: 16px;
  font-weight: 850;
  color: #0f172a;
  margin-bottom: 7px;
}

.mlc-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: #475569;
}

/* Messages Stream */
.messages-stream {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.msg-row {
  display: flex;
  gap: 12px;
}

.msg-row--user {
  justify-content: flex-end;
}

.msg-row--assistant {
  justify-content: flex-start;
  align-items: flex-start;
}

.msg-user-wrap {
  max-width: 80%;
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.user-copy-btn {
  opacity: 0;
  margin-top: 8px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  border-radius: 7px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  color: #64748b;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.16s ease;
  flex-shrink: 0;
}

.msg-user-wrap:hover .user-copy-btn {
  opacity: 1;
}

.user-copy-btn:hover {
  border-color: #6366f1;
  color: #4f46e5;
  background: #eef2ff;
}

.msg-user-card {
  padding: 12px 18px;
  border-radius: 18px 18px 4px 18px;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  color: #ffffff;
  font-size: 14.5px;
  line-height: 1.65;
  box-shadow: 0 8px 20px -8px rgba(79, 70, 229, 0.45);
}

.msg-agent-avatar {
  width: 36px;
  height: 36px;
  border-radius: 11px;
  background: #eef2ff;
  border: 1px solid #c7d2fe;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 19px;
  flex-shrink: 0;
}

.msg-agent-card {
  flex: 1;
  min-width: 0;
  padding: 16px 20px;
  border-radius: 4px 18px 18px 18px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  box-shadow: 0 6px 20px -8px rgba(15, 23, 42, 0.06);
}

.msg-thinking {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 600;
  color: #4f46e5;
  padding: 6px 0;
}

.thinking-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #4f46e5;
  animation: sf-blink 1.2s infinite ease-in-out;
}

@keyframes sf-blink {
  0%,
  100% {
    opacity: 0.3;
  }
  50% {
    opacity: 1;
  }
}

.msg-meta-foot {
  margin-top: 12px;
  padding-top: 9px;
  border-top: 1px dashed #e2e8f0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 11.5px;
  color: #94a3b8;
}

.msg-meta-foot__info {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
}

.msg-meta-foot__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.reply-tool-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-radius: 7px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.16s ease;
}

.reply-tool-btn:hover:not(:disabled) {
  border-color: #6366f1;
  color: #4f46e5;
  background: #eef2ff;
}

.reply-tool-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* Composer */
.stage-composer {
  padding: 12px 22px 16px;
  border-top: 1px solid #e2e8f0;
  background: #f8fafc;
  flex-shrink: 0;
}

.quick-prompts-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  margin-bottom: 10px;
}

.qp-lbl {
  font-size: 12px;
  font-weight: 700;
  color: #64748b;
}

.qp-pill {
  padding: 4px 11px;
  border-radius: 999px;
  border: 1px solid #cbd5e1;
  background: #ffffff;
  color: #334155;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.16s ease;
}

.qp-pill--vision {
  background: linear-gradient(135deg, #eef2ff 0%, #ecfdf5 100%);
  border-color: #818cf8;
  color: #3730a3;
  font-weight: 800;
}

.qp-pill:hover:not(:disabled) {
  border-color: #6366f1;
  color: #4f46e5;
  background: #eef2ff;
}

.qp-pill:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

@media (max-width: 1024px) {
  .ai-studio-layout {
    grid-template-columns: 1fr;
  }
  .studio-sidebar {
    position: static;
    max-height: none;
  }
  .studio-stage {
    max-height: none;
    min-height: 620px;
  }
  .missions-grid {
    grid-template-columns: 1fr;
  }
}
</style>
