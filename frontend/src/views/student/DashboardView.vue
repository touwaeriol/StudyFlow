<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  Lightning,
  Cpu,
  Trophy,
  Warning,
  Aim,
  ArrowRight,
  Refresh,
  Notebook,
} from '@element-plus/icons-vue'
import { studentApi } from '@/api'
import type { PriorityQueueItemDTO, StudentDashboardDTO } from '@/types/api'
import SubjectPill from '@/components/student/SubjectPill.vue'
import MemoryBadge from '@/components/student/MemoryBadge.vue'
import MathText from '@/components/common/MathText.vue'
import { getSubjectMeta, formatReviewCountdown } from '@/components/student/uiHelpers'

const router = useRouter()
const loading = ref(true)
const dashboard = ref<StudentDashboardDTO | null>(null)

async function loadDashboard() {
  loading.value = true
  try {
    dashboard.value = await studentApi.getDashboard()
  } finally {
    loading.value = false
  }
}

const accuracyPercent = computed(() => {
  const val = dashboard.value?.user_summary?.today_accuracy ?? 0
  return Math.max(0, Math.min(100, Math.round(val)))
})

const goalProgress = computed(() => {
  const summary = dashboard.value?.user_summary
  if (!summary || !summary.daily_goal) return 0
  return Math.min(100, Math.round((summary.today_practiced / summary.daily_goal) * 100))
})

const ringStrokeDashoffset = computed(() => {
  const circumference = 2 * Math.PI * 36
  return circumference - (accuracyPercent.value / 100) * circumference
})

const totalMemoryItems = computed(() => {
  const dist = dashboard.value?.memory_distribution || []
  return dist.reduce((acc, cur) => acc + cur.count, 0)
})

function startPriorityItem(item?: PriorityQueueItemDTO) {
  if (item) {
    router.push({
      path: '/practice',
      query: {
        mode: 'priority_cluster',
        subject: item.subject,
        knowledge_point_code: item.knowledge_point_code,
        error_tag_code: item.error_tag_code,
      },
    })
  } else {
    router.push({ path: '/practice', query: { mode: 'priority_cluster' } })
  }
}

function startMemoryReview() {
  router.push({ path: '/practice', query: { mode: 'memory_review' } })
}

function startErrorTagPractice(tagCode: string) {
  router.push({
    path: '/practice',
    query: { mode: 'error_tag', error_tag_code: tagCode },
  })
}

onMounted(() => {
  loadDashboard()
})
</script>

<template>
  <div class="dashboard-view">
    <div v-if="loading && !dashboard" class="sf-card" style="padding: 28px">
      <el-skeleton :rows="10" animated />
    </div>

    <template v-else-if="dashboard">
      <!-- 1. Warm Family Encouragement & Today Progress Hero Banner -->
      <section class="family-hero">
        <div class="family-hero__left">
          <div class="greeting-row">
            <span class="greeting-tag">🌟 今日学习舱已就绪</span>
            <span class="greeting-grade">
              {{ dashboard.user_summary.grade }} · {{ dashboard.user_summary.level_title }}
            </span>
          </div>
          <h2 class="greeting-title">
            加油，{{ dashboard.user_summary.nickname }}！今天攻克一道错题，考场就多一分笃定
          </h2>

          <div class="sister-note">
            <div class="sister-note__header">
              <span class="sister-note__badge">
                💌 来自 {{ dashboard.user_summary.parent_note_author || '姐姐伴学' }} 的暖心寄语
              </span>
            </div>
            <p class="sister-note__text">
              “{{
                dashboard.user_summary.parent_note ||
                '小航加油！咱们把高频错因一个个吃透，复验达标移出清单就是看得见的进步！'
              }}”
            </p>
          </div>
        </div>

        <div class="family-hero__right">
          <div class="today-stat-box">
            <div class="today-counter">
              <div class="today-counter__label">今日真题推练进度</div>
              <div class="today-counter__nums">
                <strong>{{ dashboard.user_summary.today_practiced }}</strong>
                <span>/ {{ dashboard.user_summary.daily_goal || 10 }} 题</span>
              </div>
              <el-progress
                :percentage="goalProgress"
                :stroke-width="8"
                :show-text="false"
                color="#34D399"
                style="margin: 10px 0 8px"
              />
              <div class="today-counter__sub">
                今日已答对 <b>{{ dashboard.user_summary.today_correct }}</b> 题 · 连续打卡
                <b>{{ dashboard.user_summary.streak_days }}</b> 天
              </div>
            </div>

            <div class="accuracy-ring-wrap">
              <svg class="accuracy-ring" width="88" height="88" viewBox="0 0 88 88">
                <circle
                  cx="44"
                  cy="44"
                  r="36"
                  fill="none"
                  stroke="rgba(255,255,255,0.16)"
                  stroke-width="8"
                />
                <circle
                  cx="44"
                  cy="44"
                  r="36"
                  fill="none"
                  stroke="#34D399"
                  stroke-width="8"
                  stroke-linecap="round"
                  :stroke-dasharray="2 * Math.PI * 36"
                  :stroke-dashoffset="ringStrokeDashoffset"
                  transform="rotate(-90 44 44)"
                />
              </svg>
              <div class="accuracy-ring__text">
                <div class="accuracy-ring__val">{{ accuracyPercent }}%</div>
                <div class="accuracy-ring__lbl">今日正确率</div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 2. Four Core KPI Cards -->
      <section class="kpi-grid">
        <div
          class="kpi-card sf-card sf-card-hover kpi-card--rose"
          @click="router.push({ path: '/mistakes', query: { status: 'unconquered' } })"
        >
          <div class="kpi-card__icon">
            <el-icon :size="22"><Warning /></el-icon>
          </div>
          <div class="kpi-card__body">
            <div class="kpi-card__label">待攻克错题（优先清单内）</div>
            <div class="kpi-card__value">{{ dashboard.kpi.unconquered_mistakes }}</div>
            <div class="kpi-card__sub">累计错题本共 {{ dashboard.kpi.total_mistakes }} 道</div>
          </div>
        </div>

        <div
          class="kpi-card sf-card sf-card-hover kpi-card--emerald"
          @click="router.push({ path: '/clusters', query: { tab: 'archive' } })"
        >
          <div class="kpi-card__icon">
            <el-icon :size="22"><Trophy /></el-icon>
          </div>
          <div class="kpi-card__body">
            <div class="kpi-card__label">已攻克退出清单</div>
            <div class="kpi-card__value">
              {{ dashboard.kpi.conquered_mistakes }}
              <span class="kpi-card__rate">{{ dashboard.kpi.conquest_rate.toFixed(1) }}%</span>
            </div>
            <div class="kpi-card__sub">复验达标后自动移出优先清单</div>
          </div>
        </div>

        <div
          class="kpi-card sf-card sf-card-hover kpi-card--amber"
          @click="router.push('/memory')"
        >
          <div class="kpi-card__icon">
            <el-icon :size="22"><Cpu /></el-icon>
          </div>
          <div class="kpi-card__body">
            <div class="kpi-card__label">今日待记忆保鲜</div>
            <div class="kpi-card__value">{{ dashboard.kpi.due_reviews_today }}</div>
            <div class="kpi-card__sub">
              {{ dashboard.kpi.consolidating_count }} 个知识点在 L2–L5 巩固中
            </div>
          </div>
        </div>

        <div
          class="kpi-card sf-card sf-card-hover kpi-card--indigo"
          @click="router.push('/clusters')"
        >
          <div class="kpi-card__icon">
            <el-icon :size="22"><Aim /></el-icon>
          </div>
          <div class="kpi-card__body">
            <div class="kpi-card__label">高频优先突击簇</div>
            <div class="kpi-card__value">{{ dashboard.kpi.priority_items_count }}</div>
            <div class="kpi-card__sub">按学科 × 知识点 × 错因权重排序</div>
          </div>
        </div>
      </section>

      <!-- 3. AI Daily Study & Memory Advice Card -->
      <section class="ai-advice-card sf-card">
        <div class="ai-advice__main">
          <div class="ai-advice__badge-row">
            <span class="ai-chip">🤖 AI 学情与记忆规划顾问</span>
            <el-button link size="small" :icon="Refresh" @click="loadDashboard">刷新学情</el-button>
          </div>
          <h3 class="ai-advice__headline">
            {{
              dashboard.ai_daily_advice?.headline ||
              '今日建议先完成到期记忆保鲜，再集中火力突破优先练习清单榜首薄弱簇！'
            }}
          </h3>
          <ul v-if="dashboard.ai_daily_advice?.highlights?.length" class="ai-advice__list">
            <li v-for="(tip, idx) in dashboard.ai_daily_advice.highlights" :key="idx">
              {{ tip }}
            </li>
          </ul>
          <div class="ai-agent-quick-row">
            <button
              type="button"
              class="agent-quick-btn agent-quick-btn--audit"
              @click="router.push({ path: '/ai-coach', query: { scene: 'profile_audit' } })"
            >
              🤖 启动 AI Agent 深度学情诊断
            </button>
            <button
              type="button"
              class="agent-quick-btn agent-quick-btn--mission"
              @click="router.push({ path: '/ai-coach', query: { scene: 'custom_mission' } })"
            >
              🎯 让 AI 定制靶向真题包
            </button>
          </div>
        </div>
        <div class="ai-advice__actions">
          <el-button
            type="primary"
            size="large"
            class="cta-btn cta-btn--primary"
            @click="startPriorityItem(dashboard.priority_queue?.[0])"
          >
            <el-icon style="margin-right: 6px"><Lightning /></el-icon>
            ⚡ 开启优先错因攻克
          </el-button>
          <el-button
            size="large"
            class="cta-btn cta-btn--emerald"
            @click="startMemoryReview"
          >
            <el-icon style="margin-right: 6px"><Cpu /></el-icon>
            🧠 完成今日记忆巩固 ({{ dashboard.kpi.due_reviews_today }})
          </el-button>
        </div>
      </section>

      <!-- 4. Two-Column Workbench: Priority Queue Top List + Analytics Column -->
      <section class="workbench-grid">
        <!-- Left: Top Priority Practice Queue -->
        <div class="sf-card panel-card">
          <div class="panel-header">
            <div>
              <h3 class="panel-title">🔥 智能优先练习清单 Top 突击榜</h3>
              <p class="panel-sub">系统自动聚类你的未攻克错题，连对达标即可复验移出清单</p>
            </div>
            <el-button link type="primary" @click="router.push('/clusters')">
              查看全部清单 <el-icon><ArrowRight /></el-icon>
            </el-button>
          </div>

          <div v-if="!dashboard.priority_queue?.length" class="empty-box">
            <div class="empty-box__emoji">🎉</div>
            <div class="empty-box__title">太棒了！当前优先练习清单已全部清空！</div>
            <p class="empty-box__desc">你可以前往北京初二真题馆挑战新套卷，或完成今日记忆保鲜巩固。</p>
            <el-button type="primary" plain @click="router.push('/bank')">前往北京真题馆</el-button>
          </div>

          <div v-else class="priority-list">
            <div
              v-for="item in dashboard.priority_queue.slice(0, 5)"
              :key="item.cluster_key"
              class="p-item"
            >
              <div class="p-item__rank" :class="`p-item__rank--${Math.min(item.rank, 4)}`">
                #{{ item.rank }}
              </div>

              <div class="p-item__body">
                <div class="p-item__top">
                  <SubjectPill :subject="item.subject" size="sm" />
                  <span class="p-item__kp">{{ item.knowledge_point_name }}</span>
                  <span
                    class="error-tag-pill"
                    :style="{
                      color: item.error_tag_color || '#EF4444',
                      backgroundColor: `${item.error_tag_color || '#EF4444'}15`,
                      borderColor: `${item.error_tag_color || '#EF4444'}40`,
                    }"
                  >
                    {{ item.error_tag_name }}
                  </span>
                  <MemoryBadge :level="item.memory_level" size="sm" :show-title="false" />
                </div>

                <div class="p-item__reason">{{ item.priority_reason }}</div>

                <div class="p-item__progress-row">
                  <span class="streak-tag">
                    🎯 攻克进度：连对
                    <b>{{ item.consecutive_correct }}/{{ item.target_streak_to_conquer }}</b>
                    次即可移出优先清单
                  </span>
                  <span class="match-count">匹配北京真题 {{ item.matched_true_questions }} 道</span>
                </div>
              </div>

              <div class="p-item__action">
                <el-button type="primary" class="push-btn" @click="startPriorityItem(item)">
                  立即推题攻克
                </el-button>
              </div>
            </div>
          </div>
        </div>

        <!-- Right: Subject Mastery + High-Freq Error Overview + L0-L5 Pyramid -->
        <div class="side-stack">
          <!-- Three Subjects Mastery -->
          <div class="sf-card panel-card">
            <div class="panel-header" style="margin-bottom: 14px">
              <div>
                <h3 class="panel-title">📊 三科掌握度诊断</h3>
                <p class="panel-sub">初二核心学科考点覆盖与练习正确率</p>
              </div>
            </div>

            <div class="subject-list">
              <div
                v-for="sub in dashboard.subject_mastery"
                :key="sub.subject"
                class="sub-card"
              >
                <div class="sub-card__top">
                  <SubjectPill :subject="sub.subject" size="md" />
                  <span class="sub-card__score" :style="{ color: getSubjectMeta(sub.subject).color }">
                    掌握度 {{ sub.mastery_score }}%
                  </span>
                </div>
                <el-progress
                  :percentage="Math.min(100, Math.round(sub.mastery_score))"
                  :stroke-width="8"
                  :show-text="false"
                  :color="getSubjectMeta(sub.subject).color"
                  style="margin: 9px 0"
                />
                <div class="sub-card__meta">
                  <span>已掌握 {{ sub.mastered_kp }}/{{ sub.total_kp }} 考点</span>
                  <span>正确率 {{ sub.accuracy.toFixed(1) }}%</span>
                  <span>错题 {{ sub.mistake_count }} 道</span>
                </div>
              </div>
            </div>
          </div>

          <!-- High Frequency Error Causes Overview -->
          <div class="sf-card panel-card">
            <div class="panel-header" style="margin-bottom: 12px">
              <div>
                <h3 class="panel-title">🔎 高频错因概览</h3>
                <p class="panel-sub">点击错因可直接开启专项真题排雷</p>
              </div>
              <el-button link type="primary" size="small" @click="router.push('/mistakes')">
                <el-icon style="margin-right: 3px"><Notebook /></el-icon>错题本
              </el-button>
            </div>

            <div v-if="!dashboard.top_error_clusters?.length" class="mini-empty">
              暂无错因统计数据
            </div>
            <div v-else class="cluster-mini-list">
              <div
                v-for="cl in dashboard.top_error_clusters.slice(0, 4)"
                :key="cl.tag_code"
                class="cluster-mini-item"
                @click="startErrorTagPractice(cl.tag_code)"
              >
                <div class="cluster-mini-item__left">
                  <span class="cluster-dot" :style="{ backgroundColor: cl.color || '#EF4444' }" />
                  <span class="cluster-name">{{ cl.tag_name }}</span>
                  <span class="cluster-unconquered">待攻克 {{ cl.unconquered_count }}</span>
                </div>
                <div class="cluster-mini-item__right">
                  <span class="cluster-share">{{ cl.share_percent.toFixed(0) }}%</span>
                  <el-icon><ArrowRight /></el-icon>
                </div>
              </div>
            </div>
          </div>

          <!-- L0-L5 Memory Pyramid Mini Bar & Due Today Preview -->
          <div class="sf-card panel-card">
            <div class="panel-header" style="margin-bottom: 12px">
              <div>
                <h3 class="panel-title">🧠 L0–L5 记忆巩固金字塔</h3>
                <p class="panel-sub">L2 及以上代表已复验攻克并退出优先清单</p>
              </div>
              <el-button link type="primary" size="small" @click="router.push('/memory')">
                详情 <el-icon><ArrowRight /></el-icon>
              </el-button>
            </div>

            <div v-if="totalMemoryItems > 0" class="pyramid-bar">
              <el-tooltip
                v-for="lv in dashboard.memory_distribution"
                :key="lv.level"
                :content="`${lv.name}: ${lv.count} 个`"
                placement="top"
              >
                <div
                  v-show="lv.count > 0"
                  class="pyramid-bar__seg"
                  :style="{
                    width: `${(lv.count / totalMemoryItems) * 100}%`,
                    backgroundColor: lv.color,
                  }"
                />
              </el-tooltip>
            </div>

            <div class="pyramid-legend">
              <div
                v-for="lv in dashboard.memory_distribution"
                :key="lv.level"
                class="pyramid-legend__item"
              >
                <span class="pyramid-legend__dot" :style="{ backgroundColor: lv.color }" />
                <span class="pyramid-legend__name">{{ lv.name }}</span>
                <strong class="pyramid-legend__cnt">{{ lv.count }}</strong>
              </div>
            </div>

            <div v-if="dashboard.due_reviews?.length" class="due-mini-section">
              <div class="due-mini-header">⏰ 今日急需记忆保鲜 ({{ dashboard.due_reviews.length }})</div>
              <div
                v-for="due in dashboard.due_reviews.slice(0, 2)"
                :key="due.id"
                class="due-mini-card"
                @click="startMemoryReview"
              >
                <div class="due-mini-card__top">
                  <SubjectPill :subject="due.subject" size="sm" :show-emoji="false" />
                  <span class="due-mini-card__kp">{{ due.knowledge_point_name }}</span>
                  <span class="due-mini-card__time">{{ formatReviewCountdown(due.next_review_at).text }}</span>
                </div>
                <MathText :text="due.question_stem" class="due-mini-card__stem" />
              </div>
            </div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.dashboard-view {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.family-hero {
  border-radius: 22px;
  padding: 26px 28px;
  background: linear-gradient(135deg, #1e1b4b 0%, #3730a3 52%, #4f46e5 100%);
  color: #ffffff;
  display: grid;
  grid-template-columns: 1.35fr 0.95fr;
  gap: 24px;
  align-items: center;
  box-shadow: 0 18px 38px -12px rgba(49, 46, 129, 0.35);
}

.greeting-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 10px;
}

.greeting-tag {
  padding: 4px 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: rgba(52, 211, 153, 0.2);
  color: #6ee7b7;
  border: 1px solid rgba(110, 231, 183, 0.35);
}

.greeting-grade {
  font-size: 12.5px;
  color: rgba(224, 231, 255, 0.85);
}

.greeting-title {
  margin: 0 0 16px;
  font-size: 22px;
  font-weight: 850;
  line-height: 1.35;
}

.sister-note {
  background: rgba(255, 255, 255, 0.11);
  border: 1px solid rgba(253, 230, 138, 0.38);
  border-radius: 15px;
  padding: 13px 16px;
  backdrop-filter: blur(8px);
}

.sister-note__header {
  margin-bottom: 5px;
}

.sister-note__badge {
  font-size: 12px;
  font-weight: 700;
  color: #fde68a;
}

.sister-note__text {
  margin: 0;
  font-size: 14px;
  line-height: 1.6;
  color: #f8fafc;
}

.today-stat-box {
  background: rgba(15, 23, 42, 0.32);
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 18px;
  padding: 18px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
}

.today-counter {
  flex: 1;
  min-width: 0;
}

.today-counter__label {
  font-size: 12.5px;
  color: rgba(226, 232, 240, 0.8);
}

.today-counter__nums {
  margin-top: 4px;
  display: flex;
  align-items: baseline;
  gap: 6px;
}

.today-counter__nums strong {
  font-size: 30px;
  font-weight: 900;
  color: #ffffff;
}

.today-counter__nums span {
  font-size: 13.5px;
  color: rgba(226, 232, 240, 0.78);
}

.today-counter__sub {
  font-size: 12px;
  color: rgba(226, 232, 240, 0.85);
}

.accuracy-ring-wrap {
  position: relative;
  width: 88px;
  height: 88px;
  flex-shrink: 0;
}

.accuracy-ring__text {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
}

.accuracy-ring__val {
  font-size: 18px;
  font-weight: 900;
  color: #6ee7b7;
  line-height: 1.1;
}

.accuracy-ring__lbl {
  font-size: 10.5px;
  color: rgba(226, 232, 240, 0.8);
  margin-top: 2px;
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 16px;
}

.kpi-card {
  padding: 18px 20px;
  display: flex;
  align-items: flex-start;
  gap: 14px;
  cursor: pointer;
}

.kpi-card__icon {
  width: 46px;
  height: 46px;
  border-radius: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.kpi-card--rose .kpi-card__icon {
  background: #fef2f2;
  color: #ef4444;
}

.kpi-card--emerald .kpi-card__icon {
  background: #ecfdf5;
  color: #10b981;
}

.kpi-card--amber .kpi-card__icon {
  background: #fffbeb;
  color: #f59e0b;
}

.kpi-card--indigo .kpi-card__icon {
  background: #eef2ff;
  color: #4f46e5;
}

.kpi-card__label {
  font-size: 12.5px;
  font-weight: 600;
  color: #64748b;
}

.kpi-card__value {
  font-size: 28px;
  font-weight: 900;
  color: #0f172a;
  line-height: 1.25;
  margin: 3px 0;
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.kpi-card__rate {
  font-size: 12.5px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
  background: #ecfdf5;
  color: #059669;
}

.kpi-card__sub {
  font-size: 12px;
  color: #94a3b8;
}

.ai-advice-card {
  padding: 20px 24px;
  background: linear-gradient(135deg, #ffffff 0%, #f5f7ff 100%);
  border: 1px solid #c7d2fe;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
}

.ai-advice__main {
  flex: 1;
  min-width: 0;
}

.ai-advice__badge-row {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
}

.ai-chip {
  display: inline-flex;
  align-items: center;
  padding: 3px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 800;
  background: #eef2ff;
  color: #4338ca;
  border: 1px solid #c7d2fe;
}

.ai-advice__headline {
  margin: 0 0 8px;
  font-size: 16.5px;
  font-weight: 800;
  color: #0f172a;
  line-height: 1.45;
}

.ai-advice__list {
  margin: 0;
  padding-left: 18px;
  color: #475569;
  font-size: 13.5px;
  line-height: 1.65;
}

.ai-agent-quick-row {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 12px;
}

.agent-quick-btn {
  padding: 7px 14px;
  border-radius: 999px;
  font-size: 12.5px;
  font-weight: 800;
  cursor: pointer;
  transition: all 0.18s ease;
}

.agent-quick-btn--audit {
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  color: #ffffff;
  border: none;
  box-shadow: 0 6px 16px -6px rgba(79, 70, 229, 0.55);
}

.agent-quick-btn--audit:hover {
  transform: translateY(-1px);
  box-shadow: 0 10px 20px -6px rgba(79, 70, 229, 0.65);
}

.agent-quick-btn--mission {
  background: #ffffff;
  color: #4338ca;
  border: 1px solid #a5b4fc;
}

.agent-quick-btn--mission:hover {
  background: #eef2ff;
  border-color: #6366f1;
}

.ai-advice__actions {
  display: flex;
  flex-direction: column;
  gap: 10px;
  flex-shrink: 0;
}

.cta-btn {
  border-radius: 12px;
  font-weight: 700;
  min-width: 224px;
  margin-left: 0 !important;
}

.cta-btn--primary {
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border: none;
  box-shadow: 0 8px 20px -6px rgba(79, 70, 229, 0.45);
}

.cta-btn--emerald {
  background: #ecfdf5;
  color: #047857;
  border: 1px solid #6ee7b7;
}

.cta-btn--emerald:hover {
  background: #d1fae5;
  color: #065f46;
}

.workbench-grid {
  display: grid;
  grid-template-columns: 1.45fr 1fr;
  gap: 20px;
  align-items: start;
}

.panel-card {
  padding: 22px;
}

.panel-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
}

.panel-title {
  margin: 0;
  font-size: 16.5px;
  font-weight: 800;
  color: #0f172a;
}

.panel-sub {
  margin: 4px 0 0;
  font-size: 12.5px;
  color: #64748b;
}

.priority-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.p-item {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 15px 16px;
  border-radius: 15px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  transition: all 0.18s ease;
}

.p-item:hover {
  background: #ffffff;
  border-color: #a5b4fc;
  box-shadow: 0 8px 20px -8px rgba(79, 70, 229, 0.15);
}

.p-item__rank {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 900;
  font-size: 14px;
  flex-shrink: 0;
  background: #e2e8f0;
  color: #475569;
}

.p-item__rank--1 {
  background: linear-gradient(135deg, #ef4444, #f97316);
  color: #ffffff;
}

.p-item__rank--2 {
  background: linear-gradient(135deg, #f59e0b, #eab308);
  color: #ffffff;
}

.p-item__rank--3 {
  background: linear-gradient(135deg, #4f46e5, #6366f1);
  color: #ffffff;
}

.p-item__body {
  flex: 1;
  min-width: 0;
}

.p-item__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.p-item__kp {
  font-size: 15px;
  font-weight: 800;
  color: #0f172a;
}

.error-tag-pill {
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  border: 1px solid;
}

.p-item__reason {
  font-size: 12.8px;
  color: #475569;
  margin-bottom: 7px;
  line-height: 1.5;
}

.p-item__progress-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}

.streak-tag {
  color: #047857;
  background: #ecfdf5;
  padding: 2px 9px;
  border-radius: 999px;
  font-weight: 600;
}

.match-count {
  color: #64748b;
}

.push-btn {
  border-radius: 10px;
  font-weight: 700;
}

.side-stack {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.subject-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.sub-card {
  padding: 12px 14px;
  border-radius: 13px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.sub-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.sub-card__score {
  font-size: 13.5px;
  font-weight: 800;
}

.sub-card__meta {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: #64748b;
}

.cluster-mini-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.cluster-mini-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 12px;
  border-radius: 11px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  cursor: pointer;
  transition: all 0.16s ease;
}

.cluster-mini-item:hover {
  border-color: #6366f1;
  background: #eef2ff;
}

.cluster-mini-item__left {
  display: flex;
  align-items: center;
  gap: 8px;
}

.cluster-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
}

.cluster-name {
  font-size: 13.5px;
  font-weight: 700;
  color: #1e293b;
}

.cluster-unconquered {
  font-size: 11.5px;
  color: #ef4444;
  background: #fef2f2;
  padding: 1px 7px;
  border-radius: 999px;
  font-weight: 600;
}

.cluster-mini-item__right {
  display: flex;
  align-items: center;
  gap: 6px;
  color: #64748b;
  font-size: 13px;
  font-weight: 700;
}

.pyramid-bar {
  height: 12px;
  border-radius: 999px;
  overflow: hidden;
  display: flex;
  background: #f1f5f9;
  margin-bottom: 12px;
}

.pyramid-bar__seg {
  height: 100%;
  transition: width 0.3s ease;
}

.pyramid-legend {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 7px 12px;
}

.pyramid-legend__item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #475569;
}

.pyramid-legend__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.pyramid-legend__name {
  flex: 1;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pyramid-legend__cnt {
  color: #0f172a;
}

.due-mini-section {
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed #e2e8f0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.due-mini-header {
  font-size: 12.5px;
  font-weight: 700;
  color: #d97706;
}

.due-mini-card {
  padding: 10px 12px;
  border-radius: 11px;
  background: #fffbeb;
  border: 1px solid #fde68a;
  cursor: pointer;
}

.due-mini-card__top {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 4px;
}

.due-mini-card__kp {
  flex: 1;
  font-size: 12.5px;
  font-weight: 700;
  color: #1e293b;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.due-mini-card__time {
  font-size: 11px;
  font-weight: 700;
  color: #b45309;
}

.due-mini-card__stem {
  font-size: 12px;
  color: #475569;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.empty-box {
  padding: 36px 20px;
  text-align: center;
}

.empty-box__emoji {
  font-size: 38px;
  margin-bottom: 8px;
}

.empty-box__title {
  font-size: 16px;
  font-weight: 800;
  color: #0f172a;
  margin-bottom: 6px;
}

.empty-box__desc {
  font-size: 13px;
  color: #64748b;
  margin: 0 0 16px;
}

.mini-empty {
  padding: 18px;
  text-align: center;
  color: #94a3b8;
  font-size: 13px;
}

@media (max-width: 1180px) {
  .family-hero {
    grid-template-columns: 1fr;
  }
  .kpi-grid {
    grid-template-columns: repeat(2, 1fr);
  }
  .ai-advice-card {
    flex-direction: column;
    align-items: stretch;
  }
  .ai-advice__actions {
    flex-direction: row;
    flex-wrap: wrap;
  }
  .workbench-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .kpi-grid {
    grid-template-columns: 1fr;
  }
  .p-item {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
