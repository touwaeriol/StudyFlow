<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import * as echarts from 'echarts'
import { Lightning, Medal, Aim, Trophy, Clock } from '@element-plus/icons-vue'
import { clusterApi } from '@/api'
import type { ClusterAnalysisDTO, ErrorTagClusterDTO, PriorityQueueItemDTO } from '@/types/api'
import SubjectPill from '@/components/student/SubjectPill.vue'
import MemoryBadge from '@/components/student/MemoryBadge.vue'
import MathText from '@/components/common/MathText.vue'
import { formatDateShort, formatReviewCountdown } from '@/components/student/uiHelpers'

const router = useRouter()
const route = useRoute()

const loading = ref(false)
const selectedSubject = ref('')
const activeTab = ref<'queue' | 'archive'>(
  route.query.tab === 'archive' ? 'archive' : 'queue'
)
const analysis = ref<ClusterAnalysisDTO>({
  error_tag_clusters: [],
  priority_queue: [],
  conquered_archive: [],
})

const chartRef = ref<HTMLDivElement | null>(null)
let chartInstance: echarts.ECharts | null = null

const totalUnconqueredInQueue = computed(() =>
  analysis.value.priority_queue.reduce((sum, item) => sum + item.mistake_count, 0)
)

function renderChart() {
  if (!chartRef.value) return
  if (!chartInstance) {
    chartInstance = echarts.init(chartRef.value)
  }
  const clusters = analysis.value.error_tag_clusters || []
  if (!clusters.length) {
    chartInstance.clear()
    return
  }

  chartInstance.setOption({
    tooltip: {
      trigger: 'item',
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#F8FAFC', fontSize: 13 },
      formatter: (params: unknown) => {
        const p = params as { name: string; value: number; percent: number; data: { unconquered: number } }
        return `<div style="font-weight:700;margin-bottom:4px">${p.name}</div>
          累计错题：<b>${p.value}</b> 道（占比 ${p.percent}%）<br/>
          待攻克：<b>${p.data?.unconquered ?? 0}</b> 道`
      },
    },
    legend: {
      bottom: 0,
      icon: 'circle',
      itemWidth: 9,
      itemHeight: 9,
      textStyle: { color: '#475569', fontSize: 12 },
    },
    series: [
      {
        name: '高频错因分布',
        type: 'pie',
        radius: ['28%', '70%'],
        center: ['50%', '45%'],
        roseType: 'area',
        itemStyle: {
          borderRadius: 8,
          borderColor: '#ffffff',
          borderWidth: 2,
        },
        label: {
          show: true,
          formatter: '{b}\n{d}%',
          fontSize: 12,
          fontWeight: 600,
          color: '#1e293b',
        },
        data: clusters.map((c) => ({
          name: c.tag_name,
          value: Math.max(1, c.mistake_count),
          unconquered: c.unconquered_count,
          itemStyle: { color: c.color || '#6366F1' },
        })),
      },
    ],
  })
}

async function loadAnalysis() {
  loading.value = true
  try {
    const res = await clusterApi.getAnalysis(selectedSubject.value || undefined)
    analysis.value = {
      error_tag_clusters: res.error_tag_clusters || [],
      priority_queue: res.priority_queue || [],
      conquered_archive: res.conquered_archive || [],
    }
    await nextTick()
    renderChart()
  } finally {
    loading.value = false
  }
}

function selectSubject(sub: string) {
  selectedSubject.value = sub
  loadAnalysis()
}

function drillErrorCluster(cl: ErrorTagClusterDTO) {
  router.push({
    path: '/practice',
    query: {
      mode: 'error_tag',
      error_tag_code: cl.tag_code,
      ...(selectedSubject.value ? { subject: selectedSubject.value } : {}),
    },
  })
}

function drillPriorityItem(item: PriorityQueueItemDTO) {
  router.push({
    path: '/practice',
    query: {
      mode: 'priority_cluster',
      subject: item.subject,
      knowledge_point_code: item.knowledge_point_code,
      error_tag_code: item.error_tag_code,
    },
  })
}

function reverifyPriorityItem(item: PriorityQueueItemDTO) {
  const firstMistakeId = item.unconquered_mistake_ids?.[0]
  router.push({
    path: '/practice',
    query: {
      mode: 'reverify',
      subject: item.subject,
      knowledge_point_code: item.knowledge_point_code,
      ...(firstMistakeId ? { mistake_id: String(firstMistakeId) } : {}),
      count: '2',
    },
  })
}

function handleResize() {
  chartInstance?.resize()
}

watch(
  () => route.query.tab,
  (tab) => {
    if (tab === 'archive') activeTab.value = 'archive'
  }
)

onMounted(() => {
  loadAnalysis()
  window.addEventListener('resize', handleResize)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  chartInstance?.dispose()
  chartInstance = null
})
</script>

<template>
  <div class="cluster-view">
    <!-- Subject Switch Header -->
    <section class="subject-bar sf-card">
      <div class="subject-bar__left">
        <span class="subject-bar__title">🧭 错因聚类视角：</span>
        <div class="sub-tabs">
          <button
            v-for="tab in [
              { label: '全科总览', val: '' },
              { label: '⚡ 物理', val: '物理' },
              { label: '📐 数学', val: '数学' },
              { label: '📜 语文', val: '语文' },
            ]"
            :key="tab.val"
            type="button"
            class="sub-tab"
            :class="{ 'sub-tab--active': selectedSubject === tab.val }"
            @click="selectSubject(tab.val)"
          >
            {{ tab.label }}
          </button>
        </div>
      </div>

      <div class="subject-bar__right">
        <span class="summary-chip summary-chip--rose">
          🔥 优先清单待突击：<b>{{ analysis.priority_queue.length }}</b> 簇（关联
          {{ totalUnconqueredInQueue }} 道错题）
        </span>
        <span class="summary-chip summary-chip--emerald">
          🏆 已攻克移出清单：<b>{{ analysis.conquered_archive.length }}</b> 道
        </span>
      </div>
    </section>

    <!-- Top Visualization: ECharts Nightingale Rose + Deep Diagnosis Cards -->
    <section v-loading="loading" class="viz-grid">
      <!-- Left ECharts Rose Chart -->
      <div class="sf-card chart-card">
        <div class="sec-head">
          <h3>📊 高频错因南丁格尔玫瑰分布</h3>
          <p>面积越大代表该类认知错因在近期错题中占比越高</p>
        </div>

        <div v-show="analysis.error_tag_clusters.length > 0" ref="chartRef" class="rose-chart" />
        <div v-if="!loading && !analysis.error_tag_clusters.length" class="chart-empty">
          暂无错因分布数据，收录错题后自动生成可视化诊断图谱
        </div>
      </div>

      <!-- Right Deep Diagnosis Cards -->
      <div class="sf-card diag-panel">
        <div class="sec-head">
          <h3>🩺 高频错因深度诊断与专项排雷</h3>
          <p>针对每一种思维漏洞提供教练级解题处方与北京真题匹配</p>
        </div>

        <div v-if="!analysis.error_tag_clusters.length" class="chart-empty">
          当前学科暂无高频错因记录 🎉
        </div>

        <div v-else class="diag-list">
          <div
            v-for="cl in analysis.error_tag_clusters"
            :key="cl.tag_code"
            class="diag-card"
            :style="{ borderLeftColor: cl.color || '#6366F1' }"
          >
            <div class="diag-card__top">
              <div class="diag-card__title-group">
                <span
                  class="diag-tag-badge"
                  :style="{
                    color: cl.color || '#EF4444',
                    backgroundColor: `${cl.color || '#EF4444'}16`,
                  }"
                >
                  {{ cl.tag_name }}
                </span>
                <span class="diag-share">占错题 {{ cl.share_percent.toFixed(1) }}%</span>
                <span class="diag-unconq">待攻克 {{ cl.unconquered_count }}/{{ cl.mistake_count }}</span>
              </div>

              <el-button
                type="primary"
                size="small"
                plain
                @click="drillErrorCluster(cl)"
              >
                <el-icon style="margin-right: 4px"><Aim /></el-icon>
                专练此错因真题 (匹配 {{ cl.matched_question_count }} 题)
              </el-button>
            </div>

            <div v-if="cl.top_knowledge_points?.length" class="diag-kps">
              <span class="diag-kps__lbl">重灾区考点：</span>
              <span v-for="kp in cl.top_knowledge_points" :key="kp" class="diag-kp-chip">
                {{ kp }}
              </span>
            </div>

            <div class="diag-advice">
              <strong>💡 教练处方：</strong>{{ cl.coach_diagnosis }}
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Bottom Main Section: Priority Queue vs Conquered Exited Archive -->
    <section class="sf-card queue-section">
      <div class="queue-tabs-bar">
        <div class="q-tabs">
          <button
            type="button"
            class="q-tab"
            :class="{ 'q-tab--active': activeTab === 'queue' }"
            @click="activeTab = 'queue'"
          >
            🔥 智能优先练习清单 ({{ analysis.priority_queue.length }})
          </button>
          <button
            type="button"
            class="q-tab q-tab--emerald"
            :class="{ 'q-tab--active': activeTab === 'archive' }"
            @click="activeTab = 'archive'"
          >
            🏆 已攻克退出清单归档 ({{ analysis.conquered_archive.length }})
          </button>
        </div>

        <div class="rule-tip">
          <span v-if="activeTab === 'queue'">
            ⚡ 排序依据：错因严重度 × 未攻克频次 × 近期遗忘风险 · 连对达标即刻移出本清单
          </span>
          <span v-else>
            🌱 已退出优先清单的知识点由艾宾浩斯 L2–L5 记忆引擎接管；若巩固抽查答错将自动回退保护
          </span>
        </div>
      </div>

      <!-- Tab 1: Intelligent Priority Practice Queue -->
      <div v-if="activeTab === 'queue'">
        <div v-if="!analysis.priority_queue.length" class="empty-queue">
          <div class="empty-queue__icon">🎉</div>
          <h4>当前优先练习清单已全部攻克清零！</h4>
          <p>切换到「已攻克退出清单归档」查看你的战果，或前往北京真题馆挑战新试卷。</p>
        </div>

        <div v-else class="pq-cards">
          <div
            v-for="item in analysis.priority_queue"
            :key="item.cluster_key"
            class="pq-card"
          >
            <div class="pq-rank" :class="`pq-rank--${Math.min(item.rank, 4)}`">
              <div class="pq-rank__num">#{{ item.rank }}</div>
              <div class="pq-rank__score">{{ item.priority_score.toFixed(0) }}分</div>
            </div>

            <div class="pq-main">
              <div class="pq-title-row">
                <SubjectPill :subject="item.subject" size="md" />
                <span class="pq-kp-name">{{ item.knowledge_point_name }}</span>
                <span class="pq-chapter">{{ item.chapter }}</span>
                <span
                  class="pq-err-pill"
                  :style="{
                    color: item.error_tag_color || '#EF4444',
                    backgroundColor: `${item.error_tag_color || '#EF4444'}15`,
                    borderColor: `${item.error_tag_color || '#EF4444'}40`,
                  }"
                >
                  🏷️ {{ item.error_tag_name }}
                </span>
                <MemoryBadge :level="item.memory_level" size="sm" />
              </div>

              <div class="pq-reason">
                🎯 <strong>优先突击原因：</strong>{{ item.priority_reason }}
              </div>

              <div class="pq-progress-wrap">
                <div class="pq-progress-label">
                  <span>
                    攻克退出进度：已连对
                    <b>{{ item.consecutive_correct }} / {{ item.target_streak_to_conquer }}</b> 次
                  </span>
                  <span class="pq-match-info">
                    关联未攻克错题 {{ item.mistake_count }} 道 · 匹配北京真题
                    {{ item.matched_true_questions }} 道
                  </span>
                </div>
                <el-progress
                  :percentage="
                    Math.min(
                      100,
                      Math.round(
                        (item.consecutive_correct / Math.max(1, item.target_streak_to_conquer)) * 100
                      )
                    )
                  "
                  :stroke-width="8"
                  :show-text="false"
                  color="#10B981"
                />
              </div>
            </div>

            <div class="pq-actions">
              <el-button type="primary" @click="drillPriorityItem(item)">
                <el-icon style="margin-right: 4px"><Lightning /></el-icon>
                定向推题 ({{ item.matched_true_questions }})
              </el-button>
              <el-button type="success" plain @click="reverifyPriorityItem(item)">
                <el-icon style="margin-right: 4px"><Medal /></el-icon>
                复验挑战
              </el-button>
            </div>
          </div>
        </div>
      </div>

      <!-- Tab 2: Conquered & Exited Archive -->
      <div v-else>
        <div class="archive-banner">
          <el-icon :size="22" color="#059669"><Trophy /></el-icon>
          <div>
            <strong>已攻克并移出优先练习清单！</strong>
            <span>
              以下错题均已完成变式复验达标，不再占用每日优先突击精力，现处于 L2–L5 长效记忆周期巩固中。
            </span>
          </div>
        </div>

        <div v-if="!analysis.conquered_archive.length" class="empty-queue">
          <div class="empty-queue__icon">🌱</div>
          <h4>还没有移出优先清单的归档错题</h4>
          <p>去优先练习清单完成连对复验，体验把薄弱点逐个清出清单的成就感吧！</p>
        </div>

        <div v-else class="archive-grid">
          <div
            v-for="arch in analysis.conquered_archive"
            :key="arch.id"
            class="archive-card"
          >
            <div class="archive-card__top">
              <div class="archive-card__badges">
                <SubjectPill :subject="arch.subject" size="sm" />
                <span class="exited-tag">✅ 已退出优先清单</span>
                <MemoryBadge :level="arch.memory_level" size="sm" />
              </div>
              <span class="archive-card__review">
                <el-icon><Clock /></el-icon>
                {{ formatReviewCountdown(arch.next_review_at).text }}
              </span>
            </div>

            <MathText :text="arch.question_stem" class="archive-card__stem" />

            <div v-if="arch.why_wrong" class="archive-card__note">
              💡 破壁沉淀：{{ arch.why_wrong }}
            </div>

            <div class="archive-card__foot">
              <span class="conquered-time">
                攻克于 {{ formatDateShort(arch.conquered_at || arch.last_practiced_at) }} · 累计连对
                {{ arch.consecutive_correct }} 次
              </span>
              <el-button
                link
                type="primary"
                size="small"
                @click="
                  router.push({
                    path: '/practice',
                    query: { mode: 'mistake_similar', mistake_id: String(arch.id) },
                  })
                "
              >
                变式保鲜抽查 →
              </el-button>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.cluster-view {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.subject-bar {
  padding: 15px 20px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.subject-bar__left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.subject-bar__title {
  font-size: 13.5px;
  font-weight: 800;
  color: #0f172a;
}

.sub-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.sub-tab {
  padding: 6px 15px;
  border-radius: 999px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  font-size: 13px;
  font-weight: 700;
  color: #475569;
  cursor: pointer;
  transition: all 0.16s ease;
}

.sub-tab--active {
  background: #4f46e5;
  color: #ffffff;
  border-color: #4f46e5;
}

.subject-bar__right {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.summary-chip {
  font-size: 12.5px;
  padding: 5px 12px;
  border-radius: 999px;
}

.summary-chip--rose {
  background: #fef2f2;
  color: #b91c1c;
  border: 1px solid #fecaca;
}

.summary-chip--emerald {
  background: #ecfdf5;
  color: #047857;
  border: 1px solid #a7f3d0;
}

.viz-grid {
  display: grid;
  grid-template-columns: 0.92fr 1.08fr;
  gap: 20px;
}

.chart-card,
.diag-panel {
  padding: 22px;
}

.sec-head {
  margin-bottom: 14px;
}

.sec-head h3 {
  margin: 0 0 4px;
  font-size: 16px;
  font-weight: 800;
  color: #0f172a;
}

.sec-head p {
  margin: 0;
  font-size: 12.5px;
  color: #64748b;
}

.rose-chart {
  width: 100%;
  height: 320px;
}

.chart-empty {
  height: 240px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #94a3b8;
  font-size: 13.5px;
  text-align: center;
}

.diag-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-height: 330px;
  overflow-y: auto;
  padding-right: 4px;
}

.diag-card {
  padding: 14px 16px;
  border-radius: 13px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-left-width: 4px;
}

.diag-card__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 9px;
}

.diag-card__title-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.diag-tag-badge {
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 800;
}

.diag-share {
  font-size: 12.5px;
  font-weight: 700;
  color: #334155;
}

.diag-unconq {
  font-size: 12px;
  color: #dc2626;
  background: #fef2f2;
  padding: 1px 8px;
  border-radius: 999px;
}

.diag-kps {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
}

.diag-kps__lbl {
  font-size: 12px;
  color: #64748b;
}

.diag-kp-chip {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: 6px;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  color: #334155;
  font-weight: 600;
}

.diag-advice {
  font-size: 12.8px;
  color: #475569;
  line-height: 1.55;
}

.queue-section {
  padding: 22px;
}

.queue-tabs-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 16px;
  margin-bottom: 18px;
  border-bottom: 1px solid #e2e8f0;
}

.q-tabs {
  display: inline-flex;
  background: #f1f5f9;
  padding: 4px;
  border-radius: 12px;
  gap: 4px;
}

.q-tab {
  padding: 8px 16px;
  border-radius: 9px;
  border: none;
  background: transparent;
  font-size: 13.5px;
  font-weight: 800;
  color: #64748b;
  cursor: pointer;
}

.q-tab--active {
  background: #ffffff;
  color: #dc2626;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.08);
}

.q-tab--emerald.q-tab--active {
  color: #059669;
}

.rule-tip {
  font-size: 12.5px;
  color: #64748b;
}

.pq-cards {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pq-card {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 16px 18px;
  border-radius: 16px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  transition: all 0.18s ease;
}

.pq-card:hover {
  background: #ffffff;
  border-color: #a5b4fc;
  box-shadow: 0 10px 24px -10px rgba(79, 70, 229, 0.18);
}

.pq-rank {
  width: 58px;
  height: 58px;
  border-radius: 14px;
  background: #e2e8f0;
  color: #334155;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.pq-rank--1 {
  background: linear-gradient(135deg, #ef4444, #f97316);
  color: #ffffff;
}

.pq-rank--2 {
  background: linear-gradient(135deg, #f59e0b, #eab308);
  color: #ffffff;
}

.pq-rank--3 {
  background: linear-gradient(135deg, #4f46e5, #6366f1);
  color: #ffffff;
}

.pq-rank__num {
  font-size: 16px;
  font-weight: 900;
  line-height: 1.1;
}

.pq-rank__score {
  font-size: 11px;
  opacity: 0.9;
  margin-top: 2px;
}

.pq-main {
  flex: 1;
  min-width: 0;
}

.pq-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 7px;
}

.pq-kp-name {
  font-size: 15.5px;
  font-weight: 800;
  color: #0f172a;
}

.pq-chapter {
  font-size: 12px;
  color: #64748b;
}

.pq-err-pill {
  font-size: 12px;
  font-weight: 700;
  padding: 2px 9px;
  border-radius: 999px;
  border: 1px solid;
}

.pq-reason {
  font-size: 13px;
  color: #334155;
  margin-bottom: 10px;
}

.pq-progress-wrap {
  max-width: 560px;
}

.pq-progress-label {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: #475569;
  margin-bottom: 5px;
}

.pq-match-info {
  color: #64748b;
}

.pq-actions {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex-shrink: 0;
}

.pq-actions :deep(.el-button) {
  margin-left: 0 !important;
  border-radius: 10px;
  font-weight: 700;
}

.archive-banner {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 13px 16px;
  border-radius: 13px;
  background: linear-gradient(135deg, #ecfdf5 0%, #f0fdf4 100%);
  border: 1px solid #a7f3d0;
  font-size: 13.5px;
  color: #065f46;
  margin-bottom: 16px;
}

.archive-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
  gap: 14px;
}

.archive-card {
  padding: 16px;
  border-radius: 14px;
  background: #f8fafc;
  border: 1px solid #d1fae5;
  border-left: 4px solid #10b981;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.archive-card__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.archive-card__badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.exited-tag {
  font-size: 11.5px;
  font-weight: 700;
  color: #047857;
  background: #ecfdf5;
  padding: 2px 8px;
  border-radius: 999px;
}

.archive-card__review {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  font-weight: 700;
  color: #0284c7;
}

.archive-card__stem {
  font-size: 13.5px;
  color: #1e293b;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.archive-card__note {
  font-size: 12.5px;
  color: #475569;
  background: #ffffff;
  padding: 8px 10px;
  border-radius: 9px;
  border: 1px solid #e2e8f0;
}

.archive-card__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: auto;
  padding-top: 8px;
  border-top: 1px dashed #e2e8f0;
}

.conquered-time {
  font-size: 11.5px;
  color: #64748b;
}

.empty-queue {
  text-align: center;
  padding: 44px 20px;
}

.empty-queue__icon {
  font-size: 40px;
  margin-bottom: 8px;
}

.empty-queue h4 {
  margin: 0 0 6px;
  font-size: 16px;
}

.empty-queue p {
  margin: 0;
  font-size: 13px;
  color: #64748b;
}

@media (max-width: 1080px) {
  .viz-grid {
    grid-template-columns: 1fr;
  }
  .pq-card {
    flex-direction: column;
    align-items: flex-start;
  }
  .pq-actions {
    flex-direction: row;
    width: 100%;
  }
}
</style>
