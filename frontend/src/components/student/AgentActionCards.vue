<script setup lang="ts">
import { useRouter } from 'vue-router'
import { Lightning, CircleCheck, ChatLineRound, Notebook } from '@element-plus/icons-vue'
import type { AgentActionCardDTO } from '@/types/api'
import SubjectPill from './SubjectPill.vue'

defineProps<{
  cards: AgentActionCardDTO[]
}>()

const emit = defineEmits<{
  (e: 'navigate'): void
}>()

const router = useRouter()

function goMission(sessionId?: string) {
  if (!sessionId) return
  emit('navigate')
  router.push({
    path: '/practice',
    query: { session_id: sessionId },
  })
}

function goMistakeBook() {
  emit('navigate')
  router.push('/mistakes')
}
</script>

<template>
  <div v-if="cards && cards.length > 0" class="agent-actions-stack">
    <template v-for="(card, idx) in cards" :key="`${card.type}-${card.session_id || card.mistake_id || idx}`">
      <!-- 1. Agent Custom Practice Mission Card -->
      <div v-if="card.type === 'practice_mission'" class="mission-card">
        <div class="mission-card__main">
          <div class="mission-card__badges">
            <span class="mission-tag">🎯 AI Agent 定制靶向真题包</span>
            <SubjectPill v-if="card.subject" :subject="card.subject" size="sm" />
            <span v-if="card.question_count" class="q-count-chip">
              精选 {{ card.question_count }} 道北京初二真题
            </span>
          </div>

          <h4 class="mission-card__title">
            {{ card.title || 'AI 靶向变式真题突击训练包' }}
          </h4>
          <p class="mission-card__desc">
            {{
              card.reason_banner ||
              card.description ||
              '系统已结合你的薄弱错因与记忆等级，从北京名校真题库精准组装本套训练包。'
            }}
          </p>
        </div>

        <div class="mission-card__cta">
          <el-button
            type="primary"
            size="large"
            class="enter-mission-btn"
            @click="goMission(card.session_id)"
          >
            <el-icon style="margin-right: 6px"><Lightning /></el-icon>
            ⚡ 立即进入定制训练场
          </el-button>
        </div>
      </div>

      <!-- 2. Mistake Enriched Confirmation Card -->
      <div v-else-if="card.type === 'mistake_enriched'" class="enriched-card">
        <div class="enriched-card__icon">
          <el-icon :size="20"><CircleCheck /></el-icon>
        </div>
        <div class="enriched-card__body">
          <div class="enriched-card__title">
            ✨ 已将 AI 错因诊断批注写入错题 #{{ card.mistake_id }}
          </div>
          <div class="enriched-card__desc">
            {{
              card.description ||
              card.title ||
              '核心思维断层批注与错因标签已同步写入你的错题整理本，优先清单权重已自动校准。'
            }}
          </div>
        </div>
        <el-button size="small" type="success" plain @click="goMistakeBook">
          查看错题本
        </el-button>
      </div>

      <!-- 2.5 Mistake Recorded from Image/Chat Card -->
      <div v-else-if="card.type === 'mistake_recorded'" class="recorded-card">
        <div class="recorded-card__icon">
          <el-icon :size="20"><Notebook /></el-icon>
        </div>
        <div class="recorded-card__body">
          <div class="recorded-card__top">
            <span class="recorded-card__title">
              📒 AI 已将图片/对话错题结构化录入错题本 (#{{ card.mistake_id }})
            </span>
            <SubjectPill v-if="card.subject" :subject="card.subject" size="sm" />
          </div>
          <div v-if="card.title" class="recorded-card__subtitle">{{ card.title }}</div>
          <div class="recorded-card__desc">
            {{
              card.description ||
              '题目、错因标签与避坑提示已自动归档至错题整理本，并纳入智能优先练习清单！'
            }}
          </div>
        </div>
        <el-button size="small" type="primary" plain @click="goMistakeBook">
          📖 前往错题本查看
        </el-button>
      </div>

      <!-- 3. Companion Encouragement Sent Card -->
      <div v-else-if="card.type === 'encouragement_sent'" class="encourage-card">
        <el-icon :size="18" color="#D97706"><ChatLineRound /></el-icon>
        <div>
          <strong>💌 {{ card.title || '伴学鼓励寄语已更新' }}</strong>
          <div v-if="card.description" class="encourage-card__desc">{{ card.description }}</div>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.agent-actions-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 14px;
}

.mission-card {
  padding: 18px 20px;
  border-radius: 16px;
  background: linear-gradient(135deg, #1e1b4b 0%, #312e81 55%, #065f46 100%);
  color: #ffffff;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  box-shadow: 0 14px 28px -10px rgba(49, 46, 129, 0.4);
}

.mission-card__main {
  flex: 1;
  min-width: 240px;
}

.mission-card__badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.mission-tag {
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 800;
  background: rgba(52, 211, 153, 0.22);
  color: #6ee7b7;
  border: 1px solid rgba(110, 231, 183, 0.4);
}

.q-count-chip {
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 700;
  background: rgba(255, 255, 255, 0.14);
  color: #fde68a;
}

.mission-card__title {
  margin: 0 0 6px;
  font-size: 16px;
  font-weight: 850;
  color: #ffffff;
}

.mission-card__desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.55;
  color: rgba(226, 232, 240, 0.88);
}

.enter-mission-btn {
  border-radius: 12px;
  font-weight: 800;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  border: none;
  box-shadow: 0 8px 18px -4px rgba(16, 185, 129, 0.5);
}

.enriched-card {
  padding: 13px 16px;
  border-radius: 13px;
  background: linear-gradient(135deg, #ecfdf5 0%, #f0fdf4 100%);
  border: 1px solid #6ee7b7;
  display: flex;
  align-items: center;
  gap: 12px;
}

.enriched-card__icon {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  background: #10b981;
  color: #ffffff;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.enriched-card__body {
  flex: 1;
  min-width: 0;
}

.enriched-card__title {
  font-size: 13.8px;
  font-weight: 800;
  color: #065f46;
}

.enriched-card__desc {
  font-size: 12.5px;
  color: #047857;
  margin-top: 2px;
  line-height: 1.5;
}

.recorded-card {
  padding: 14px 16px;
  border-radius: 14px;
  background: linear-gradient(135deg, #ecfdf5 0%, #eef2ff 100%);
  border: 1px solid #818cf8;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  box-shadow: 0 8px 20px -8px rgba(79, 70, 229, 0.18);
}

.recorded-card__icon {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  background: linear-gradient(135deg, #10b981 0%, #4f46e5 100%);
  color: #ffffff;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.recorded-card__body {
  flex: 1;
  min-width: 200px;
}

.recorded-card__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.recorded-card__title {
  font-size: 13.8px;
  font-weight: 800;
  color: #1e1b4b;
}

.recorded-card__subtitle {
  font-size: 12.8px;
  font-weight: 700;
  color: #3730a3;
  margin-top: 2px;
}

.recorded-card__desc {
  font-size: 12.5px;
  color: #334155;
  margin-top: 2px;
  line-height: 1.5;
}

.encourage-card {
  padding: 12px 14px;
  border-radius: 12px;
  background: #fffbeb;
  border: 1px solid #fde68a;
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: #92400e;
}

.encourage-card__desc {
  font-size: 12px;
  margin-top: 2px;
}
</style>
