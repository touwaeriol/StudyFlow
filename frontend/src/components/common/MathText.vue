<script setup lang="ts">
import { computed } from 'vue'
import katex from 'katex'

const props = withDefaults(
  defineProps<{
    text?: string
    inline?: boolean
  }>(),
  {
    text: '',
    inline: false,
  }
)

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

const renderedHtml = computed(() => {
  const src = props.text || ''
  if (!src) return ''
  // Match $$...$$, \[...\], \(...\), or $...$
  const regex = /(\$\$[\s\S]+?\$\$|\\\[[\s\S]+?\\\]|\\\([\s\S]+?\\\)|\$[^\n$]+?\$)/g
  let lastIndex = 0
  let out = ''
  let match: RegExpExecArray | null
  while ((match = regex.exec(src)) !== null) {
    if (match.index > lastIndex) {
      out += escapeHtml(src.slice(lastIndex, match.index)).replace(/\n/g, '<br/>')
    }
    const token = match[0]
    let isDisplay = false
    let expr = ''
    if (token.startsWith('$$')) {
      isDisplay = true
      expr = token.slice(2, -2)
    } else if (token.startsWith('\\[')) {
      isDisplay = true
      expr = token.slice(2, -2)
    } else if (token.startsWith('\\(')) {
      isDisplay = false
      expr = token.slice(2, -2)
    } else {
      isDisplay = false
      expr = token.slice(1, -1)
    }
    try {
      out += katex.renderToString(expr.trim(), {
        displayMode: isDisplay,
        throwOnError: false,
        strict: false,
      })
    } catch {
      out += `<code>${escapeHtml(expr)}</code>`
    }
    lastIndex = regex.lastIndex
  }
  if (lastIndex < src.length) {
    out += escapeHtml(src.slice(lastIndex)).replace(/\n/g, '<br/>')
  }
  return out
})
</script>

<template>
  <component :is="inline ? 'span' : 'div'" class="sf-math-text" v-html="renderedHtml" />
</template>

<style scoped>
.sf-math-text {
  line-height: 1.75;
  word-break: break-word;
}
.sf-math-text :deep(.katex) {
  font-size: 1.04em;
}
</style>
