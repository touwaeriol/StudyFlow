<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import * as echarts from 'echarts'
import { MagicStick, Lightning, Cpu, Clock, Calendar } from '@element-plus/icons-vue'
import { memoryApi } from '@/api'
import type { MemoryItemDTO, MemoryOverviewDTO } from '@/types/api'
import SubjectPill from '@/components/student/SubjectPill.vue'
import MemoryBadge from '@/components/student/MemoryBadge.vue'
import MathText from '@/components/common/MathText.vue'
import { getMemoryLevelMeta, formatReviewCountdown } from '@/components/student/uiHelpers'

const router = useRouter()
const loading = ref(true)
const refreshingAi = ref(false)
const overview = ref<MemoryOverviewDTO | null>(null)

const curveChartRef = ref<HTMLDivElement | null>(null)
let curveChart: echarts.ECharts | null = null

const enrichedLevels = computed(() => {
  const apiLevels = overview.value?.levels || []
  return [0, 1, 2, 3, 4, 5].map((lv) => {
    const found = apiLevels.find((item) => item.level === lv)
    const meta = getMemoryLevelMeta(lv)
    return {
      level: lv,
      code: meta.code,
      title: meta.title,
      color: found?.color || meta.color,
      bg: meta.bg,
      border: meta.border,
      count: found?.count ?? 0,
      interval: found?.interval_label || meta.interval,
      stage: found?.cognitive_stage || meta.stage,
      description: found?.description || meta.description,
      inPriorityQueue: meta.inPriorityQueue,
    }
  })
})

const maxUpcomingCount = computed(() => {
  const list = overview.value?.upcoming_7days || []
  return Math.max(1, ...list.map((d) => d.count))
})

function renderCurveChart() {
  if (!curveChartRef.value || !overview.value) return
  if (!curveChart) {
    curveChart = echarts.init(curveChartRef.value)
  }
  const points = overview.value.forgetting_curve || []
  const labels = points.map((p) => p.label || (p.day === 0 ? '初学当天' : `第${p.day}天`))

  curveChart.setOption({
    tooltip: {
      trigger: 'axis',
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#F8FAFC', fontSize: 13 },
      formatter: (params: unknown) => {
        const list = params as { axisValue: string; seriesName: string; value: number; color: string }[]
        if (!list.length) return ''
        const lines = list.map(
          (item) =>
            `<span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${item.color};margin-right:6px"></span>${item.seriesName}: <b>${item.value}%</b>`
        )
        return `<div style="font-weight:700;margin-bottom:5px">${list[0].axisValue}</div>${lines.join('<br/>')}`
      },
    },
    legend: {
      top: 0,
      right: 10,
      textStyle: { color: '#475569', fontSize: 12, fontWeight: 600 },
    },
    grid: {
      left: 44,
      right: 20,
      top: 40,
      bottom: 30,
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: labels,
      axisLabel: { color: '#64748b', fontSize: 12 },
      axisLine: { lineStyle: { color: '#e2e8f0' } },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 100,
      axisLabel: { formatter: '{value}%', color: '#64748b', fontSize: 12 },
      splitLine: { lineStyle: { type: 'dashed', color: '#e2e8f0' } },
    },
    series: [
      {
        name: 'StudyFlow 五轮提取巩固留存率',
        type: 'line',
        smooth: 0.35,
        symbolSize: 8,
        itemStyle: { color: '#10B981' },
        lineStyle: { width: 3.5, color: '#10B981' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(16, 185, 129, 0.28)' },
            { offset: 1, color: 'rgba(16, 185, 129, 0.02)' },
          ]),
        },
        data: points.map((p) => p.studyflow_consolidated),
      },
      {
        name: '艾宾浩斯自然遗忘曲线（无靶向巩固）',
        type: 'line',
        smooth: 0.35,
        symbolSize: 7,
        itemStyle: { color: '#EF4444' },
        lineStyle: { width: 2.5, type: 'dashed', color: '#EF4444' },
        data: points.map((p) => p.raw_ebbinghaus),
      },
    ],
  })
}

async function loadOverview() {
  loading.value = true
  try {
    overview.value = await memoryApi.getOverview()
    await nextTick()
    renderCurveChart()
  } finally {
    loading.value = false
  }
}

async function handleRefreshAiPlan() {
  refreshingAi.value = true
  try {
    const freshAdvice = await memoryApi.refreshAiPlan()
    if (overview.value) {
      overview.value.ai_schedule_advice = freshAdvice
    }
    ElMessage.success('已结合你最新的错因分布与留存率重新生成 AI 记忆巩固方案！')
  } finally {
    refreshingAi.value = false
  }
}

function startAllMemoryReview() {
  router.push({ path: '/practice', query: { mode: 'memory_review' } })
}

function startSingleItemReview(item: MemoryItemDTO) {
  router.push({
    path: '/practice',
    query: {
      mode: 'memory_review',
      subject: item.subject,
      knowledge_point_code: item.knowledge_point_code,
      ...(item.mistake_id ? { mistake_id: String(item.mistake_id) } : {}),
    },
  })
}

function handleResize() {
  curveChart?.resize()
}

onMounted(() => {
  loadOverview()
  window.addEventListener('resize', handleResize)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  curveChart?.dispose()
  curveChart = null
})
</script>

<template>
  <div class="memory-view">
    <div v-if="loading && !overview" class="sf-card" style="padding: 28px">
      <el-skeleton :rows="10" animated />
    </div>

    <template v-else-if="overview">
      <!-- 1. L0-L5 Human 6-Level Memory Consolidation System Banner & Cards -->
      <section class="sf-card levels-showcase">
        <div class="levels-header">
          <div>
            <span class="science-pill">🧬 艾宾浩斯遗忘曲线 × FSRS 检索强度模型</span>
            <h2 class="levels-title">L0–L5 人类六级记忆巩固与遗忘回退保护体系</h2>
            <p class="levels-desc">
              <b>L0–L1</b> 停留在「优先练习清单」高频攻坚；复验达标升入
              <b>L2</b> 即正式<b>退出优先清单</b>转入长效周期保鲜；若在 L2–L5
              巩固抽查中答错，系统自动触发<b>遗忘回退保护（降回 L1 重返优先清单）</b>，确保考场零盲区！
            </p>
          </div>
          <el-button
            type="primary"
            size="large"
            class="review-cta-btn"
            @click="startAllMemoryReview"
          >
            <el-icon style="margin-right: 6px"><Lightning /></el-icon>
            一键开启今日记忆保鲜 ({{ overview.due_today.length }})
          </el-button>
        </div>

        <div class="levels-grid">
          <div
            v-for="lv in enrichedLevels"
            :key="lv.level"
            class="lv-card"
            :style="{ backgroundColor: lv.bg, borderColor: lv.border }"
          >
            <div class="lv-card__top">
              <span class="lv-code" :style="{ backgroundColor: lv.color }">{{ lv.code }}</span>
              <span class="lv-title" :style="{ color: lv.color }">{{ lv.title }}</span>
              <strong class="lv-count">{{ lv.count }}</strong>
            </div>
            <div class="lv-interval">⏱ 间隔：{{ lv.interval }}</div>
            <div class="lv-stage">
              {{ lv.inPriorityQueue ? '🔥 优先清单内' : '🏆 已退出清单 · 巩固期' }}
            </div>
            <p class="lv-desc">{{ lv.description }}</p>
          </div>
        </div>
      </section>

      <!-- 2. Dual Forgetting Curve Chart + AI Memory Science Advisor -->
      <section class="science-grid">
        <!-- ECharts Dual Curve -->
        <div class="sf-card curve-card">
          <div class="card-head">
            <div>
              <h3>📈 自然遗忘曲线 vs StudyFlow 五轮检索巩固曲线</h3>
              <p>利用「提取效应（Testing Effect）」在第 1 / 3 / 7 / 15 / 30 天打断遗忘陡降</p>
            </div>
          </div>
          <div ref="curveChartRef" class="curve-chart" />
        </div>

        <!-- AI Schedule Advisor Cabin -->
        <div class="sf-card ai-cabin">
          <div class="ai-cabin__top">
            <span class="engine-badge">
              <el-icon><Cpu /></el-icon>
              {{ overview.ai_schedule_advice.engine_mode || 'AI 认知记忆规划引擎' }}
            </span>
            <el-button
              type="primary"
              plain
              size="small"
              :loading="refreshingAi"
              @click="handleRefreshAiPlan"
            >
              <el-icon style="margin-right: 4px"><MagicStick /></el-icon>
              ✨ 重新生成 AI 个性化记忆规划
            </el-button>
          </div>

          <div class="ai-metrics-row">
            <div class="ai-metric">
              <div class="ai-metric__lbl">预估期末考场记忆留存率</div>
              <div class="ai-metric__val ai-metric__val--emerald">
                {{ overview.ai_schedule_advice.estimated_retention.toFixed(1) }}%
              </div>
            </div>
            <div class="ai-metric">
              <div class="ai-metric__lbl">AI 建议每日保鲜投入</div>
              <div class="ai-metric__val ai-metric__val--indigo">
                {{ overview.ai_schedule_advice.daily_recommended_minutes }} <span>分钟/天</span>
              </div>
            </div>
          </div>

          <div class="rationale-box">
            <div class="rationale-box__title">🔬 神经记忆固结科学依据</div>
            <p class="rationale-box__text">{{ overview.ai_schedule_advice.scientific_rationale }}</p>
          </div>

          <div
            v-if="overview.ai_schedule_advice.personal_recommendations?.length"
            class="personal-recs"
          >
            <div class="personal-recs__title">🎯 针对小航当前学情的专属排期建议</div>
            <ul>
              <li
                v-for="(rec, idx) in overview.ai_schedule_advice.personal_recommendations"
                :key="idx"
              >
                {{ rec }}
              </li>
            </ul>
          </div>
        </div>
      </section>

      <!-- 3. Error-Cause-Specific Consolidation Frequency Strategies Table -->
      <section class="sf-card strategy-section">
        <div class="card-head">
          <div>
            <h3>🧭 不同认知错因的专属记忆巩固频次策略表</h3>
            <p>拒绝一刀切复习！不同错因的大脑遗忘速率不同，StudyFlow 动态定制差异化间隔系数</p>
          </div>
        </div>

        <div class="strategy-grid">
          <div
            v-for="st in overview.ai_schedule_advice.strategies_by_error_tag"
            :key="st.tag_code"
            class="strategy-card"
          >
            <div class="strategy-card__tag">{{ st.tag_name }}</div>
            <div class="strategy-card__intervals">
              <span class="int-lbl">黄金间隔序列：</span>
              <strong>{{ st.intervals }}</strong>
            </div>
            <p class="strategy-card__method">💡 <b>科学提取法：</b>{{ st.method }}</p>
          </div>
        </div>
      </section>

      <!-- 4. Due Today List + Upcoming 7-Day Review Load Forecast -->
      <section class="schedule-grid">
        <!-- Due Today List -->
        <div class="sf-card due-card">
          <div class="card-head">
            <div>
              <h3>⏰ 今日到期巩固清单 ({{ overview.due_today.length }})</h3>
              <p>趁记忆痕迹尚未跌破临界点，用 1 道变式真题完成突触唤醒</p>
            </div>
            <el-button
              v-if="overview.due_today.length"
              type="primary"
              @click="startAllMemoryReview"
            >
              全部一键巩固
            </el-button>
          </div>

          <div v-if="!overview.due_today.length" class="due-empty">
            <div class="due-empty__icon">🌟</div>
            <h4>太棒了！今日到期的记忆巩固任务已全部清零！</h4>
            <p>大脑海马体正在稳步将你攻克的知识点转化为考场长效记忆。</p>
          </div>

          <div v-else class="due-list">
            <div v-for="item in overview.due_today" :key="item.id" class="due-item">
              <div class="due-item__main">
                <div class="due-item__top">
                  <SubjectPill :subject="item.subject" size="sm" />
                  <span class="due-item__kp">{{ item.knowledge_point_name }}</span>
                  <MemoryBadge :level="item.memory_level" size="sm" />
                  <span class="due-overdue">
                    <el-icon><Clock /></el-icon>
                    {{ formatReviewCountdown(item.next_review_at).text }}
                  </span>
                </div>

                <MathText :text="item.question_stem" class="due-item__stem" />

                <div class="due-item__meta">
                  <span>
                    当前预估记忆留存率：
                    <b :style="{ color: item.retention_estimate < 70 ? '#DC2626' : '#059669' }">
                      {{ item.retention_estimate }}%
                    </b>
                  </span>
                  <span v-if="item.error_tag_names?.length">
                    关联错因：{{ item.error_tag_names.join('、') }}
                  </span>
                </div>
              </div>

              <el-button type="primary" plain @click="startSingleItemReview(item)">
                立即提取巩固
              </el-button>
            </div>
          </div>
        </div>

        <!-- Upcoming 7 Days Calendar Forecast -->
        <div class="sf-card forecast-card">
          <div class="card-head">
            <div>
              <h3>
                <el-icon style="vertical-align: -2px; margin-right: 4px"><Calendar /></el-icon>
                未来 7 天巩固负荷预报
              </h3>
              <p>均衡分散每日复习压力，告别考前突击熬夜</p>
            </div>
          </div>

          <div class="forecast-list">
            <div
              v-for="(day, idx) in overview.upcoming_7days"
              :key="day.date + idx"
              class="forecast-row"
            >
              <div class="forecast-row__date">
                <strong>{{ day.label }}</strong>
                <span>{{ day.date }}</span>
              </div>
              <div class="forecast-row__bar-track">
                <div
                  class="forecast-row__bar-fill"
                  :class="{ 'forecast-row__bar-fill--today': idx === 0 }"
                  :style="{
                    width: day.count > 0 ? `${Math.max(12, (day.count / maxUpcomingCount) * 100)}%` : '0%',
                  }"
                />
              </div>
              <div class="forecast-row__cnt">
                <b>{{ day.count }}</b> 题
              </div>
            </div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.memory-view {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.levels-showcase {
  padding: 24px;
  background: linear-gradient(180deg, #ffffff 0%, #f8fafc 100%);
}

.levels-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.science-pill {
  display: inline-block;
  padding: 4px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 800;
  background: #eef2ff;
  color: #4338ca;
  margin-bottom: 8px;
}

.levels-title {
  margin: 0 0 8px;
  font-size: 20px;
  font-weight: 850;
  color: #0f172a;
}

.levels-desc {
  margin: 0;
  max-width: 820px;
  font-size: 13.5px;
  line-height: 1.65;
  color: #475569;
}

.review-cta-btn {
  border-radius: 13px;
  font-weight: 800;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  border: none;
  box-shadow: 0 10px 22px -6px rgba(16, 185, 129, 0.4);
}

.levels-grid {
  display: grid;
  grid-template-columns: repeat(6, 1fr);
  gap: 12px;
}

.lv-card {
  padding: 14px;
  border-radius: 14px;
  border: 1px solid;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.lv-card__top {
  display: flex;
  align-items: center;
  gap: 6px;
}

.lv-code {
  padding: 2px 7px;
  border-radius: 7px;
  color: #ffffff;
  font-size: 12px;
  font-weight: 900;
}

.lv-title {
  font-size: 13.5px;
  font-weight: 800;
  flex: 1;
}

.lv-count {
  font-size: 18px;
  font-weight: 900;
  color: #0f172a;
}

.lv-interval {
  font-size: 12px;
  font-weight: 700;
  color: #334155;
}

.lv-stage {
  font-size: 11.5px;
  font-weight: 700;
  color: #475569;
}

.lv-desc {
  margin: 2px 0 0;
  font-size: 11.5px;
  line-height: 1.5;
  color: #64748b;
}

.science-grid {
  display: grid;
  grid-template-columns: 1.05fr 0.95fr;
  gap: 20px;
}

.curve-card,
.ai-cabin,
.strategy-section,
.due-card,
.forecast-card {
  padding: 22px;
}

.card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.card-head h3 {
  margin: 0 0 4px;
  font-size: 16px;
  font-weight: 800;
  color: #0f172a;
}

.card-head p {
  margin: 0;
  font-size: 12.5px;
  color: #64748b;
}

.curve-chart {
  width: 100%;
  height: 310px;
}

.ai-cabin {
  background: linear-gradient(145deg, #ffffff 0%, #f5f7ff 100%);
  border-color: #c7d2fe;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.ai-cabin__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.engine-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 800;
  background: #eef2ff;
  color: #4338ca;
}

.ai-metrics-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.ai-metric {
  padding: 13px 15px;
  border-radius: 13px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
}

.ai-metric__lbl {
  font-size: 12px;
  color: #64748b;
  margin-bottom: 4px;
}

.ai-metric__val {
  font-size: 26px;
  font-weight: 900;
}

.ai-metric__val span {
  font-size: 13px;
  font-weight: 600;
}

.ai-metric__val--emerald {
  color: #059669;
}

.ai-metric__val--indigo {
  color: #4f46e5;
}

.rationale-box {
  padding: 12px 14px;
  border-radius: 12px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
}

.rationale-box__title {
  font-size: 12.5px;
  font-weight: 800;
  color: #334155;
  margin-bottom: 4px;
}

.rationale-box__text {
  margin: 0;
  font-size: 12.8px;
  line-height: 1.6;
  color: #475569;
}

.personal-recs {
  padding: 12px 14px;
  border-radius: 12px;
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
}

.personal-recs__title {
  font-size: 12.5px;
  font-weight: 800;
  color: #065f46;
  margin-bottom: 6px;
}

.personal-recs ul {
  margin: 0;
  padding-left: 18px;
  font-size: 12.8px;
  line-height: 1.6;
  color: #047857;
}

.strategy-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 14px;
}

.strategy-card {
  padding: 16px;
  border-radius: 14px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.strategy-card__tag {
  font-size: 14.5px;
  font-weight: 800;
  color: #0f172a;
  margin-bottom: 8px;
}

.strategy-card__intervals {
  padding: 7px 11px;
  border-radius: 9px;
  background: #eef2ff;
  color: #3730a3;
  font-size: 12.5px;
  margin-bottom: 9px;
}

.int-lbl {
  color: #6366f1;
}

.strategy-card__method {
  margin: 0;
  font-size: 12.8px;
  line-height: 1.6;
  color: #475569;
}

.schedule-grid {
  display: grid;
  grid-template-columns: 1.35fr 0.65fr;
  gap: 20px;
  align-items: start;
}

.due-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.due-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 16px;
  border-radius: 14px;
  background: #fffbeb;
  border: 1px solid #fde68a;
}

.due-item__main {
  flex: 1;
  min-width: 0;
}

.due-item__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.due-item__kp {
  font-size: 14.5px;
  font-weight: 800;
  color: #0f172a;
}

.due-overdue {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  font-weight: 700;
  color: #b45309;
}

.due-item__stem {
  font-size: 13.5px;
  color: #334155;
  margin-bottom: 6px;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.due-item__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  font-size: 12px;
  color: #64748b;
}

.due-empty {
  text-align: center;
  padding: 38px 18px;
}

.due-empty__icon {
  font-size: 38px;
  margin-bottom: 6px;
}

.due-empty h4 {
  margin: 0 0 6px;
  font-size: 15.5px;
}

.due-empty p {
  margin: 0;
  font-size: 13px;
  color: #64748b;
}

.forecast-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.forecast-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.forecast-row__date {
  width: 68px;
  display: flex;
  flex-direction: column;
}

.forecast-row__date strong {
  font-size: 13px;
  color: #0f172a;
}

.forecast-row__date span {
  font-size: 11px;
  color: #94a3b8;
}

.forecast-row__bar-track {
  flex: 1;
  height: 12px;
  border-radius: 999px;
  background: #f1f5f9;
  overflow: hidden;
}

.forecast-row__bar-fill {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, #6366f1, #818cf8);
  transition: width 0.3s ease;
}

.forecast-row__bar-fill--today {
  background: linear-gradient(90deg, #f59e0b, #10b981);
}

.forecast-row__cnt {
  width: 46px;
  text-align: right;
  font-size: 12.5px;
  color: #475569;
}

@media (max-width: 1240px) {
  .levels-grid {
    grid-template-columns: repeat(3, 1fr);
  }
  .science-grid,
  .schedule-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 680px) {
  .levels-grid {
    grid-template-columns: 1fr 1fr;
  }
  .due-item {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
