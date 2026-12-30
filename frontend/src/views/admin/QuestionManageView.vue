<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox, ElNotification } from 'element-plus'
import {
  Plus,
  Search,
  Refresh,
  FolderOpened,
  Edit,
  Delete,
  View,
  Document,
} from '@element-plus/icons-vue'
import { bankApi, taxonomyApi, adminApi } from '@/api'
import type {
  QuestionDTO,
  ExamPaperDTO,
  KnowledgePointDTO,
  ErrorTagDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import QuestionEditorDrawer from '@/components/admin/QuestionEditorDrawer.vue'

const DEFAULT_LOCAL_BANK_DIR = 'C:\\Users\\16790\\Downloads\\Downloads'

const activeTab = ref<'questions' | 'papers'>('questions')
const scanning = ref(false)
const scanDirPath = ref(DEFAULT_LOCAL_BANK_DIR)

// Metadata references
const papers = ref<ExamPaperDTO[]>([])
const knowledgePoints = ref<KnowledgePointDTO[]>([])
const errorTags = ref<ErrorTagDTO[]>([])

// Questions list state
const qLoading = ref(false)
const questions = ref<QuestionDTO[]>([])
const qTotal = ref(0)
const filters = reactive({
  subject: '',
  question_type: '',
  paper_id: undefined as number | undefined,
  knowledge_point_code: '',
  error_tag_code: '',
  difficulty: undefined as number | undefined,
  keyword: '',
  page: 1,
  page_size: 12,
})

// Papers tab filters
const paperSubjectFilter = ref('')
const paperKeyword = ref('')
const pLoading = ref(false)

// Editor Drawer State
const editorVisible = ref(false)
const editingQuestion = ref<QuestionDTO | null>(null)
const presetPaperId = ref<number | undefined>(undefined)
const presetSubject = ref<string | undefined>(undefined)

// Preview Single Question Modal
const previewVisible = ref(false)
const previewQuestion = ref<QuestionDTO | null>(null)

// Paper Full Questions Drawer
const paperDrawerVisible = ref(false)
const paperDetailLoading = ref(false)
const currentPaperDetail = ref<{ paper: ExamPaperDTO; questions: QuestionDTO[] } | null>(null)

async function loadMeta() {
  pLoading.value = true
  try {
    const [paperList, kpTree, tagList] = await Promise.all([
      bankApi.listPapers(),
      taxonomyApi.getKnowledgeTree(),
      taxonomyApi.getErrorTags(),
    ])
    papers.value = paperList || []
    knowledgePoints.value = kpTree.flat || []
    errorTags.value = tagList || []
  } finally {
    pLoading.value = false
  }
}

async function fetchQuestions() {
  qLoading.value = true
  try {
    const res = await bankApi.listQuestions({
      subject: filters.subject || undefined,
      question_type: filters.question_type || undefined,
      paper_id: filters.paper_id || undefined,
      knowledge_point_code: filters.knowledge_point_code || undefined,
      error_tag_code: filters.error_tag_code || undefined,
      difficulty: filters.difficulty || undefined,
      keyword: filters.keyword.trim() || undefined,
      page: filters.page,
      page_size: filters.page_size,
    })
    questions.value = res.items || []
    qTotal.value = res.total || 0
  } finally {
    qLoading.value = false
  }
}

function handleSearchQuestions() {
  filters.page = 1
  fetchQuestions()
}

function handleResetFilters() {
  filters.subject = ''
  filters.question_type = ''
  filters.paper_id = undefined
  filters.knowledge_point_code = ''
  filters.error_tag_code = ''
  filters.difficulty = undefined
  filters.keyword = ''
  filters.page = 1
  fetchQuestions()
}

async function handleScanLocalBank() {
  scanning.value = true
  try {
    const res = await adminApi.scanLocalBank(scanDirPath.value.trim() || DEFAULT_LOCAL_BANK_DIR)
    ElNotification.success({
      title: '📂 本地北京初二真题库扫描同步完成',
      message:
        res.message ||
        `成功扫描 ${res.scanned_files} 份本地文档，同步 ${res.papers_synced} 套真题试卷，当前共 ${res.questions_total} 道结构化真题在库！`,
      duration: 5500,
    })
    await Promise.all([loadMeta(), fetchQuestions()])
  } finally {
    scanning.value = false
  }
}

const filteredKnowledgeOptions = computed(() => {
  if (!filters.subject) return knowledgePoints.value
  return knowledgePoints.value.filter((k) => k.subject === filters.subject)
})

const filteredPapers = computed(() => {
  const kw = paperKeyword.value.trim().toLowerCase()
  return papers.value.filter((p) => {
    if (paperSubjectFilter.value && p.subject !== paperSubjectFilter.value) {
      return false
    }
    if (!kw) return true
    return (
      p.title.toLowerCase().includes(kw) ||
      p.school.toLowerCase().includes(kw) ||
      p.district.toLowerCase().includes(kw) ||
      p.file_name.toLowerCase().includes(kw)
    )
  })
})

function openCreateQuestion(paper?: ExamPaperDTO) {
  editingQuestion.value = null
  presetPaperId.value = paper?.id
  presetSubject.value = paper?.subject || filters.subject || '物理'
  editorVisible.value = true
}

function openEditQuestion(q: QuestionDTO) {
  editingQuestion.value = q
  presetPaperId.value = undefined
  presetSubject.value = undefined
  editorVisible.value = true
}

function openPreviewQuestion(q: QuestionDTO) {
  previewQuestion.value = q
  previewVisible.value = true
}

async function handleDeleteQuestion(q: QuestionDTO) {
  try {
    await ElMessageBox.confirm(
      `确定从真题库中删除编号为「${q.code || '#' + q.id}」的真题吗？`,
      '删除真题确认',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
      }
    )
    await adminApi.deleteQuestion(q.id)
    ElMessage.success('真题已删除')
    fetchQuestions()
    loadMeta()
  } catch {
    // cancelled
  }
}

async function openPaperDetail(paper: ExamPaperDTO) {
  paperDrawerVisible.value = true
  paperDetailLoading.value = true
  try {
    currentPaperDetail.value = await bankApi.getPaper(paper.id)
  } finally {
    paperDetailLoading.value = false
  }
}

function filterByPaper(paper: ExamPaperDTO) {
  filters.paper_id = paper.id
  filters.subject = paper.subject
  filters.page = 1
  activeTab.value = 'questions'
  fetchQuestions()
}

function onQuestionSaved() {
  fetchQuestions()
  loadMeta()
  if (paperDrawerVisible.value && currentPaperDetail.value?.paper.id) {
    openPaperDetail(currentPaperDetail.value.paper)
  }
}

function typeLabel(t: string): string {
  const map: Record<string, string> = {
    single_choice: '单选题',
    multi_choice: '多选题',
    fill_blank: '填空题',
    short_answer: '解答综合',
  }
  return map[t] || t
}

function subjectColor(sub: string): 'primary' | 'success' | 'warning' {
  if (sub === '物理') return 'primary'
  if (sub === '数学') return 'success'
  return 'warning'
}

onMounted(() => {
  loadMeta()
  fetchQuestions()
})
</script>

<template>
  <div class="questions-page">
    <!-- Top Header & Standout 1-Click Local Directory Scan -->
    <section class="top-card sf-card">
      <div class="top-row">
        <div>
          <h1 class="page-heading">📚 北京初二真题库与 21 套源试卷管理中心</h1>
          <p class="page-subtitle">
            支持 KaTeX 数学物理公式实时双栏渲染、多维知识点与易错标签标注，以及一键扫描同步本地真题目录
          </p>
        </div>

        <div class="top-actions">
          <el-popover placement="bottom-end" :width="380" trigger="hover">
            <template #reference>
              <el-button
                class="scan-btn"
                type="warning"
                :icon="FolderOpened"
                :loading="scanning"
                @click="handleScanLocalBank"
              >
                📂 一键扫描同步本地真题库 ({{ DEFAULT_LOCAL_BANK_DIR }})
              </el-button>
            </template>
            <div class="scan-popover">
              <div class="scan-pop-title">配置或确认本地真题源目录</div>
              <el-input
                v-model="scanDirPath"
                size="small"
                placeholder="C:\Users\16790\Downloads\Downloads"
              />
              <div class="scan-pop-tip">
                点击按钮将扫描该目录下的 `.docx` / `.pdf` 试卷元数据并与结构化真题种子库对齐同步。
              </div>
            </div>
          </el-popover>

          <el-button type="primary" :icon="Plus" @click="openCreateQuestion()">
            新增结构化真题
          </el-button>
        </div>
      </div>

      <el-tabs v-model="activeTab" class="bank-tabs">
        <el-tab-pane :label="`📝 结构化真题管理 (${qTotal})`" name="questions" />
        <el-tab-pane :label="`🗂️ 21套源试卷目录 (${papers.length})`" name="papers" />
      </el-tabs>
    </section>

    <!-- TAB 1: Structured Questions CRUD -->
    <section v-show="activeTab === 'questions'" class="workspace-stack">
      <div class="filter-panel sf-card">
        <div class="filter-grid">
          <el-select
            v-model="filters.subject"
            placeholder="全部学科"
            clearable
            @change="handleSearchQuestions"
          >
            <el-option label="⚡ 物理" value="物理" />
            <el-option label="📐 数学" value="数学" />
            <el-option label="📜 语文" value="语文" />
          </el-select>

          <el-select
            v-model="filters.question_type"
            placeholder="全部题型"
            clearable
            @change="handleSearchQuestions"
          >
            <el-option label="单选题" value="single_choice" />
            <el-option label="多选题" value="multi_choice" />
            <el-option label="填空题" value="fill_blank" />
            <el-option label="解答/实验综合题" value="short_answer" />
          </el-select>

          <el-select
            v-model="filters.paper_id"
            placeholder="按源真题试卷筛选"
            filterable
            clearable
            @change="handleSearchQuestions"
          >
            <el-option
              v-for="p in papers"
              :key="p.id"
              :label="`[${p.subject}] ${p.title}`"
              :value="p.id"
            />
          </el-select>

          <el-select
            v-model="filters.knowledge_point_code"
            placeholder="按考查知识点筛选"
            filterable
            clearable
            @change="handleSearchQuestions"
          >
            <el-option
              v-for="kp in filteredKnowledgeOptions"
              :key="kp.code"
              :label="`${kp.name} (${kp.subject})`"
              :value="kp.code"
            />
          </el-select>

          <el-select
            v-model="filters.error_tag_code"
            placeholder="按易错陷阱标签筛选"
            clearable
            @change="handleSearchQuestions"
          >
            <el-option
              v-for="tag in errorTags"
              :key="tag.code"
              :label="tag.name"
              :value="tag.code"
            />
          </el-select>

          <el-select
            v-model="filters.difficulty"
            placeholder="难度星级"
            clearable
            @change="handleSearchQuestions"
          >
            <el-option v-for="d in [1, 2, 3, 4, 5]" :key="d" :label="`${d} 星难度`" :value="d" />
          </el-select>
        </div>

        <div class="filter-bottom">
          <el-input
            v-model="filters.keyword"
            placeholder="搜索题干关键词、公式、编号或解析内容..."
            clearable
            :prefix-icon="Search"
            style="max-width: 420px"
            @keyup.enter="handleSearchQuestions"
            @clear="handleSearchQuestions"
          />
          <div class="filter-btns">
            <el-button type="primary" :icon="Search" @click="handleSearchQuestions">
              筛选真题
            </el-button>
            <el-button :icon="Refresh" plain @click="handleResetFilters">
              重置条件
            </el-button>
          </div>
        </div>
      </div>

      <div class="table-box sf-card">
        <el-table
          v-loading="qLoading"
          :data="questions"
          stripe
          style="width: 100%"
          empty-text="未检索到匹配的真题记录"
        >
          <el-table-column label="编号 / 学科 / 题型" width="165">
            <template #default="{ row }">
              <div class="meta-col">
                <code class="q-code">{{ row.code || `#${row.id}` }}</code>
                <div class="tag-pair">
                  <el-tag size="small" :type="subjectColor(row.subject)" effect="dark">
                    {{ row.subject }}
                  </el-tag>
                  <el-tag size="small" effect="plain" type="info">
                    {{ typeLabel(row.question_type) }}
                  </el-tag>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="题干预览 (KaTeX 数学渲染) & 来源试卷" min-width="340">
            <template #default="{ row }">
              <div class="stem-cell" @click="openPreviewQuestion(row)">
                <div class="stem-preview">
                  <MathText :text="row.stem" />
                </div>
                <div class="source-line">
                  <span v-if="row.source_paper_title" class="paper-source">
                    📄 {{ row.source_paper_title }}
                  </span>
                  <el-tag v-if="row.images?.length" size="small" type="warning" effect="plain">
                    🖼️ 含 {{ row.images.length }} 张配图
                  </el-tag>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="关联知识点 & 易错标签" min-width="220">
            <template #default="{ row }">
              <div class="tags-wrap">
                <el-tag
                  v-for="kp in row.knowledge_points"
                  :key="kp.code"
                  size="small"
                  effect="light"
                  type="primary"
                >
                  {{ kp.name }}
                </el-tag>
                <span
                  v-for="et in row.prone_error_tags"
                  :key="et.code"
                  class="err-pill"
                  :style="{
                    color: et.color || '#ef4444',
                    borderColor: (et.color || '#ef4444') + '55',
                    backgroundColor: (et.color || '#ef4444') + '12',
                  }"
                >
                  #{{ et.name }}
                </span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="难度" width="125" align="center">
            <template #default="{ row }">
              <el-rate :model-value="row.difficulty" disabled size="small" />
            </template>
          </el-table-column>

          <el-table-column label="标准答案" width="150">
            <template #default="{ row }">
              <div class="ans-clamp">
                <MathText :text="row.answer" inline />
              </div>
            </template>
          </el-table-column>

          <el-table-column label="操作" width="185" fixed="right" align="center">
            <template #default="{ row }">
              <el-button link type="primary" :icon="View" @click="openPreviewQuestion(row)">
                预览
              </el-button>
              <el-button link type="primary" :icon="Edit" @click="openEditQuestion(row)">
                编辑
              </el-button>
              <el-button link type="danger" :icon="Delete" @click="handleDeleteQuestion(row)">
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>

        <div class="pagination-row">
          <el-pagination
            v-model:current-page="filters.page"
            v-model:page-size="filters.page_size"
            :total="qTotal"
            :page-sizes="[12, 24, 50]"
            layout="total, sizes, prev, pager, next"
            background
            @current-change="fetchQuestions"
            @size-change="handleSearchQuestions"
          />
        </div>
      </div>
    </section>

    <!-- TAB 2: 21 Exam Papers Catalog -->
    <section v-show="activeTab === 'papers'" v-loading="pLoading" class="workspace-stack">
      <div class="papers-toolbar sf-card">
        <el-radio-group v-model="paperSubjectFilter">
          <el-radio-button value="">全部试卷 ({{ papers.length }})</el-radio-button>
          <el-radio-button value="物理">⚡ 物理</el-radio-button>
          <el-radio-button value="数学">📐 数学</el-radio-button>
          <el-radio-button value="语文">📜 语文</el-radio-button>
        </el-radio-group>

        <el-input
          v-model="paperKeyword"
          placeholder="检索试卷标题、学校（如理工附分）、区县或源文件名..."
          clearable
          :prefix-icon="Search"
          style="width: 340px"
        />
      </div>

      <div v-if="filteredPapers.length" class="papers-grid">
        <div
          v-for="paper in filteredPapers"
          :key="paper.id"
          class="paper-card sf-card sf-card-hover"
        >
          <div class="paper-card-top">
            <div class="paper-badges">
              <el-tag size="small" :type="subjectColor(paper.subject)" effect="dark">
                {{ paper.subject }}
              </el-tag>
              <el-tag v-if="paper.district" size="small" effect="plain">
                {{ paper.district }}
              </el-tag>
              <el-tag v-if="paper.paper_type" size="small" type="info" effect="plain">
                {{ paper.paper_type }}
              </el-tag>
            </div>
            <el-tag
              size="small"
              :type="paper.has_official_answer ? 'success' : 'info'"
              effect="light"
            >
              {{ paper.has_official_answer ? '✓ 含答案解析' : '纯试题卷' }}
            </el-tag>
          </div>

          <h3 class="paper-title">{{ paper.title }}</h3>

          <div class="paper-meta">
            <span v-if="paper.school">🏫 {{ paper.school }}</span>
            <span v-if="paper.year">📅 {{ paper.year }}</span>
            <span>📝 结构化入库 <b>{{ paper.question_count }}</b> 题</span>
          </div>

          <div v-if="paper.file_name" class="paper-file">
            <el-icon><Document /></el-icon>
            <span>{{ paper.file_name }}</span>
          </div>

          <p v-if="paper.summary" class="paper-summary">{{ paper.summary }}</p>

          <div class="paper-actions">
            <el-button size="small" type="primary" plain @click="openPaperDetail(paper)">
              📖 查看整卷真题
            </el-button>
            <el-button size="small" plain @click="filterByPaper(paper)">
              🔎 题库筛选
            </el-button>
            <el-button size="small" plain :icon="Plus" @click="openCreateQuestion(paper)">
              补录题目
            </el-button>
          </div>
        </div>
      </div>

      <el-empty v-else class="sf-card" description="暂无匹配的源真题试卷" />
    </section>

    <!-- Single Question Detail Preview Modal -->
    <el-dialog
      v-model="previewVisible"
      title="👁️ 结构化真题完整预览"
      width="720px"
      destroy-on-close
    >
      <div v-if="previewQuestion" class="q-detail-modal">
        <div class="qd-badges">
          <el-tag :type="subjectColor(previewQuestion.subject)" effect="dark">
            {{ previewQuestion.subject }}
          </el-tag>
          <el-tag effect="plain">{{ typeLabel(previewQuestion.question_type) }}</el-tag>
          <el-tag type="info" effect="plain">{{ previewQuestion.score }} 分</el-tag>
          <span v-if="previewQuestion.source_paper_title" class="qd-source">
            来源：{{ previewQuestion.source_paper_title }}
          </span>
        </div>

        <div class="qd-stem">
          <MathText :text="previewQuestion.stem" />
        </div>

        <div v-if="previewQuestion.images?.length" class="qd-images">
          <img
            v-for="(url, idx) in previewQuestion.images"
            :key="idx"
            :src="url"
            alt="试题配图"
          />
        </div>

        <div v-if="previewQuestion.options?.length" class="qd-options">
          <div v-for="(opt, idx) in previewQuestion.options" :key="idx" class="qd-opt">
            <MathText :text="opt" />
          </div>
        </div>

        <div class="qd-ans">
          <strong>✅ 标准答案：</strong>
          <MathText :text="previewQuestion.answer" inline />
        </div>

        <div v-if="previewQuestion.explanation" class="qd-exp">
          <strong>📖 解析步骤：</strong>
          <MathText :text="previewQuestion.explanation" />
        </div>

        <div v-if="previewQuestion.consolidation_tip" class="qd-tip">
          <strong>⚡ 30秒巩固口诀：</strong>
          <MathText :text="previewQuestion.consolidation_tip" />
        </div>
      </div>

      <template #footer>
        <el-button @click="previewVisible = false">关闭</el-button>
        <el-button
          v-if="previewQuestion"
          type="primary"
          :icon="Edit"
          @click="previewVisible = false; openEditQuestion(previewQuestion)"
        >
          编辑此题
        </el-button>
      </template>
    </el-dialog>

    <!-- Full Exam Paper Questions Drawer -->
    <el-drawer
      v-model="paperDrawerVisible"
      size="820px"
      destroy-on-close
      :title="currentPaperDetail?.paper?.title || '试卷真题列表'"
    >
      <div v-loading="paperDetailLoading" class="paper-drawer-body">
        <template v-if="currentPaperDetail">
          <div class="pd-summary-bar">
            <span>
              {{ currentPaperDetail.paper.subject }} · {{ currentPaperDetail.paper.school }} ·
              共收录 <b>{{ currentPaperDetail.questions.length }}</b> 道结构化真题
            </span>
            <el-button
              type="primary"
              size="small"
              :icon="Plus"
              @click="openCreateQuestion(currentPaperDetail.paper)"
            >
              在此卷下新增真题
            </el-button>
          </div>

          <div v-if="currentPaperDetail.questions.length" class="pd-q-list">
            <div
              v-for="(q, idx) in currentPaperDetail.questions"
              :key="q.id"
              class="pd-q-card"
            >
              <div class="pd-q-head">
                <div>
                  <span class="pd-idx">第 {{ idx + 1 }} 题</span>
                  <el-tag size="small" effect="plain">{{ typeLabel(q.question_type) }}</el-tag>
                  <code class="pd-code">{{ q.code }}</code>
                </div>
                <el-button
                  size="small"
                  link
                  type="primary"
                  :icon="Edit"
                  @click="openEditQuestion(q)"
                >
                  编辑
                </el-button>
              </div>
              <div class="pd-q-stem">
                <MathText :text="q.stem" />
              </div>
              <div v-if="q.options?.length" class="pd-q-opts">
                <div v-for="(o, oi) in q.options" :key="oi" class="pd-opt">
                  <MathText :text="o" />
                </div>
              </div>
              <div class="pd-q-ans">
                答案：<MathText :text="q.answer" inline />
              </div>
            </div>
          </div>
          <el-empty v-else description="该试卷暂未录入结构化单题" />
        </template>
      </div>
    </el-drawer>

    <!-- Create / Edit Question Drawer with Split Live LaTeX Preview -->
    <QuestionEditorDrawer
      v-model="editorVisible"
      :editing-question="editingQuestion"
      :preset-paper-id="presetPaperId"
      :preset-subject="presetSubject"
      :papers="papers"
      :knowledge-points="knowledgePoints"
      :error-tags="errorTags"
      @saved="onQuestionSaved"
    />
  </div>
</template>

<style scoped>
.questions-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.top-card {
  padding: 20px 24px 6px;
}

.top-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.page-heading {
  margin: 0;
  font-size: 20px;
  font-weight: 800;
  color: #0f172a;
}

.page-subtitle {
  margin: 6px 0 0;
  font-size: 13px;
  color: #64748b;
}

.top-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.scan-btn {
  font-weight: 700;
  border-radius: 10px;
  box-shadow: 0 4px 14px rgba(245, 158, 11, 0.25);
}

.scan-popover {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.scan-pop-title {
  font-size: 12.5px;
  font-weight: 700;
  color: #0f172a;
}

.scan-pop-tip {
  font-size: 11.5px;
  color: #64748b;
  line-height: 1.45;
}

.bank-tabs {
  margin-top: 12px;
}

.bank-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}

.workspace-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.filter-panel {
  padding: 16px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.filter-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
}

.filter-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.filter-btns {
  display: flex;
  gap: 8px;
}

.table-box {
  padding: 18px 20px;
}

.meta-col {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.q-code {
  font-family: 'JetBrains Mono', Consolas, monospace;
  font-size: 11.5px;
  color: #475569;
  background: #f1f5f9;
  padding: 2px 6px;
  border-radius: 5px;
  align-self: flex-start;
}

.tag-pair {
  display: flex;
  gap: 5px;
}

.stem-cell {
  cursor: pointer;
}

.stem-preview {
  max-height: 68px;
  overflow: hidden;
  font-size: 13px;
  color: #0f172a;
}

.source-line {
  margin-top: 6px;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.paper-source {
  font-size: 11.5px;
  color: #64748b;
}

.tags-wrap {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.err-pill {
  font-size: 11px;
  font-weight: 700;
  padding: 1px 7px;
  border-radius: 999px;
  border: 1px solid;
}

.ans-clamp {
  max-height: 50px;
  overflow: hidden;
  font-weight: 600;
  color: #059669;
  font-size: 12.5px;
}

.pagination-row {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.papers-toolbar {
  padding: 14px 18px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.papers-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.paper-card {
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.paper-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.paper-badges {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.paper-title {
  margin: 2px 0 0;
  font-size: 15px;
  font-weight: 800;
  color: #0f172a;
  line-height: 1.45;
}

.paper-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 12px;
  color: #475569;
}

.paper-file {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: #64748b;
  background: #f8fafc;
  padding: 5px 9px;
  border-radius: 7px;
  word-break: break-all;
}

.paper-summary {
  margin: 0;
  font-size: 12px;
  color: #64748b;
  line-height: 1.55;
}

.paper-actions {
  margin-top: auto;
  padding-top: 8px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.q-detail-modal {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.qd-badges {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.qd-source {
  font-size: 12px;
  color: #64748b;
}

.qd-stem {
  font-size: 14.5px;
  color: #0f172a;
  padding: 12px 14px;
  background: #f8fafc;
  border-radius: 10px;
}

.qd-images img {
  max-width: 100%;
  max-height: 220px;
  border-radius: 8px;
}

.qd-options {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.qd-opt {
  padding: 8px 12px;
  border-radius: 8px;
  border: 1px solid #e2e8f0;
}

.qd-ans {
  color: #059669;
  font-size: 13.5px;
}

.qd-exp {
  font-size: 13px;
  color: #334155;
  background: #f8fafc;
  padding: 10px 12px;
  border-radius: 9px;
}

.qd-tip {
  font-size: 13px;
  color: #92400e;
  background: #fffbeb;
  border: 1px solid #fcd34d;
  padding: 10px 12px;
  border-radius: 9px;
}

.paper-drawer-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pd-summary-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  background: #eef2ff;
  border-radius: 10px;
  font-size: 13px;
  color: #1e1b4b;
}

.pd-q-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.pd-q-card {
  border: 1px solid #e2e8f0;
  border-radius: 11px;
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.pd-q-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.pd-idx {
  font-weight: 800;
  margin-right: 8px;
  color: #0f172a;
}

.pd-code {
  margin-left: 8px;
  font-size: 11.5px;
  color: #64748b;
}

.pd-q-opts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
  font-size: 12.5px;
}

.pd-opt {
  background: #f8fafc;
  padding: 5px 9px;
  border-radius: 6px;
}

.pd-q-ans {
  font-size: 12.5px;
  font-weight: 700;
  color: #059669;
}

@media (max-width: 1280px) {
  .filter-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .papers-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 780px) {
  .filter-grid,
  .papers-grid,
  .pd-q-opts {
    grid-template-columns: 1fr;
  }
}
</style>
