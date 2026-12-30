<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  Search,
  Collection,
  Reading,
  Aim,
  Notebook,
  EditPen,
  View,
} from '@element-plus/icons-vue'
import { bankApi, taxonomyApi } from '@/api'
import type {
  ErrorTagDTO,
  ExamPaperDTO,
  KnowledgePointDTO,
  QuestionDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import SubjectPill from '@/components/student/SubjectPill.vue'
import MistakeCreateDialog from '@/components/student/MistakeCreateDialog.vue'
import {
  extractOptionKey,
  getQuestionTypeLabel,
  stripOptionPrefix,
} from '@/components/student/uiHelpers'

const router = useRouter()

const activeView = ref<'papers' | 'questions'>('papers')

// Taxonomy
const errorTags = ref<ErrorTagDTO[]>([])
const knowledgePoints = ref<KnowledgePointDTO[]>([])

// Tab 1: Papers State
const papersLoading = ref(false)
const paperSubject = ref('')
const paperKeyword = ref('')
const papers = ref<ExamPaperDTO[]>([])

// Full Paper Browse Drawer
const paperDrawerVisible = ref(false)
const paperDrawerLoading = ref(false)
const activePaperDetail = ref<{ paper: ExamPaperDTO; questions: QuestionDTO[] } | null>(null)
const drawerExpandedIds = ref<Record<number, boolean>>({})

// Tab 2: Questions Search State
const questionsLoading = ref(false)
const questions = ref<QuestionDTO[]>([])
const questionTotal = ref(0)
const qFilters = reactive({
  subject: '',
  question_type: '',
  knowledge_point_code: '',
  error_tag_code: '',
  difficulty: undefined as number | undefined,
  keyword: '',
  page: 1,
  page_size: 10,
})

// Inline Trial & Answer Collapse State per question ID
const expandedAnswerIds = ref<Record<number, boolean>>({})
const inlineTrialOpenIds = ref<Record<number, boolean>>({})
const inlineTrialInputs = ref<Record<number, string>>({})
const inlineTrialChecked = ref<Record<number, 'correct' | 'wrong' | null>>({})

// Collect to Mistake Book Modal
const collectVisible = ref(false)
const collectTarget = ref<QuestionDTO | null>(null)

const filteredPapers = computed(() => {
  const kw = paperKeyword.value.trim().toLowerCase()
  if (!kw) return papers.value
  return papers.value.filter(
    (p) =>
      p.title.toLowerCase().includes(kw) ||
      (p.school || '').toLowerCase().includes(kw) ||
      (p.district || '').toLowerCase().includes(kw) ||
      (p.paper_type || '').toLowerCase().includes(kw)
  )
})

const filteredKps = computed(() => {
  if (!qFilters.subject) return knowledgePoints.value
  return knowledgePoints.value.filter((k) => k.subject === qFilters.subject)
})

async function loadTaxonomy() {
  const [tags, kpTree] = await Promise.all([
    taxonomyApi.getErrorTags(),
    taxonomyApi.getKnowledgeTree(),
  ])
  errorTags.value = tags || []
  knowledgePoints.value = kpTree.flat || []
}

async function loadPapers() {
  papersLoading.value = true
  try {
    papers.value = (await bankApi.listPapers(paperSubject.value || undefined)) || []
  } finally {
    papersLoading.value = false
  }
}

async function loadQuestions() {
  questionsLoading.value = true
  try {
    const res = await bankApi.listQuestions({
      subject: qFilters.subject || undefined,
      question_type: qFilters.question_type || undefined,
      knowledge_point_code: qFilters.knowledge_point_code || undefined,
      error_tag_code: qFilters.error_tag_code || undefined,
      difficulty: qFilters.difficulty || undefined,
      keyword: qFilters.keyword.trim() || undefined,
      page: qFilters.page,
      page_size: qFilters.page_size,
    })
    questions.value = res.items || []
    questionTotal.value = res.total || 0
  } finally {
    questionsLoading.value = false
  }
}

function selectPaperSubject(sub: string) {
  paperSubject.value = sub
  loadPapers()
}

function handleQuestionFilterChange() {
  qFilters.page = 1
  loadQuestions()
}

function selectQuestionSubject(sub: string) {
  qFilters.subject = sub
  qFilters.knowledge_point_code = ''
  handleQuestionFilterChange()
}

async function openPaperDrawer(paper: ExamPaperDTO) {
  paperDrawerVisible.value = true
  paperDrawerLoading.value = true
  drawerExpandedIds.value = {}
  try {
    activePaperDetail.value = await bankApi.getPaper(paper.id)
  } finally {
    paperDrawerLoading.value = false
  }
}

function startPaperDrill(paper: ExamPaperDTO) {
  router.push({
    path: '/practice',
    query: {
      mode: 'paper_drill',
      paper_id: String(paper.id),
      subject: paper.subject,
    },
  })
}

function toggleAnswer(qId: number) {
  expandedAnswerIds.value[qId] = !expandedAnswerIds.value[qId]
}

function toggleInlineTrial(q: QuestionDTO) {
  inlineTrialOpenIds.value[q.id] = !inlineTrialOpenIds.value[q.id]
  if (!inlineTrialInputs.value[q.id]) {
    inlineTrialInputs.value[q.id] = ''
  }
}

function pickInlineChoice(q: QuestionDTO, key: string) {
  if (q.question_type === 'single_choice') {
    inlineTrialInputs.value[q.id] = key
    checkInlineAnswer(q)
  } else {
    const current = (inlineTrialInputs.value[q.id] || '').split('').filter(Boolean)
    const idx = current.indexOf(key)
    if (idx >= 0) current.splice(idx, 1)
    else current.push(key)
    inlineTrialInputs.value[q.id] = current.sort().join('')
    inlineTrialChecked.value[q.id] = null
  }
}

function checkInlineAnswer(q: QuestionDTO) {
  const userAns = (inlineTrialInputs.value[q.id] || '').trim().toUpperCase()
  const stdAns = (q.answer || '').trim().toUpperCase()
  if (!userAns) return
  const matched = userAns === stdAns
  inlineTrialChecked.value[q.id] = matched ? 'correct' : 'wrong'
  expandedAnswerIds.value[q.id] = true
}

function openCollectModal(q: QuestionDTO) {
  collectTarget.value = q
  collectVisible.value = true
}

onMounted(() => {
  loadTaxonomy()
  loadPapers()
  loadQuestions()
})
</script>

<template>
  <div class="bank-view">
    <!-- Top Hero & View Switcher -->
    <section class="bank-hero sf-card">
      <div class="bank-hero__left">
        <span class="bank-badge">🏛️ 北京初二（八年级上）精品真题资源舱</span>
        <h2>理工附分 · 十一学校 · 海淀 · 东城 · 西城 · 朝阳名校真题馆</h2>
        <p>
          全库结构化拆解知识点、高频易错点与 30 秒避坑口诀，支持整卷检阅、套卷抽题演练、在线试做与一键收入错题本。
        </p>
      </div>

      <div class="view-switcher">
        <button
          type="button"
          class="vs-btn"
          :class="{ 'vs-btn--active': activeView === 'papers' }"
          @click="activeView = 'papers'"
        >
          <el-icon><Collection /></el-icon>
          <span>名校真题套卷馆 ({{ papers.length }})</span>
        </button>
        <button
          type="button"
          class="vs-btn"
          :class="{ 'vs-btn--active': activeView === 'questions' }"
          @click="activeView = 'questions'"
        >
          <el-icon><Search /></el-icon>
          <span>真题分类检索库 ({{ questionTotal }})</span>
        </button>
      </div>
    </section>

    <!-- ==================== VIEW 1: EXAM PAPERS GALLERY ==================== -->
    <section v-if="activeView === 'papers'" class="papers-section">
      <div class="sf-card filter-strip">
        <div class="sub-pills">
          <button
            v-for="sub in [
              { label: '全部套卷', val: '' },
              { label: '⚡ 物理真题卷', val: '物理' },
              { label: '📐 数学真题卷', val: '数学' },
              { label: '📜 语文真题卷', val: '语文' },
            ]"
            :key="sub.val"
            type="button"
            class="sub-pill"
            :class="{ 'sub-pill--active': paperSubject === sub.val }"
            @click="selectPaperSubject(sub.val)"
          >
            {{ sub.label }}
          </button>
        </div>

        <el-input
          v-model="paperKeyword"
          placeholder="搜索学校、城区或卷名（如：理工附分、十一、海淀、期中…）"
          :prefix-icon="Search"
          clearable
          style="max-width: 360px"
        />
      </div>

      <div v-loading="papersLoading" class="papers-grid">
        <div
          v-for="paper in filteredPapers"
          :key="paper.id"
          class="paper-card sf-card sf-card-hover"
        >
          <div class="paper-card__top">
            <div class="paper-card__tags">
              <SubjectPill :subject="paper.subject" size="sm" />
              <span v-if="paper.district" class="meta-chip">{{ paper.district }}</span>
              <span v-if="paper.school" class="meta-chip meta-chip--school">{{ paper.school }}</span>
              <span v-if="paper.paper_type" class="meta-chip">{{ paper.paper_type }}</span>
            </div>
            <span v-if="paper.has_official_answer" class="official-badge">✅ 含官方答案精析</span>
          </div>

          <h3 class="paper-card__title">{{ paper.title }}</h3>
          <p class="paper-card__summary">
            {{ paper.summary || '涵盖北京初二核心高频考点与易错变式题型，适合定向查漏补缺。' }}
          </p>

          <div class="paper-card__footer">
            <span class="q-cnt-pill">📄 收录 {{ paper.question_count }} 道结构化真题</span>

            <div class="paper-card__btns">
              <el-button size="small" plain @click="openPaperDrawer(paper)">
                <el-icon style="margin-right: 4px"><Reading /></el-icon>
                整卷浏览
              </el-button>
              <el-button size="small" type="primary" @click="startPaperDrill(paper)">
                <el-icon style="margin-right: 4px"><Aim /></el-icon>
                套卷抽题演练
              </el-button>
            </div>
          </div>
        </div>
      </div>

      <div v-if="!papersLoading && !filteredPapers.length" class="sf-card empty-box">
        未找到匹配的真题套卷，请尝试调整学科或关键词。
      </div>
    </section>

    <!-- ==================== VIEW 2: CATEGORIZED QUESTION SEARCH ==================== -->
    <section v-else class="questions-section">
      <div class="sf-card q-filter-panel">
        <div class="sub-pills">
          <button
            v-for="sub in [
              { label: '全部学科', val: '' },
              { label: '⚡ 物理', val: '物理' },
              { label: '📐 数学', val: '数学' },
              { label: '📜 语文', val: '语文' },
            ]"
            :key="sub.val"
            type="button"
            class="sub-pill"
            :class="{ 'sub-pill--active': qFilters.subject === sub.val }"
            @click="selectQuestionSubject(sub.val)"
          >
            {{ sub.label }}
          </button>
        </div>

        <div class="q-filter-controls">
          <el-select
            v-model="qFilters.question_type"
            placeholder="全部题型"
            clearable
            style="width: 140px"
            @change="handleQuestionFilterChange"
          >
            <el-option label="单选题" value="single_choice" />
            <el-option label="多选题" value="multi_choice" />
            <el-option label="填空题" value="fill_blank" />
            <el-option label="综合解答题" value="short_answer" />
          </el-select>

          <el-select
            v-model="qFilters.knowledge_point_code"
            placeholder="按知识点检索"
            clearable
            filterable
            style="width: 220px"
            @change="handleQuestionFilterChange"
          >
            <el-option
              v-for="kp in filteredKps"
              :key="kp.code"
              :label="`${kp.subject} · ${kp.name}`"
              :value="kp.code"
            />
          </el-select>

          <el-select
            v-model="qFilters.error_tag_code"
            placeholder="按易错陷阱检索"
            clearable
            style="width: 175px"
            @change="handleQuestionFilterChange"
          >
            <el-option
              v-for="tag in errorTags"
              :key="tag.code"
              :label="tag.name"
              :value="tag.code"
            />
          </el-select>

          <el-select
            v-model="qFilters.difficulty"
            placeholder="难度星级"
            clearable
            style="width: 130px"
            @change="handleQuestionFilterChange"
          >
            <el-option v-for="d in [1, 2, 3, 4, 5]" :key="d" :label="`${d} 星难度`" :value="d" />
          </el-select>

          <el-input
            v-model="qFilters.keyword"
            placeholder="搜索真题题干或考点关键词..."
            :prefix-icon="Search"
            clearable
            style="flex: 1; min-width: 200px"
            @keyup.enter="handleQuestionFilterChange"
            @clear="handleQuestionFilterChange"
          />
        </div>
      </div>

      <!-- Questions Cards List -->
      <div v-loading="questionsLoading" class="q-cards-list">
        <article v-for="q in questions" :key="q.id" class="q-bank-card sf-card">
          <div class="q-bank-card__top">
            <div class="q-bank-card__badges">
              <SubjectPill :subject="q.subject" size="sm" />
              <span class="type-pill">{{ getQuestionTypeLabel(q.question_type) }}</span>
              <span class="diff-stars">{{ '★'.repeat(Math.max(1, q.difficulty || 3)) }}</span>
              <span class="paper-source">🏛️ {{ q.source_paper_title }}</span>
            </div>

            <div class="q-bank-card__kps">
              <span v-for="kp in q.knowledge_points" :key="kp.code" class="kp-tag">
                🧭 {{ kp.name }}
              </span>
              <span
                v-for="et in q.prone_error_tags"
                :key="et.code"
                class="prone-tag"
                :style="{
                  color: et.color || '#EF4444',
                  backgroundColor: `${et.color || '#EF4444'}14`,
                }"
              >
                ⚠️ 易犯：{{ et.name }}
              </span>
            </div>
          </div>

          <MathText :text="q.stem" class="q-bank-card__stem" />

          <div v-if="q.images?.length" class="q-bank-images">
            <el-image
              v-for="(img, idx) in q.images"
              :key="idx"
              :src="img"
              :preview-src-list="q.images"
              fit="contain"
              class="q-bank-img"
            />
          </div>

          <div v-if="q.options?.length" class="q-bank-options">
            <div v-for="(opt, idx) in q.options" :key="idx" class="q-bank-opt">
              <span class="q-bank-opt__key">{{ extractOptionKey(opt, idx) }}.</span>
              <MathText :text="stripOptionPrefix(opt)" inline />
            </div>
          </div>

          <!-- Quick Inline Trial Box -->
          <div v-if="inlineTrialOpenIds[q.id]" class="inline-trial-box">
            <div class="inline-trial__row">
              <span class="inline-trial__lbl">✍️ 在线快速试做：</span>

              <template
                v-if="q.question_type === 'single_choice' || q.question_type === 'multi_choice'"
              >
                <div class="trial-opt-btns">
                  <button
                    v-for="(opt, idx) in q.options"
                    :key="idx"
                    type="button"
                    class="trial-opt-btn"
                    :class="{
                      'trial-opt-btn--picked': (inlineTrialInputs[q.id] || '').includes(
                        extractOptionKey(opt, idx)
                      ),
                    }"
                    @click="pickInlineChoice(q, extractOptionKey(opt, idx))"
                  >
                    {{ extractOptionKey(opt, idx) }}
                  </button>
                </div>
                <el-button
                  v-if="q.question_type === 'multi_choice'"
                  size="small"
                  type="primary"
                  @click="checkInlineAnswer(q)"
                >
                  核对多选答案
                </el-button>
              </template>

              <template v-else>
                <el-input
                  v-model="inlineTrialInputs[q.id]"
                  size="small"
                  placeholder="输入你的答案后核对..."
                  style="max-width: 280px"
                  @keyup.enter="checkInlineAnswer(q)"
                />
                <el-button size="small" type="primary" @click="checkInlineAnswer(q)">
                  核对答案
                </el-button>
              </template>

              <span
                v-if="inlineTrialChecked[q.id] === 'correct'"
                class="trial-feedback trial-feedback--ok"
              >
                🎉 回答正确！掌握得很扎实！
              </span>
              <span
                v-else-if="inlineTrialChecked[q.id] === 'wrong'"
                class="trial-feedback trial-feedback--err"
              >
                💡 与标准答案不符，已为你展开解析，建议收入错题本！
              </span>
            </div>
          </div>

          <!-- Collapsible Answer & Consolidation Tip -->
          <div v-if="expandedAnswerIds[q.id]" class="q-answer-drawer">
            <div class="q-ans-line">
              <strong>✅ 标准答案：</strong>
              <MathText :text="q.answer" inline />
            </div>
            <div v-if="q.explanation" class="q-exp-line">
              <strong>📐 详细解析：</strong>
              <MathText :text="q.explanation" />
            </div>
            <div v-if="q.consolidation_tip" class="q-tip-line">
              <strong>⚡ 30秒避坑口诀：</strong>
              <MathText :text="q.consolidation_tip" inline />
            </div>
          </div>

          <div class="q-bank-card__actions">
            <div class="left-acts">
              <el-button size="small" type="primary" plain @click="toggleInlineTrial(q)">
                <el-icon style="margin-right: 4px"><EditPen /></el-icon>
                {{ inlineTrialOpenIds[q.id] ? '收起试做' : '立即试做' }}
              </el-button>
              <el-button size="small" plain @click="toggleAnswer(q.id)">
                <el-icon style="margin-right: 4px"><View /></el-icon>
                {{ expandedAnswerIds[q.id] ? '收起答案解析' : '查看答案与避坑口诀' }}
              </el-button>
            </div>

            <el-button size="small" type="warning" plain @click="openCollectModal(q)">
              <el-icon style="margin-right: 4px"><Notebook /></el-icon>
              收入我的错题本
            </el-button>
          </div>
        </article>

        <div v-if="!questionsLoading && !questions.length" class="sf-card empty-box">
          当前检索条件下暂无匹配真题。
        </div>

        <div v-if="questionTotal > qFilters.page_size" class="page-bar">
          <el-pagination
            v-model:current-page="qFilters.page"
            :page-size="qFilters.page_size"
            :total="questionTotal"
            layout="total, prev, pager, next"
            background
            @current-change="loadQuestions"
          />
        </div>
      </div>
    </section>

    <!-- Full Paper Inspection Drawer -->
    <el-drawer
      v-model="paperDrawerVisible"
      title="📖 北京名校真题整卷检阅"
      size="720px"
      destroy-on-close
    >
      <div v-if="paperDrawerLoading" style="padding: 20px">
        <el-skeleton :rows="10" animated />
      </div>

      <div v-else-if="activePaperDetail" class="paper-drawer-body">
        <div class="paper-drawer-head">
          <div class="paper-drawer-head__badges">
            <SubjectPill :subject="activePaperDetail.paper.subject" size="md" />
            <span v-if="activePaperDetail.paper.district" class="meta-chip">
              {{ activePaperDetail.paper.district }}
            </span>
            <span v-if="activePaperDetail.paper.school" class="meta-chip meta-chip--school">
              {{ activePaperDetail.paper.school }}
            </span>
          </div>
          <h3>{{ activePaperDetail.paper.title }}</h3>
          <p>{{ activePaperDetail.paper.summary }}</p>
          <el-button
            type="primary"
            @click="
              paperDrawerVisible = false;
              startPaperDrill(activePaperDetail.paper);
            "
          >
            🎯 开启本卷实战抽题演练
          </el-button>
        </div>

        <div class="paper-q-list">
          <div
            v-for="(pq, idx) in activePaperDetail.questions"
            :key="pq.id"
            class="paper-q-item"
          >
            <div class="paper-q-item__head">
              <span class="pq-num">第 {{ idx + 1 }} 题</span>
              <span class="type-pill">{{ getQuestionTypeLabel(pq.question_type) }}</span>
              <span class="diff-stars">{{ '★'.repeat(Math.max(1, pq.difficulty || 3)) }}</span>
              <div style="margin-left: auto; display: flex; gap: 6px">
                <el-button
                  link
                  type="primary"
                  size="small"
                  @click="drawerExpandedIds[pq.id] = !drawerExpandedIds[pq.id]"
                >
                  {{ drawerExpandedIds[pq.id] ? '隐藏解析' : '查看解析' }}
                </el-button>
                <el-button link type="warning" size="small" @click="openCollectModal(pq)">
                  + 收入错题本
                </el-button>
              </div>
            </div>

            <MathText :text="pq.stem" class="paper-q-item__stem" />

            <div v-if="pq.images?.length" class="q-bank-images">
              <el-image
                v-for="(img, i) in pq.images"
                :key="i"
                :src="img"
                :preview-src-list="pq.images"
                fit="contain"
                class="q-bank-img"
              />
            </div>

            <div v-if="pq.options?.length" class="q-bank-options">
              <div v-for="(opt, oIdx) in pq.options" :key="oIdx" class="q-bank-opt">
                <MathText :text="opt" inline />
              </div>
            </div>

            <div v-if="drawerExpandedIds[pq.id]" class="q-answer-drawer" style="margin-top: 10px">
              <div class="q-ans-line">
                <strong>✅ 答案：</strong><MathText :text="pq.answer" inline />
              </div>
              <div v-if="pq.explanation" class="q-exp-line">
                <strong>📐 解析：</strong><MathText :text="pq.explanation" />
              </div>
              <div v-if="pq.consolidation_tip" class="q-tip-line">
                <strong>⚡ 口诀：</strong><MathText :text="pq.consolidation_tip" inline />
              </div>
            </div>
          </div>
        </div>
      </div>
    </el-drawer>

    <!-- Collect Question into Mistake Notebook Modal -->
    <MistakeCreateDialog
      v-model="collectVisible"
      :preset-question="collectTarget"
      :error-tags="errorTags"
      :knowledge-points="knowledgePoints"
    />
  </div>
</template>

<style scoped>
.bank-view {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.bank-hero {
  padding: 22px 26px;
  background: linear-gradient(135deg, #1e1b4b 0%, #312e81 55%, #4338ca 100%);
  color: #ffffff;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
}

.bank-badge {
  display: inline-block;
  padding: 3px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: rgba(255, 255, 255, 0.14);
  color: #fde68a;
  margin-bottom: 8px;
}

.bank-hero__left h2 {
  margin: 0 0 6px;
  font-size: 20px;
  font-weight: 850;
}

.bank-hero__left p {
  margin: 0;
  font-size: 13px;
  color: rgba(226, 232, 240, 0.85);
  max-width: 680px;
}

.view-switcher {
  display: inline-flex;
  background: rgba(15, 23, 42, 0.35);
  padding: 5px;
  border-radius: 14px;
  gap: 6px;
}

.vs-btn {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 10px 16px;
  border-radius: 10px;
  border: none;
  background: transparent;
  color: rgba(226, 232, 240, 0.82);
  font-size: 13.5px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.18s ease;
}

.vs-btn--active {
  background: #ffffff;
  color: #1e1b4b;
  box-shadow: 0 4px 12px rgba(15, 23, 42, 0.15);
}

.filter-strip,
.q-filter-panel {
  padding: 16px 20px;
}

.filter-strip {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.q-filter-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 16px;
}

.q-filter-controls {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.sub-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.sub-pill {
  padding: 6px 14px;
  border-radius: 999px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  font-size: 13px;
  font-weight: 700;
  color: #475569;
  cursor: pointer;
}

.sub-pill--active {
  background: #4f46e5;
  color: #ffffff;
  border-color: #4f46e5;
}

.papers-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
  gap: 16px;
}

.paper-card {
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.paper-card__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.paper-card__tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.meta-chip {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: 6px;
  background: #f1f5f9;
  color: #475569;
  font-weight: 600;
}

.meta-chip--school {
  background: #eef2ff;
  color: #4338ca;
}

.official-badge {
  font-size: 11.5px;
  font-weight: 700;
  color: #059669;
  background: #ecfdf5;
  padding: 2px 8px;
  border-radius: 999px;
}

.paper-card__title {
  margin: 2px 0 0;
  font-size: 16px;
  font-weight: 800;
  color: #0f172a;
  line-height: 1.45;
}

.paper-card__summary {
  margin: 0;
  font-size: 12.8px;
  color: #64748b;
  line-height: 1.6;
  flex: 1;
}

.paper-card__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 12px;
  margin-top: 4px;
  border-top: 1px dashed #e2e8f0;
}

.q-cnt-pill {
  font-size: 12.5px;
  font-weight: 700;
  color: #475569;
}

.paper-card__btns {
  display: flex;
  gap: 8px;
}

/* Questions List */
.q-cards-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.q-bank-card {
  padding: 20px 22px;
}

.q-bank-card__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
}

.q-bank-card__badges,
.q-bank-card__kps {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
}

.type-pill {
  font-size: 12px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 6px;
  background: #f1f5f9;
  color: #475569;
}

.diff-stars {
  color: #f59e0b;
  font-size: 13px;
}

.paper-source {
  font-size: 12px;
  color: #64748b;
}

.kp-tag {
  font-size: 11.5px;
  font-weight: 600;
  padding: 2px 9px;
  border-radius: 999px;
  background: #eef2ff;
  color: #4338ca;
}

.prone-tag {
  font-size: 11.5px;
  font-weight: 700;
  padding: 2px 9px;
  border-radius: 999px;
}

.q-bank-card__stem {
  font-size: 15px;
  color: #0f172a;
  margin-bottom: 12px;
}

.q-bank-images {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 12px;
}

.q-bank-img {
  max-height: 160px;
  max-width: 280px;
  border-radius: 10px;
  border: 1px solid #e2e8f0;
  padding: 6px;
  background: #ffffff;
}

.q-bank-options {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 8px;
  margin-bottom: 12px;
}

.q-bank-opt {
  padding: 8px 12px;
  border-radius: 9px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  font-size: 13.8px;
  display: flex;
  gap: 6px;
}

.q-bank-opt__key {
  font-weight: 800;
  color: #4f46e5;
}

.inline-trial-box {
  padding: 10px 14px;
  border-radius: 11px;
  background: #eef2ff;
  border: 1px solid #c7d2fe;
  margin-bottom: 12px;
}

.inline-trial__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.inline-trial__lbl {
  font-size: 12.5px;
  font-weight: 800;
  color: #3730a3;
}

.trial-opt-btns {
  display: flex;
  gap: 6px;
}

.trial-opt-btn {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  border: 1px solid #a5b4fc;
  background: #ffffff;
  font-weight: 800;
  color: #3730a3;
  cursor: pointer;
}

.trial-opt-btn--picked {
  background: #4f46e5;
  border-color: #4f46e5;
  color: #ffffff;
}

.trial-feedback {
  font-size: 12.5px;
  font-weight: 700;
}

.trial-feedback--ok {
  color: #059669;
}

.trial-feedback--err {
  color: #d97706;
}

.q-answer-drawer {
  padding: 14px 16px;
  border-radius: 12px;
  background: #f8fafc;
  border: 1px solid #cbd5e1;
  margin-bottom: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 13.5px;
}

.q-ans-line {
  color: #059669;
}

.q-exp-line {
  color: #334155;
}

.q-tip-line {
  padding: 8px 11px;
  border-radius: 9px;
  background: #fffbeb;
  border: 1px solid #fde68a;
  color: #92400e;
}

.q-bank-card__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 12px;
  border-top: 1px dashed #e2e8f0;
}

.left-acts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.page-bar {
  display: flex;
  justify-content: center;
  padding-top: 8px;
}

.empty-box {
  padding: 42px 20px;
  text-align: center;
  color: #64748b;
  font-size: 14px;
}

/* Full Paper Drawer */
.paper-drawer-body {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.paper-drawer-head {
  padding: 18px;
  border-radius: 15px;
  background: linear-gradient(135deg, #eef2ff 0%, #f8fafc 100%);
  border: 1px solid #c7d2fe;
}

.paper-drawer-head__badges {
  display: flex;
  gap: 8px;
  margin-bottom: 8px;
}

.paper-drawer-head h3 {
  margin: 0 0 6px;
  font-size: 17px;
  color: #0f172a;
}

.paper-drawer-head p {
  margin: 0 0 12px;
  font-size: 13px;
  color: #475569;
}

.paper-q-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.paper-q-item {
  padding: 16px;
  border-radius: 13px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
}

.paper-q-item__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}

.pq-num {
  font-size: 12.5px;
  font-weight: 800;
  padding: 2px 9px;
  border-radius: 7px;
  background: #0f172a;
  color: #ffffff;
}

.paper-q-item__stem {
  font-size: 14.5px;
  margin-bottom: 10px;
}
</style>
