<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { RefreshRight, CopyDocument } from '@element-plus/icons-vue'
import { agentApi, mistakeApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type {
  AgentActionCardDTO,
  AgentAttachmentDTO,
  AgentMessageDTO,
  MistakeDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import AgentMarkdown from '@/components/common/AgentMarkdown.vue'
import RichChatComposer from '@/components/common/RichChatComposer.vue'
import AttachmentGallery from '@/components/common/AttachmentGallery.vue'
import SubjectPill from './SubjectPill.vue'
import MemoryBadge from './MemoryBadge.vue'
import AgentTracePanel, { type TraceStepView } from './AgentTracePanel.vue'
import AgentActionCards from './AgentActionCards.vue'

interface ChatBubble {
  id: string | number
  role: 'user' | 'assistant'
  content: string
  attachments?: AgentAttachmentDTO[]
  tool_calls: TraceStepView[]
  action_cards: AgentActionCardDTO[]
  provider?: string
  model?: string
  streaming?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    mistake?: MistakeDTO | null
    mistakeId?: number
  }>(),
  {
    mistake: null,
    mistakeId: 0,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'enriched', mistakeId: number): void
}>()

const authStore = useAuthStore()

const visible = computed({
  get: () => props.modelValue,
  set: (val: boolean) => emit('update:modelValue', val),
})

const loadingContext = ref(false)
const activeMistake = ref<MistakeDTO | null>(null)
const sessionId = ref<number | undefined>(undefined)
const messages = ref<ChatBubble[]>([])
const streaming = ref(false)
const inputPrompt = ref('')
const pendingAttachments = ref<AgentAttachmentDTO[]>([])
const scrollContainerRef = ref<HTMLDivElement | null>(null)
let abortCtrl: AbortController | null = null

const quickActions = [
  {
    label: '🔬 深度拆解思维断层与避坑口诀',
    prompt:
      '请调用单题深度透视工具，帮我深度剖析这道错题的思维断层，对比我的错解与标准答案的本质差异，并提炼一条30秒考场避坑口诀！',
  },
  {
    label: '🎯 针对此错题自动组 3 道北京变式真题包',
    prompt:
      '请围绕这道错题的知识点和错因陷阱，从北京初二真题库检索 3 道最匹配的同类变式真题，直接调用工具为我组装一套靶向复验训练包！',
  },
  {
    label: '✍️ 提炼 AI 错因批注写入错题本',
    prompt:
      '请透视这道错题的核心卡点，提炼一段精炼的 AI 错因诊断批注并补全关联错因标签，直接调用工具写入我的错题整理本！',
  },
]

const resolvedMistakeId = computed(() => {
  return activeMistake.value?.id || props.mistake?.id || props.mistakeId || 0
})

async function scrollToBottom() {
  await nextTick()
  if (scrollContainerRef.value) {
    scrollContainerRef.value.scrollTop = scrollContainerRef.value.scrollHeight
  }
}

function mapDtoToBubble(m: AgentMessageDTO): ChatBubble {
  return {
    id: m.id,
    role: m.role,
    content: m.content || '',
    attachments: m.attachments || [],
    tool_calls: (m.tool_calls || []).map((tc) => ({ ...tc, running: false })),
    action_cards: m.action_cards || [],
    provider: m.provider,
    model: m.model,
    streaming: false,
  }
}

async function initDrawerContext() {
  stopStreaming()
  messages.value = []
  pendingAttachments.value = []
  sessionId.value = undefined
  activeMistake.value = props.mistake || null

  const targetId = props.mistake?.id || props.mistakeId || 0
  if (!targetId) return

  loadingContext.value = true
  try {
    if (!activeMistake.value) {
      const detail = await mistakeApi.detail(targetId)
      activeMistake.value = detail.mistake
    }
    const existingSessions = await agentApi.listSessions({
      scene: 'mistake_diagnosis',
      mistake_id: targetId,
    })
    if (existingSessions && existingSessions.length > 0) {
      const latest = existingSessions[0]
      sessionId.value = latest.id
      const detail = await agentApi.getSession(latest.id)
      messages.value = (detail.messages || []).map(mapDtoToBubble)
      scrollToBottom()
    }
  } finally {
    loadingContext.value = false
  }
}

function startFreshThread() {
  stopStreaming()
  sessionId.value = undefined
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

async function sendPrompt(promptText?: string) {
  const isQuickChip = typeof promptText === 'string'
  const atts = isQuickChip ? [] : [...pendingAttachments.value]
  let text = (promptText ?? inputPrompt.value).trim()

  if ((!text && atts.length === 0) || streaming.value) return
  const mId = resolvedMistakeId.value
  if (!mId) {
    ElMessage.warning('未找到关联的错题 ID')
    return
  }

  if (!text && atts.length > 0) {
    text = '请帮我检查上传的手写草稿纸推导截图/资料，指出哪一步计算或思路有误，并给出规范修正步骤！'
  }

  if (!isQuickChip) {
    inputPrompt.value = ''
    pendingAttachments.value = []
  }

  messages.value.push({
    id: `u-${Date.now()}`,
    role: 'user',
    content: text,
    attachments: atts,
    tool_calls: [],
    action_cards: [],
  })

  const assistantBubble: ChatBubble = {
    id: `a-${Date.now()}`,
    role: 'assistant',
    content: '',
    tool_calls: [],
    action_cards: [],
    streaming: true,
  }
  messages.value.push(assistantBubble)
  const activeAssistant = messages.value[messages.value.length - 1]

  streaming.value = true
  abortCtrl = new AbortController()
  await scrollToBottom()

  try {
    await agentApi.stream(
      {
        session_id: sessionId.value,
        scene: 'mistake_diagnosis',
        mistake_id: mId,
        prompt: text,
        attachments: atts.length > 0 ? atts : undefined,
      },
      {
        onSession: (info) => {
          sessionId.value = info.session_id
          activeAssistant.provider = info.provider
          activeAssistant.model = info.model
        },
        onToolStart: (step) => {
          activeAssistant.tool_calls.push({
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
          const idx = activeAssistant.tool_calls.findIndex(
            (t) => t.call_id === step.call_id || t.step === step.step
          )
          if (idx >= 0) {
            activeAssistant.tool_calls[idx] = { ...step, running: false }
          } else {
            activeAssistant.tool_calls.push({ ...step, running: false })
          }
          scrollToBottom()
        },
        onActionCard: (card) => {
          activeAssistant.action_cards.push(card)
          if (card.type === 'mistake_enriched' || card.type === 'mistake_recorded') {
            authStore.refreshProfile()
            emit('enriched', card.mistake_id || mId)
          }
          scrollToBottom()
        },
        onDelta: (chunk) => {
          activeAssistant.content += chunk
          scrollToBottom()
        },
        onDone: (finalData) => {
          sessionId.value = finalData.session.id
          activeAssistant.streaming = false
          if (finalData.message) {
            if (!activeAssistant.content && finalData.message.content) {
              activeAssistant.content = finalData.message.content
            }
            if (finalData.message.tool_calls?.length) {
              activeAssistant.tool_calls = finalData.message.tool_calls.map((t) => ({
                ...t,
                running: false,
              }))
            }
            if (finalData.message.action_cards?.length && !activeAssistant.action_cards.length) {
              activeAssistant.action_cards = finalData.message.action_cards
            }
            activeAssistant.provider = finalData.message.provider
            activeAssistant.model = finalData.message.model
          }
          scrollToBottom()
        },
        onError: (msg) => {
          ElMessage.error(msg)
          if (!activeAssistant.content) {
            activeAssistant.content = `> ⚠️ 诊断请求中断：${msg}`
          }
        },
      },
      abortCtrl.signal
    )
  } catch (err: unknown) {
    const isAbort = err instanceof DOMException && err.name === 'AbortError'
    if (isAbort) {
      if (!activeAssistant.content) {
        activeAssistant.content = '_已手动停止本次 AI 拆解生成。_'
      }
    }
  } finally {
    activeAssistant.streaming = false
    activeAssistant.tool_calls.forEach((t) => {
      t.running = false
    })
    streaming.value = false
    abortCtrl = null
  }
}

async function copyReplyText(content: string) {
  if (!content) return
  try {
    await navigator.clipboard.writeText(content)
    ElMessage.success('回复内容已复制')
  } catch {
    ElMessage.warning('复制失败，请手动选中文本复制')
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      initDrawerContext()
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
    title="🤖 单道错题 AI Agent 深度拆解与举一反三"
    size="680px"
    destroy-on-close
  >
    <div v-loading="loadingContext" class="ai-diag-drawer">
      <!-- Top Mistake Snapshot -->
      <div v-if="activeMistake" class="mistake-snapshot">
        <div class="snapshot-top">
          <div class="snapshot-badges">
            <SubjectPill :subject="activeMistake.subject" size="sm" />
            <MemoryBadge :level="activeMistake.memory_level" size="sm" />
            <span class="snapshot-paper">{{ activeMistake.source_paper_title || '错题记录' }}</span>
          </div>
          <el-button
            v-if="messages.length > 0"
            link
            type="primary"
            size="small"
            :icon="RefreshRight"
            @click="startFreshThread"
          >
            新建拆解对话
          </el-button>
        </div>

        <MathText :text="activeMistake.question_stem" class="snapshot-stem" />

        <div class="snapshot-ans-row">
          <span class="snap-wrong">
            ❌ 我的错解：<MathText :text="activeMistake.my_wrong_answer || '未填'" inline />
          </span>
          <span class="snap-right">
            ✅ 标准答案：<MathText :text="activeMistake.standard_answer" inline />
          </span>
        </div>

        <!-- 3 Quick 1-Click Agent Buttons -->
        <div class="quick-mission-chips">
          <button
            v-for="qa in quickActions"
            :key="qa.label"
            type="button"
            class="qm-chip"
            :disabled="streaming"
            @click="sendPrompt(qa.prompt)"
          >
            {{ qa.label }}
          </button>
        </div>
      </div>

      <!-- Streaming Chat Stage -->
      <div ref="scrollContainerRef" class="diag-chat-stage">
        <div v-if="messages.length === 0" class="diag-empty">
          <div class="diag-empty__icon">🤖</div>
          <h4>AI 伴学 Agent 已就绪 · 随时为你透视本题</h4>
          <p>
            点击上方任一快捷指令，Agent 将自动调用<strong>单题深度透视工具</strong>、<strong>北京真题库检索工具</strong>或<strong>自动组卷工具</strong>为你定制突破方案，也可以在下方直接用苏格拉底追问法提问！
          </p>
        </div>

        <div v-for="msg in messages" :key="msg.id" class="chat-row" :class="`chat-row--${msg.role}`">
          <template v-if="msg.role === 'user'">
            <div class="user-bubble">
              <AttachmentGallery
                v-if="msg.attachments?.length"
                :attachments="msg.attachments"
                compact
                invert-theme
                style="margin-bottom: 6px"
              />
              <div v-if="msg.content">{{ msg.content }}</div>
            </div>
          </template>

          <template v-else>
            <div class="agent-bubble">
              <AgentTracePanel
                :steps="msg.tool_calls"
                :provider="msg.provider"
                :model="msg.model"
              />

              <AttachmentGallery
                v-if="msg.attachments?.length"
                :attachments="msg.attachments"
                compact
                style="margin-bottom: 8px"
              />

              <div v-if="msg.content" class="agent-md-wrap">
                <AgentMarkdown :content="msg.content" />
              </div>
              <div v-else-if="msg.streaming" class="thinking-line">
                ✨ Agent 正在结合你的作答轨迹组织诊断结论...
              </div>

              <AgentActionCards
                :cards="msg.action_cards"
                @navigate="visible = false"
              />

              <div v-if="!msg.streaming && msg.content" class="drawer-reply-actions">
                <button
                  type="button"
                  class="copy-reply-btn"
                  @click="copyReplyText(msg.content)"
                >
                  <el-icon><CopyDocument /></el-icon>
                  <span>复制回复</span>
                </button>
              </div>
            </div>
          </template>
        </div>
      </div>

      <!-- Bottom Multi-Turn Follow-up Rich Composer (supports Ctrl+V scratch paper photo!) -->
      <div class="diag-composer">
        <RichChatComposer
          v-model="inputPrompt"
          v-model:attachments="pendingAttachments"
          compact
          :streaming="streaming"
          send-label="发送追问"
          placeholder="直接 Ctrl+V 粘贴手写草稿纸截图（如：你看我这一步哪里算错了？），或输入追问..."
          @send="sendPrompt()"
          @stop="stopStreaming"
        />
      </div>
    </div>
  </el-drawer>
</template>

<style scoped>
.ai-diag-drawer {
  height: calc(100vh - 88px);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mistake-snapshot {
  padding: 13px 15px;
  border-radius: 14px;
  background: linear-gradient(135deg, #f8fafc 0%, #eef2ff 100%);
  border: 1px solid #c7d2fe;
  flex-shrink: 0;
}

.snapshot-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}

.snapshot-badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.snapshot-paper {
  font-size: 11.5px;
  color: #64748b;
}

.snapshot-stem {
  font-size: 13.5px;
  color: #0f172a;
  max-height: 76px;
  overflow-y: auto;
  margin-bottom: 8px;
}

.snapshot-ans-row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 12.5px;
  font-weight: 700;
  margin-bottom: 10px;
}

.snap-wrong {
  color: #dc2626;
  background: #fef2f2;
  padding: 2px 9px;
  border-radius: 8px;
}

.snap-right {
  color: #059669;
  background: #ecfdf5;
  padding: 2px 9px;
  border-radius: 8px;
}

.quick-mission-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
}

.qm-chip {
  padding: 6px 11px;
  border-radius: 999px;
  border: 1px solid #a5b4fc;
  background: #ffffff;
  color: #3730a3;
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.16s ease;
}

.qm-chip:hover:not(:disabled) {
  background: #4f46e5;
  border-color: #4f46e5;
  color: #ffffff;
}

.qm-chip:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.diag-chat-stage {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 8px 4px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.diag-empty {
  margin: auto 0;
  text-align: center;
  padding: 28px 20px;
}

.diag-empty__icon {
  font-size: 42px;
  margin-bottom: 8px;
}

.diag-empty h4 {
  margin: 0 0 8px;
  font-size: 16px;
  color: #0f172a;
}

.diag-empty p {
  margin: 0;
  font-size: 13px;
  line-height: 1.65;
  color: #64748b;
}

.chat-row {
  display: flex;
}

.chat-row--user {
  justify-content: flex-end;
}

.chat-row--assistant {
  justify-content: flex-start;
}

.user-bubble {
  max-width: 85%;
  padding: 10px 15px;
  border-radius: 15px 15px 3px 15px;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  color: #ffffff;
  font-size: 13.8px;
  line-height: 1.6;
}

.agent-bubble {
  width: 100%;
  padding: 14px 16px;
  border-radius: 15px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  box-shadow: 0 4px 16px -6px rgba(15, 23, 42, 0.06);
}

.thinking-line {
  font-size: 13px;
  color: #6366f1;
  font-weight: 600;
  padding: 6px 0;
}

.diag-composer {
  flex-shrink: 0;
  padding-top: 8px;
  border-top: 1px solid #e2e8f0;
}

.drawer-reply-actions {
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px dashed #e2e8f0;
  display: flex;
  justify-content: flex-end;
}

.copy-reply-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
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

.copy-reply-btn:hover {
  border-color: #6366f1;
  color: #4f46e5;
  background: #eef2ff;
}
</style>
