<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { CopyDocument, Download, Document, View } from '@element-plus/icons-vue'
import MathText from '@/components/common/MathText.vue'
import type { AgentAttachmentDTO } from '@/types/api'

const props = withDefaults(
  defineProps<{
    attachments?: AgentAttachmentDTO[]
    compact?: boolean
    invertTheme?: boolean
  }>(),
  {
    attachments: () => [],
    compact: false,
    invertTheme: false,
  }
)

const previewDoc = ref<AgentAttachmentDTO | null>(null)
const docDialogVisible = ref(false)

const imageItems = computed(() => (props.attachments || []).filter((a) => a.kind === 'image'))
const docItems = computed(() => (props.attachments || []).filter((a) => a.kind !== 'image'))
const allImageUrls = computed(() => imageItems.value.map((i) => i.url))

function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function extBadge(ext: string): string {
  const clean = (ext || '').replace(/^\./, '').toUpperCase()
  return clean || 'FILE'
}

async function copyImageToClipboard(att: AgentAttachmentDTO) {
  try {
    if (!navigator.clipboard || typeof ClipboardItem === 'undefined') {
      await navigator.clipboard.writeText(window.location.origin + att.url)
      ElMessage.success('当前浏览器限制二进制剪贴板，已复制图片链接')
      return
    }
    const img = new Image()
    img.crossOrigin = 'anonymous'
    const pngBlob = await new Promise<Blob>((resolve, reject) => {
      img.onload = () => {
        const canvas = document.createElement('canvas')
        canvas.width = img.naturalWidth || img.width
        canvas.height = img.naturalHeight || img.height
        const ctx = canvas.getContext('2d')
        if (!ctx) {
          reject(new Error('Canvas context unavailable'))
          return
        }
        ctx.drawImage(img, 0, 0)
        canvas.toBlob((blob) => {
          if (blob) resolve(blob)
          else reject(new Error('PNG blob conversion failed'))
        }, 'image/png')
      }
      img.onerror = () => reject(new Error('Image load failed'))
      img.src = att.url
    })
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': pngBlob })])
    ElMessage.success('图片已复制到剪贴板，可直接粘贴使用')
  } catch {
    try {
      await navigator.clipboard.writeText(window.location.origin + att.url)
      ElMessage.success('已复制图片直链地址')
    } catch {
      ElMessage.warning('复制图片失败，请右键图片选择复制')
    }
  }
}

function openDocPreview(att: AgentAttachmentDTO) {
  previewDoc.value = att
  docDialogVisible.value = true
}

async function copyExtractedText(text?: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('文档解析文本已复制')
  } catch {
    ElMessage.warning('复制失败')
  }
}
</script>

<template>
  <div v-if="attachments && attachments.length > 0" class="sf-att-gallery" :class="{ 'is-compact': compact, 'is-invert': invertTheme }">
    <!-- Image Grid -->
    <div v-if="imageItems.length > 0" class="sf-att-images">
      <div v-for="(img, idx) in imageItems" :key="img.id || img.url" class="sf-att-img-card">
        <el-image
          :src="img.url"
          :preview-src-list="allImageUrls"
          :initial-index="idx"
          fit="cover"
          preview-teleported
          class="sf-att-img"
        />
        <div class="sf-att-img-actions">
          <button type="button" class="img-act-btn" title="复制图片到剪贴板" @click.stop="copyImageToClipboard(img)">
            <el-icon><CopyDocument /></el-icon>
            <span>复制图片</span>
          </button>
          <a :href="img.url" :download="img.name || 'image.png'" class="img-act-btn" title="下载原图" @click.stop>
            <el-icon><Download /></el-icon>
          </a>
        </div>
        <div class="sf-att-img-caption" :title="img.name">{{ img.name }}</div>
      </div>
    </div>

    <!-- Document Cards -->
    <div v-if="docItems.length > 0" class="sf-att-docs">
      <div v-for="doc in docItems" :key="doc.id || doc.url" class="sf-att-doc-card">
        <div class="doc-badge" :class="`doc-badge--${extBadge(doc.ext).toLowerCase()}`">
          {{ extBadge(doc.ext) }}
        </div>
        <div class="doc-info">
          <div class="doc-name-row">
            <span class="doc-name" :title="doc.name">{{ doc.name }}</span>
            <span v-if="doc.size_bytes" class="doc-size">{{ formatSize(doc.size_bytes) }}</span>
          </div>
          <div v-if="doc.parse_summary" class="doc-summary">{{ doc.parse_summary }}</div>
        </div>
        <div class="doc-actions">
          <button
            v-if="doc.extracted_text || (doc.preview_images && doc.preview_images.length > 0)"
            type="button"
            class="doc-btn"
            title="查看 AI 解析提取内容"
            @click="openDocPreview(doc)"
          >
            <el-icon><View /></el-icon>
            <span>解析预览</span>
          </button>
          <a :href="doc.url" :download="doc.name" class="doc-btn" title="下载原文件">
            <el-icon><Download /></el-icon>
          </a>
        </div>
      </div>
    </div>

    <!-- Extracted Document Text & Figures Preview Modal -->
    <el-dialog
      v-model="docDialogVisible"
      :title="`📄 附件解析预览：${previewDoc?.name || ''}`"
      width="680px"
      append-to-body
    >
      <div v-if="previewDoc" class="doc-preview-modal">
        <div class="doc-preview-meta">
          <el-tag size="small" type="success" effect="light">{{ previewDoc.parse_summary || '已提取文档内容' }}</el-tag>
          <el-button
            v-if="previewDoc.extracted_text"
            size="small"
            plain
            :icon="CopyDocument"
            @click="copyExtractedText(previewDoc.extracted_text)"
          >
            复制提取文本
          </el-button>
        </div>

        <div v-if="previewDoc.preview_images && previewDoc.preview_images.length > 0" class="doc-preview-figs">
          <div class="figs-label">提取的文档插图 / 页面渲染图（已同步送入 AI 视觉模型）：</div>
          <div class="figs-row">
            <el-image
              v-for="(pUrl, pIdx) in previewDoc.preview_images"
              :key="pUrl"
              :src="pUrl"
              :preview-src-list="previewDoc.preview_images"
              :initial-index="pIdx"
              fit="contain"
              preview-teleported
              class="fig-thumb"
            />
          </div>
        </div>

        <div v-if="previewDoc.extracted_text" class="doc-preview-body">
          <MathText :text="previewDoc.extracted_text" />
        </div>
        <div v-else class="doc-preview-empty">
          <el-icon><Document /></el-icon>
          <span>该文档无纯文本层，已自动通过高清图像模式送入 AI 视觉引擎识别。</span>
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<style scoped>
.sf-att-gallery {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 8px;
}

.sf-att-images {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.sf-att-img-card {
  position: relative;
  width: 168px;
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid rgba(148, 163, 184, 0.35);
  background: #f8fafc;
  box-shadow: 0 3px 10px rgba(15, 23, 42, 0.06);
}

.is-compact .sf-att-img-card {
  width: 132px;
}

.sf-att-img {
  display: block;
  width: 100%;
  height: 118px;
  cursor: zoom-in;
}

.is-compact .sf-att-img {
  height: 94px;
}

.sf-att-img-actions {
  position: absolute;
  top: 6px;
  right: 6px;
  display: flex;
  gap: 4px;
  opacity: 0;
  transition: opacity 0.16s ease;
}

.sf-att-img-card:hover .sf-att-img-actions {
  opacity: 1;
}

.img-act-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 3px 7px;
  border-radius: 7px;
  border: none;
  background: rgba(15, 23, 42, 0.78);
  color: #ffffff;
  font-size: 11px;
  cursor: pointer;
  text-decoration: none;
  backdrop-filter: blur(4px);
}

.img-act-btn:hover {
  background: #4f46e5;
}

.sf-att-img-caption {
  padding: 4px 8px;
  font-size: 11px;
  color: #475569;
  background: rgba(255, 255, 255, 0.92);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sf-att-docs {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sf-att-doc-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-radius: 11px;
  background: rgba(248, 250, 252, 0.96);
  border: 1px solid #cbd5e1;
  color: #0f172a;
}

.is-invert .sf-att-doc-card {
  background: rgba(255, 255, 255, 0.95);
  border-color: rgba(255, 255, 255, 0.4);
}

.doc-badge {
  flex-shrink: 0;
  padding: 5px 8px;
  border-radius: 8px;
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0.03em;
  background: #e0e7ff;
  color: #3730a3;
}

.doc-badge--pdf {
  background: #fee2e2;
  color: #b91c1c;
}

.doc-badge--docx,
.doc-badge--doc {
  background: #dbeafe;
  color: #1d4ed8;
}

.doc-badge--xlsx,
.doc-badge--csv {
  background: #d1fae5;
  color: #047857;
}

.doc-info {
  flex: 1;
  min-width: 0;
}

.doc-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.doc-name {
  font-size: 13px;
  font-weight: 600;
  color: #0f172a;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.doc-size {
  flex-shrink: 0;
  font-size: 11px;
  color: #64748b;
}

.doc-summary {
  font-size: 11.5px;
  color: #059669;
  margin-top: 2px;
}

.doc-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.doc-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  border-radius: 7px;
  border: 1px solid #cbd5e1;
  background: #ffffff;
  color: #334155;
  font-size: 11.5px;
  cursor: pointer;
  text-decoration: none;
}

.doc-btn:hover {
  border-color: #6366f1;
  color: #4f46e5;
}

.doc-preview-modal {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.doc-preview-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.doc-preview-figs {
  background: #f8fafc;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid #e2e8f0;
}

.figs-label {
  font-size: 12px;
  font-weight: 600;
  color: #475569;
  margin-bottom: 8px;
}

.figs-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.fig-thumb {
  width: 110px;
  height: 82px;
  border-radius: 8px;
  border: 1px solid #cbd5e1;
  background: #fff;
}

.doc-preview-body {
  max-height: 420px;
  overflow-y: auto;
  padding: 14px;
  border-radius: 10px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  font-size: 13.5px;
}

.doc-preview-empty {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 18px;
  color: #64748b;
  font-size: 13px;
}
</style>
