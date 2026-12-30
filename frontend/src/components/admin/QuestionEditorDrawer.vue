<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus, Delete, Check } from '@element-plus/icons-vue'
import { adminApi } from '@/api'
import type {
  QuestionDTO,
  ExamPaperDTO,
  KnowledgePointDTO,
  ErrorTagDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'

const props = defineProps<{
  modelValue: boolean
  editingQuestion: QuestionDTO | null
  presetPaperId?: number
  presetSubject?: string
  papers: ExamPaperDTO[]
  knowledgePoints: KnowledgePointDTO[]
  errorTags: ErrorTagDTO[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'saved'): void
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const saving = ref(false)

const form = reactive({
  code: '',
  subject: '物理',
  question_type: 'single_choice' as QuestionDTO['question_type'],
  paper_id: 0,
  difficulty: 3,
  score: 3,
  stem: '',
  options: ['A. ', 'B. ', 'C. ', 'D. '] as string[],
  imagesText: '',
  answer: '',
  explanation: '',
  consolidation_tip: '',
  knowledge_point_codes: [] as string[],
  prone_error_tag_codes: [] as string[],
})

const latexSnippets = [
  { label: '分式 a/b', code: '$\\frac{a}{b}$' },
  { label: '二次根式', code: '$\\sqrt{x^2+1}$' },
  { label: '幂运算', code: '$x^{2n}$' },
  { label: '全等三角形', code: '$\\triangle ABC \\cong \\triangle DEF$' },
  { label: '密度公式', code: '$\\rho = \\frac{m}{V}$' },
  { label: '透镜物距', code: '$f < u < 2f$' },
]

const isChoiceQuestion = computed(
  () => form.question_type === 'single_choice' || form.question_type === 'multi_choice'
)

const subjectFilteredPapers = computed(() => {
  return props.papers.filter((p) => !form.subject || p.subject === form.subject)
})

const subjectFilteredKps = computed(() => {
  const matched = props.knowledgePoints.filter((k) => k.subject === form.subject)
  return matched.length ? matched : props.knowledgePoints
})

const parsedImages = computed(() => {
  return form.imagesText
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean)
})

function resetOrHydrate() {
  const q = props.editingQuestion
  if (q) {
    form.code = q.code || ''
    form.subject = q.subject || '物理'
    form.question_type = q.question_type || 'single_choice'
    form.paper_id = q.paper_id || 0
    form.difficulty = q.difficulty || 3
    form.score = q.score || 3
    form.stem = q.stem || ''
    form.options =
      q.options && q.options.length ? [...q.options] : ['A. ', 'B. ', 'C. ', 'D. ']
    form.imagesText = (q.images || []).join('\n')
    form.answer = q.answer || ''
    form.explanation = q.explanation || ''
    form.consolidation_tip = q.consolidation_tip || ''
    form.knowledge_point_codes = (q.knowledge_points || []).map((k) => k.code)
    form.prone_error_tag_codes = (q.prone_error_tags || []).map((t) => t.code)
  } else {
    form.code = ''
    form.subject = props.presetSubject || '物理'
    form.question_type = 'single_choice'
    form.paper_id = props.presetPaperId || 0
    form.difficulty = 3
    form.score = 3
    form.stem = ''
    form.options = ['A. ', 'B. ', 'C. ', 'D. ']
    form.imagesText = ''
    form.answer = ''
    form.explanation = ''
    form.consolidation_tip = ''
    form.knowledge_point_codes = []
    form.prone_error_tag_codes = []
  }
}

watch(
  () => [props.modelValue, props.editingQuestion, props.presetPaperId, props.presetSubject],
  ([open]) => {
    if (open) {
      resetOrHydrate()
    }
  },
  { immediate: true }
)

function insertSnippet(snippet: string) {
  form.stem = form.stem ? `${form.stem} ${snippet}` : snippet
}

function addOption() {
  const nextLetter = String.fromCharCode(65 + form.options.length)
  form.options.push(`${nextLetter}. `)
}

function removeOption(idx: number) {
  if (form.options.length <= 2) {
    ElMessage.warning('选择题至少保留 2 个选项')
    return
  }
  form.options.splice(idx, 1)
}

function questionTypeLabel(t: string): string {
  const map: Record<string, string> = {
    single_choice: '单选题',
    multi_choice: '多选题',
    fill_blank: '填空题',
    short_answer: '解答 / 实验探究题',
  }
  return map[t] || t
}

async function handleSave() {
  if (!form.stem.trim()) {
    ElMessage.warning('请输入真题题干内容')
    return
  }
  if (!form.answer.trim()) {
    ElMessage.warning('请填写标准答案')
    return
  }

  const cleanedOptions = isChoiceQuestion.value
    ? form.options.map((o) => o.trim()).filter(Boolean)
    : []

  if (isChoiceQuestion.value && cleanedOptions.length < 2) {
    ElMessage.warning('请至少填写 2 个有效选项')
    return
  }

  const selectedPaper = props.papers.find((p) => p.id === form.paper_id)

  const payload = {
    code: form.code.trim() || undefined,
    subject: form.subject,
    question_type: form.question_type,
    paper_id: form.paper_id || 0,
    source_paper_title: selectedPaper?.title || props.editingQuestion?.source_paper_title || '',
    difficulty: form.difficulty,
    score: form.score,
    stem: form.stem.trim(),
    options: cleanedOptions,
    images: parsedImages.value,
    answer: form.answer.trim(),
    explanation: form.explanation.trim(),
    consolidation_tip: form.consolidation_tip.trim(),
    knowledge_point_codes: form.knowledge_point_codes,
    prone_error_tag_codes: form.prone_error_tag_codes,
  }

  saving.value = true
  try {
    if (props.editingQuestion?.id) {
      await adminApi.updateQuestion(props.editingQuestion.id, payload)
      ElMessage.success('真题更新成功')
    } else {
      await adminApi.createQuestion(payload)
      ElMessage.success('新结构化真题已入库')
    }
    visible.value = false
    emit('saved')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-drawer
    v-model="visible"
    size="1120px"
    destroy-on-close
    :title="editingQuestion ? `✏️ 编辑结构化真题 (#${editingQuestion.id})` : '➕ 录入结构化真题（支持 LaTeX 实时双栏预览）'"
  >
    <div class="editor-split">
      <!-- Left Form Column -->
      <div class="editor-form-pane">
        <el-form :model="form" label-position="top">
          <div class="grid-3">
            <el-form-item label="学科" required>
              <el-select v-model="form.subject" style="width: 100%">
                <el-option label="⚡ 物理" value="物理" />
                <el-option label="📐 数学" value="数学" />
                <el-option label="📜 语文" value="语文" />
              </el-select>
            </el-form-item>

            <el-form-item label="题型" required>
              <el-select v-model="form.question_type" style="width: 100%">
                <el-option label="单选题 (single_choice)" value="single_choice" />
                <el-option label="多选题 (multi_choice)" value="multi_choice" />
                <el-option label="填空题 (fill_blank)" value="fill_blank" />
                <el-option label="解答/实验综合题 (short_answer)" value="short_answer" />
              </el-select>
            </el-form-item>

            <el-form-item label="题目编码 (可选，自动生成)">
              <el-input v-model="form.code" placeholder="如 Q_PHY_LENS_018" />
            </el-form-item>
          </div>

          <div class="grid-3">
            <el-form-item label="关联源真题试卷" class="col-span-2">
              <el-select
                v-model="form.paper_id"
                filterable
                clearable
                placeholder="选择所属北京初二真题试卷（可选）"
                style="width: 100%"
              >
                <el-option :value="0" label="不绑定特定试卷（通用题库）" />
                <el-option
                  v-for="p in subjectFilteredPapers"
                  :key="p.id"
                  :value="p.id"
                  :label="`[${p.subject}] ${p.title}`"
                />
              </el-select>
            </el-form-item>

            <el-form-item label="分值 & 难度星级">
              <div class="score-diff-row">
                <el-input-number v-model="form.score" :min="1" :max="30" size="small" />
                <span class="unit-txt">分</span>
                <el-rate v-model="form.difficulty" />
              </div>
            </el-form-item>
          </div>

          <el-form-item label="真题题干（支持 $...$ 行内与 $$...$$ 块级 LaTeX 公式）" required>
            <div class="snippet-toolbar">
              <span class="snippet-label">快捷插入公式：</span>
              <button
                v-for="s in latexSnippets"
                :key="s.label"
                type="button"
                class="snippet-btn"
                @click="insertSnippet(s.code)"
              >
                {{ s.label }}
              </button>
            </div>
            <el-input
              v-model="form.stem"
              type="textarea"
              :rows="4"
              placeholder="请输入完整题干，数学/物理符号请使用 $...$ 包裹..."
            />
          </el-form-item>

          <el-form-item v-if="isChoiceQuestion" label="选择题选项列表（支持 LaTeX 公式）">
            <div class="options-editor">
              <div
                v-for="(_, idx) in form.options"
                :key="idx"
                class="option-row"
              >
                <el-input
                  v-model="form.options[idx]"
                  :placeholder="`选项 ${String.fromCharCode(65 + idx)} 内容，例如 ${String.fromCharCode(65 + idx)}. ...`"
                />
                <el-button
                  plain
                  type="danger"
                  size="small"
                  :icon="Delete"
                  @click="removeOption(idx)"
                />
              </div>
              <el-button size="small" plain :icon="Plus" @click="addOption">
                添加选项
              </el-button>
            </div>
          </el-form-item>

          <el-form-item label="标准答案" required>
            <el-input
              v-model="form.answer"
              :placeholder="isChoiceQuestion ? '如：D 或 AC' : '填写精确答案或评分要点（支持 LaTeX）'"
            />
          </el-form-item>

          <el-form-item label="分步详解与破题思路 (explanation)">
            <el-input
              v-model="form.explanation"
              type="textarea"
              :rows="3"
              placeholder="详细写出推导步骤、公式代入过程与关键采分点..."
            />
          </el-form-item>

          <el-form-item label="⚡ 30秒巩固口诀微卡 (consolidation_tip)">
            <el-input
              v-model="form.consolidation_tip"
              type="textarea"
              :rows="2"
              placeholder="例如：口诀：凹透镜发散推迟会聚，撤走凹透镜 → 像距变短 → 光屏靠近透镜！"
            />
          </el-form-item>

          <div class="grid-2">
            <el-form-item label="关联知识点 (多选)">
              <el-select
                v-model="form.knowledge_point_codes"
                multiple
                filterable
                collapse-tags
                collapse-tags-tooltip
                placeholder="绑定考查知识点"
                style="width: 100%"
              >
                <el-option
                  v-for="kp in subjectFilteredKps"
                  :key="kp.code"
                  :label="`${kp.name} (${kp.chapter})`"
                  :value="kp.code"
                />
              </el-select>
            </el-form-item>

            <el-form-item label="易错陷阱标签 (多选)">
              <el-select
                v-model="form.prone_error_tag_codes"
                multiple
                collapse-tags
                collapse-tags-tooltip
                placeholder="标注常见失分错因"
                style="width: 100%"
              >
                <el-option
                  v-for="tag in errorTags"
                  :key="tag.code"
                  :label="`${tag.name} (${tag.category})`"
                  :value="tag.code"
                />
              </el-select>
            </el-form-item>
          </div>

          <el-form-item label="配图地址（可选，每行一个如 /uploads/exam_media/xxx.png）">
            <el-input
              v-model="form.imagesText"
              type="textarea"
              :rows="2"
              placeholder="/uploads/exam_media/example.png"
            />
          </el-form-item>
        </el-form>
      </div>

      <!-- Right Live LaTeX Split Preview Column -->
      <div class="editor-preview-pane">
        <div class="preview-sticky">
          <div class="preview-header">
            <span class="preview-badge">👁️ 学生端 KaTeX 实时渲染预览</span>
            <span class="preview-meta">
              {{ form.subject }} · {{ questionTypeLabel(form.question_type) }} · {{ form.score }}分
            </span>
          </div>

          <div class="preview-card">
            <div class="pv-stem">
              <MathText :text="form.stem || '在此处实时预览题干与 LaTeX 数学物理公式渲染效果...'" />
            </div>

            <div v-if="parsedImages.length" class="pv-images">
              <img
                v-for="(imgUrl, i) in parsedImages"
                :key="i"
                :src="imgUrl"
                alt="题目配图"
                class="pv-img"
              />
            </div>

            <div v-if="isChoiceQuestion && form.options.length" class="pv-options">
              <div
                v-for="(opt, idx) in form.options"
                :key="idx"
                class="pv-option-item"
              >
                <MathText :text="opt" />
              </div>
            </div>

            <div class="pv-answer-block">
              <div class="pv-ans-line">
                <span class="pv-label">✅ 标准答案：</span>
                <MathText :text="form.answer || '—'" inline />
              </div>

              <div v-if="form.explanation" class="pv-exp-line">
                <div class="pv-label">📖 详细解析：</div>
                <MathText :text="form.explanation" />
              </div>

              <div v-if="form.consolidation_tip" class="pv-tip-card">
                <div class="pv-tip-title">⚡ 30秒巩固口诀微卡</div>
                <MathText :text="form.consolidation_tip" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="drawer-footer">
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" :icon="Check" :loading="saving" @click="handleSave">
          {{ editingQuestion ? '保存真题修改' : '确认录入真题库' }}
        </el-button>
      </div>
    </template>
  </el-drawer>
</template>

<style scoped>
.editor-split {
  display: grid;
  grid-template-columns: 1.2fr 0.95fr;
  gap: 22px;
  align-items: start;
}

.grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.col-span-2 {
  grid-column: span 2;
}

.grid-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.score-diff-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.unit-txt {
  font-size: 12px;
  color: #64748b;
}

.snippet-toolbar {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-bottom: 7px;
}

.snippet-label {
  font-size: 11.5px;
  color: #64748b;
}

.snippet-btn {
  border: 1px solid #c7d2fe;
  background: #eef2ff;
  color: #4338ca;
  border-radius: 6px;
  padding: 2px 8px;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
}

.snippet-btn:hover {
  background: #e0e7ff;
}

.options-editor {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.option-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.editor-preview-pane {
  position: sticky;
  top: 0;
}

.preview-sticky {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 14px;
  padding: 16px;
}

.preview-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.preview-badge {
  font-size: 12.5px;
  font-weight: 800;
  color: #4f46e5;
}

.preview-meta {
  font-size: 12px;
  color: #64748b;
}

.preview-card {
  background: #ffffff;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.pv-stem {
  font-size: 14px;
  color: #0f172a;
}

.pv-images {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.pv-img {
  max-width: 100%;
  max-height: 180px;
  border-radius: 8px;
  border: 1px solid #e2e8f0;
}

.pv-options {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.pv-option-item {
  padding: 8px 12px;
  border-radius: 9px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  font-size: 13px;
}

.pv-answer-block {
  border-top: 1px dashed #e2e8f0;
  padding-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  font-size: 13px;
}

.pv-label {
  font-weight: 700;
  color: #334155;
}

.pv-ans-line {
  color: #059669;
  font-weight: 600;
}

.pv-tip-card {
  background: linear-gradient(135deg, #fffbeb 0%, #fef3c7 100%);
  border: 1px solid #fcd34d;
  border-radius: 10px;
  padding: 10px 12px;
  color: #92400e;
  font-size: 12.5px;
}

.pv-tip-title {
  font-weight: 800;
  margin-bottom: 4px;
}

.drawer-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

@media (max-width: 960px) {
  .editor-split {
    grid-template-columns: 1fr;
  }
}
</style>
