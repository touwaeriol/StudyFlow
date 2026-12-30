<script setup lang="ts">
import { computed } from 'vue'
import MathText from '@/components/common/MathText.vue'
import type { EncouragementDTO, PracticeSubmitResultDTO } from '@/types/api'
import { getMemoryLevelMeta } from './uiHelpers'

const props = defineProps<{
  encouragement: EncouragementDTO
  consolidationCard?: PracticeSubmitResultDTO['consolidation_card'] | null
  masteryDelta?: PracticeSubmitResultDTO['mastery_delta'] | null
  autoRecordedMistakeId?: number
}>()

const toneClass = computed(() => {
  if (props.encouragement.tone === 'milestone') return 'sf-enc--milestone'
  if (props.encouragement.tone === 'celebrate') return 'sf-enc--celebrate'
  return 'sf-enc--warm'
})

const toneEmoji = computed(() => {
  if (props.encouragement.tone === 'milestone') return '🏆'
  if (props.encouragement.tone === 'celebrate') return '🎉'
  return '🌱'
})

const oldMeta = computed(() =>
  props.masteryDelta ? getMemoryLevelMeta(props.masteryDelta.old_level) : null
)
const newMeta = computed(() =>
  props.masteryDelta ? getMemoryLevelMeta(props.masteryDelta.new_level) : null
)

const hasConsolidation = computed(() => {
  const c = props.consolidationCard
  return Boolean(c && (c.knowledge_name || c.formula_tip || c.pitfall_tip))
})
</script>

<template>
  <div class="sf-enc" :class="toneClass">
    <div class="sf-enc__header">
      <div class="sf-enc__icon">{{ toneEmoji }}</div>
      <div class="sf-enc__main">
        <div class="sf-enc__top-row">
          <span v-if="encouragement.badge" class="sf-enc__badge">{{ encouragement.badge }}</span>
          <span
            v-if="masteryDelta?.conquered_now || masteryDelta?.exited_priority_queue"
            class="sf-enc__milestone-pill"
          >
            🏅 已通过复验攻克 · 正式移出优先练习清单！
          </span>
          <span
            v-else-if="masteryDelta?.relapsed_to_priority"
            class="sf-enc__relapse-pill"
          >
            🛡️ 遗忘回退保护已触发 · 重新纳入优先清单强化
          </span>
          <span
            v-else-if="autoRecordedMistakeId && autoRecordedMistakeId > 0"
            class="sf-enc__recorded-pill"
          >
            📒 已自动记入错题整理本 (#{{ autoRecordedMistakeId }})
          </span>
        </div>
        <h4 class="sf-enc__headline">{{ encouragement.headline }}</h4>
        <p class="sf-enc__message">{{ encouragement.message }}</p>
      </div>
    </div>

    <!-- Memory Level Delta Strip -->
    <div v-if="masteryDelta && oldMeta && newMeta" class="sf-enc__delta">
      <div class="sf-enc__delta-left">
        <span class="sf-enc__delta-label">记忆巩固层级变动</span>
        <span class="sf-enc__level-chip" :style="{ color: oldMeta.color, background: oldMeta.bg }">
          {{ oldMeta.code }} {{ oldMeta.title }}
        </span>
        <span class="sf-enc__arrow">→</span>
        <span
          class="sf-enc__level-chip sf-enc__level-chip--new"
          :style="{ color: newMeta.color, background: newMeta.bg, borderColor: newMeta.border }"
        >
          {{ newMeta.code }} {{ newMeta.title }}
        </span>
      </div>
      <div v-if="masteryDelta.next_interval_label" class="sf-enc__delta-right">
        ⏰ 下次巩固节点：<strong>{{ masteryDelta.next_interval_label }}</strong>
      </div>
    </div>

    <!-- 30-Second Micro Consolidation Card -->
    <div v-if="hasConsolidation && consolidationCard" class="sf-enc__microcard">
      <div class="sf-enc__micro-header">
        <span class="sf-enc__micro-tag">⚡ 30秒核心知识点巩固微卡</span>
        <span v-if="consolidationCard.knowledge_name" class="sf-enc__micro-kp">
          {{ consolidationCard.knowledge_name }}
        </span>
      </div>
      <div class="sf-enc__micro-grid">
        <div v-if="consolidationCard.formula_tip" class="sf-enc__micro-box sf-enc__micro-box--formula">
          <div class="sf-enc__micro-title">📐 核心公式与规律</div>
          <MathText :text="consolidationCard.formula_tip" class="sf-enc__micro-body" />
        </div>
        <div v-if="consolidationCard.pitfall_tip" class="sf-enc__micro-box sf-enc__micro-box--pitfall">
          <div class="sf-enc__micro-title">🛡️ 考场避坑口诀</div>
          <MathText :text="consolidationCard.pitfall_tip" class="sf-enc__micro-body" />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sf-enc {
  border-radius: 16px;
  padding: 18px 20px;
  border: 1px solid transparent;
  transition: all 0.25s ease;
}

.sf-enc--celebrate {
  background: linear-gradient(135deg, #ecfdf5 0%, #f0fdf4 55%, #eef2ff 100%);
  border-color: #6ee7b7;
  box-shadow: 0 10px 26px -8px rgba(16, 185, 129, 0.2);
}

.sf-enc--milestone {
  background: linear-gradient(135deg, #fefce8 0%, #ecfdf5 55%, #eef2ff 100%);
  border-color: #fcd34d;
  box-shadow: 0 12px 28px -8px rgba(245, 158, 11, 0.24);
}

.sf-enc--warm {
  background: linear-gradient(135deg, #fffbeb 0%, #eef2ff 100%);
  border-color: #fde68a;
  box-shadow: 0 10px 24px -8px rgba(79, 70, 229, 0.12);
}

.sf-enc__header {
  display: flex;
  align-items: flex-start;
  gap: 14px;
}

.sf-enc__icon {
  width: 44px;
  height: 44px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.85);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 23px;
  flex-shrink: 0;
  box-shadow: 0 4px 12px rgba(15, 23, 42, 0.06);
}

.sf-enc__main {
  flex: 1;
  min-width: 0;
}

.sf-enc__top-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.sf-enc__badge {
  display: inline-flex;
  align-items: center;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: rgba(255, 255, 255, 0.92);
  color: #059669;
  border: 1px solid rgba(16, 185, 129, 0.25);
}

.sf-enc--warm .sf-enc__badge {
  color: #4f46e5;
  border-color: rgba(79, 70, 229, 0.25);
}

.sf-enc__milestone-pill {
  padding: 3px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: linear-gradient(135deg, #f59e0b, #10b981);
  color: #ffffff;
}

.sf-enc__relapse-pill {
  padding: 3px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  background: #fff7ed;
  color: #c2410c;
  border: 1px solid #fed7aa;
}

.sf-enc__recorded-pill {
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  background: #eef2ff;
  color: #4338ca;
  border: 1px solid #c7d2fe;
}

.sf-enc__headline {
  margin: 0 0 5px;
  font-size: 16.5px;
  font-weight: 800;
  color: #0f172a;
}

.sf-enc__message {
  margin: 0;
  font-size: 13.8px;
  line-height: 1.65;
  color: #334155;
}

.sf-enc__delta {
  margin-top: 14px;
  padding: 10px 14px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.78);
  border: 1px solid rgba(148, 163, 184, 0.22);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 13px;
}

.sf-enc__delta-left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.sf-enc__delta-label {
  font-weight: 600;
  color: #475569;
}

.sf-enc__level-chip {
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  border: 1px solid transparent;
}

.sf-enc__level-chip--new {
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.06);
}

.sf-enc__arrow {
  font-weight: 800;
  color: #64748b;
}

.sf-enc__delta-right {
  color: #334155;
  font-size: 12.5px;
}

.sf-enc__microcard {
  margin-top: 14px;
  background: #ffffff;
  border-radius: 13px;
  padding: 14px 16px;
  border: 1px solid rgba(79, 70, 229, 0.16);
}

.sf-enc__micro-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
}

.sf-enc__micro-tag {
  font-size: 12.5px;
  font-weight: 800;
  color: #4f46e5;
}

.sf-enc__micro-kp {
  font-size: 12.5px;
  font-weight: 600;
  color: #475569;
  background: #f1f5f9;
  padding: 2px 10px;
  border-radius: 999px;
}

.sf-enc__micro-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 10px;
}

.sf-enc__micro-box {
  padding: 10px 12px;
  border-radius: 10px;
}

.sf-enc__micro-box--formula {
  background: #f8fafc;
  border-left: 3px solid #4f46e5;
}

.sf-enc__micro-box--pitfall {
  background: #fffbeb;
  border-left: 3px solid #f59e0b;
}

.sf-enc__micro-title {
  font-size: 12px;
  font-weight: 700;
  color: #334155;
  margin-bottom: 4px;
}

.sf-enc__micro-body {
  font-size: 13px;
  color: #1e293b;
}
</style>
