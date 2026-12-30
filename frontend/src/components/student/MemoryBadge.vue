<script setup lang="ts">
import { computed } from 'vue'
import { getMemoryLevelMeta } from './uiHelpers'

const props = withDefaults(
  defineProps<{
    level?: number
    showTitle?: boolean
    size?: 'sm' | 'md'
  }>(),
  {
    level: 0,
    showTitle: true,
    size: 'md',
  }
)

const meta = computed(() => getMemoryLevelMeta(props.level))
</script>

<template>
  <el-tooltip placement="top" :show-after="200">
    <template #content>
      <div style="max-width: 260px; line-height: 1.55">
        <div style="font-weight: 700; margin-bottom: 3px">
          {{ meta.code }} · {{ meta.title }}（{{ meta.interval }}）
        </div>
        <div style="font-size: 12px; opacity: 0.9; margin-bottom: 3px">{{ meta.stage }}</div>
        <div style="font-size: 12px; opacity: 0.82">{{ meta.description }}</div>
      </div>
    </template>
    <span
      class="sf-memory-badge"
      :class="`sf-memory-badge--${size}`"
      :style="{
        color: meta.color,
        backgroundColor: meta.bg,
        borderColor: meta.border,
      }"
    >
      <span class="sf-memory-badge__dot" :style="{ backgroundColor: meta.color }" />
      <span class="sf-memory-badge__code">{{ meta.code }}</span>
      <span v-if="showTitle" class="sf-memory-badge__title">{{ meta.title }}</span>
    </span>
  </el-tooltip>
</template>

<style scoped>
.sf-memory-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  border-radius: 999px;
  border: 1px solid transparent;
  font-weight: 600;
  white-space: nowrap;
  cursor: help;
}

.sf-memory-badge--sm {
  padding: 2px 8px;
  font-size: 11.5px;
}

.sf-memory-badge--md {
  padding: 3px 10px;
  font-size: 12.5px;
}

.sf-memory-badge__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
}

.sf-memory-badge__code {
  font-weight: 800;
  letter-spacing: 0.02em;
}

.sf-memory-badge__title {
  font-weight: 600;
}
</style>
