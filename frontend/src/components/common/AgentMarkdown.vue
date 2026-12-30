<script setup lang="ts">
import { computed } from 'vue'
import katex from 'katex'

const props = withDefaults(
  defineProps<{
    content?: string
  }>(),
  {
    content: '',
  }
)

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function renderInlineFormatting(escapedText: string): string {
  return escapedText
    .replace(/`([^`]+)`/g, '<code class="sf-md-code">$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\*([^*\n]+)\*/g, '<em>$1</em>')
}

function renderMarkdownWithMath(raw: string): string {
  if (!raw) return ''

  // Step 1: Extract math expressions and fenced code blocks into placeholders
  const placeholders: string[] = []
  const stash = (html: string) => {
    const token = `@@SF_TOKEN_${placeholders.length}@@`
    placeholders.push(html)
    return token
  }

  let working = raw.replace(/```(\w*)\n([\s\S]*?)```/g, (_m, _lang, code) => {
    return stash(`<pre class="sf-md-pre"><code>${escapeHtml(code.trimEnd())}</code></pre>`)
  })

  working = working.replace(/\$\$([\s\S]+?)\$\$/g, (_m, expr) => {
    try {
      return stash(
        `<div class="sf-md-math-block">${katex.renderToString(expr.trim(), {
          displayMode: true,
          throwOnError: false,
          strict: false,
        })}</div>`
      )
    } catch {
      return stash(`<pre class="sf-md-pre"><code>${escapeHtml(expr)}</code></pre>`)
    }
  })

  working = working.replace(/\$([^\n$]+?)\$/g, (_m, expr) => {
    try {
      return stash(
        katex.renderToString(expr.trim(), {
          displayMode: false,
          throwOnError: false,
          strict: false,
        })
      )
    } catch {
      return stash(`<code class="sf-md-code">${escapeHtml(expr)}</code>`)
    }
  })

  // Step 2: Line-by-line block markdown rendering
  const lines = working.split(/\r?\n/)
  const htmlBlocks: string[] = []
  let inList: 'ul' | 'ol' | null = null
  let tableRows: string[][] = []

  const flushList = () => {
    if (inList) {
      htmlBlocks.push(`</${inList}>`)
      inList = null
    }
  }

  const flushTable = () => {
    if (tableRows.length === 0) return
    let tbl = '<div class="sf-md-table-wrap"><table class="sf-md-table">'
    tableRows.forEach((cells, idx) => {
      if (idx === 1 && cells.every((c) => /^[-:\s]+$/.test(c))) {
        return
      }
      const tag = idx === 0 ? 'th' : 'td'
      tbl +=
        '<tr>' +
        cells.map((c) => `<${tag}>${renderInlineFormatting(escapeHtml(c.trim()))}</${tag}>`).join('') +
        '</tr>'
    })
    tbl += '</table></div>'
    htmlBlocks.push(tbl)
    tableRows = []
  }

  for (const rawLine of lines) {
    const trimmed = rawLine.trim()

    // Markdown table row
    if (trimmed.startsWith('|') && trimmed.endsWith('|') && trimmed.length > 2) {
      flushList()
      const cells = trimmed.slice(1, -1).split('|')
      tableRows.push(cells)
      continue
    } else {
      flushTable()
    }

    if (!trimmed) {
      flushList()
      continue
    }

    if (/^---+$/.test(trimmed)) {
      flushList()
      htmlBlocks.push('<hr class="sf-md-hr" />')
      continue
    }

    const headingMatch = trimmed.match(/^(#{1,4})\s+(.+)$/)
    if (headingMatch) {
      flushList()
      const level = Math.min(headingMatch[1].length + 1, 5)
      htmlBlocks.push(
        `<h${level} class="sf-md-h sf-md-h${level}">${renderInlineFormatting(escapeHtml(headingMatch[2]))}</h${level}>`
      )
      continue
    }

    if (trimmed.startsWith('> ')) {
      flushList()
      htmlBlocks.push(
        `<blockquote class="sf-md-quote">${renderInlineFormatting(escapeHtml(trimmed.slice(2)))}</blockquote>`
      )
      continue
    }

    const ulMatch = trimmed.match(/^[-*•]\s+(.+)$/)
    if (ulMatch) {
      if (inList !== 'ul') {
        flushList()
        htmlBlocks.push('<ul class="sf-md-list">')
        inList = 'ul'
      }
      htmlBlocks.push(`<li>${renderInlineFormatting(escapeHtml(ulMatch[1]))}</li>`)
      continue
    }

    const olMatch = trimmed.match(/^\d+[.)、]\s+(.+)$/)
    if (olMatch) {
      if (inList !== 'ol') {
        flushList()
        htmlBlocks.push('<ol class="sf-md-list">')
        inList = 'ol'
      }
      htmlBlocks.push(`<li>${renderInlineFormatting(escapeHtml(olMatch[1]))}</li>`)
      continue
    }

    flushList()
    htmlBlocks.push(`<p class="sf-md-p">${renderInlineFormatting(escapeHtml(trimmed))}</p>`)
  }

  flushList()
  flushTable()

  let finalHtml = htmlBlocks.join('\n')
  placeholders.forEach((ph, i) => {
    finalHtml = finalHtml.replace(`@@SF_TOKEN_${i}@@`, () => ph)
  })
  return finalHtml
}

const rendered = computed(() => renderMarkdownWithMath(props.content || ''))
</script>

<template>
  <div class="sf-agent-md" v-html="rendered" />
</template>

<style scoped>
.sf-agent-md {
  font-size: 14.5px;
  line-height: 1.78;
  color: #1e293b;
  word-break: break-word;
}
.sf-agent-md :deep(.sf-md-h) {
  margin: 14px 0 8px;
  font-weight: 700;
  color: #0f172a;
}
.sf-agent-md :deep(.sf-md-h2) {
  font-size: 17px;
  border-bottom: 1px solid #e2e8f0;
  padding-bottom: 6px;
}
.sf-agent-md :deep(.sf-md-h3) {
  font-size: 15.5px;
  color: #312e81;
}
.sf-agent-md :deep(.sf-md-h4) {
  font-size: 14.5px;
}
.sf-agent-md :deep(.sf-md-p) {
  margin: 7px 0;
}
.sf-agent-md :deep(.sf-md-list) {
  margin: 6px 0 10px;
  padding-left: 20px;
}
.sf-agent-md :deep(.sf-md-list li) {
  margin: 4px 0;
}
.sf-agent-md :deep(.sf-md-quote) {
  margin: 10px 0;
  padding: 8px 14px;
  border-left: 4px solid #6366f1;
  background: #eef2ff;
  border-radius: 0 10px 10px 0;
  color: #3730a3;
}
.sf-agent-md :deep(.sf-md-code) {
  padding: 2px 6px;
  border-radius: 6px;
  background: #f1f5f9;
  color: #be123c;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 0.92em;
}
.sf-agent-md :deep(.sf-md-pre) {
  margin: 10px 0;
  padding: 12px 14px;
  border-radius: 10px;
  background: #0f172a;
  color: #e2e8f0;
  overflow-x: auto;
  font-size: 13px;
}
.sf-agent-md :deep(.sf-md-math-block) {
  margin: 10px 0;
  overflow-x: auto;
}
.sf-agent-md :deep(.sf-md-hr) {
  border: none;
  border-top: 1px dashed #cbd5e1;
  margin: 12px 0;
}
.sf-agent-md :deep(.sf-md-table-wrap) {
  overflow-x: auto;
  margin: 10px 0;
}
.sf-agent-md :deep(.sf-md-table) {
  width: 100%;
  border-collapse: collapse;
  font-size: 13.5px;
}
.sf-agent-md :deep(.sf-md-table th),
.sf-agent-md :deep(.sf-md-table td) {
  border: 1px solid #e2e8f0;
  padding: 7px 11px;
  text-align: left;
}
.sf-agent-md :deep(.sf-md-table th) {
  background: #f8fafc;
  font-weight: 600;
  color: #334155;
}
</style>
