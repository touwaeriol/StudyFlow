<script setup lang="ts">
import { computed } from 'vue'
import { getSubjectMeta } from './uiHelpers'

const props = withDefaults(
  defineProps<{
    subject?: string
    size?: 'sm' | 'md' | 'lg'
    showEmoji?: boolean
  }>(),
  {
    subject: '综合',
    size: 'md',
    showEmoji: true,
  }
)

const meta = computed(() => getSubjectMeta(props.subject))
</script>

<template>
  <span
    class="sf-subject-pill"
    :class="`sf-subject-pill--${size}`"
    :style="{
      color: meta.color,
      backgroundColor: meta.bg,
      borderColor: meta.border,
    }"
  >
    <span v-if="showEmoji" class="sf-subject-pill__emoji">{{ meta.emoji }}</span>
    <span>{{ meta.label }}</span>
  </span>
</template>

<style scoped>
.sf-subject-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 600;
  border-radius: 999px;
  border: 1px solid transparent;
  line-height: 1.2;
  white-space: nowrap;
  user-select: none;
}

.sf-subject-pill--sm {
  padding: 2px 8px;
  font-size: 12px;
}

.sf-subject-pill--md {
  padding: 4px 11px;
  font-size: 12.5px;
}

.sf-subject-pill--lg {
  padding: 6px 14px;
  font-size: 13.5px;
}

.sf-subject-pill__emoji {
  font-size: 0.95em;
}
</style>
