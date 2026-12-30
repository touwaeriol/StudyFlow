<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Check, Picture, Close, Loading } from '@element-plus/icons-vue'
import { agentApi, bankApi, mistakeApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type {
  AgentAttachmentDTO,
  ErrorTagDTO,
  KnowledgePointDTO,
  MistakeDTO,
  QuestionDTO,
} from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import SubjectPill from './SubjectPill.vue'
import { getQuestionTypeLabel } from './uiHelpers'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    presetQuestion?: QuestionDTO | null
    errorTags: ErrorTagDTO[]
    knowledgePoints: KnowledgePointDTO[]
  }>(),
  {
    presetQuestion: null,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'created', mistake: MistakeDTO): void
}>()

const authStore = useAuthStore()
const activeTab = ref<'bank' | 'custom'>('bank')
const submitting = ref(false)

// Bank question search state
const bankLoading = ref(false)
const bankSubject = ref('')
const bankKeyword = ref('')
const bankQuestions = ref<QuestionDTO[]>([])
const selectedQuestion = ref<QuestionDTO | null>(null)

// Custom entry image upload / paste state
const customImages = ref<AgentAttachmentDTO[]>([])
const uploadingImages = ref(false)
const isImgDragOver = ref(false)
const customImgInputRef = ref<HTMLInputElement | null>(null)
const customImageUrls = computed(() => customImages.value.map((img) => img.url))

const reflectionTemplates = [
  '审题时漏看了关键限定条件，导致方向选反',
  '核心概念边界模糊，把正反过程记混了',
  '公式适用条件没对齐就盲目代入',
  '计算移项/去分母时符号出错，最后未验算',
  '古诗文/字音字形易混字记忆提取失误',
]

const form = reactive({
  subject: '物理',
  custom_type: 'single_choice',
  custom_stem: '',
  custom_option_a: '',
  custom_option_b: '',
  custom_option_c: '',
  custom_option_d: '',
  custom_answer: '',
  custom_explanation: '',
  my_wrong_answer: '',
  why_wrong: '',
  error_tag_codes: [] as string[],
  knowledge_point_codes: [] as string[],
  severity: 2,
})

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const activeSubjectForKp = computed(() => {
  if (activeTab.value === 'bank' && selectedQuestion.value) {
    return selectedQuestion.value.subject
  }
  return form.subject
})

const filteredKps = computed(() => {
  if (!activeSubjectForKp.value) return props.knowledgePoints
  return props.knowledgePoints.filter((kp) => kp.subject === activeSubjectForKp.value)
})

const isChoiceQuestion = computed(() => {
  if (activeTab.value === 'bank') {
    const t = selectedQuestion.value?.question_type
    return t === 'single_choice' || t === 'multi_choice'
  }
  return form.custom_type === 'single_choice' || form.custom_type === 'multi_choice'
})

async function searchBankQuestions() {
  bankLoading.value = true
  try {
    const res = await bankApi.listQuestions({
      subject: bankSubject.value || undefined,
      keyword: bankKeyword.value.trim() || undefined,
      page: 1,
      page_size: 10,
    })
    bankQuestions.value = res.items || []
  } finally {
    bankLoading.value = false
  }
}

function selectBankQuestion(q: QuestionDTO) {
  selectedQuestion.value = q
  form.subject = q.subject
  if (q.knowledge_points?.length) {
    form.knowledge_point_codes = q.knowledge_points.map((k) => k.code)
  }
  if (q.prone_error_tags?.length && form.error_tag_codes.length === 0) {
    form.error_tag_codes = q.prone_error_tags.slice(0, 2).map((t) => t.code)
  }
}

function appendTemplate(tpl: string) {
  form.why_wrong = form.why_wrong ? `${form.why_wrong}；${tpl}` : tpl
}

async function uploadCustomImageFiles(rawFiles: File[]) {
  const imgFiles = rawFiles.filter(
    (f) => f.type.startsWith('image/') || /\.(png|jpe?g|gif|webp|bmp)$/i.test(f.name || '')
  )
  if (imgFiles.length === 0) {
    ElMessage.warning('请选择或粘贴图片格式的错题截图（PNG / JPG / WebP）')
    return
  }
  const normalized = imgFiles.map((f, idx) => {
    if (!f.name || f.name === 'image.png' || f.name === 'blob') {
      const ext = f.type.split('/')[1] || 'png'
      const ts = new Date().toTimeString().slice(0, 8).replace(/:/g, '')
      return new File([f], `错题截图_${ts}_${idx + 1}.${ext}`, { type: f.type || 'image/png' })
    }
    return f
  })

  uploadingImages.value = true
  try {
    const uploaded = await agentApi.uploadFiles(normalized)
    customImages.value = [...customImages.value, ...uploaded.filter((u) => u.kind === 'image' || u.url)]
    ElMessage.success(`已上传 ${uploaded.length} 张错题原图`)
  } finally {
    uploadingImages.value = false
  }
}

function triggerCustomImagePick() {
  customImgInputRef.value?.click()
}

function onCustomImgInputChange(e: Event) {
  const input = e.target as HTMLInputElement
  if (input.files && input.files.length > 0) {
    void uploadCustomImageFiles(Array.from(input.files))
  }
  input.value = ''
}

function handleCustomImgDrop(e: DragEvent) {
  e.preventDefault()
  isImgDragOver.value = false
  if (e.dataTransfer?.files?.length) {
    void uploadCustomImageFiles(Array.from(e.dataTransfer.files))
  }
}

function handleCustomPaste(e: ClipboardEvent) {
  const cd = e.clipboardData
  if (!cd) return
  const files: File[] = []
  if (cd.items && cd.items.length > 0) {
    for (let i = 0; i < cd.items.length; i++) {
      const item = cd.items[i]
      if (item.kind === 'file') {
        const f = item.getAsFile()
        if (f && (f.type.startsWith('image/') || /\.(png|jpe?g|gif|webp|bmp)$/i.test(f.name))) {
          files.push(f)
        }
      }
    }
  }
  if (files.length === 0 && cd.files && cd.files.length > 0) {
    for (let i = 0; i < cd.files.length; i++) {
      const f = cd.files[i]
      if (f.type.startsWith('image/') || /\.(png|jpe?g|gif|webp|bmp)$/i.test(f.name)) {
        files.push(f)
      }
    }
  }
  if (files.length > 0) {
    const hasText = Array.from(cd.types || []).includes('text/plain') && cd.getData('text/plain').trim().length > 0
    if (!hasText) {
      e.preventDefault()
    }
    void uploadCustomImageFiles(files)
  }
}

function removeCustomImage(idx: number) {
  customImages.value.splice(idx, 1)
}

function resetForm() {
  form.subject = '物理'
  form.custom_type = 'single_choice'
  form.custom_stem = ''
  form.custom_option_a = ''
  form.custom_option_b = ''
  form.custom_option_c = ''
  form.custom_option_d = ''
  form.custom_answer = ''
  form.custom_explanation = ''
  form.my_wrong_answer = ''
  form.why_wrong = ''
  form.error_tag_codes = []
  form.knowledge_point_codes = []
  form.severity = 2
  customImages.value = []
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      resetForm()
      if (props.presetQuestion) {
        activeTab.value = 'bank'
        selectBankQuestion(props.presetQuestion)
      } else {
        activeTab.value = 'bank'
        selectedQuestion.value = null
        searchBankQuestions()
      }
    }
  }
)

async function handleSubmit() {
  if (activeTab.value === 'bank') {
    if (!selectedQuestion.value) {
      ElMessage.warning('请先从列表中点击选择一道北京真题')
      return
    }
  } else {
    if (!form.custom_stem.trim() && customImages.value.length === 0) {
      ElMessage.warning('请填写错题题干内容（支持 $LaTeX$ 公式）或上传/粘贴错题截图')
      return
    }
    if (!form.custom_answer.trim()) {
      ElMessage.warning('请填写该题的标准答案')
      return
    }
  }

  if (!form.my_wrong_answer.trim()) {
    ElMessage.warning('请记录一下你的当时错答，方便对比复盘')
    return
  }
  if (!form.why_wrong.trim()) {
    ElMessage.warning('请写一句“为什么错”，反思是攻克错题最关键的一步！')
    return
  }
  if (form.error_tag_codes.length === 0) {
    ElMessage.warning('请至少选择 1 个错因标签，用于智能聚类优先练习清单')
    return
  }

  submitting.value = true
  try {
    const customOptions =
      activeTab.value === 'custom' && isChoiceQuestion.value
        ? [
            form.custom_option_a ? `A. ${form.custom_option_a}` : '',
            form.custom_option_b ? `B. ${form.custom_option_b}` : '',
            form.custom_option_c ? `C. ${form.custom_option_c}` : '',
            form.custom_option_d ? `D. ${form.custom_option_d}` : '',
          ].filter(Boolean)
        : []

    const created = await mistakeApi.create({
      question_id: activeTab.value === 'bank' ? selectedQuestion.value?.id : undefined,
      subject: activeTab.value === 'bank' ? selectedQuestion.value!.subject : form.subject,
      custom_stem:
        activeTab.value === 'custom'
          ? form.custom_stem.trim() || '（详见错题原图截图）'
          : undefined,
      custom_type: activeTab.value === 'custom' ? form.custom_type : undefined,
      custom_options: activeTab.value === 'custom' ? customOptions : undefined,
      custom_images:
        activeTab.value === 'custom' && customImages.value.length > 0
          ? customImages.value.map((img) => img.url)
          : undefined,
      custom_answer: activeTab.value === 'custom' ? form.custom_answer.trim() : undefined,
      custom_explanation: activeTab.value === 'custom' ? form.custom_explanation.trim() : undefined,
      my_wrong_answer: form.my_wrong_answer.trim(),
      why_wrong: form.why_wrong.trim(),
      error_tag_codes: form.error_tag_codes,
      knowledge_point_codes: form.knowledge_point_codes,
      severity: form.severity,
    })

    await authStore.refreshProfile()
    ElMessage.success('错题已收录并自动编入智能优先练习清单！')
    emit('created', created)
    visible.value = false
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    title="📒 整理收录新错题 · 归因入库"
    width="820px"
    top="5vh"
    destroy-on-close
  >
    <el-tabs v-if="!presetQuestion" v-model="activeTab" class="create-tabs">
      <el-tab-pane label="🏛️ 从北京真题库选题录入" name="bank" />
      <el-tab-pane label="✍️ 自主手动录入错题（支持 LaTeX）" name="custom" />
    </el-tabs>

    <!-- Tab 1: Pick from True Question Bank -->
    <div v-if="activeTab === 'bank'" class="bank-picker-section">
      <template v-if="!presetQuestion">
        <div class="bank-search-bar">
          <el-select
            v-model="bankSubject"
            placeholder="全部学科"
            clearable
            style="width: 130px"
            @change="searchBankQuestions"
          >
            <el-option label="物理" value="物理" />
            <el-option label="数学" value="数学" />
            <el-option label="语文" value="语文" />
          </el-select>
          <el-input
            v-model="bankKeyword"
            placeholder="搜索北京真题关键词（如：凸透镜、分式、古诗默写…）"
            :prefix-icon="Search"
            clearable
            @keyup.enter="searchBankQuestions"
            @clear="searchBankQuestions"
          />
          <el-button type="primary" plain @click="searchBankQuestions">检索真题</el-button>
        </div>

        <div v-loading="bankLoading" class="bank-candidate-list">
          <div
            v-for="q in bankQuestions"
            :key="q.id"
            class="candidate-item"
            :class="{ 'candidate-item--selected': selectedQuestion?.id === q.id }"
            @click="selectBankQuestion(q)"
          >
            <div class="candidate-item__top">
              <div class="candidate-item__badges">
                <SubjectPill :subject="q.subject" size="sm" />
                <span class="q-type-chip">{{ getQuestionTypeLabel(q.question_type) }}</span>
                <span class="q-paper-chip">{{ q.source_paper_title }}</span>
              </div>
              <span v-if="selectedQuestion?.id === q.id" class="selected-mark">
                <el-icon><Check /></el-icon> 已选中
              </span>
            </div>
            <MathText :text="q.stem" class="candidate-item__stem" />
          </div>
          <div v-if="!bankLoading && !bankQuestions.length" class="empty-hint">
            未检索到匹配真题，可切换关键词或使用「自主手动录入错题」
          </div>
        </div>
      </template>

      <!-- Selected Question Preview Banner -->
      <div v-if="selectedQuestion" class="selected-preview">
        <div class="selected-preview__head">
          <SubjectPill :subject="selectedQuestion.subject" size="sm" />
          <strong>已选真题：{{ selectedQuestion.source_paper_title }}</strong>
          <span class="selected-ans">标准答案：{{ selectedQuestion.answer }}</span>
        </div>
        <MathText :text="selectedQuestion.stem" class="selected-preview__stem" />
      </div>
    </div>

    <!-- Tab 2: Custom Manual Entry -->
    <div v-else class="custom-entry-section" @paste="handleCustomPaste">
      <div class="row-2">
        <div class="form-block">
          <label class="f-label">所属学科 *</label>
          <el-radio-group v-model="form.subject" style="width: 100%">
            <el-radio-button value="物理">⚡ 物理</el-radio-button>
            <el-radio-button value="数学">📐 数学</el-radio-button>
            <el-radio-button value="语文">📜 语文</el-radio-button>
          </el-radio-group>
        </div>
        <div class="form-block">
          <label class="f-label">题型 *</label>
          <el-select v-model="form.custom_type" style="width: 100%">
            <el-option label="单选题" value="single_choice" />
            <el-option label="多选题" value="multi_choice" />
            <el-option label="填空题" value="fill_blank" />
            <el-option label="综合解答题" value="short_answer" />
          </el-select>
        </div>
      </div>

      <div class="form-block">
        <label class="f-label">错题题干 *（支持 $...$ 输入数学/物理公式，如 $\frac{1}{x-1}$）</label>
        <el-input
          v-model="form.custom_stem"
          type="textarea"
          :rows="3"
          placeholder="请输入题目完整题干..."
        />
        <div v-if="form.custom_stem.trim()" class="latex-preview">
          <span class="latex-preview__tag">公式排版预览：</span>
          <MathText :text="form.custom_stem" />
        </div>
      </div>

      <!-- Mistake Image / Screenshot Upload & Ctrl+V Paste Box -->
      <div class="form-block">
        <label class="f-label">
          🖼️ 错题原图 / 截图（支持点击上传、拖拽或在此处按 Ctrl+V 粘贴截图）
        </label>
        <input
          ref="customImgInputRef"
          type="file"
          accept="image/*"
          multiple
          hidden
          @change="onCustomImgInputChange"
        />
        <div
          class="mistake-img-dropzone"
          :class="{ 'is-dragover': isImgDragOver }"
          tabindex="0"
          @click="triggerCustomImagePick"
          @dragover.prevent="isImgDragOver = true"
          @dragleave.prevent="isImgDragOver = false"
          @drop="handleCustomImgDrop"
        >
          <el-icon v-if="uploadingImages" class="spin-icon" :size="20"><Loading /></el-icon>
          <el-icon v-else :size="20" color="#4F46E5"><Picture /></el-icon>
          <span>
            {{
              uploadingImages
                ? '正在上传错题截图...'
                : '点击选择图片、拖拽图片至此，或在弹窗内直接按 Ctrl+V 粘贴截图'
            }}
          </span>
        </div>

        <div v-if="customImages.length > 0" class="custom-img-thumbs">
          <div v-for="(img, idx) in customImages" :key="img.id || img.url" class="custom-img-item">
            <el-image
              :src="img.url"
              :preview-src-list="customImageUrls"
              :initial-index="idx"
              fit="cover"
              preview-teleported
              class="custom-img-el"
            />
            <button
              type="button"
              class="custom-img-del"
              title="移除图片"
              @click.stop="removeCustomImage(idx)"
            >
              <el-icon><Close /></el-icon>
            </button>
          </div>
        </div>
      </div>

      <div v-if="isChoiceQuestion" class="options-grid">
        <el-input v-model="form.custom_option_a" placeholder="选项 A 内容">
          <template #prepend>A</template>
        </el-input>
        <el-input v-model="form.custom_option_b" placeholder="选项 B 内容">
          <template #prepend>B</template>
        </el-input>
        <el-input v-model="form.custom_option_c" placeholder="选项 C 内容">
          <template #prepend>C</template>
        </el-input>
        <el-input v-model="form.custom_option_d" placeholder="选项 D 内容">
          <template #prepend>D</template>
        </el-input>
      </div>

      <div class="row-2">
        <div class="form-block">
          <label class="f-label">标准答案 *</label>
          <el-input v-model="form.custom_answer" placeholder="如：D 或 x = 3" />
        </div>
        <div class="form-block">
          <label class="f-label">解析/订正要点（选填）</label>
          <el-input v-model="form.custom_explanation" placeholder="记录老师讲评的关键步骤" />
        </div>
      </div>
    </div>

    <!-- Shared Reflection & Attribution Section -->
    <div class="attribution-box">
      <div class="attribution-box__title">🔍 错解对比与深层错因归因（决定优先练习清单权重）</div>

      <div class="row-2">
        <div class="form-block">
          <label class="f-label">❌ 我的当时错解 *</label>
          <div class="wrong-ans-row">
            <el-input
              v-model="form.my_wrong_answer"
              placeholder="填入你当时写错的选项或结果，例如 C"
            />
            <div v-if="isChoiceQuestion" class="quick-choice-chips">
              <button
                v-for="opt in ['A', 'B', 'C', 'D']"
                :key="opt"
                type="button"
                class="choice-chip"
                :class="{ 'choice-chip--active': form.my_wrong_answer === opt }"
                @click="form.my_wrong_answer = opt"
              >
                {{ opt }}
              </button>
            </div>
          </div>
        </div>

        <div class="form-block">
          <label class="f-label">⭐ 错误严重程度</label>
          <div style="padding-top: 4px">
            <el-rate
              v-model="form.severity"
              :max="3"
              show-text
              :texts="['偶发失误', '重点易错', '高频重灾区']"
            />
          </div>
        </div>
      </div>

      <div class="form-block">
        <label class="f-label">💡 为什么错？（一句话反思当时的思维卡点）*</label>
        <el-input
          v-model="form.why_wrong"
          type="textarea"
          :rows="2"
          placeholder="例如：拿走近视镜（凹透镜）后以为光线更发散，其实撤走发散透镜等于光线提前会聚！"
        />
        <div class="tpl-chips">
          <span class="tpl-chips__lbl">快捷灵感：</span>
          <button
            v-for="tpl in reflectionTemplates"
            :key="tpl"
            type="button"
            class="tpl-chip"
            @click="appendTemplate(tpl)"
          >
            + {{ tpl }}
          </button>
        </div>
      </div>

      <div class="row-2">
        <div class="form-block">
          <label class="f-label">🏷️ 错因标签（可多选）*</label>
          <el-select
            v-model="form.error_tag_codes"
            multiple
            placeholder="请选择错因标签"
            style="width: 100%"
          >
            <el-option
              v-for="tag in errorTags"
              :key="tag.code"
              :label="`${tag.name}（${tag.category}）`"
              :value="tag.code"
            />
          </el-select>
        </div>

        <div class="form-block">
          <label class="f-label">🧭 对应知识点（可多选）</label>
          <el-select
            v-model="form.knowledge_point_codes"
            multiple
            filterable
            placeholder="关联初二核心考点"
            style="width: 100%"
          >
            <el-option
              v-for="kp in filteredKps"
              :key="kp.code"
              :label="`${kp.name}（${kp.chapter}）`"
              :value="kp.code"
            />
          </el-select>
        </div>
      </div>
    </div>

    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="submitting" @click="handleSubmit">
        确认收录并加入优先攻克清单
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.create-tabs {
  margin-top: -10px;
}

.bank-search-bar {
  display: flex;
  gap: 10px;
  margin-bottom: 12px;
}

.bank-candidate-list {
  max-height: 210px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-right: 4px;
  margin-bottom: 12px;
}

.candidate-item {
  padding: 10px 14px;
  border-radius: 12px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  cursor: pointer;
  transition: all 0.16s ease;
}

.candidate-item:hover {
  border-color: #818cf8;
  background: #ffffff;
}

.candidate-item--selected {
  border-color: #10b981;
  background: #ecfdf5;
}

.candidate-item__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 5px;
}

.candidate-item__badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.q-type-chip {
  font-size: 11.5px;
  padding: 1px 7px;
  border-radius: 6px;
  background: #e2e8f0;
  color: #475569;
  font-weight: 600;
}

.q-paper-chip {
  font-size: 11.5px;
  color: #64748b;
}

.selected-mark {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 12px;
  font-weight: 800;
  color: #059669;
}

.candidate-item__stem {
  font-size: 13px;
  color: #1e293b;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.selected-preview {
  padding: 12px 14px;
  border-radius: 12px;
  background: #eef2ff;
  border: 1px solid #c7d2fe;
  margin-bottom: 14px;
}

.selected-preview__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: #1e1b4b;
  margin-bottom: 6px;
}

.selected-ans {
  margin-left: auto;
  font-weight: 700;
  color: #059669;
  background: #ffffff;
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 12px;
}

.selected-preview__stem {
  font-size: 13px;
  color: #334155;
}

.custom-entry-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 14px;
}

.options-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.latex-preview {
  margin-top: 6px;
  padding: 8px 12px;
  border-radius: 10px;
  background: #f8fafc;
  border: 1px dashed #cbd5e1;
  font-size: 13px;
}

.latex-preview__tag {
  font-size: 11.5px;
  font-weight: 700;
  color: #6366f1;
}

.attribution-box {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 14px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.attribution-box__title {
  font-size: 13.5px;
  font-weight: 800;
  color: #0f172a;
}

.row-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.form-block {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.f-label {
  font-size: 12.5px;
  font-weight: 700;
  color: #334155;
}

.wrong-ans-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.quick-choice-chips {
  display: flex;
  gap: 4px;
}

.choice-chip {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  border: 1px solid #cbd5e1;
  background: #ffffff;
  font-weight: 700;
  cursor: pointer;
}

.choice-chip--active {
  background: #ef4444;
  color: #ffffff;
  border-color: #ef4444;
}

.tpl-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
}

.tpl-chips__lbl {
  font-size: 11.5px;
  color: #64748b;
}

.tpl-chip {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  color: #475569;
  cursor: pointer;
}

.tpl-chip:hover {
  border-color: #6366f1;
  color: #4f46e5;
}

.empty-hint {
  text-align: center;
  padding: 18px;
  font-size: 12.5px;
  color: #94a3b8;
}

.mistake-img-dropzone {
  padding: 12px 16px;
  border-radius: 12px;
  border: 1.5px dashed #a5b4fc;
  background: #f5f7ff;
  color: #4338ca;
  font-size: 12.8px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  cursor: pointer;
  transition: all 0.16s ease;
  outline: none;
}

.mistake-img-dropzone:hover,
.mistake-img-dropzone:focus,
.mistake-img-dropzone.is-dragover {
  background: #eef2ff;
  border-color: #4f46e5;
  box-shadow: 0 0 0 3px rgba(79, 70, 229, 0.12);
}

.custom-img-thumbs {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 8px;
}

.custom-img-item {
  position: relative;
  width: 86px;
  height: 86px;
  border-radius: 10px;
  overflow: hidden;
  border: 1px solid #cbd5e1;
  background: #ffffff;
}

.custom-img-el {
  width: 100%;
  height: 100%;
}

.custom-img-del {
  position: absolute;
  top: 4px;
  right: 4px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: none;
  background: rgba(15, 23, 42, 0.72);
  color: #ffffff;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  font-size: 11px;
}

.custom-img-del:hover {
  background: #ef4444;
}

.spin-icon {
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

@media (max-width: 720px) {
  .row-2,
  .options-grid {
    grid-template-columns: 1fr;
  }
}
</style>
