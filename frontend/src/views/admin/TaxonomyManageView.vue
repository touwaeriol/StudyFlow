<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Edit, Delete, Search, Refresh, MagicStick } from '@element-plus/icons-vue'
import { taxonomyApi, adminApi } from '@/api'
import type { KnowledgePointDTO, SubjectTreeNode, ErrorTagDTO } from '@/types/api'
import MathText from '@/components/common/MathText.vue'

const activeTab = ref<'knowledge' | 'errortags'>('knowledge')

// Knowledge Tree State
const kpLoading = ref(false)
const treeNodes = ref<SubjectTreeNode[]>([])
const flatPoints = ref<KnowledgePointDTO[]>([])
const selectedSubject = ref<string>('')
const kpKeyword = ref('')

// Error Tags State
const tagLoading = ref(false)
const errorTags = ref<ErrorTagDTO[]>([])

// Knowledge Point Modal
const kpDialogVisible = ref(false)
const kpSaving = ref(false)
const editingKpId = ref<number | null>(null)
const kpForm = reactive({
  code: '',
  subject: '物理',
  chapter: '',
  name: '',
  description: '',
  formula_tip: '',
  pitfall_tip: '',
  difficulty: 3,
  importance: 4,
})

// Error Tag Modal
const tagDialogVisible = ref(false)
const tagSaving = ref(false)
const editingTagId = ref<number | null>(null)
const tagForm = reactive({
  code: '',
  name: '',
  category: '认知理解',
  color: '#EF4444',
  icon: 'Warning',
  severity_weight: 1.25,
  memory_interval_factor: 0.9,
  recommended_intervals: '1天 → 3天 → 6天 → 14天 → 27天',
  coach_advice: '',
})

const colorPresets = [
  '#EF4444',
  '#F97316',
  '#F59E0B',
  '#10B981',
  '#06B6D4',
  '#3B82F6',
  '#6366F1',
  '#8B5CF6',
  '#EC4899',
]

async function loadKnowledgeTree() {
  kpLoading.value = true
  try {
    const res = await taxonomyApi.getKnowledgeTree(selectedSubject.value || undefined)
    treeNodes.value = res.tree || []
    flatPoints.value = res.flat || []
  } finally {
    kpLoading.value = false
  }
}

async function loadErrorTags() {
  tagLoading.value = true
  try {
    errorTags.value = (await taxonomyApi.getErrorTags()) || []
  } finally {
    tagLoading.value = false
  }
}

const filteredTree = computed<SubjectTreeNode[]>(() => {
  const kw = kpKeyword.value.trim().toLowerCase()
  if (!kw) return treeNodes.value
  return treeNodes.value
    .map((subjNode) => {
      const chapters = subjNode.chapters
        .map((ch) => ({
          chapter: ch.chapter,
          points: ch.points.filter(
            (p) =>
              p.name.toLowerCase().includes(kw) ||
              p.code.toLowerCase().includes(kw) ||
              p.chapter.toLowerCase().includes(kw) ||
              (p.formula_tip && p.formula_tip.toLowerCase().includes(kw)) ||
              (p.pitfall_tip && p.pitfall_tip.toLowerCase().includes(kw))
          ),
        }))
        .filter((ch) => ch.points.length > 0)
      return {
        subject: subjNode.subject,
        chapters,
      }
    })
    .filter((s) => s.chapters.length > 0)
})

const existingChaptersForSubject = computed(() => {
  const node = treeNodes.value.find((s) => s.subject === kpForm.subject)
  return node ? node.chapters.map((c) => c.chapter) : []
})

function openCreateKp(presetSubject?: string, presetChapter?: string) {
  editingKpId.value = null
  kpForm.subject = presetSubject || selectedSubject.value || '物理'
  kpForm.chapter = presetChapter || ''
  kpForm.code = ''
  kpForm.name = ''
  kpForm.description = ''
  kpForm.formula_tip = ''
  kpForm.pitfall_tip = ''
  kpForm.difficulty = 3
  kpForm.importance = 4
  kpDialogVisible.value = true
}

function openEditKp(kp: KnowledgePointDTO) {
  editingKpId.value = kp.id
  kpForm.code = kp.code
  kpForm.subject = kp.subject
  kpForm.chapter = kp.chapter
  kpForm.name = kp.name
  kpForm.description = kp.description || ''
  kpForm.formula_tip = kp.formula_tip || ''
  kpForm.pitfall_tip = kp.pitfall_tip || ''
  kpForm.difficulty = kp.difficulty || 3
  kpForm.importance = kp.importance || 4
  kpDialogVisible.value = true
}

async function submitKp() {
  if (!kpForm.code.trim() || !kpForm.name.trim() || !kpForm.chapter.trim()) {
    ElMessage.warning('请完整填写知识点编码、所属章节与考点名称')
    return
  }
  kpSaving.value = true
  try {
    const payload = {
      code: kpForm.code.trim(),
      subject: kpForm.subject,
      chapter: kpForm.chapter.trim(),
      name: kpForm.name.trim(),
      description: kpForm.description.trim(),
      formula_tip: kpForm.formula_tip.trim(),
      pitfall_tip: kpForm.pitfall_tip.trim(),
      difficulty: kpForm.difficulty,
      importance: kpForm.importance,
    }
    if (editingKpId.value) {
      await adminApi.updateKnowledgePoint(editingKpId.value, payload)
      ElMessage.success(`考点「${payload.name}」已更新`)
    } else {
      await adminApi.createKnowledgePoint(payload)
      ElMessage.success(`新考点「${payload.name}」已录入知识图谱`)
    }
    kpDialogVisible.value = false
    loadKnowledgeTree()
  } finally {
    kpSaving.value = false
  }
}

async function handleDeleteKp(kp: KnowledgePointDTO) {
  try {
    await ElMessageBox.confirm(
      `确定删除考点「${kp.name} (${kp.code})」吗？已关联该考点的历史题目将移除此标签关联。`,
      '删除知识点确认',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
      }
    )
    await adminApi.deleteKnowledgePoint(kp.id)
    ElMessage.success('知识点已删除')
    loadKnowledgeTree()
  } catch {
    // cancelled
  }
}

function generateIntervalsFromFactor() {
  const base = [1, 3, 7, 15, 30]
  const factor = tagForm.memory_interval_factor || 1
  const parts = base.map((d) => {
    const scaled = d * factor
    if (scaled < 1) {
      return `${Math.max(6, Math.round(scaled * 24))}小时`
    }
    return `${Math.max(1, Math.round(scaled))}天`
  })
  tagForm.recommended_intervals = parts.join(' → ')
}

function openCreateTag() {
  editingTagId.value = null
  tagForm.code = ''
  tagForm.name = ''
  tagForm.category = '认知理解'
  tagForm.color = '#EF4444'
  tagForm.icon = 'Warning'
  tagForm.severity_weight = 1.2
  tagForm.memory_interval_factor = 0.9
  generateIntervalsFromFactor()
  tagForm.coach_advice = ''
  tagDialogVisible.value = true
}

function openEditTag(tag: ErrorTagDTO) {
  editingTagId.value = tag.id
  tagForm.code = tag.code
  tagForm.name = tag.name
  tagForm.category = tag.category || '认知理解'
  tagForm.color = tag.color || '#EF4444'
  tagForm.icon = tag.icon || 'Warning'
  tagForm.severity_weight = tag.severity_weight || 1.0
  tagForm.memory_interval_factor = tag.memory_interval_factor || 1.0
  tagForm.recommended_intervals = tag.recommended_intervals || ''
  tagForm.coach_advice = tag.coach_advice || ''
  tagDialogVisible.value = true
}

async function submitTag() {
  if (!tagForm.code.trim() || !tagForm.name.trim()) {
    ElMessage.warning('请填写错因标签编码与名称')
    return
  }
  tagSaving.value = true
  try {
    const payload = {
      code: tagForm.code.trim().toUpperCase(),
      name: tagForm.name.trim(),
      category: tagForm.category.trim(),
      color: tagForm.color,
      icon: tagForm.icon.trim() || 'Warning',
      severity_weight: tagForm.severity_weight,
      memory_interval_factor: tagForm.memory_interval_factor,
      recommended_intervals: tagForm.recommended_intervals.trim(),
      coach_advice: tagForm.coach_advice.trim(),
    }
    if (editingTagId.value) {
      await adminApi.updateErrorTag(editingTagId.value, payload)
      ElMessage.success(`错因标签「${payload.name}」参数已更新`)
    } else {
      await adminApi.createErrorTag(payload)
      ElMessage.success(`新增错因标签「${payload.name}」成功`)
    }
    tagDialogVisible.value = false
    loadErrorTags()
  } finally {
    tagSaving.value = false
  }
}

function subjectTagType(subject: string): 'primary' | 'success' | 'warning' {
  if (subject === '物理') return 'primary'
  if (subject === '数学') return 'success'
  return 'warning'
}

onMounted(() => {
  loadKnowledgeTree()
  loadErrorTags()
})
</script>

<template>
  <div class="taxonomy-page">
    <!-- Header Banner -->
    <section class="header-card sf-card">
      <div class="header-top">
        <div>
          <h1 class="page-heading">🏷️ 三科知识图谱与错因记忆衰减体系</h1>
          <p class="page-subtitle">
            维护初二物理、数学、语文章节考点树（含 30 秒巩固公式微卡与避坑口诀）及驱动优先练习清单与艾宾浩斯复习间隔的错因权重矩阵
          </p>
        </div>
        <div class="summary-pills">
          <div class="sum-pill">
            <span>结构化考点总数</span>
            <strong>{{ flatPoints.length }} 个</strong>
          </div>
          <div class="sum-pill">
            <span>多维错因标签</span>
            <strong>{{ errorTags.length }} 类</strong>
          </div>
        </div>
      </div>

      <el-tabs v-model="activeTab" class="top-tabs">
        <el-tab-pane label="🧭 三科知识图谱管理 (物理 / 数学 / 语文)" name="knowledge" />
        <el-tab-pane label="🏷️ 错因标签与记忆衰减系数配置" name="errortags" />
      </el-tabs>
    </section>

    <!-- TAB 1: Knowledge Tree Management -->
    <section v-show="activeTab === 'knowledge'" v-loading="kpLoading" class="tab-workspace">
      <div class="toolbar-card sf-card">
        <div class="toolbar-left">
          <el-radio-group v-model="selectedSubject" @change="loadKnowledgeTree">
            <el-radio-button value="">全部三科</el-radio-button>
            <el-radio-button value="物理">⚡ 物理</el-radio-button>
            <el-radio-button value="数学">📐 数学</el-radio-button>
            <el-radio-button value="语文">📜 语文</el-radio-button>
          </el-radio-group>

          <el-input
            v-model="kpKeyword"
            placeholder="检索考点名称、编码、公式或避坑口诀..."
            clearable
            :prefix-icon="Search"
            style="width: 280px"
          />
        </div>

        <div class="toolbar-right">
          <el-button :icon="Refresh" plain @click="loadKnowledgeTree">刷新图谱</el-button>
          <el-button type="primary" :icon="Plus" @click="openCreateKp()">
            新增知识点
          </el-button>
        </div>
      </div>

      <div v-if="filteredTree.length" class="subjects-stack">
        <div
          v-for="subjNode in filteredTree"
          :key="subjNode.subject"
          class="subject-section sf-card"
        >
          <div class="subject-banner">
            <div class="subject-title-wrap">
              <el-tag :type="subjectTagType(subjNode.subject)" effect="dark" size="large">
                {{ subjNode.subject }}
              </el-tag>
              <span class="chapter-count">
                共 {{ subjNode.chapters.length }} 个章节 ·
                {{ subjNode.chapters.reduce((s, c) => s + c.points.length, 0) }} 个核心考点
              </span>
            </div>
            <el-button
              size="small"
              type="primary"
              plain
              :icon="Plus"
              @click="openCreateKp(subjNode.subject)"
            >
              添加{{ subjNode.subject }}考点
            </el-button>
          </div>

          <div class="chapters-list">
            <div
              v-for="ch in subjNode.chapters"
              :key="ch.chapter"
              class="chapter-block"
            >
              <div class="chapter-head">
                <span class="chapter-name">📂 {{ ch.chapter }}</span>
                <div class="chapter-actions">
                  <el-tag size="small" type="info" effect="plain">{{ ch.points.length }} 个考点</el-tag>
                  <el-button
                    text
                    type="primary"
                    size="small"
                    :icon="Plus"
                    @click="openCreateKp(subjNode.subject, ch.chapter)"
                  >
                    本章新增
                  </el-button>
                </div>
              </div>

              <el-table :data="ch.points" size="small" border stripe>
                <el-table-column label="考点编码" prop="code" width="145">
                  <template #default="{ row }">
                    <code class="code-pill">{{ row.code }}</code>
                  </template>
                </el-table-column>

                <el-table-column label="知识点名称" min-width="175">
                  <template #default="{ row }">
                    <div class="kp-name">{{ row.name }}</div>
                    <div v-if="row.description" class="kp-desc">{{ row.description }}</div>
                  </template>
                </el-table-column>

                <el-table-column label="30秒核心公式 / 定理微卡 (formula_tip)" min-width="240">
                  <template #default="{ row }">
                    <div v-if="row.formula_tip" class="tip-box formula">
                      <MathText :text="row.formula_tip" />
                    </div>
                    <span v-else class="muted-empty">未配置</span>
                  </template>
                </el-table-column>

                <el-table-column label="高频易错避坑指南 (pitfall_tip)" min-width="240">
                  <template #default="{ row }">
                    <div v-if="row.pitfall_tip" class="tip-box pitfall">
                      <MathText :text="row.pitfall_tip" />
                    </div>
                    <span v-else class="muted-empty">未配置</span>
                  </template>
                </el-table-column>

                <el-table-column label="难度 / 重要度" width="145" align="center">
                  <template #default="{ row }">
                    <div class="rate-line">
                      <span>难度</span>
                      <el-rate :model-value="row.difficulty" disabled size="small" />
                    </div>
                    <div class="rate-line">
                      <span>考频</span>
                      <el-rate :model-value="row.importance" disabled size="small" />
                    </div>
                  </template>
                </el-table-column>

                <el-table-column label="操作" width="130" align="center" fixed="right">
                  <template #default="{ row }">
                    <el-button
                      link
                      type="primary"
                      :icon="Edit"
                      @click="openEditKp(row)"
                    >
                      编辑
                    </el-button>
                    <el-button
                      link
                      type="danger"
                      :icon="Delete"
                      @click="handleDeleteKp(row)"
                    >
                      删除
                    </el-button>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </div>
        </div>
      </div>

      <el-empty
        v-else
        class="sf-card"
        description="未检索到匹配的知识点，可点击右上角新增"
      />
    </section>

    <!-- TAB 2: Error Tags & Memory Decay Factor Config -->
    <section v-show="activeTab === 'errortags'" v-loading="tagLoading" class="tab-workspace">
      <div class="science-callout sf-card">
        <div class="callout-main">
          <div class="callout-title">
            🧠 认知科学参数说明：错因聚类权重 × 记忆衰减调节系数
          </div>
          <p class="callout-text">
            <b>聚类优先级权重 (severity_weight)</b> 决定该错因在「优先练习清单」中的排序分值（越高越优先推题突破）；
            <b>记忆间隔调节系数 (memory_interval_factor)</b> 动态缩放艾宾浩斯基准复习周期：
            <code>&lt; 1.0</code> 代表高频加密检索（如记忆遗忘、概念混淆），<code>&gt; 1.0</code> 代表拉长周期配合规范验算（如计算粗心）。
          </p>
        </div>
        <div class="callout-actions">
          <el-button :icon="Refresh" plain @click="loadErrorTags">刷新</el-button>
          <el-button type="primary" :icon="Plus" @click="openCreateTag">
            新增错因标签
          </el-button>
        </div>
      </div>

      <div class="tags-grid">
        <div
          v-for="tag in errorTags"
          :key="tag.id"
          class="error-tag-card sf-card sf-card-hover"
          :style="{ borderTopColor: tag.color || '#6366f1' }"
        >
          <div class="etag-header">
            <div class="etag-title-group">
              <span
                class="etag-badge"
                :style="{
                  backgroundColor: (tag.color || '#ef4444') + '18',
                  color: tag.color || '#ef4444',
                  borderColor: (tag.color || '#ef4444') + '45',
                }"
              >
                {{ tag.name }}
              </span>
              <el-tag size="small" type="info" effect="plain">{{ tag.category }}</el-tag>
            </div>
            <el-button
              size="small"
              plain
              :icon="Edit"
              @click="openEditTag(tag)"
            >
              配置系数
            </el-button>
          </div>

          <div class="etag-code">编码：<code>{{ tag.code }}</code></div>

          <div class="etag-metrics">
            <div class="metric-chip">
              <span class="m-label">聚类优先级权重</span>
              <strong class="m-val" :style="{ color: tag.color || '#4f46e5' }">
                × {{ Number(tag.severity_weight || 1).toFixed(2) }}
              </strong>
            </div>
            <div class="metric-chip">
              <span class="m-label">记忆衰减调节系数</span>
              <strong class="m-val">
                × {{ Number(tag.memory_interval_factor || 1).toFixed(2) }}
                <small class="factor-hint">
                  {{ tag.memory_interval_factor < 1 ? '(加密复习)' : tag.memory_interval_factor > 1 ? '(拉长间隔)' : '(标准基准)' }}
                </small>
              </strong>
            </div>
          </div>

          <div class="etag-intervals">
            <span class="int-label">⏱️ 推荐巩固节奏：</span>
            <span class="int-val">{{ tag.recommended_intervals || '1天 → 3天 → 7天 → 15天 → 30天' }}</span>
          </div>

          <div class="etag-advice">
            <span class="adv-label">💡 伴学教练策略：</span>
            <span>{{ tag.coach_advice || '建议结合同类真题对比辨析，强化提取检索。' }}</span>
          </div>
        </div>
      </div>
    </section>

    <!-- Create / Edit Knowledge Point Dialog -->
    <el-dialog
      v-model="kpDialogVisible"
      :title="editingKpId ? '✏️ 编辑知识点与巩固微卡' : '➕ 新增结构化知识点'"
      width="680px"
      destroy-on-close
    >
      <el-form :model="kpForm" label-width="115px">
        <div class="form-row-2">
          <el-form-item label="所属学科" required>
            <el-select v-model="kpForm.subject" style="width: 100%">
              <el-option label="物理" value="物理" />
              <el-option label="数学" value="数学" />
              <el-option label="语文" value="语文" />
            </el-select>
          </el-form-item>
          <el-form-item label="考点唯一编码" required>
            <el-input v-model="kpForm.code" placeholder="如 PHY_8A_05_02" />
          </el-form-item>
        </div>

        <el-form-item label="所属章节" required>
          <el-select
            v-model="kpForm.chapter"
            filterable
            allow-create
            default-first-option
            placeholder="选择已有章节或直接输入新章节名称"
            style="width: 100%"
          >
            <el-option
              v-for="chName in existingChaptersForSubject"
              :key="chName"
              :label="chName"
              :value="chName"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="知识点名称" required>
          <el-input v-model="kpForm.name" placeholder="例如：凸透镜成像规律及动态变化" />
        </el-form-item>

        <el-form-item label="考点大纲说明">
          <el-input
            v-model="kpForm.description"
            type="textarea"
            :rows="2"
            placeholder="简要描述考查范围与北京初二期中/期末命题特征"
          />
        </el-form-item>

        <el-form-item label="30秒公式微卡">
          <el-input
            v-model="kpForm.formula_tip"
            type="textarea"
            :rows="2"
            placeholder="支持 $...$ LaTeX 公式，练完题即时展示在巩固微卡上"
          />
          <div v-if="kpForm.formula_tip" class="live-math-preview">
            <span class="preview-tag">LaTeX 预览：</span>
            <MathText :text="kpForm.formula_tip" />
          </div>
        </el-form-item>

        <el-form-item label="高频避坑指南">
          <el-input
            v-model="kpForm.pitfall_tip"
            type="textarea"
            :rows="2"
            placeholder="支持 $...$ LaTeX 公式，点明学生最容易踩坑的边界陷阱"
          />
          <div v-if="kpForm.pitfall_tip" class="live-math-preview warn">
            <span class="preview-tag">避坑预览：</span>
            <MathText :text="kpForm.pitfall_tip" />
          </div>
        </el-form-item>

        <div class="form-row-2">
          <el-form-item label="考点难度">
            <el-rate v-model="kpForm.difficulty" show-score />
          </el-form-item>
          <el-form-item label="期中/期末重要度">
            <el-rate v-model="kpForm.importance" show-score />
          </el-form-item>
        </div>
      </el-form>

      <template #footer>
        <el-button @click="kpDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="kpSaving" @click="submitKp">
          {{ editingKpId ? '保存考点更新' : '创建知识点' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- Create / Edit Error Tag Dialog -->
    <el-dialog
      v-model="tagDialogVisible"
      :title="editingTagId ? '✏️ 配置错因权重与记忆衰减系数' : '➕ 新增错因标签体系'"
      width="600px"
      destroy-on-close
    >
      <el-form :model="tagForm" label-width="135px">
        <div class="form-row-2">
          <el-form-item label="错因编码" required>
            <el-input
              v-model="tagForm.code"
              :disabled="Boolean(editingTagId)"
              placeholder="如 CONCEPT_CONFUSION"
            />
          </el-form-item>
          <el-form-item label="错因名称" required>
            <el-input v-model="tagForm.name" placeholder="如 概念混淆" />
          </el-form-item>
        </div>

        <div class="form-row-2">
          <el-form-item label="认知归类">
            <el-select
              v-model="tagForm.category"
              allow-create
              filterable
              style="width: 100%"
            >
              <el-option label="认知理解" value="认知理解" />
              <el-option label="记忆提取" value="记忆提取" />
              <el-option label="运算习惯" value="运算习惯" />
              <el-option label="审题建模" value="审题建模" />
              <el-option label="表达规范" value="表达规范" />
            </el-select>
          </el-form-item>

          <el-form-item label="视觉标识色">
            <div class="color-picker-row">
              <el-color-picker v-model="tagForm.color" />
              <div class="preset-dots">
                <span
                  v-for="c in colorPresets"
                  :key="c"
                  class="color-dot"
                  :style="{ backgroundColor: c }"
                  @click="tagForm.color = c"
                />
              </div>
            </div>
          </el-form-item>
        </div>

        <div class="form-row-2">
          <el-form-item label="聚类优先级权重">
            <el-input-number
              v-model="tagForm.severity_weight"
              :min="0.5"
              :max="3.0"
              :step="0.05"
              :precision="2"
              style="width: 100%"
            />
          </el-form-item>

          <el-form-item label="记忆间隔调节系数">
            <el-input-number
              v-model="tagForm.memory_interval_factor"
              :min="0.3"
              :max="2.5"
              :step="0.05"
              :precision="2"
              style="width: 100%"
              @change="generateIntervalsFromFactor"
            />
          </el-form-item>
        </div>

        <el-form-item label="推荐巩固时间轴">
          <div class="interval-input-row">
            <el-input
              v-model="tagForm.recommended_intervals"
              placeholder="例如：1天 → 3天 → 7天 → 14天 → 30天"
            />
            <el-button
              plain
              :icon="MagicStick"
              title="按调节系数自动换算五轮间隔"
              @click="generateIntervalsFromFactor"
            >
              按系数换算
            </el-button>
          </div>
        </el-form-item>

        <el-form-item label="AI 伴学诊断建议">
          <el-input
            v-model="tagForm.coach_advice"
            type="textarea"
            :rows="3"
            placeholder="针对该类错因的科学纠偏方法，将在聚类分析与AI记忆中心向学生展示"
          />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="tagDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="tagSaving" @click="submitTag">
          保存错因配置
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.taxonomy-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.header-card {
  padding: 20px 24px 6px;
}

.header-top {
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
  max-width: 880px;
}

.summary-pills {
  display: flex;
  gap: 10px;
}

.sum-pill {
  padding: 8px 14px;
  border-radius: 12px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}

.sum-pill span {
  font-size: 11px;
  color: #64748b;
}

.sum-pill strong {
  font-size: 17px;
  color: #4f46e5;
  font-weight: 800;
}

.top-tabs {
  margin-top: 12px;
}

.top-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}

.tab-workspace {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.toolbar-card {
  padding: 14px 18px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.toolbar-left,
.toolbar-right {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.subjects-stack {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.subject-section {
  padding: 18px 20px;
}

.subject-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-bottom: 14px;
  border-bottom: 1px solid #e2e8f0;
  margin-bottom: 14px;
}

.subject-title-wrap {
  display: flex;
  align-items: center;
  gap: 12px;
}

.chapter-count {
  font-size: 13px;
  font-weight: 600;
  color: #475569;
}

.chapters-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.chapter-block {
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  padding: 12px 14px;
  background: #fcfdff;
}

.chapter-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.chapter-name {
  font-size: 14px;
  font-weight: 700;
  color: #1e293b;
}

.chapter-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.code-pill {
  font-family: 'JetBrains Mono', Consolas, monospace;
  font-size: 11.5px;
  background: #f1f5f9;
  color: #334155;
  padding: 2px 6px;
  border-radius: 5px;
}

.kp-name {
  font-weight: 700;
  color: #0f172a;
  font-size: 13px;
}

.kp-desc {
  font-size: 11.5px;
  color: #64748b;
  margin-top: 2px;
}

.tip-box {
  font-size: 12px;
  padding: 6px 9px;
  border-radius: 8px;
  line-height: 1.5;
}

.tip-box.formula {
  background: #eef2ff;
  color: #312e81;
}

.tip-box.pitfall {
  background: #fffbeb;
  color: #92400e;
}

.muted-empty {
  font-size: 11.5px;
  color: #cbd5e1;
}

.rate-line {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  font-size: 11px;
  color: #64748b;
}

.science-callout {
  padding: 16px 20px;
  background: linear-gradient(135deg, #eef2ff 0%, #f8fafc 100%);
  border-color: #c7d2fe;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.callout-title {
  font-size: 14.5px;
  font-weight: 800;
  color: #1e1b4b;
}

.callout-text {
  margin: 6px 0 0;
  font-size: 12.5px;
  color: #334155;
  line-height: 1.6;
  max-width: 920px;
}

.callout-actions {
  display: flex;
  gap: 10px;
}

.tags-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.error-tag-card {
  padding: 18px;
  border-top-width: 4px;
  display: flex;
  flex-direction: column;
  gap: 11px;
}

.etag-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.etag-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.etag-badge {
  font-size: 14px;
  font-weight: 800;
  padding: 3px 12px;
  border-radius: 999px;
  border: 1px solid;
}

.etag-code {
  font-size: 11.5px;
  color: #64748b;
}

.etag-metrics {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.metric-chip {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  padding: 8px 10px;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.m-label {
  font-size: 11px;
  color: #64748b;
}

.m-val {
  font-size: 15px;
  font-weight: 800;
  color: #0f172a;
}

.factor-hint {
  font-size: 11px;
  font-weight: 600;
  color: #64748b;
}

.etag-intervals {
  font-size: 12px;
  padding: 8px 10px;
  border-radius: 9px;
  background: #f0f9ff;
  color: #0369a1;
}

.int-label {
  font-weight: 700;
}

.etag-advice {
  font-size: 12px;
  line-height: 1.55;
  color: #475569;
  background: #fffbeb;
  padding: 8px 10px;
  border-radius: 9px;
}

.adv-label {
  font-weight: 700;
  color: #92400e;
}

.form-row-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.live-math-preview {
  margin-top: 6px;
  width: 100%;
  padding: 8px 12px;
  border-radius: 8px;
  background: #eef2ff;
  border: 1px dashed #a5b4fc;
  font-size: 12.5px;
}

.live-math-preview.warn {
  background: #fffbeb;
  border-color: #fcd34d;
}

.preview-tag {
  font-size: 11px;
  font-weight: 700;
  color: #4f46e5;
}

.color-picker-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.preset-dots {
  display: flex;
  gap: 5px;
  flex-wrap: wrap;
}

.color-dot {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  cursor: pointer;
  border: 2px solid #ffffff;
  box-shadow: 0 0 0 1px rgba(15, 23, 42, 0.15);
}

.interval-input-row {
  display: flex;
  gap: 8px;
  width: 100%;
}

@media (max-width: 1200px) {
  .tags-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 780px) {
  .tags-grid,
  .form-row-2 {
    grid-template-columns: 1fr;
  }
}
</style>
