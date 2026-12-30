<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Lightning,
  Aim,
  Cpu,
  Collection,
  Timer,
  ArrowRight,
  Check,
  Close,
  Trophy,
  RefreshRight,
  MagicStick,
} from '@element-plus/icons-vue'
import { bankApi, mistakeApi, practiceApi, taxonomyApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type {
  ErrorTagDTO,
  ExamPaperDTO,
  PracticeFinishDTO,
  PracticeSessionDTO,
  PracticeSubmitResultDTO,
  QuestionDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import SubjectPill from '@/components/student/SubjectPill.vue'
import EncouragementCard from '@/components/student/EncouragementCard.vue'
import MistakeAiDiagnosisDrawer from '@/components/student/MistakeAiDiagnosisDrawer.vue'
import {
  extractOptionKey,
  formatDurationSec,
  getPracticeModeLabel,
  getQuestionTypeLabel,
  stripOptionPrefix,
} from '@/components/student/uiHelpers'

type PracticeMode =
  | 'priority_cluster'
  | 'error_tag'
  | 'mistake_similar'
  | 'reverify'
  | 'memory_review'
  | 'paper_drill'

const VALID_MODES: PracticeMode[] = [
  'priority_cluster',
  'error_tag',
  'mistake_similar',
  'reverify',
  'memory_review',
  'paper_drill',
]

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const phase = ref<'config' | 'active' | 'summary'>('config')
const generating = ref(false)
const submitting = ref(false)
const finishing = ref(false)

// Metadata for Config Cockpit & Quick Backfill
const errorTags = ref<ErrorTagDTO[]>([])
const papers = ref<ExamPaperDTO[]>([])

const config = reactive<{
  mode: PracticeMode
  subject: string
  error_tag_code: string
  knowledge_point_code: string
  mistake_id: number
  paper_id: number | undefined
  count: number
}>({
  mode: 'priority_cluster',
  subject: '',
  error_tag_code: '',
  knowledge_point_code: '',
  mistake_id: 0,
  paper_id: undefined,
  count: 5,
})

const modeCards: {
  mode: PracticeMode
  title: string
  desc: string
  badge: string
  icon: typeof Lightning
  accent: string
}[] = [
  {
    mode: 'priority_cluster',
    title: '🔥 按优先清单突击',
    desc: '自动锁定当前风险分最高的薄弱考点 × 高频错因簇，连对达标即移出优先清单！',
    badge: '最推荐 · 靶向破壁',
    icon: Lightning,
    accent: '#4F46E5',
  },
  {
    mode: 'error_tag',
    title: '🎯 按高频错因专练',
    desc: '针对概念混淆、审题漏条件、计算粗心等顽固思维漏洞集中抽取北京真题排雷。',
    badge: '专项拔根',
    icon: Aim,
    accent: '#EF4444',
  },
  {
    mode: 'memory_review',
    title: '🧠 今日记忆保鲜抽查',
    desc: '基于艾宾浩斯 L0–L5 到期巩固节点进行检索式提取训练，打断 24h 遗忘陡降。',
    badge: '长效留存',
    icon: Cpu,
    accent: '#10B981',
  },
  {
    mode: 'paper_drill',
    title: '🏛️ 北京名校真题套卷演练',
    desc: '从理工附分、十一学校、海淀、东城、西城等 21 套初二真题卷中定向抽题实战。',
    badge: '名校实战',
    icon: Collection,
    accent: '#D97706',
  },
]

// Active Arena State
const session = ref<PracticeSessionDTO | null>(null)
const currentIndex = ref(0)
const resultsByQuestionId = ref<Record<number, PracticeSubmitResultDTO>>({})

// Answer state for current question
const selectedSingle = ref('')
const selectedMulti = ref<string[]>([])
const textAnswer = ref('')
const showPreBackfill = ref(false)
const backfillTags = ref<string[]>([])
const backfillWhyWrong = ref('')
const savingPostReflection = ref(false)
const postReflectionSaved = ref(false)

// Timer state
const questionElapsedSec = ref(0)
const totalElapsedSec = ref(0)
let timerHandle: ReturnType<typeof setInterval> | null = null

// Summary State
const finishSummary = ref<PracticeFinishDTO | null>(null)

// AI Agent Deep Diagnosis Drawer State
const aiDiagVisible = ref(false)
const aiDiagMistakeId = ref(0)

const filteredPapers = computed(() => {
  if (!config.subject) return papers.value
  return papers.value.filter((p) => p.subject === config.subject)
})

const currentQuestion = computed<QuestionDTO | null>(() => {
  if (!session.value?.questions?.length) return null
  return session.value.questions[currentIndex.value] || null
})

const currentResult = computed<PracticeSubmitResultDTO | null>(() => {
  if (!currentQuestion.value) return null
  return resultsByQuestionId.value[currentQuestion.value.id] || null
})

const isQuestionFinalized = computed(() => {
  return Boolean(currentResult.value && !currentResult.value.needs_self_assess)
})

const isLastQuestion = computed(() => {
  if (!session.value) return true
  return currentIndex.value >= session.value.questions.length - 1
})

const currentUserAnswerString = computed(() => {
  const q = currentQuestion.value
  if (!q) return ''
  if (q.question_type === 'single_choice') return selectedSingle.value
  if (q.question_type === 'multi_choice') {
    return [...selectedMulti.value].sort().join('')
  }
  return textAnswer.value.trim()
})

const summaryRingOffset = computed(() => {
  const acc = Math.max(0, Math.min(100, finishSummary.value?.accuracy ?? 0))
  const c = 2 * Math.PI * 44
  return c - (acc / 100) * c
})

function startTimer() {
  stopTimer()
  timerHandle = setInterval(() => {
    if (phase.value === 'active' && !isQuestionFinalized.value) {
      questionElapsedSec.value += 1
      totalElapsedSec.value += 1
    }
  }, 1000)
}

function stopTimer() {
  if (timerHandle) {
    clearInterval(timerHandle)
    timerHandle = null
  }
}

function resetQuestionInputs() {
  selectedSingle.value = ''
  selectedMulti.value = []
  textAnswer.value = ''
  showPreBackfill.value = false
  backfillTags.value = []
  backfillWhyWrong.value = ''
  postReflectionSaved.value = false
  questionElapsedSec.value = 0

  // Restore if already answered in session
  const q = currentQuestion.value
  const existing = q ? resultsByQuestionId.value[q.id] : null
  if (q && existing) {
    if (q.question_type === 'single_choice') {
      selectedSingle.value = existing.user_answer
    } else if (q.question_type === 'multi_choice') {
      selectedMulti.value = existing.user_answer.split('')
    } else {
      textAnswer.value = existing.user_answer
    }
  }
}

async function loadConfigMeta() {
  const [tags, paperList] = await Promise.all([
    taxonomyApi.getErrorTags(),
    bankApi.listPapers(),
  ])
  errorTags.value = tags || []
  papers.value = paperList || []
}

async function startPracticeSession(overridePayload?: Parameters<typeof practiceApi.generate>[0]) {
  const payload = overridePayload || {
    mode: config.mode,
    subject: config.subject || undefined,
    error_tag_code: config.mode === 'error_tag' ? config.error_tag_code || undefined : config.error_tag_code || undefined,
    knowledge_point_code: config.knowledge_point_code || undefined,
    mistake_id: config.mistake_id || undefined,
    paper_id: config.mode === 'paper_drill' ? config.paper_id : undefined,
    count: config.count,
  }

  generating.value = true
  try {
    const res = await practiceApi.generate(payload)
    if (!res.questions || res.questions.length === 0) {
      ElMessage.info('当前筛选条件下暂无匹配的真题，已为你打开练习模式配置舱自由选择')
      phase.value = 'config'
      return
    }
    session.value = res
    currentIndex.value = 0
    resultsByQuestionId.value = {}
    totalElapsedSec.value = 0
    finishSummary.value = null
    phase.value = 'active'
    resetQuestionInputs()
    startTimer()
  } finally {
    generating.value = false
  }
}

async function loadExistingAgentSession(targetSessionId: string) {
  generating.value = true
  try {
    const res = await practiceApi.getSession(targetSessionId)
    if (!res.questions || res.questions.length === 0) {
      ElMessage.warning('该定制训练包暂无题目，已切换回配置舱')
      phase.value = 'config'
      return
    }
    session.value = res
    currentIndex.value = 0
    resultsByQuestionId.value = {}
    totalElapsedSec.value = 0
    finishSummary.value = null
    phase.value = 'active'
    resetQuestionInputs()
    startTimer()
  } finally {
    generating.value = false
  }
}

function summonAiForCurrentQuestion() {
  const q = currentQuestion.value
  if (!q) return
  const recordedMistakeId =
    currentResult.value?.auto_recorded_mistake_id || config.mistake_id || 0
  if (recordedMistakeId > 0) {
    aiDiagMistakeId.value = recordedMistakeId
    aiDiagVisible.value = true
    return
  }
  const userAns = currentResult.value?.user_answer || currentUserAnswerString.value || '未作答'
  router.push({
    path: '/ai-coach',
    query: {
      scene: 'coach_chat',
      prompt: `请帮我深度拆解这道${q.subject}真题：「${q.stem.slice(0, 140)}」（我的作答：${userAns}，标准答案：${q.answer}），指出核心易错陷阱并推荐变式巩固思路！`,
    },
  })
}

function syncFromRouteQuery() {
  const q = route.query
  if (q.session_id) {
    loadExistingAgentSession(String(q.session_id))
    return
  }
  const hasAutoTrigger = Boolean(
    q.mode || q.mistake_id || q.paper_id || q.error_tag_code || q.knowledge_point_code
  )
  if (!hasAutoTrigger) return

  const rawMode = (q.mode as string) || 'priority_cluster'
  const mode: PracticeMode = VALID_MODES.includes(rawMode as PracticeMode)
    ? (rawMode as PracticeMode)
    : 'priority_cluster'

  config.mode = mode
  config.subject = (q.subject as string) || ''
  config.error_tag_code = (q.error_tag_code as string) || ''
  config.knowledge_point_code = (q.knowledge_point_code as string) || ''
  config.mistake_id = q.mistake_id ? Number(q.mistake_id) : 0
  config.paper_id = q.paper_id ? Number(q.paper_id) : undefined
  config.count = q.count ? Math.max(1, Number(q.count)) : mode === 'reverify' ? 2 : 5

  startPracticeSession({
    mode: config.mode,
    subject: config.subject || undefined,
    error_tag_code: config.error_tag_code || undefined,
    knowledge_point_code: config.knowledge_point_code || undefined,
    mistake_id: config.mistake_id || undefined,
    paper_id: config.paper_id,
    count: config.count,
  })
}

function toggleMultiOption(key: string) {
  if (isQuestionFinalized.value) return
  const idx = selectedMulti.value.indexOf(key)
  if (idx >= 0) {
    selectedMulti.value.splice(idx, 1)
  } else {
    selectedMulti.value.push(key)
  }
}

function selectSingleOption(key: string) {
  if (isQuestionFinalized.value) return
  selectedSingle.value = key
}

function getOptionStateClass(optKey: string): string {
  const q = currentQuestion.value
  if (!q) return ''
  const isSelected =
    q.question_type === 'single_choice'
      ? selectedSingle.value === optKey
      : selectedMulti.value.includes(optKey)

  if (!isQuestionFinalized.value) {
    return isSelected ? 'opt-card--selected' : ''
  }

  const std = (currentResult.value?.standard_answer || q.answer || '').toUpperCase()
  const isRightKey = std.includes(optKey)

  if (isRightKey) return 'opt-card--correct'
  if (isSelected && !isRightKey) return 'opt-card--wrong'
  return 'opt-card--muted'
}

async function submitCurrentQuestion(selfAssessed: boolean | null = null) {
  if (!session.value || !currentQuestion.value) return
  const ans = currentUserAnswerString.value

  if (!ans && selfAssessed === null) {
    ElMessage.warning('请先选择或输入你的答案再提交哦！')
    return
  }

  submitting.value = true
  try {
    const res = await practiceApi.submitItem({
      session_id: session.value.session_id,
      question_id: currentQuestion.value.id,
      user_answer: ans || (selfAssessed ? '自评答对' : '自评待订正'),
      self_assessed_correct: selfAssessed,
      time_spent_sec: Math.max(1, questionElapsedSec.value),
      mistake_id: config.mistake_id || undefined,
      backfill_error_tag_codes: backfillTags.value.length ? backfillTags.value : undefined,
      why_wrong: backfillWhyWrong.value.trim() || undefined,
    })
    resultsByQuestionId.value[currentQuestion.value.id] = res
    if (!res.needs_self_assess) {
      authStore.refreshProfile()
    }
  } finally {
    submitting.value = false
  }
}

async function savePostWrongReflection() {
  const targetMistakeId =
    currentResult.value?.auto_recorded_mistake_id || config.mistake_id || 0
  if (!targetMistakeId) {
    ElMessage.info('错因反思已记录！')
    postReflectionSaved.value = true
    return
  }
  savingPostReflection.value = true
  try {
    await mistakeApi.update(targetMistakeId, {
      error_tag_codes: backfillTags.value.length ? backfillTags.value : undefined,
      why_wrong: backfillWhyWrong.value.trim() || undefined,
    })
    postReflectionSaved.value = true
    ElMessage.success('已同步更新至错题整理本，优先清单权重已实时校准！')
  } finally {
    savingPostReflection.value = false
  }
}

function goToQuestion(idx: number) {
  if (!session.value) return
  if (idx < 0 || idx >= session.value.questions.length) return
  currentIndex.value = idx
  resetQuestionInputs()
}

function handleNextQuestion() {
  if (isLastQuestion.value) {
    handleFinishSession()
  } else {
    goToQuestion(currentIndex.value + 1)
  }
}

async function handleFinishSession() {
  if (!session.value) return
  finishing.value = true
  try {
    stopTimer()
    finishSummary.value = await practiceApi.finish(session.value.session_id)
    phase.value = 'summary'
    await authStore.refreshProfile()
  } finally {
    finishing.value = false
  }
}

function backToConfigCockpit() {
  stopTimer()
  session.value = null
  finishSummary.value = null
  config.mistake_id = 0
  config.knowledge_point_code = ''
  phase.value = 'config'
  if (Object.keys(route.query).length > 0) {
    router.replace({ path: '/practice', query: {} })
  }
}

watch(
  () => route.fullPath,
  () => {
    if (route.path === '/practice' && Object.keys(route.query).length > 0) {
      syncFromRouteQuery()
    }
  }
)

onMounted(async () => {
  await loadConfigMeta()
  syncFromRouteQuery()
})

onBeforeUnmount(() => {
  stopTimer()
})
</script>

<template>
  <div class="practice-arena">
    <!-- ==================== PHASE 1: PRACTICE CONFIG COCKPIT ==================== -->
    <section v-if="phase === 'config'" class="config-cockpit">
      <div class="cockpit-hero sf-card">
        <div class="cockpit-hero__head">
          <span class="cockpit-pill">🎯 北京初二真题靶向推练引擎</span>
          <h2>选择你的定向推练模式 · 每一题都直击提分靶心</h2>
          <p>
            系统基于海淀、东城、西城、理工附分、十一学校等 21 套结构化真题，结合你的错因聚类与艾宾浩斯记忆等级智能组卷。
          </p>
        </div>

        <!-- 4 Mode Selection Cards -->
        <div class="mode-grid">
          <div
            v-for="m in modeCards"
            :key="m.mode"
            class="mode-card"
            :class="{ 'mode-card--active': config.mode === m.mode }"
            @click="config.mode = m.mode"
          >
            <div class="mode-card__top">
              <div
                class="mode-card__icon"
                :style="{ backgroundColor: `${m.accent}15`, color: m.accent }"
              >
                <el-icon :size="20"><component :is="m.icon" /></el-icon>
              </div>
              <span class="mode-card__badge">{{ m.badge }}</span>
            </div>
            <div class="mode-card__title">{{ m.title }}</div>
            <p class="mode-card__desc">{{ m.desc }}</p>
          </div>
        </div>

        <!-- Dynamic Filter Parameters -->
        <div class="config-controls">
          <div class="ctrl-group">
            <label class="ctrl-label">训练学科范围</label>
            <div class="ctrl-pills">
              <button
                v-for="sub in [
                  { label: '全科智能混排', val: '' },
                  { label: '⚡ 物理', val: '物理' },
                  { label: '📐 数学', val: '数学' },
                  { label: '📜 语文', val: '语文' },
                ]"
                :key="sub.val"
                type="button"
                class="ctrl-pill"
                :class="{ 'ctrl-pill--active': config.subject === sub.val }"
                @click="config.subject = sub.val"
              >
                {{ sub.label }}
              </button>
            </div>
          </div>

          <div v-if="config.mode === 'error_tag'" class="ctrl-group">
            <label class="ctrl-label">选择要突破的高频错因标签</label>
            <el-select
              v-model="config.error_tag_code"
              placeholder="不限错因（智能优先最高频错因）"
              clearable
              size="large"
              style="width: 100%; max-width: 380px"
            >
              <el-option
                v-for="tag in errorTags"
                :key="tag.code"
                :label="`${tag.name}（${tag.category}）`"
                :value="tag.code"
              />
            </el-select>
          </div>

          <div v-if="config.mode === 'paper_drill'" class="ctrl-group">
            <label class="ctrl-label">选择北京名校真题套卷</label>
            <el-select
              v-model="config.paper_id"
              placeholder="随机从全部北京名校真题卷抽取"
              clearable
              filterable
              size="large"
              style="width: 100%; max-width: 520px"
            >
              <el-option
                v-for="p in filteredPapers"
                :key="p.id"
                :label="`[${p.subject}] ${p.title}（${p.question_count}题）`"
                :value="p.id"
              />
            </el-select>
          </div>

          <div class="ctrl-group">
            <label class="ctrl-label">本轮题量设置</label>
            <div class="ctrl-pills">
              <button
                v-for="cnt in [
                  { label: '3 题 · 极速微练 (约4分钟)', val: 3 },
                  { label: '5 题 · 黄金标准突击 (约8分钟)', val: 5 },
                  { label: '8 题 · 深度综合强化 (约15分钟)', val: 8 },
                ]"
                :key="cnt.val"
                type="button"
                class="ctrl-pill"
                :class="{ 'ctrl-pill--active': config.count === cnt.val }"
                @click="config.count = cnt.val"
              >
                {{ cnt.label }}
              </button>
            </div>
          </div>
        </div>

        <div class="cockpit-launch">
          <el-button
            type="primary"
            size="large"
            class="launch-btn"
            :loading="generating"
            @click="startPracticeSession()"
          >
            🚀 开始定向推练
          </el-button>
        </div>
      </div>
    </section>

    <!-- ==================== PHASE 2: ACTIVE QUESTION ARENA ==================== -->
    <section v-else-if="phase === 'active' && session && currentQuestion" class="active-arena">
      <!-- Top Arena Progress Header -->
      <div class="arena-topbar sf-card">
        <div class="arena-topbar__left">
          <span class="arena-mode-chip">{{ getPracticeModeLabel(session.mode) }}</span>
          <h2 class="arena-title">{{ session.title }}</h2>
        </div>

        <div class="arena-topbar__right">
          <div class="timer-pill">
            <el-icon><Timer /></el-icon>
            <span>本题 {{ formatDurationSec(questionElapsedSec) }}</span>
            <span class="timer-sep">|</span>
            <span>总计 {{ formatDurationSec(totalElapsedSec) }}</span>
          </div>

          <el-button size="small" plain @click="backToConfigCockpit">切换模式</el-button>
          <el-button
            size="small"
            type="primary"
            plain
            :loading="finishing"
            @click="handleFinishSession"
          >
            提前交卷结算
          </el-button>
        </div>
      </div>

      <!-- Reason Banner & Segmented Question Progress -->
      <div class="arena-reason-bar sf-card">
        <div class="reason-banner-text">
          <span>🎯</span>
          <span>{{ session.reason_banner }}</span>
        </div>

        <div class="progress-dots">
          <button
            v-for="(q, idx) in session.questions"
            :key="q.id"
            type="button"
            class="p-dot"
            :class="{
              'p-dot--current': idx === currentIndex,
              'p-dot--right':
                resultsByQuestionId[q.id] &&
                !resultsByQuestionId[q.id].needs_self_assess &&
                resultsByQuestionId[q.id].is_correct,
              'p-dot--wrong':
                resultsByQuestionId[q.id] &&
                !resultsByQuestionId[q.id].needs_self_assess &&
                !resultsByQuestionId[q.id].is_correct,
              'p-dot--pending': resultsByQuestionId[q.id]?.needs_self_assess,
            }"
            @click="goToQuestion(idx)"
          >
            {{ idx + 1 }}
          </button>
        </div>
      </div>

      <!-- Main Question Card -->
      <div class="question-stage sf-card">
        <div class="q-meta-bar">
          <div class="q-meta-bar__left">
            <span class="q-index-badge">
              第 {{ currentIndex + 1 }} / {{ session.questions.length }} 题
            </span>
            <SubjectPill :subject="currentQuestion.subject" size="md" />
            <span class="q-type-tag">{{ getQuestionTypeLabel(currentQuestion.question_type) }}</span>
            <span class="q-score-tag">{{ currentQuestion.score || 2 }} 分</span>
            <span class="q-diff-stars" :title="`难度 ${currentQuestion.difficulty || 3} 星`">
              {{ '★'.repeat(Math.max(1, currentQuestion.difficulty || 3)) }}
            </span>
          </div>

          <div class="q-meta-bar__right">
            <span v-if="currentQuestion.match_reason" class="match-reason-pill">
              ⚡ {{ currentQuestion.match_reason }}
            </span>
            <span class="source-paper-pill">
              🏛️ {{ currentQuestion.source_paper_title || '北京初二精选真题' }}
            </span>
          </div>
        </div>

        <!-- Question Stem -->
        <div class="q-stem-area">
          <MathText :text="currentQuestion.stem" class="q-stem-content" />

          <div v-if="currentQuestion.images?.length" class="q-figures">
            <el-image
              v-for="(img, i) in currentQuestion.images"
              :key="i"
              :src="img"
              :preview-src-list="currentQuestion.images"
              fit="contain"
              class="q-figure-img"
            />
          </div>
        </div>

        <!-- Interactive Answer Inputs -->
        <div class="q-answer-area">
          <!-- Single Choice -->
          <div
            v-if="currentQuestion.question_type === 'single_choice'"
            class="options-list"
          >
            <button
              v-for="(opt, idx) in currentQuestion.options"
              :key="idx"
              type="button"
              class="opt-card"
              :class="getOptionStateClass(extractOptionKey(opt, idx))"
              @click="selectSingleOption(extractOptionKey(opt, idx))"
            >
              <span class="opt-key">{{ extractOptionKey(opt, idx) }}</span>
              <MathText :text="stripOptionPrefix(opt)" inline class="opt-body" />
            </button>
          </div>

          <!-- Multi Choice -->
          <div
            v-else-if="currentQuestion.question_type === 'multi_choice'"
            class="options-list"
          >
            <div class="multi-tip">💡 多选题：请点击选择所有符合题意的选项（已选：{{ currentUserAnswerString || '无' }}）</div>
            <button
              v-for="(opt, idx) in currentQuestion.options"
              :key="idx"
              type="button"
              class="opt-card"
              :class="getOptionStateClass(extractOptionKey(opt, idx))"
              @click="toggleMultiOption(extractOptionKey(opt, idx))"
            >
              <span class="opt-key">{{ extractOptionKey(opt, idx) }}</span>
              <MathText :text="stripOptionPrefix(opt)" inline class="opt-body" />
            </button>
          </div>

          <!-- Fill Blank / Short Answer -->
          <div v-else class="subjective-box">
            <label class="subj-label">
              {{
                currentQuestion.question_type === 'fill_blank'
                  ? '✍️ 请在下方填写你的答案（多空可用分号或空格隔开）：'
                  : '✍️ 请在草稿纸推导后写下关键步骤或结论，提交后可对照标准评分点自评：'
              }}
            </label>
            <el-input
              v-if="currentQuestion.question_type === 'fill_blank'"
              v-model="textAnswer"
              size="large"
              :disabled="isQuestionFinalized"
              placeholder="输入你的填空答案..."
              @keyup.enter="submitCurrentQuestion(null)"
            />
            <el-input
              v-else
              v-model="textAnswer"
              type="textarea"
              :rows="4"
              :disabled="isQuestionFinalized"
              placeholder="写出核心公式、推导过程或最终答语..."
            />
          </div>
        </div>

        <!-- Submit Action Bar (before submission) -->
        <div v-if="!currentResult" class="submit-bar">
          <el-button
            type="primary"
            size="large"
            class="submit-ans-btn"
            :loading="submitting"
            @click="submitCurrentQuestion(null)"
          >
            提交答案并即时判分
          </el-button>

          <el-button
            v-if="
              currentQuestion.question_type === 'short_answer' ||
              currentQuestion.question_type === 'fill_blank'
            "
            size="large"
            plain
            @click="
              resultsByQuestionId[currentQuestion.id] = {
                attempt_id: 0,
                is_correct: false,
                needs_self_assess: true,
                user_answer: textAnswer || '草稿纸作答',
                standard_answer: currentQuestion.answer,
                explanation: currentQuestion.explanation,
                encouragement: { tone: 'warm_encourage', badge: '', headline: '', message: '' },
                consolidation_card: { knowledge_name: '', formula_tip: '', pitfall_tip: '' },
                mastery_delta: {
                  knowledge_point_code: '',
                  old_level: 0,
                  new_level: 0,
                  conquered_now: false,
                  exited_priority_queue: false,
                  relapsed_to_priority: false,
                  next_review_at: '',
                  next_interval_label: '',
                },
                auto_recorded_mistake_id: 0,
              }
            "
          >
            直接查看参考答案并诚实自评
          </el-button>
        </div>

        <!-- Rubric Honest Self-Assessment Panel (when needs_self_assess === true) -->
        <div v-else-if="currentResult.needs_self_assess" class="self-assess-panel">
          <div class="self-assess__header">
            ⚖️ <strong>主观题 / 多空题诚实对照自评</strong> — 请核对下方官方标准答案与关键步骤：
          </div>
          <div class="self-assess__std">
            <div class="std-title">✅ 标准参考答案：</div>
            <MathText :text="currentResult.standard_answer || currentQuestion.answer" />
          </div>
          <div v-if="currentResult.explanation || currentQuestion.explanation" class="self-assess__exp">
            <div class="std-title">📐 评分要点与解析：</div>
            <MathText :text="currentResult.explanation || currentQuestion.explanation" />
          </div>

          <!-- Optional Error Cause Quick Pick before marking wrong -->
          <div class="quick-backfill-strip">
            <div class="quick-backfill-strip__head" @click="showPreBackfill = !showPreBackfill">
              💡 若有偏差，可点此顺手勾选错因标签（可选）
            </div>
            <div v-if="showPreBackfill" class="quick-backfill-strip__body">
              <el-select
                v-model="backfillTags"
                multiple
                placeholder="快选本次错因标签"
                style="width: 100%; margin-bottom: 8px"
              >
                <el-option
                  v-for="tag in errorTags"
                  :key="tag.code"
                  :label="tag.name"
                  :value="tag.code"
                />
              </el-select>
              <el-input
                v-model="backfillWhyWrong"
                placeholder="一句话记录哪里漏了（如：忘了检验分母不为0）"
              />
            </div>
          </div>

          <div class="self-assess__btns">
            <el-button
              type="success"
              size="large"
              :loading="submitting"
              @click="submitCurrentQuestion(true)"
            >
              <el-icon style="margin-right: 5px"><Check /></el-icon>
              ✅ 对照答案，我完全答对了
            </el-button>
            <el-button
              type="danger"
              plain
              size="large"
              :loading="submitting"
              @click="submitCurrentQuestion(false)"
            >
              <el-icon style="margin-right: 5px"><Close /></el-icon>
              ❌ 步骤或结果有误，记入错题本强化
            </el-button>
          </div>
        </div>

        <!-- ==================== INSTANT POST-SUBMIT FEEDBACK PANEL ==================== -->
        <div v-else class="feedback-panel">
          <!-- 1. Warm Encouragement + Mastery Delta + 30s Consolidation Micro-Card -->
          <EncouragementCard
            :encouragement="currentResult.encouragement"
            :consolidation-card="currentResult.consolidation_card"
            :mastery-delta="currentResult.mastery_delta"
            :auto-recorded-mistake-id="currentResult.auto_recorded_mistake_id"
          />

          <!-- 2. User Answer vs Standard Answer Strip -->
          <div class="result-compare-row">
            <div
              class="res-pill"
              :class="currentResult.is_correct ? 'res-pill--right' : 'res-pill--wrong'"
            >
              <span>{{ currentResult.is_correct ? '✅ 你的作答：' : '❌ 你的作答：' }}</span>
              <MathText :text="currentResult.user_answer || '未作答'" inline />
            </div>
            <div class="res-pill res-pill--right">
              <span>🎯 标准答案：</span>
              <MathText :text="currentResult.standard_answer || currentQuestion.answer" inline />
            </div>
          </div>

          <!-- 3. Quick 5-Second Wrong Reflection Enrichment (when answered wrong) -->
          <div v-if="!currentResult.is_correct && !postReflectionSaved" class="post-wrong-box">
            <div class="post-wrong-box__title">
              ✍️ 趁热打铁：用 5 秒钟标记这次为什么错？（将同步至错题整理本）
            </div>
            <div class="post-wrong-box__row">
              <el-select
                v-model="backfillTags"
                multiple
                placeholder="快选错因标签（如：概念混淆）"
                style="min-width: 220px"
              >
                <el-option
                  v-for="tag in errorTags"
                  :key="tag.code"
                  :label="tag.name"
                  :value="tag.code"
                />
              </el-select>
              <el-input
                v-model="backfillWhyWrong"
                placeholder="一句话提醒自己下次怎么避坑..."
                style="flex: 1"
              />
              <el-button
                type="primary"
                plain
                :loading="savingPostReflection"
                @click="savePostWrongReflection"
              >
                保存错因反思
              </el-button>
            </div>
          </div>

          <!-- 4. Detailed Step-by-Step Explanation -->
          <div class="explanation-card">
            <div class="explanation-card__head">📖 名师逐层详解</div>
            <MathText
              :text="
                currentResult.explanation ||
                currentQuestion.explanation ||
                '结合上方 30 秒核心知识点巩固微卡理解解题关键步骤。'
              "
              class="explanation-card__body"
            />
          </div>

          <!-- 5. Next Question / Finish CTA + Summon AI Agent Deep Diagnosis -->
          <div class="next-action-bar">
            <el-button
              size="large"
              class="summon-ai-btn"
              :class="{ 'summon-ai-btn--wrong': !currentResult.is_correct }"
              @click="summonAiForCurrentQuestion"
            >
              <el-icon style="margin-right: 6px"><MagicStick /></el-icon>
              🤖 召唤 AI Agent 深度拆解本题
            </el-button>

            <el-button
              type="primary"
              size="large"
              class="next-btn"
              :loading="finishing"
              @click="handleNextQuestion"
            >
              <template v-if="!isLastQuestion">
                下一题（{{ currentIndex + 2 }} / {{ session.questions.length }}）
                <el-icon style="margin-left: 6px"><ArrowRight /></el-icon>
              </template>
              <template v-else>
                <el-icon style="margin-right: 6px"><Trophy /></el-icon>
                完成本轮训练 · 查看攻克战报
              </template>
            </el-button>
          </div>
        </div>
      </div>
    </section>

    <!-- ==================== PHASE 3: SESSION SUMMARY SCREEN ==================== -->
    <section v-else-if="phase === 'summary' && finishSummary" class="summary-screen">
      <div class="summary-card sf-card">
        <div class="summary-hero">
          <div class="summary-ring-box">
            <svg width="108" height="108" viewBox="0 0 108 108">
              <circle cx="54" cy="54" r="44" fill="none" stroke="#E2E8F0" stroke-width="10" />
              <circle
                cx="54"
                cy="54"
                r="44"
                fill="none"
                stroke="#10B981"
                stroke-width="10"
                stroke-linecap="round"
                :stroke-dasharray="2 * Math.PI * 44"
                :stroke-dashoffset="summaryRingOffset"
                transform="rotate(-90 54 54)"
              />
            </svg>
            <div class="summary-ring-text">
              <strong>{{ finishSummary.accuracy.toFixed(0) }}%</strong>
              <span>本轮正确率</span>
            </div>
          </div>

          <div class="summary-hero__info">
            <div class="xp-gain-pill">🌟 本轮斩获 +{{ finishSummary.xp_earned }} XP</div>
            <h2>🎉 定向推练圆满完成！每一次思考都在加固你的知识护城河</h2>
            <div class="summary-stats-line">
              <span>共完成 <b>{{ finishSummary.answered }}/{{ finishSummary.total }}</b> 题</span>
              <span>精准答对 <b style="color: #059669">{{ finishSummary.correct }}</b> 题</span>
              <span>总耗时 <b>{{ formatDurationSec(totalElapsedSec) }}</b></span>
              <span v-if="finishSummary.new_mistakes_recorded > 0">
                自动收录待攻克错题 <b style="color: #dc2626">{{ finishSummary.new_mistakes_recorded }}</b> 道
              </span>
            </div>
          </div>
        </div>

        <!-- Newly Conquered Knowledge Points Celebration -->
        <div v-if="finishSummary.newly_conquered?.length" class="conquered-celebration">
          <div class="conquered-celebration__title">
            🏆 重大突破！以下知识点已通过复验正式攻克，成功移出优先练习清单：
          </div>
          <div class="conquered-pills">
            <span v-for="kp in finishSummary.newly_conquered" :key="kp" class="conquered-kp-pill">
              🏅 {{ kp }}（已转入 +3天 L2 记忆巩固）
            </span>
          </div>
        </div>

        <!-- AI Coach Summary -->
        <div class="coach-summary-box">
          <div class="coach-summary-box__title">🤖 AI 伴学教练复盘建议</div>
          <p class="coach-summary-box__body">{{ finishSummary.coach_summary }}</p>
          <div v-if="finishSummary.next_action" class="coach-next">
            👉 推荐下一步行动：<strong>{{ finishSummary.next_action }}</strong>
          </div>
        </div>

        <!-- Navigation Actions -->
        <div class="summary-actions">
          <el-button type="primary" size="large" @click="router.push('/clusters')">
            查看更新后的优先练习清单
          </el-button>
          <el-button type="success" plain size="large" @click="router.push('/memory')">
            查看 AI 记忆巩固时间表
          </el-button>
          <el-button plain size="large" @click="router.push('/mistakes')">
            打开错题整理本
          </el-button>
          <el-button plain size="large" :icon="RefreshRight" @click="backToConfigCockpit">
            再来一轮定向强化
          </el-button>
        </div>
      </div>
    </section>

    <!-- In-Arena AI Deep Diagnosis Drawer (keeps practice session alive!) -->
    <MistakeAiDiagnosisDrawer
      v-model="aiDiagVisible"
      :mistake-id="aiDiagMistakeId"
    />
  </div>
</template>

<style scoped>
.practice-arena {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

/* Config Cockpit */
.cockpit-hero {
  padding: 28px 30px;
}

.cockpit-pill {
  display: inline-block;
  padding: 4px 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 800;
  background: #eef2ff;
  color: #4338ca;
  margin-bottom: 10px;
}

.cockpit-hero__head h2 {
  margin: 0 0 8px;
  font-size: 22px;
  font-weight: 850;
  color: #0f172a;
}

.cockpit-hero__head p {
  margin: 0 0 22px;
  font-size: 13.8px;
  color: #64748b;
  max-width: 780px;
  line-height: 1.6;
}

.mode-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 14px;
  margin-bottom: 24px;
}

.mode-card {
  padding: 18px;
  border-radius: 16px;
  border: 2px solid #e2e8f0;
  background: #f8fafc;
  cursor: pointer;
  transition: all 0.18s ease;
}

.mode-card:hover {
  background: #ffffff;
  border-color: #a5b4fc;
}

.mode-card--active {
  background: linear-gradient(145deg, #eef2ff 0%, #ffffff 100%);
  border-color: #4f46e5;
  box-shadow: 0 12px 26px -10px rgba(79, 70, 229, 0.25);
}

.mode-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.mode-card__icon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.mode-card__badge {
  font-size: 11px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
  background: #ffffff;
  color: #475569;
  border: 1px solid #e2e8f0;
}

.mode-card__title {
  font-size: 15px;
  font-weight: 800;
  color: #0f172a;
  margin-bottom: 6px;
}

.mode-card__desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: #64748b;
}

.config-controls {
  padding: 20px;
  border-radius: 16px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  display: flex;
  flex-direction: column;
  gap: 18px;
  margin-bottom: 24px;
}

.ctrl-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ctrl-label {
  font-size: 13px;
  font-weight: 800;
  color: #334155;
}

.ctrl-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.ctrl-pill {
  padding: 8px 16px;
  border-radius: 11px;
  border: 1px solid #cbd5e1;
  background: #ffffff;
  font-size: 13px;
  font-weight: 700;
  color: #475569;
  cursor: pointer;
  transition: all 0.16s ease;
}

.ctrl-pill--active {
  background: #4f46e5;
  color: #ffffff;
  border-color: #4f46e5;
}

.cockpit-launch {
  display: flex;
  justify-content: center;
}

.launch-btn {
  min-width: 260px;
  height: 48px;
  border-radius: 14px;
  font-size: 16px;
  font-weight: 800;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border: none;
  box-shadow: 0 12px 26px -8px rgba(79, 70, 229, 0.45);
}

/* Active Arena */
.active-arena {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.arena-topbar {
  padding: 14px 20px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.arena-topbar__left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.arena-mode-chip {
  padding: 4px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 800;
  background: #eef2ff;
  color: #4338ca;
}

.arena-title {
  margin: 0;
  font-size: 17px;
  font-weight: 800;
  color: #0f172a;
}

.arena-topbar__right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.timer-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 999px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  font-size: 12.5px;
  font-weight: 700;
  color: #334155;
  font-variant-numeric: tabular-nums;
}

.timer-sep {
  opacity: 0.35;
}

.arena-reason-bar {
  padding: 12px 20px;
  background: linear-gradient(135deg, #eef2ff 0%, #f8fafc 100%);
  border-color: #c7d2fe;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.reason-banner-text {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 600;
  color: #312e81;
}

.progress-dots {
  display: flex;
  align-items: center;
  gap: 6px;
}

.p-dot {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  border: 1px solid #cbd5e1;
  background: #ffffff;
  font-size: 13px;
  font-weight: 800;
  color: #475569;
  cursor: pointer;
  transition: all 0.16s ease;
}

.p-dot--current {
  border-color: #4f46e5;
  box-shadow: 0 0 0 3px rgba(79, 70, 229, 0.2);
  color: #4f46e5;
}

.p-dot--right {
  background: #10b981;
  border-color: #10b981;
  color: #ffffff;
}

.p-dot--wrong {
  background: #ef4444;
  border-color: #ef4444;
  color: #ffffff;
}

.p-dot--pending {
  background: #f59e0b;
  border-color: #f59e0b;
  color: #ffffff;
}

.question-stage {
  padding: 24px 28px;
}

.q-meta-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-bottom: 16px;
  margin-bottom: 18px;
  border-bottom: 1px solid #f1f5f9;
}

.q-meta-bar__left,
.q-meta-bar__right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.q-index-badge {
  padding: 4px 11px;
  border-radius: 8px;
  background: #0f172a;
  color: #ffffff;
  font-size: 12.5px;
  font-weight: 800;
}

.q-type-tag,
.q-score-tag {
  font-size: 12.5px;
  font-weight: 600;
  color: #475569;
  background: #f1f5f9;
  padding: 3px 9px;
  border-radius: 7px;
}

.q-diff-stars {
  color: #f59e0b;
  font-size: 13px;
}

.match-reason-pill {
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: #ecfdf5;
  color: #047857;
  border: 1px solid #a7f3d0;
}

.source-paper-pill {
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  background: #f8fafc;
  color: #475569;
  border: 1px solid #e2e8f0;
}

.q-stem-area {
  margin-bottom: 22px;
}

.q-stem-content {
  font-size: 16.5px;
  color: #0f172a;
  line-height: 1.85;
}

.q-figures {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  margin-top: 14px;
}

.q-figure-img {
  max-height: 220px;
  max-width: 360px;
  border-radius: 12px;
  border: 1px solid #e2e8f0;
  padding: 8px;
  background: #ffffff;
}

.options-list {
  display: flex;
  flex-direction: column;
  gap: 11px;
  margin-bottom: 22px;
}

.multi-tip {
  font-size: 13px;
  font-weight: 700;
  color: #4f46e5;
  margin-bottom: 4px;
}

.opt-card {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 18px;
  border-radius: 14px;
  border: 1.5px solid #e2e8f0;
  background: #f8fafc;
  cursor: pointer;
  text-align: left;
  transition: all 0.16s ease;
}

.opt-card:hover {
  border-color: #818cf8;
  background: #ffffff;
}

.opt-key {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 800;
  font-size: 14px;
  color: #334155;
  flex-shrink: 0;
}

.opt-body {
  font-size: 15px;
  color: #1e293b;
}

.opt-card--selected {
  border-color: #4f46e5;
  background: #eef2ff;
}

.opt-card--selected .opt-key {
  background: #4f46e5;
  border-color: #4f46e5;
  color: #ffffff;
}

.opt-card--correct {
  border-color: #10b981;
  background: #ecfdf5;
}

.opt-card--correct .opt-key {
  background: #10b981;
  border-color: #10b981;
  color: #ffffff;
}

.opt-card--wrong {
  border-color: #ef4444;
  background: #fef2f2;
}

.opt-card--wrong .opt-key {
  background: #ef4444;
  border-color: #ef4444;
  color: #ffffff;
}

.opt-card--muted {
  opacity: 0.68;
}

.subjective-box {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 20px;
}

.subj-label {
  font-size: 13.5px;
  font-weight: 700;
  color: #334155;
}

.submit-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.submit-ans-btn {
  min-width: 210px;
  border-radius: 12px;
  font-weight: 800;
}

/* Self Assess Panel */
.self-assess-panel {
  margin-top: 16px;
  padding: 18px 20px;
  border-radius: 16px;
  background: #fffbeb;
  border: 1px solid #fcd34d;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.self-assess__header {
  font-size: 14.5px;
  color: #92400e;
}

.self-assess__std,
.self-assess__exp {
  padding: 12px 14px;
  border-radius: 11px;
  background: #ffffff;
  border: 1px solid #fde68a;
  font-size: 14px;
}

.std-title {
  font-size: 12.5px;
  font-weight: 800;
  color: #059669;
  margin-bottom: 4px;
}

.quick-backfill-strip {
  padding: 10px 12px;
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.75);
  border: 1px dashed #f59e0b;
}

.quick-backfill-strip__head {
  font-size: 12.5px;
  font-weight: 700;
  color: #b45309;
  cursor: pointer;
}

.quick-backfill-strip__body {
  margin-top: 10px;
}

.self-assess__btns {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

/* Feedback Panel */
.feedback-panel {
  margin-top: 18px;
  padding-top: 20px;
  border-top: 1px dashed #cbd5e1;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.result-compare-row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.res-pill {
  flex: 1;
  min-width: 220px;
  padding: 11px 15px;
  border-radius: 12px;
  font-size: 14px;
  font-weight: 700;
  display: flex;
  align-items: center;
  gap: 8px;
}

.res-pill--right {
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
  color: #065f46;
}

.res-pill--wrong {
  background: #fef2f2;
  border: 1px solid #fecaca;
  color: #991b1b;
}

.post-wrong-box {
  padding: 13px 16px;
  border-radius: 13px;
  background: #f8fafc;
  border: 1px solid #cbd5e1;
}

.post-wrong-box__title {
  font-size: 12.5px;
  font-weight: 800;
  color: #334155;
  margin-bottom: 9px;
}

.post-wrong-box__row {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.explanation-card {
  padding: 16px 18px;
  border-radius: 14px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.explanation-card__head {
  font-size: 13.5px;
  font-weight: 800;
  color: #0f172a;
  margin-bottom: 8px;
}

.explanation-card__body {
  font-size: 14px;
  color: #334155;
}

.next-action-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.summon-ai-btn {
  height: 46px;
  border-radius: 12px;
  font-weight: 800;
  background: linear-gradient(135deg, #eef2ff 0%, #f5f3ff 100%);
  border: 1px solid #a5b4fc;
  color: #4338ca;
}

.summon-ai-btn--wrong {
  background: linear-gradient(135deg, #4f46e5 0%, #7c3aed 100%);
  border: none;
  color: #ffffff;
  box-shadow: 0 8px 20px -6px rgba(79, 70, 229, 0.5);
}

.summon-ai-btn:hover {
  transform: translateY(-1px);
}

.next-btn {
  min-width: 240px;
  height: 46px;
  border-radius: 12px;
  font-size: 15px;
  font-weight: 800;
}

/* Summary Screen */
.summary-card {
  padding: 32px;
  max-width: 920px;
  margin: 0 auto;
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.summary-hero {
  display: flex;
  align-items: center;
  gap: 24px;
}

.summary-ring-box {
  position: relative;
  width: 108px;
  height: 108px;
  flex-shrink: 0;
}

.summary-ring-text {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
}

.summary-ring-text strong {
  font-size: 22px;
  font-weight: 900;
  color: #059669;
}

.summary-ring-text span {
  font-size: 11px;
  color: #64748b;
}

.xp-gain-pill {
  display: inline-block;
  padding: 4px 12px;
  border-radius: 999px;
  background: #fefce8;
  border: 1px solid #fde047;
  color: #a16207;
  font-size: 13px;
  font-weight: 800;
  margin-bottom: 8px;
}

.summary-hero__info h2 {
  margin: 0 0 10px;
  font-size: 21px;
  font-weight: 850;
  color: #0f172a;
}

.summary-stats-line {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  font-size: 14px;
  color: #475569;
}

.conquered-celebration {
  padding: 16px 20px;
  border-radius: 15px;
  background: linear-gradient(135deg, #ecfdf5 0%, #fefce8 100%);
  border: 1px solid #6ee7b7;
}

.conquered-celebration__title {
  font-size: 14px;
  font-weight: 800;
  color: #065f46;
  margin-bottom: 10px;
}

.conquered-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.conquered-kp-pill {
  padding: 5px 12px;
  border-radius: 999px;
  background: #ffffff;
  border: 1px solid #34d399;
  color: #047857;
  font-size: 13px;
  font-weight: 800;
}

.coach-summary-box {
  padding: 18px 20px;
  border-radius: 15px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.coach-summary-box__title {
  font-size: 14px;
  font-weight: 800;
  color: #4338ca;
  margin-bottom: 6px;
}

.coach-summary-box__body {
  margin: 0 0 10px;
  font-size: 14px;
  line-height: 1.65;
  color: #334155;
}

.coach-next {
  font-size: 13px;
  color: #0f172a;
}

.summary-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

@media (max-width: 1120px) {
  .mode-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 680px) {
  .mode-grid {
    grid-template-columns: 1fr;
  }
  .summary-hero {
    flex-direction: column;
    text-align: center;
  }
}
</style>
