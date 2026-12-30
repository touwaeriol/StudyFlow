<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Picture, Paperclip, Promotion, Close, Loading, VideoPause } from '@element-plus/icons-vue'
import { agentApi } from '@/api'
import type { AgentAttachmentDTO } from '@/types/api'

const props = withDefaults(
  defineProps<{
    modelValue: string
    attachments: AgentAttachmentDTO[]
    streaming?: boolean
    placeholder?: string
    rows?: number
    sendLabel?: string
    compact?: boolean
  }>(),
  {
    streaming: false,
    placeholder: '支持直接 Ctrl+V 粘贴截图/文件、拖拽上传试卷，或输入问题 (Enter 发送，Shift+Enter 换行)...',
    rows: 2,
    sendLabel: '发送',
    compact: false,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', val: string): void
  (e: 'update:attachments', list: AgentAttachmentDTO[]): void
  (e: 'send'): void
  (e: 'stop'): void
}>()

const uploadingCount = ref(0)
const isDragOver = ref(false)
const imageInputRef = ref<HTMLInputElement | null>(null)
const fileInputRef = ref<HTMLInputElement | null>(null)

function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

async function processFiles(rawFiles: File[]) {
  if (!rawFiles || rawFiles.length === 0) return
  const normalized: File[] = rawFiles.map((f, idx) => {
    if (!f.name || f.name === 'image.png' || f.name === 'blob') {
      const ext = f.type.split('/')[1] || 'png'
      const ts = new Date().toTimeString().slice(0, 8).replace(/:/g, '')
      return new File([f], `剪贴板截图_${ts}_${idx + 1}.${ext}`, { type: f.type || 'image/png' })
    }
    return f
  })

  uploadingCount.value += normalized.length
  try {
    const uploaded = await agentApi.uploadFiles(normalized)
    const merged = [...props.attachments, ...uploaded]
    emit('update:attachments', merged)
    ElMessage.success(`已添加 ${uploaded.length} 个附件并完成智能预处理`)
  } finally {
    uploadingCount.value = Math.max(0, uploadingCount.value - normalized.length)
  }
}

function handlePaste(e: ClipboardEvent) {
  const cd = e.clipboardData
  if (!cd) return

  const collected: File[] = []

  // 1. Check clipboard items (screenshots, copied images, copied Explorer/Finder files)
  if (cd.items && cd.items.length > 0) {
    for (let i = 0; i < cd.items.length; i++) {
      const item = cd.items[i]
      if (item.kind === 'file') {
        const f = item.getAsFile()
        if (f) collected.push(f)
      }
    }
  }

  // 2. Fallback to clipboardData.files if items didn't populate them
  if (collected.length === 0 && cd.files && cd.files.length > 0) {
    for (let i = 0; i < cd.files.length; i++) {
      collected.push(cd.files[i])
    }
  }

  if (collected.length > 0) {
    // Prevent raw filename/binary garbage paste when pasting pure files/images without text
    const hasPlainText = Array.from(cd.types || []).includes('text/plain') && cd.getData('text/plain').trim().length > 0
    if (!hasPlainText) {
      e.preventDefault()
    }
    void processFiles(collected)
  }
}

function handleDrop(e: DragEvent) {
  e.preventDefault()
  isDragOver.value = false
  const dt = e.dataTransfer
  if (!dt || !dt.files || dt.files.length === 0) return
  const files = Array.from(dt.files)
  void processFiles(files)
}

function handleDragOver(e: DragEvent) {
  e.preventDefault()
  if (e.dataTransfer?.types?.includes('Files')) {
    isDragOver.value = true
  }
}

function handleDragLeave(e: DragEvent) {
  e.preventDefault()
  isDragOver.value = false
}

function triggerImagePick() {
  imageInputRef.value?.click()
}

function triggerFilePick() {
  fileInputRef.value?.click()
}

function onFileInputChange(e: Event) {
  const input = e.target as HTMLInputElement
  if (input.files && input.files.length > 0) {
    void processFiles(Array.from(input.files))
  }
  input.value = ''
}

function removeAttachment(idx: number) {
  const copy = [...props.attachments]
  copy.splice(idx, 1)
  emit('update:attachments', copy)
}

function handleKeydown(e: KeyboardEvent) {
  if (e.isComposing) return
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    trySend()
  }
}

function trySend() {
  if (props.streaming || uploadingCount.value > 0) return
  const hasText = props.modelValue.trim().length > 0
  const hasFiles = props.attachments.length > 0
  if (!hasText && !hasFiles) return
  emit('send')
}

defineExpose({
  uploadExternalFiles: processFiles,
})
</script>

<template>
  <div
    class="sf-rich-composer"
    :class="{ 'is-dragover': isDragOver, 'is-compact': compact }"
    @dragover="handleDragOver"
    @dragleave="handleDragLeave"
    @drop="handleDrop"
  >
    <!-- Drag-and-drop overlay -->
    <div v-if="isDragOver" class="composer-drop-mask">
      <span>📥 松开鼠标上传错题截图、Word试卷 (.docx)、PDF、表格或文本资料</span>
    </div>

    <!-- Hidden file inputs -->
    <input
      ref="imageInputRef"
      type="file"
      accept="image/*"
      multiple
      style="display: none"
      @change="onFileInputChange"
    />
    <input
      ref="fileInputRef"
      type="file"
      accept="image/*,.docx,.pdf,.xlsx,.csv,.tsv,.txt,.md,.json,.yaml,.yml,.html,.xml,.py,.go,.js,.ts,.sql"
      multiple
      style="display: none"
      @change="onFileInputChange"
    />

    <!-- Pending Attachments Strip -->
    <div v-if="attachments.length > 0 || uploadingCount > 0" class="pending-strip">
      <div v-for="(att, idx) in attachments" :key="att.id || idx" class="pending-chip">
        <el-image
          v-if="att.kind === 'image'"
          :src="att.url"
          :preview-src-list="[att.url]"
          fit="cover"
          preview-teleported
          class="pending-thumb"
        />
        <div v-else class="pending-ext">{{ (att.ext || 'FILE').replace('.', '').toUpperCase() }}</div>

        <div class="pending-meta">
          <div class="pending-name" :title="att.name">{{ att.name }}</div>
          <div class="pending-sub" :title="att.parse_summary">
            {{ att.parse_summary || formatSize(att.size_bytes) }}
          </div>
        </div>

        <button type="button" class="pending-remove" title="移除附件" @click="removeAttachment(idx)">
          <el-icon><Close /></el-icon>
        </button>
      </div>

      <div v-if="uploadingCount > 0" class="pending-uploading">
        <el-icon class="is-loading"><Loading /></el-icon>
        <span>正在上传并解析 {{ uploadingCount }} 个文件...</span>
      </div>
    </div>

    <!-- Action Toolbar -->
    <div class="composer-toolbar">
      <div class="toolbar-left">
        <button type="button" class="tool-pill" :disabled="streaming" @click="triggerImagePick">
          <el-icon><Picture /></el-icon>
          <span>上传图片</span>
        </button>
        <button type="button" class="tool-pill" :disabled="streaming" @click="triggerFilePick">
          <el-icon><Paperclip /></el-icon>
          <span>上传试卷/文件 (Word·PDF·表格·文本)</span>
        </button>
        <span v-if="!compact" class="paste-tip">💡 支持直接 Ctrl+V 粘贴截图或本地文件 · 拖拽文件到此</span>
      </div>
    </div>

    <!-- Main Input Row -->
    <div class="composer-input-row">
      <textarea
        :value="modelValue"
        :rows="rows"
        :disabled="streaming"
        :placeholder="placeholder"
        class="composer-textarea"
        @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
        @paste="handlePaste"
        @keydown="handleKeydown"
      />

      <div class="composer-btn-col">
        <el-button
          v-if="streaming"
          type="danger"
          plain
          class="send-btn"
          :icon="VideoPause"
          @click="emit('stop')"
        >
          停止生成
        </el-button>
        <el-button
          v-else
          type="primary"
          class="send-btn"
          :loading="uploadingCount > 0"
          :disabled="!modelValue.trim() && attachments.length === 0"
          :icon="Promotion"
          @click="trySend"
        >
          {{ sendLabel }}
        </el-button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sf-rich-composer {
  position: relative;
  border-radius: 14px;
  border: 1.5px solid #dbe2ef;
  background: #ffffff;
  padding: 8px 12px 10px;
  transition: border-color 0.18s ease, box-shadow 0.18s ease;
}

.sf-rich-composer:focus-within {
  border-color: #6366f1;
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.12);
}

.sf-rich-composer.is-dragover {
  border-color: #4f46e5;
  background: #eef2ff;
}

.composer-drop-mask {
  position: absolute;
  inset: 0;
  z-index: 10;
  border-radius: 13px;
  background: rgba(238, 242, 255, 0.94);
  border: 2px dashed #4f46e5;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13.5px;
  font-weight: 700;
  color: #3730a3;
  pointer-events: none;
}

.pending-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding-bottom: 8px;
  margin-bottom: 6px;
  border-bottom: 1px dashed #e2e8f0;
}

.pending-chip {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: 280px;
  padding: 5px 8px;
  border-radius: 10px;
  background: #f8fafc;
  border: 1px solid #cbd5e1;
}

.pending-thumb {
  width: 40px;
  height: 40px;
  border-radius: 7px;
  flex-shrink: 0;
  border: 1px solid #e2e8f0;
}

.pending-ext {
  width: 40px;
  height: 40px;
  border-radius: 7px;
  background: #e0e7ff;
  color: #3730a3;
  font-size: 10.5px;
  font-weight: 800;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.pending-meta {
  flex: 1;
  min-width: 0;
}

.pending-name {
  font-size: 12px;
  font-weight: 600;
  color: #0f172a;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pending-sub {
  font-size: 11px;
  color: #059669;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pending-remove {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: none;
  background: #e2e8f0;
  color: #475569;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  padding: 0;
}

.pending-remove:hover {
  background: #ef4444;
  color: #ffffff;
}

.pending-uploading {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 10px;
  background: #eef2ff;
  color: #4338ca;
  font-size: 12px;
  font-weight: 600;
}

.composer-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.toolbar-left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.tool-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border-radius: 8px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  color: #334155;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s ease;
}

.tool-pill:hover:not(:disabled) {
  background: #eef2ff;
  border-color: #a5b4fc;
  color: #4338ca;
}

.tool-pill:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.paste-tip {
  font-size: 11.5px;
  color: #64748b;
  margin-left: 4px;
}

.composer-input-row {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}

.composer-textarea {
  flex: 1;
  width: 100%;
  border: none;
  outline: none;
  resize: none;
  background: transparent;
  font-family: inherit;
  font-size: 14px;
  line-height: 1.6;
  color: #0f172a;
  min-height: 44px;
  max-height: 160px;
}

.composer-textarea::placeholder {
  color: #94a3b8;
}

.composer-btn-col {
  flex-shrink: 0;
}

.send-btn {
  height: 40px;
  border-radius: 10px;
  padding: 0 18px;
  font-weight: 600;
}
</style>
