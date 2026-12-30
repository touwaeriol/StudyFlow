<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Plus,
  Search,
  Aim,
  Medal,
  EditPen,
  Delete,
  Clock,
  Lightning,
  MagicStick,
} from '@element-plus/icons-vue'
import { mistakeApi, taxonomyApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type {
  ErrorTagDTO,
  KnowledgePointDTO,
  MistakeDTO,
  PracticeAttemptDTO,
  QuestionDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import SubjectPill from '@/components/student/SubjectPill.vue'
import MemoryBadge from '@/components/student/MemoryBadge.vue'
import MistakeCreateDialog from '@/components/student/MistakeCreateDialog.vue'
import MistakeAiDiagnosisDrawer from '@/components/student/MistakeAiDiagnosisDrawer.vue'
import {
  formatDateShort,
  formatReviewCountdown,
  getQuestionTypeLabel,
} from '@/components/student/uiHelpers'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const loading = ref(false)
const mistakes = ref<MistakeDTO[]>([])
const total = ref(0)

const errorTags = ref<ErrorTagDTO[]>([])
const knowledgePoints = ref<KnowledgePointDTO[]>([])

const filters = reactive({
  subject: (route.query.subject as string) || '',
  status: (route.query.status as string) || '',
  error_tag_code: '',
  knowledge_point_code: '',
  keyword: '',
  page: 1,
  page_size: 10,
})

const createVisible = ref(false)

// Per-Mistake AI Deep Diagnosis Drawer State
const aiDiagVisible = ref(false)
const aiDiagTarget = ref<MistakeDTO | null>(null)

// Re-verification Dialog State
const reverifyVisible = ref(false)
const reverifyTarget = ref<MistakeDTO | null>(null)
const reverifyNote = ref('')
const reverifyLoading = ref(false)
const reverifyResult = ref<{
  headline: string
  message: string
  next_review_plan: string
} | null>(null)

// Detail & Edit Drawer State
const drawerVisible = ref(false)
const drawerLoading = ref(false)
const savingEdit = ref(false)
const detailMistake = ref<MistakeDTO | null>(null)
const detailAttempts = ref<PracticeAttemptDTO[]>([])
const detailSimilar = ref<QuestionDTO[]>([])

const editForm = reactive({
  my_wrong_answer: '',
  why_wrong: '',
  error_tag_codes: [] as string[],
  knowledge_point_codes: [] as string[],
  severity: 2,
})

const filteredKpsForBar = computed(() => {
  if (!filters.subject) return knowledgePoints.value
  return knowledgePoints.value.filter((k) => k.subject === filters.subject)
})

const filteredKpsForEdit = computed(() => {
  const sub = detailMistake.value?.subject
  if (!sub) return knowledgePoints.value
  return knowledgePoints.value.filter((k) => k.subject === sub)
})

async function loadTaxonomy() {
  const [tags, kpTree] = await Promise.all([
    taxonomyApi.getErrorTags(),
    taxonomyApi.getKnowledgeTree(),
  ])
  errorTags.value = tags || []
  knowledgePoints.value = kpTree.flat || []
}

async function loadMistakes() {
  loading.value = true
  try {
    const res = await mistakeApi.list({
      subject: filters.subject || undefined,
      status: filters.status || undefined,
      error_tag_code: filters.error_tag_code || undefined,
      knowledge_point_code: filters.knowledge_point_code || undefined,
      keyword: filters.keyword.trim() || undefined,
      page: filters.page,
      page_size: filters.page_size,
    })
    mistakes.value = res.items || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function handleFilterChange() {
  filters.page = 1
  loadMistakes()
}

function setSubject(sub: string) {
  filters.subject = sub
  filters.knowledge_point_code = ''
  handleFilterChange()
}

function setStatus(st: string) {
  filters.status = st
  handleFilterChange()
}

function goSimilarPractice(m: MistakeDTO) {
  router.push({
    path: '/practice',
    query: {
      mode: 'mistake_similar',
      mistake_id: String(m.id),
      subject: m.subject,
    },
  })
}

function openReverifyDialog(m: MistakeDTO) {
  reverifyTarget.value = m
  reverifyNote.value = ''
  reverifyResult.value = null
  reverifyVisible.value = true
}

function launchLiveReverifyTest() {
  if (!reverifyTarget.value) return
  const m = reverifyTarget.value
  reverifyVisible.value = false
  router.push({
    path: '/practice',
    query: {
      mode: 'reverify',
      mistake_id: String(m.id),
      subject: m.subject,
      count: '2',
    },
  })
}

async function confirmSelfReverify() {
  if (!reverifyTarget.value) return
  if (!reverifyNote.value.trim()) {
    ElMessage.warning('请简要写一句你的复验掌握心得（如：已独立默写出公式并核对边界）')
    return
  }
  reverifyLoading.value = true
  try {
    const res = await mistakeApi.reverify(reverifyTarget.value.id, {
      passed: true,
      note: reverifyNote.value.trim(),
    })
    reverifyResult.value = {
      headline: res.encouragement?.headline || '🎉 恭喜复验达标，正式标记已攻克！',
      message:
        res.encouragement?.message ||
        '该错题已从优先练习清单移出，正式转入艾宾浩斯 L2+ 记忆巩固排期！',
      next_review_plan: res.next_review_plan || '将在 3 天后开启首次抗遗忘记忆巩固抽查',
    }
    await Promise.all([loadMistakes(), authStore.refreshProfile()])
  } finally {
    reverifyLoading.value = false
  }
}

async function openDetailDrawer(m: MistakeDTO) {
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const res = await mistakeApi.detail(m.id)
    detailMistake.value = res.mistake
    detailAttempts.value = res.attempts || []
    detailSimilar.value = res.similar_questions || []

    editForm.my_wrong_answer = res.mistake.my_wrong_answer || ''
    editForm.why_wrong = res.mistake.why_wrong || ''
    editForm.error_tag_codes = (res.mistake.error_tags || []).map((t) => t.code)
    editForm.knowledge_point_codes = (res.mistake.knowledge_points || []).map((k) => k.code)
    editForm.severity = res.mistake.severity || 2
  } finally {
    drawerLoading.value = false
  }
}

async function handleSaveReflection() {
  if (!detailMistake.value) return
  savingEdit.value = true
  try {
    const updated = await mistakeApi.update(detailMistake.value.id, {
      my_wrong_answer: editForm.my_wrong_answer.trim(),
      why_wrong: editForm.why_wrong.trim(),
      error_tag_codes: editForm.error_tag_codes,
      knowledge_point_codes: editForm.knowledge_point_codes,
      severity: editForm.severity,
    })
    detailMistake.value = updated
    ElMessage.success('错因反思与知识点标签已更新！')
    loadMistakes()
  } finally {
    savingEdit.value = false
  }
}

async function handleDeleteMistake(id: number) {
  await mistakeApi.remove(id)
  ElMessage.success('已移除该条错题记录')
  drawerVisible.value = false
  await Promise.all([loadMistakes(), authStore.refreshProfile()])
}

function openAiDiagnosis(m: MistakeDTO) {
  aiDiagTarget.value = m
  aiDiagVisible.value = true
}

async function handleAiEnriched(mistakeId: number) {
  await loadMistakes()
  if (drawerVisible.value && detailMistake.value?.id === mistakeId) {
    const refreshed = await mistakeApi.detail(mistakeId)
    detailMistake.value = refreshed.mistake
    editForm.why_wrong = refreshed.mistake.why_wrong || ''
    editForm.error_tag_codes = (refreshed.mistake.error_tags || []).map((t) => t.code)
  }
}

onMounted(() => {
  loadTaxonomy()
  loadMistakes()
})
</script>

<template>
  <div class="mistake-book-view">
    <!-- Top Filter & Action Cockpit -->
    <section class="filter-panel sf-card">
      <div class="filter-top-row">
        <!-- Subject Pills -->
        <div class="pill-tabs">
          <button
            v-for="sub in [
              { label: '全部学科', val: '' },
              { label: '⚡ 物理', val: '物理' },
              { label: '📐 数学', val: '数学' },
              { label: '📜 语文', val: '语文' },
            ]"
            :key="sub.val"
            type="button"
            class="pill-tab"
            :class="{ 'pill-tab--active': filters.subject === sub.val }"
            @click="setSubject(sub.val)"
          >
            {{ sub.label }}
          </button>
        </div>

        <!-- Status Segmented Tabs -->
        <div class="status-tabs">
          <button
            type="button"
            class="status-tab"
            :class="{ 'status-tab--active': filters.status === '' }"
            @click="setStatus('')"
          >
            全部 ({{ total }})
          </button>
          <button
            type="button"
            class="status-tab status-tab--rose"
            :class="{ 'status-tab--active': filters.status === 'unconquered' }"
            @click="setStatus('unconquered')"
          >
            🔥 待攻克 · 优先清单内
          </button>
          <button
            type="button"
            class="status-tab status-tab--emerald"
            :class="{ 'status-tab--active': filters.status === 'conquered' }"
            @click="setStatus('conquered')"
          >
            ✅ 已攻克 · 记忆巩固中
          </button>
        </div>

        <el-button type="primary" class="create-btn" @click="createVisible = true">
          <el-icon style="margin-right: 5px"><Plus /></el-icon>
          + 整理新错题
        </el-button>
      </div>

      <div class="filter-bottom-row">
        <el-select
          v-model="filters.error_tag_code"
          placeholder="按错因标签筛选"
          clearable
          style="width: 190px"
          @change="handleFilterChange"
        >
          <el-option
            v-for="tag in errorTags"
            :key="tag.code"
            :label="tag.name"
            :value="tag.code"
          />
        </el-select>

        <el-select
          v-model="filters.knowledge_point_code"
          placeholder="按关联知识点筛选"
          clearable
          filterable
          style="width: 240px"
          @change="handleFilterChange"
        >
          <el-option
            v-for="kp in filteredKpsForBar"
            :key="kp.code"
            :label="`${kp.subject} · ${kp.name}`"
            :value="kp.code"
          />
        </el-select>

        <el-input
          v-model="filters.keyword"
          placeholder="搜索题干、错因反思或真题试卷来源..."
          :prefix-icon="Search"
          clearable
          style="flex: 1; min-width: 220px"
          @keyup.enter="handleFilterChange"
          @clear="handleFilterChange"
        />

        <el-button plain @click="handleFilterChange">查询</el-button>
      </div>
    </section>

    <!-- Mistake Cards List -->
    <div v-loading="loading" class="mistake-list">
      <div v-if="!loading && !mistakes.length" class="sf-card empty-state">
        <div class="empty-state__icon">📒</div>
        <h3>当前筛选条件下暂无错题记录</h3>
        <p>每整理并攻克一道错题，都是在为期中期末考场扫清一颗暗雷！</p>
        <el-button type="primary" @click="createVisible = true">+ 立即整理第一道错题</el-button>
      </div>

      <article
        v-for="m in mistakes"
        :key="m.id"
        class="mistake-card sf-card"
        :class="{ 'mistake-card--conquered': m.status === 'conquered' }"
      >
        <!-- Top Meta Strip -->
        <div class="m-header">
          <div class="m-header__left">
            <SubjectPill :subject="m.subject" size="md" />
            <span class="paper-badge">{{ m.source_paper_title || '自主整理错题' }}</span>
            <span class="type-badge">{{ getQuestionTypeLabel(m.question_type) }}</span>
            <span class="severity-stars" :title="`重要程度 ${m.severity} 星`">
              {{ '★'.repeat(Math.max(1, m.severity || 1)) }}
            </span>
          </div>

          <div class="m-header__right">
            <span v-if="m.status === 'unconquered'" class="queue-pill queue-pill--active">
              🔥 优先练习清单内
            </span>
            <span v-else class="queue-pill queue-pill--exited">
              🏆 已攻克 · 已退出优先清单
            </span>
            <MemoryBadge :level="m.memory_level" size="md" />
            <span class="streak-pill">
              已练 {{ m.practice_count }} 次 · 连对 <b>{{ m.consecutive_correct }}</b> 次
            </span>
          </div>
        </div>

        <!-- Question Stem & Figures -->
        <div class="m-stem-box" @click="openDetailDrawer(m)">
          <MathText :text="m.question_stem" class="m-stem" />
          <div v-if="m.question_images?.length" class="m-images">
            <el-image
              v-for="(img, idx) in m.question_images"
              :key="idx"
              :src="img"
              :preview-src-list="m.question_images"
              fit="contain"
              class="m-img-thumb"
              @click.stop
            />
          </div>
        </div>

        <!-- Wrong vs Standard Answer Comparison -->
        <div class="ans-compare">
          <div class="ans-box ans-box--wrong">
            <span class="ans-box__tag">❌ 我的错解</span>
            <MathText :text="m.my_wrong_answer || '未填写'" inline class="ans-box__val" />
          </div>
          <div class="ans-box ans-box--right">
            <span class="ans-box__tag">✅ 正确答案</span>
            <MathText :text="m.standard_answer" inline class="ans-box__val" />
          </div>
        </div>

        <!-- Why Wrong Reflection Quote -->
        <div class="why-wrong-box">
          <div class="why-wrong-box__label">💡 为什么错（错因深度反思）</div>
          <div class="why-wrong-box__content">
            {{ m.why_wrong || '点击右侧「详情 / 编辑反思」补充当时的思维误区吧！' }}
          </div>
        </div>

        <!-- Tags & Action Footer -->
        <div class="m-footer">
          <div class="m-tags">
            <span
              v-for="tag in m.error_tags"
              :key="tag.code"
              class="err-pill"
              :style="{
                color: tag.color || '#EF4444',
                backgroundColor: `${tag.color || '#EF4444'}14`,
                borderColor: `${tag.color || '#EF4444'}40`,
              }"
            >
              🏷️ {{ tag.name }}
            </span>

            <span v-for="kp in m.knowledge_points" :key="kp.code" class="kp-pill">
              🧭 {{ kp.name }}
            </span>

            <span v-if="m.next_review_at" class="review-time-pill">
              <el-icon><Clock /></el-icon>
              {{ formatReviewCountdown(m.next_review_at).text }}
            </span>
          </div>

          <div class="m-actions">
            <el-button class="ai-diag-btn" size="default" @click="openAiDiagnosis(m)">
              <el-icon style="margin-right: 4px"><MagicStick /></el-icon>
              🤖 AI 深度拆解
            </el-button>

            <el-button type="primary" size="default" @click="goSimilarPractice(m)">
              <el-icon style="margin-right: 4px"><Aim /></el-icon>
              🎯 同类真题推练
            </el-button>

            <el-button
              v-if="m.status === 'unconquered'"
              type="success"
              plain
              size="default"
              @click="openReverifyDialog(m)"
            >
              <el-icon style="margin-right: 4px"><Medal /></el-icon>
              🏅 复验标记攻克
            </el-button>

            <el-button plain size="default" @click="openDetailDrawer(m)">
              <el-icon style="margin-right: 4px"><EditPen /></el-icon>
              详情 / 编辑反思
            </el-button>
          </div>
        </div>
      </article>

      <!-- Pagination -->
      <div v-if="total > filters.page_size" class="pagination-row">
        <el-pagination
          v-model:current-page="filters.page"
          :page-size="filters.page_size"
          :total="total"
          layout="total, prev, pager, next"
          background
          @current-change="loadMistakes"
        />
      </div>
    </div>

    <!-- Create Mistake Modal -->
    <MistakeCreateDialog
      v-model="createVisible"
      :error-tags="errorTags"
      :knowledge-points="knowledgePoints"
      @created="loadMistakes"
    />

    <!-- Re-verification Dialog -->
    <el-dialog
      v-model="reverifyVisible"
      title="🏅 错题复验攻克 · 退出优先练习清单"
      width="560px"
      destroy-on-close
    >
      <template v-if="reverifyTarget && !reverifyResult">
        <div class="reverify-intro">
          <div class="reverify-intro__head">
            <SubjectPill :subject="reverifyTarget.subject" size="sm" />
            <span class="reverify-intro__paper">{{ reverifyTarget.source_paper_title }}</span>
          </div>
          <MathText :text="reverifyTarget.question_stem" class="reverify-intro__stem" />
        </div>

        <div class="reverify-mode-card reverify-mode-card--recommended">
          <div class="reverify-mode-card__title">🚀 方式一：2道同类北京真题实战复验（强烈推荐）</div>
          <p class="reverify-mode-card__desc">
            系统自动抽取 2 道同知识点变式真题进行闭卷测试，避免“背下原题答案 ABCD”。全部答对后自动标记已攻克！
          </p>
          <el-button type="primary" @click="launchLiveReverifyTest">
            <el-icon style="margin-right: 4px"><Lightning /></el-icon>
            开启 2 题实战变式复验挑战
          </el-button>
        </div>

        <div class="reverify-mode-card">
          <div class="reverify-mode-card__title">✍️ 方式二：草稿纸独立重做通过 · 填写心得直接攻克</div>
          <p class="reverify-mode-card__desc">
            确认已能遮住答案独立推导全过程，记录你的防错口诀或突破心得后移出优先清单，转入 +3天 L2 记忆巩固。
          </p>
          <el-input
            v-model="reverifyNote"
            type="textarea"
            :rows="2"
            placeholder="填写复验心得，例如：已能独立画出凹透镜撤去前后的光路对比图，明确像距变短！"
            style="margin-bottom: 10px"
          />
          <el-button type="success" :loading="reverifyLoading" @click="confirmSelfReverify">
            确认复验通过 · 标记已攻克并移出优先清单
          </el-button>
        </div>
      </template>

      <template v-else-if="reverifyResult">
        <div class="reverify-celebrate">
          <div class="reverify-celebrate__icon">🏆</div>
          <h3>{{ reverifyResult.headline }}</h3>
          <p>{{ reverifyResult.message }}</p>
          <div class="reverify-celebrate__plan">⏰ 记忆巩固排期：{{ reverifyResult.next_review_plan }}</div>
          <el-button type="primary" style="margin-top: 16px" @click="reverifyVisible = false">
            太棒了，继续保持！
          </el-button>
        </div>
      </template>
    </el-dialog>

    <!-- Rich Mistake Detail & Reflection Edit Drawer -->
    <el-drawer
      v-model="drawerVisible"
      title="📖 错题深度剖析与反思档案"
      size="620px"
      destroy-on-close
    >
      <div v-if="drawerLoading" style="padding: 20px">
        <el-skeleton :rows="10" animated />
      </div>

      <div v-else-if="detailMistake" class="drawer-body">
        <!-- Stem & Options -->
        <div class="drawer-section">
          <div class="drawer-badges">
            <SubjectPill :subject="detailMistake.subject" size="md" />
            <MemoryBadge :level="detailMistake.memory_level" />
            <span class="paper-badge">{{ detailMistake.source_paper_title }}</span>
            <el-button
              size="small"
              class="ai-diag-btn"
              style="margin-left: auto"
              @click="openAiDiagnosis(detailMistake)"
            >
              🤖 AI 深度拆解与组变式包
            </el-button>
          </div>

          <MathText :text="detailMistake.question_stem" class="drawer-stem" />

          <div v-if="detailMistake.question_images?.length" class="m-images" style="margin-top: 10px">
            <el-image
              v-for="(img, i) in detailMistake.question_images"
              :key="i"
              :src="img"
              :preview-src-list="detailMistake.question_images"
              fit="contain"
              class="m-img-thumb"
            />
          </div>

          <div v-if="detailMistake.question_options?.length" class="drawer-options">
            <div v-for="(opt, idx) in detailMistake.question_options" :key="idx" class="drawer-opt">
              <MathText :text="opt" inline />
            </div>
          </div>
        </div>

        <!-- Explanation & Consolidation Mnemonic -->
        <div class="drawer-section drawer-section--explain">
          <div class="sec-heading">📐 标准答案与名师详解</div>
          <div class="std-ans-line">
            正确答案：<MathText :text="detailMistake.standard_answer" inline />
          </div>
          <MathText
            :text="detailMistake.explanation || '暂无详细文字解析'"
            class="explain-text"
          />

          <div
            v-if="detailMistake.consolidation_tip || detailMistake.knowledge_points?.length"
            class="kp-tips-stack"
          >
            <div v-if="detailMistake.consolidation_tip" class="tip-callout">
              <strong>⚡ 避坑口诀：</strong>
              <MathText :text="detailMistake.consolidation_tip" inline />
            </div>
            <div
              v-for="kp in detailMistake.knowledge_points"
              :key="kp.code"
              class="kp-mini-card"
            >
              <div class="kp-mini-card__name">🧭 {{ kp.name }}（{{ kp.chapter }}）</div>
              <div v-if="kp.formula_tip" class="kp-mini-card__line">
                <b>规律：</b><MathText :text="kp.formula_tip" inline />
              </div>
              <div v-if="kp.pitfall_tip" class="kp-mini-card__line">
                <b>易错点：</b><MathText :text="kp.pitfall_tip" inline />
              </div>
            </div>
          </div>
        </div>

        <!-- Editable Reflection Form -->
        <div class="drawer-section">
          <div class="sec-heading">✍️ 编辑我的错解与错因反思</div>
          <div class="edit-stack">
            <div>
              <label class="e-lbl">我的错解</label>
              <el-input v-model="editForm.my_wrong_answer" />
            </div>
            <div>
              <label class="e-lbl">为什么错（错因反思）</label>
              <el-input v-model="editForm.why_wrong" type="textarea" :rows="3" />
            </div>
            <div>
              <label class="e-lbl">错因标签</label>
              <el-select v-model="editForm.error_tag_codes" multiple style="width: 100%">
                <el-option
                  v-for="tag in errorTags"
                  :key="tag.code"
                  :label="tag.name"
                  :value="tag.code"
                />
              </el-select>
            </div>
            <div>
              <label class="e-lbl">关联知识点</label>
              <el-select
                v-model="editForm.knowledge_point_codes"
                multiple
                filterable
                style="width: 100%"
              >
                <el-option
                  v-for="kp in filteredKpsForEdit"
                  :key="kp.code"
                  :label="kp.name"
                  :value="kp.code"
                />
              </el-select>
            </div>
            <div class="edit-actions">
              <el-button type="primary" :loading="savingEdit" @click="handleSaveReflection">
                保存反思更新
              </el-button>
              <el-popconfirm
                title="确定从错题本中删除这条记录吗？"
                @confirm="handleDeleteMistake(detailMistake.id)"
              >
                <template #reference>
                  <el-button type="danger" plain :icon="Delete">删除错题</el-button>
                </template>
              </el-popconfirm>
            </div>
          </div>
        </div>

        <!-- Practice Attempts Timeline -->
        <div class="drawer-section">
          <div class="sec-heading">⏱️ 历次推练与复验轨迹 ({{ detailAttempts.length }})</div>
          <div v-if="!detailAttempts.length" class="mini-hint">暂无针对该题的推练记录</div>
          <el-timeline v-else style="padding-left: 4px; margin-top: 10px">
            <el-timeline-item
              v-for="att in detailAttempts"
              :key="att.id"
              :type="att.is_correct ? 'success' : 'danger'"
              :timestamp="formatDateShort(att.created_at)"
            >
              <div class="att-row">
                <span :class="att.is_correct ? 'att-pass' : 'att-fail'">
                  {{ att.is_correct ? '✅ 答对' : '❌ 答错' }}
                </span>
                <span>作答：{{ att.user_answer || '未填' }}</span>
                <span>耗时 {{ att.time_spent_sec }}s</span>
              </div>
            </el-timeline-item>
          </el-timeline>
        </div>

        <!-- Similar True Questions -->
        <div v-if="detailSimilar.length" class="drawer-section">
          <div class="sec-heading-row">
            <span class="sec-heading">🎯 同类北京真题推荐 ({{ detailSimilar.length }})</span>
            <el-button
              type="primary"
              size="small"
              @click="
                drawerVisible = false;
                goSimilarPractice(detailMistake);
              "
            >
              一键推练同类题
            </el-button>
          </div>
          <div class="similar-list">
            <div v-for="sq in detailSimilar" :key="sq.id" class="similar-card">
              <div class="similar-card__paper">{{ sq.source_paper_title }}</div>
              <MathText :text="sq.stem" class="similar-card__stem" />
            </div>
          </div>
        </div>
      </div>
    </el-drawer>

    <!-- Per-Mistake AI Agent Deep Diagnosis Drawer -->
    <MistakeAiDiagnosisDrawer
      v-model="aiDiagVisible"
      :mistake="aiDiagTarget"
      @enriched="handleAiEnriched"
    />
  </div>
</template>

<style scoped>
.mistake-book-view {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.filter-panel {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.filter-top-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.pill-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.pill-tab {
  padding: 7px 15px;
  border-radius: 999px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  font-size: 13px;
  font-weight: 700;
  color: #475569;
  cursor: pointer;
  transition: all 0.16s ease;
}

.pill-tab--active {
  background: #4f46e5;
  color: #ffffff;
  border-color: #4f46e5;
  box-shadow: 0 6px 14px -4px rgba(79, 70, 229, 0.4);
}

.status-tabs {
  display: inline-flex;
  background: #f1f5f9;
  padding: 3px;
  border-radius: 11px;
  gap: 3px;
}

.status-tab {
  padding: 6px 13px;
  border-radius: 9px;
  border: none;
  background: transparent;
  font-size: 12.5px;
  font-weight: 700;
  color: #64748b;
  cursor: pointer;
}

.status-tab--active {
  background: #ffffff;
  color: #0f172a;
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.07);
}

.status-tab--rose.status-tab--active {
  color: #dc2626;
}

.status-tab--emerald.status-tab--active {
  color: #059669;
}

.create-btn {
  border-radius: 11px;
  font-weight: 700;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border: none;
}

.filter-bottom-row {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.mistake-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.mistake-card {
  padding: 20px 22px;
  border-left: 4px solid #ef4444;
}

.mistake-card--conquered {
  border-left-color: #10b981;
}

.m-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.m-header__left,
.m-header__right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.paper-badge {
  font-size: 12px;
  font-weight: 600;
  color: #475569;
  background: #f1f5f9;
  padding: 3px 10px;
  border-radius: 999px;
}

.type-badge {
  font-size: 12px;
  color: #64748b;
}

.severity-stars {
  color: #f59e0b;
  font-size: 13px;
  letter-spacing: 1px;
}

.queue-pill {
  font-size: 12px;
  font-weight: 700;
  padding: 3px 10px;
  border-radius: 999px;
}

.queue-pill--active {
  background: #fef2f2;
  color: #dc2626;
  border: 1px solid #fecaca;
}

.queue-pill--exited {
  background: #ecfdf5;
  color: #059669;
  border: 1px solid #a7f3d0;
}

.streak-pill {
  font-size: 12px;
  color: #475569;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  padding: 3px 10px;
  border-radius: 999px;
}

.m-stem-box {
  cursor: pointer;
  margin-bottom: 14px;
}

.m-stem {
  font-size: 15px;
  color: #0f172a;
}

.m-images {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 8px;
}

.m-img-thumb {
  max-height: 130px;
  max-width: 220px;
  border-radius: 10px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  padding: 4px;
}

.ans-compare {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  margin-bottom: 12px;
}

.ans-box {
  padding: 10px 14px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13.5px;
}

.ans-box--wrong {
  background: #fef2f2;
  border: 1px solid #fecaca;
  color: #991b1b;
}

.ans-box--right {
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
  color: #065f46;
}

.ans-box__tag {
  font-size: 12px;
  font-weight: 800;
  flex-shrink: 0;
}

.ans-box__val {
  font-weight: 700;
}

.why-wrong-box {
  padding: 12px 15px;
  border-radius: 12px;
  background: linear-gradient(135deg, #fffbeb 0%, #fefce8 100%);
  border-left: 3px solid #f59e0b;
  margin-bottom: 14px;
}

.why-wrong-box__label {
  font-size: 12px;
  font-weight: 800;
  color: #b45309;
  margin-bottom: 3px;
}

.why-wrong-box__content {
  font-size: 13.5px;
  color: #334155;
  line-height: 1.6;
}

.m-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 12px;
  border-top: 1px dashed #e2e8f0;
}

.m-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
}

.err-pill {
  font-size: 12px;
  font-weight: 700;
  padding: 3px 10px;
  border-radius: 999px;
  border: 1px solid;
}

.kp-pill {
  font-size: 12px;
  font-weight: 600;
  padding: 3px 10px;
  border-radius: 999px;
  background: #eef2ff;
  color: #4338ca;
  border: 1px solid #c7d2fe;
}

.review-time-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #64748b;
}

.m-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.ai-diag-btn {
  background: linear-gradient(135deg, #eef2ff 0%, #f5f3ff 100%);
  border-color: #a5b4fc;
  color: #4338ca;
  font-weight: 800;
}

.ai-diag-btn:hover {
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border-color: #4f46e5;
  color: #ffffff;
}

.pagination-row {
  display: flex;
  justify-content: center;
  padding-top: 8px;
}

.empty-state {
  padding: 52px 24px;
  text-align: center;
}

.empty-state__icon {
  font-size: 42px;
  margin-bottom: 8px;
}

.empty-state h3 {
  margin: 0 0 6px;
  font-size: 17px;
}

.empty-state p {
  margin: 0 0 18px;
  color: #64748b;
  font-size: 13.5px;
}

/* Re-verification Modal */
.reverify-intro {
  padding: 12px 14px;
  background: #f8fafc;
  border-radius: 12px;
  border: 1px solid #e2e8f0;
  margin-bottom: 14px;
}

.reverify-intro__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.reverify-intro__paper {
  font-size: 12px;
  color: #64748b;
}

.reverify-intro__stem {
  font-size: 13.5px;
  color: #1e293b;
}

.reverify-mode-card {
  padding: 14px 16px;
  border-radius: 14px;
  border: 1px solid #e2e8f0;
  margin-bottom: 12px;
}

.reverify-mode-card--recommended {
  background: linear-gradient(135deg, #eef2ff 0%, #f5f3ff 100%);
  border-color: #a5b4fc;
}

.reverify-mode-card__title {
  font-size: 14px;
  font-weight: 800;
  color: #0f172a;
  margin-bottom: 5px;
}

.reverify-mode-card__desc {
  margin: 0 0 11px;
  font-size: 12.5px;
  color: #475569;
  line-height: 1.55;
}

.reverify-celebrate {
  text-align: center;
  padding: 16px 12px;
}

.reverify-celebrate__icon {
  font-size: 48px;
  margin-bottom: 8px;
}

.reverify-celebrate h3 {
  margin: 0 0 8px;
  color: #065f46;
  font-size: 19px;
}

.reverify-celebrate p {
  margin: 0 0 12px;
  color: #334155;
  line-height: 1.6;
}

.reverify-celebrate__plan {
  display: inline-block;
  padding: 6px 14px;
  border-radius: 999px;
  background: #ecfdf5;
  color: #047857;
  font-weight: 700;
  font-size: 13px;
}

/* Detail Drawer */
.drawer-body {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.drawer-section {
  padding: 16px;
  border-radius: 14px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.drawer-section--explain {
  background: #ffffff;
  border-color: #c7d2fe;
}

.drawer-badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.drawer-stem {
  font-size: 15px;
  color: #0f172a;
}

.drawer-options {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.drawer-opt {
  padding: 8px 12px;
  border-radius: 9px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  font-size: 13.5px;
}

.sec-heading {
  font-size: 14px;
  font-weight: 800;
  color: #0f172a;
  margin-bottom: 10px;
}

.sec-heading-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.sec-heading-row .sec-heading {
  margin-bottom: 0;
}

.std-ans-line {
  font-size: 14px;
  font-weight: 800;
  color: #059669;
  margin-bottom: 8px;
}

.explain-text {
  font-size: 13.5px;
  color: #334155;
}

.kp-tips-stack {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.tip-callout {
  padding: 10px 12px;
  border-radius: 10px;
  background: #fffbeb;
  border: 1px solid #fde68a;
  font-size: 13px;
  color: #92400e;
}

.kp-mini-card {
  padding: 10px 12px;
  border-radius: 10px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  font-size: 12.5px;
}

.kp-mini-card__name {
  font-weight: 800;
  color: #3730a3;
  margin-bottom: 4px;
}

.kp-mini-card__line {
  color: #475569;
  margin-top: 2px;
}

.edit-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.e-lbl {
  display: block;
  font-size: 12px;
  font-weight: 700;
  color: #475569;
  margin-bottom: 4px;
}

.edit-actions {
  display: flex;
  justify-content: space-between;
  margin-top: 6px;
}

.att-row {
  display: flex;
  gap: 12px;
  font-size: 13px;
  color: #475569;
}

.att-pass {
  font-weight: 700;
  color: #059669;
}

.att-fail {
  font-weight: 700;
  color: #dc2626;
}

.similar-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.similar-card {
  padding: 10px 12px;
  border-radius: 10px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
}

.similar-card__paper {
  font-size: 11.5px;
  font-weight: 700;
  color: #6366f1;
  margin-bottom: 4px;
}

.similar-card__stem {
  font-size: 13px;
  color: #334155;
}

.mini-hint {
  font-size: 12.5px;
  color: #94a3b8;
}

@media (max-width: 768px) {
  .ans-compare {
    grid-template-columns: 1fr;
  }
}
</style>
