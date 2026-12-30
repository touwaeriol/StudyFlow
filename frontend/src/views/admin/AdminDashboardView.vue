<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Refresh, Search, Right, MagicStick } from '@element-plus/icons-vue'
import type { EChartsCoreOption } from 'echarts'
import { adminApi, agentApi } from '@/api'
import type { AdminDashboardDTO, AgentToolsOverviewDTO } from '@/types/api'
import EChartPanel from '@/components/admin/EChartPanel.vue'
import AdminAgentDrawer from '@/components/admin/AdminAgentDrawer.vue'

const router = useRouter()
const loading = ref(false)
const dashboard = ref<AdminDashboardDTO | null>(null)
const agentOverview = ref<AgentToolsOverviewDTO | null>(null)
const agentDrawerVisible = ref(false)

function formatPct(val?: number): string {
  if (val === undefined || val === null || Number.isNaN(val)) return '0.0'
  return Number(val).toFixed(1)
}

function formatLatency(ms?: number): string {
  if (ms === undefined || ms === null || Number.isNaN(ms)) return '0.00'
  return Number(ms).toFixed(2)
}

function formatTimeAgo(raw?: string): string {
  if (!raw) return '暂无记录'
  const dt = new Date(raw)
  if (Number.isNaN(dt.getTime())) return raw
  return dt.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

async function fetchDashboard(showToast = false) {
  loading.value = true
  try {
    const [dashData, toolsData] = await Promise.all([
      adminApi.getDashboard(),
      agentApi.getTools().catch(() => null),
    ])
    dashboard.value = dashData
    if (toolsData) {
      agentOverview.value = toolsData
    }
    if (showToast) {
      ElMessage.success('驾驶舱实时指标与 AI Agent 引擎探针已刷新')
    }
  } finally {
    loading.value = false
  }
}

const agentHealthText = computed(() => {
  const ov = agentOverview.value
  const toolTotal = ov?.tools?.length || 11
  if (ov) {
    const proto =
      ov.provider === 'anthropic'
        ? '🟣 Anthropic 原生'
        : ov.provider === 'openai'
        ? '🟢 OpenAI 协议'
        : `🧠 内置规划器 (预设 ${ov.configured_provider.toUpperCase()})`
    return `${proto} · ${toolTotal} 工具就绪`
  }
  return dashboard.value?.system_health?.ai_configured
    ? `LLM + ${toolTotal}工具双协议 Agent 在线`
    : `内置认知 Agent 引擎 · ${toolTotal}工具在线`
})

const kpiCards = computed(() => {
  const k = dashboard.value?.kpi
  const unconquered = Math.max(0, (k?.total_mistakes ?? 0) - (k?.total_conquered ?? 0))
  return [
    {
      title: '学习用户总数',
      value: `${k?.total_students ?? 0}`,
      unit: '人',
      sub: `近 7 日活跃 ${k?.active_students_7d ?? 0} 人`,
      emoji: '👨‍🎓',
      accent: '#4f46e5',
      bg: '#eef2ff',
    },
    {
      title: '累计收录错题',
      value: `${k?.total_mistakes ?? 0}`,
      unit: '道',
      sub: `当前待攻克 ${unconquered} 道`,
      emoji: '📓',
      accent: '#ef4444',
      bg: '#fef2f2',
    },
    {
      title: '已复验攻克数',
      value: `${k?.total_conquered ?? 0}`,
      unit: '道',
      sub: `总攻克率 ${formatPct(k?.overall_conquest_rate)}%`,
      emoji: '🏆',
      accent: '#10b981',
      bg: '#ecfdf5',
    },
    {
      title: '累计真题推练题次',
      value: `${k?.total_practice_attempts ?? 0}`,
      unit: '次',
      sub: `${k?.total_papers ?? 0} 套真题 · ${k?.total_questions ?? 0} 题支撑`,
      emoji: '🎯',
      accent: '#0ea5e9',
      bg: '#f0f9ff',
    },
    {
      title: '平均答题正确率',
      value: `${formatPct(k?.overall_accuracy)}`,
      unit: '%',
      sub: '客观题秒判 + 主观题自评回填',
      emoji: '📈',
      accent: '#8b5cf6',
      bg: '#f5f3ff',
    },
    {
      title: '记忆巩固按时完成率',
      value: `${formatPct(k?.due_reviews_completion_rate)}`,
      unit: '%',
      sub: '艾宾浩斯 L0–L5 检索提取闭环',
      emoji: '🧠',
      accent: '#f59e0b',
      bg: '#fffbeb',
    },
  ]
})

// 1. 近 14 天真题练习量、新增错题、攻克数与正确率双轴趋势图
const trendOption = computed<EChartsCoreOption>(() => {
  const list = dashboard.value?.daily_trend_14d || []
  const dates = list.map((d) => d.date)
  return {
    tooltip: {
      trigger: 'axis',
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#f8fafc', fontSize: 12 },
    },
    legend: {
      top: 0,
      icon: 'roundRect',
      itemWidth: 12,
      itemHeight: 8,
      textStyle: { color: '#475569', fontSize: 12 },
    },
    grid: { left: 42, right: 48, top: 40, bottom: 28 },
    xAxis: {
      type: 'category',
      data: dates,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#64748b', fontSize: 11 },
    },
    yAxis: [
      {
        type: 'value',
        name: '题次 / 数量',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { lineStyle: { color: '#f1f5f9' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
      {
        type: 'value',
        name: '正确率 %',
        min: 0,
        max: 100,
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      },
    ],
    series: [
      {
        name: '真题练习量',
        type: 'bar',
        barMaxWidth: 16,
        itemStyle: { color: '#6366f1', borderRadius: [5, 5, 0, 0] },
        data: list.map((d) => d.practice_count),
      },
      {
        name: '新增错题',
        type: 'bar',
        barMaxWidth: 16,
        itemStyle: { color: '#f97316', borderRadius: [5, 5, 0, 0] },
        data: list.map((d) => d.new_mistakes),
      },
      {
        name: '复验攻克数',
        type: 'bar',
        barMaxWidth: 16,
        itemStyle: { color: '#10b981', borderRadius: [5, 5, 0, 0] },
        data: list.map((d) => d.conquered_count),
      },
      {
        name: '答题正确率',
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        symbol: 'circle',
        symbolSize: 7,
        lineStyle: { width: 3, color: '#0ea5e9' },
        itemStyle: { color: '#0ea5e9', borderWidth: 2, borderColor: '#ffffff' },
        areaStyle: {
          color: {
            type: 'linear',
            x: 0,
            y: 0,
            x2: 0,
            y2: 1,
            colorStops: [
              { offset: 0, color: 'rgba(14, 165, 233, 0.22)' },
              { offset: 1, color: 'rgba(14, 165, 233, 0.01)' },
            ],
          },
        },
        data: list.map((d) => Number((d.accuracy ?? 0).toFixed(1))),
      },
    ],
  }
})

// 2. 全站高频错因聚类占比玫瑰环形图
const errorCauseOption = computed<EChartsCoreOption>(() => {
  const list = dashboard.value?.error_cause_breakdown || []
  return {
    tooltip: {
      trigger: 'item',
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#f8fafc', fontSize: 12 },
      formatter: '{b}<br/>错题频次：<b>{c}</b> 道 ({d}%)',
    },
    legend: {
      orient: 'vertical',
      right: 6,
      top: 'middle',
      icon: 'circle',
      itemWidth: 10,
      textStyle: { color: '#334155', fontSize: 12 },
    },
    series: [
      {
        name: '高频错因分布',
        type: 'pie',
        radius: ['34%', '74%'],
        center: ['36%', '52%'],
        roseType: 'radius',
        itemStyle: {
          borderRadius: 7,
          borderColor: '#ffffff',
          borderWidth: 2,
        },
        label: {
          show: true,
          formatter: '{b}\n{d}%',
          fontSize: 11,
          color: '#334155',
        },
        data: list.map((item) => ({
          name: item.tag_name,
          value: item.count,
          itemStyle: item.color ? { color: item.color } : undefined,
        })),
      },
    ],
  }
})

// 3. 三大学科题量、错题数、正确率与攻克率对比柱状图
const subjectStatsOption = computed<EChartsCoreOption>(() => {
  const list = dashboard.value?.subject_stats || []
  const subjects = list.map((s) => s.subject)
  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#f8fafc', fontSize: 12 },
    },
    legend: {
      top: 0,
      icon: 'roundRect',
      itemWidth: 12,
      itemHeight: 8,
      textStyle: { color: '#475569', fontSize: 12 },
    },
    grid: { left: 42, right: 48, top: 42, bottom: 26 },
    xAxis: {
      type: 'category',
      data: subjects,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#0f172a', fontWeight: 600, fontSize: 12.5 },
    },
    yAxis: [
      {
        type: 'value',
        name: '题数 / 题次',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { lineStyle: { color: '#f1f5f9' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
      {
        type: 'value',
        name: '比率 %',
        min: 0,
        max: 100,
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      },
    ],
    series: [
      {
        name: '入库真题数',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: { color: '#4f46e5', borderRadius: [6, 6, 0, 0] },
        data: list.map((s) => s.question_count),
      },
      {
        name: '累计错题数',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: { color: '#ef4444', borderRadius: [6, 6, 0, 0] },
        data: list.map((s) => s.mistake_count),
      },
      {
        name: '练习总题次',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: { color: '#38bdf8', borderRadius: [6, 6, 0, 0] },
        data: list.map((s) => s.practice_count),
      },
      {
        name: '平均正确率',
        type: 'line',
        yAxisIndex: 1,
        symbolSize: 8,
        lineStyle: { width: 2.5, color: '#f59e0b' },
        itemStyle: { color: '#f59e0b' },
        data: list.map((s) => Number((s.avg_accuracy ?? 0).toFixed(1))),
      },
      {
        name: '复验攻克率',
        type: 'line',
        yAxisIndex: 1,
        symbolSize: 8,
        lineStyle: { width: 2.5, color: '#10b981' },
        itemStyle: { color: '#10b981' },
        data: list.map((s) => Number((s.conquest_rate ?? 0).toFixed(1))),
      },
    ],
  }
})

// 4. 人类六级记忆巩固分布图 (L0–L5)
const memoryFunnelOption = computed<EChartsCoreOption>(() => {
  const list = dashboard.value?.memory_funnel || []
  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#f8fafc', fontSize: 12 },
      formatter: (params: unknown) => {
        const arr = Array.isArray(params) ? params : [params]
        const first = arr[0] as { name?: string; value?: number } | undefined
        if (!first) return ''
        return `${first.name}<br/>当前分布：<b>${first.value ?? 0}</b> 道知识点/错题`
      },
    },
    grid: { left: 118, right: 38, top: 16, bottom: 24 },
    xAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: '#f1f5f9' } },
      axisLabel: { color: '#64748b', fontSize: 11 },
    },
    yAxis: {
      type: 'category',
      inverse: true,
      data: list.map((m) => m.name),
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: '#1e293b', fontWeight: 600, fontSize: 12 },
    },
    series: [
      {
        name: '记忆层级题量',
        type: 'bar',
        barWidth: 20,
        showBackground: true,
        backgroundStyle: { color: '#f8fafc', borderRadius: 8 },
        label: {
          show: true,
          position: 'right',
          formatter: '{c} 项',
          color: '#334155',
          fontWeight: 700,
          fontSize: 11.5,
        },
        data: list.map((m) => ({
          value: m.count,
          itemStyle: {
            color: m.color || '#6366f1',
            borderRadius: [0, 8, 8, 0],
          },
        })),
      },
    ],
  }
})

function inspectStudent(userId: number) {
  router.push({ path: '/admin/users', query: { inspect: String(userId) } })
}

onMounted(() => {
  fetchDashboard()
})
</script>

<template>
  <div v-loading="loading" class="dashboard-page">
    <!-- Top Executive Banner + Runtime Health Strip -->
    <section class="health-banner sf-card">
      <div class="health-top">
        <div>
          <h1 class="page-heading">📊 智学流 · 全站学情与记忆引擎驾驶舱</h1>
          <p class="page-subtitle">
            实时聚合北京初二真题训练流、高频错因聚类、艾宾浩斯 L0–L5 记忆巩固进展及底层基础设施运行状态
          </p>
        </div>
        <div class="health-actions">
          <el-button
            class="agent-launch-btn"
            type="primary"
            :icon="MagicStick"
            @click="agentDrawerVisible = true"
          >
            🤖 AI 教研督学诊断 Agent
          </el-button>
          <el-button plain @click="router.push('/admin/questions')">
            📚 管理真题库
          </el-button>
          <el-button type="primary" plain :icon="Refresh" @click="fetchDashboard(true)">
            刷新实时数据
          </el-button>
        </div>
      </div>

      <div v-if="dashboard?.system_health" class="health-strip">
        <div class="health-pill">
          <span class="pill-dot ok" />
          <span class="pill-label">数据库引擎</span>
          <strong class="pill-val">
            {{ dashboard.system_health.db_driver.toUpperCase() }} · {{ dashboard.system_health.db_status }}
          </strong>
        </div>

        <div class="health-pill">
          <span class="pill-dot ok" />
          <span class="pill-label">Valkey 缓存与会话</span>
          <strong class="pill-val">
            {{ dashboard.system_health.valkey_mode }} ({{ dashboard.system_health.valkey_status }}) · PING
            {{ formatLatency(dashboard.system_health.valkey_latency_ms) }} ms
          </strong>
        </div>

        <div class="health-pill clickable" @click="router.push('/admin/settings')">
          <span class="pill-dot indigo" />
          <span class="pill-label">Casbin RBAC</span>
          <strong class="pill-val">{{ dashboard.system_health.casbin_policy_count }} 条生效策略</strong>
        </div>

        <div class="health-pill clickable" @click="router.push('/admin/settings')">
          <span
            class="pill-dot"
            :class="agentOverview?.live_llm_configured || dashboard.system_health.ai_configured ? 'ok' : 'indigo'"
          />
          <span class="pill-label">AI Agent 引擎</span>
          <strong class="pill-val">
            {{ agentHealthText }}
          </strong>
        </div>

        <el-tooltip
          :content="`本地扫描源路径：${dashboard.system_health.question_bank_dir || '默认内置题库'}`"
          placement="top"
        >
          <div class="health-pill clickable" @click="router.push('/admin/questions')">
            <span class="pill-dot cyan" />
            <span class="pill-label">京考真题资产</span>
            <strong class="pill-val">
              {{ dashboard.kpi.total_papers }} 套真题卷 · {{ dashboard.kpi.total_questions }} 道结构化真题
            </strong>
          </div>
        </el-tooltip>
      </div>
    </section>

    <!-- 6 Executive KPI Cards -->
    <section class="kpi-grid">
      <div
        v-for="card in kpiCards"
        :key="card.title"
        class="kpi-card sf-card sf-card-hover"
      >
        <div class="kpi-icon" :style="{ backgroundColor: card.bg, color: card.accent }">
          {{ card.emoji }}
        </div>
        <div class="kpi-body">
          <div class="kpi-title">{{ card.title }}</div>
          <div class="kpi-number">
            <span class="kpi-val">{{ card.value }}</span>
            <span class="kpi-unit">{{ card.unit }}</span>
          </div>
          <div class="kpi-sub">{{ card.sub }}</div>
        </div>
      </div>
    </section>

    <!-- 4 ECharts Analytics Panels -->
    <section class="charts-grid">
      <!-- Panel 1: 14d Dual-Axis Trend -->
      <div class="chart-card sf-card chart-wide">
        <div class="chart-header">
          <div>
            <h3 class="chart-title">📈 近 14 天真题练习量、新增错题、复验攻克与正确率趋势</h3>
            <p class="chart-desc">左轴追踪每日刷题与错题消长，右轴监控实战答题正确率演化曲线</p>
          </div>
          <el-tag size="small" effect="plain" type="primary">14天双轴动态追踪</el-tag>
        </div>
        <EChartPanel
          :option="trendOption"
          height="310px"
          :empty="!dashboard?.daily_trend_14d?.length"
          empty-text="近 14 天暂无练习与错题趋势记录"
        />
      </div>

      <!-- Panel 2: High-Frequency Error Cause Rose Chart -->
      <div class="chart-card sf-card">
        <div class="chart-header">
          <div>
            <h3 class="chart-title">🎯 全站高频错因聚类占比分析</h3>
            <p class="chart-desc">自动识别概念混淆、记忆遗忘、计算粗心等核心失分点</p>
          </div>
          <el-button text type="primary" size="small" @click="router.push('/admin/taxonomy')">
            配置错因系数 <el-icon><Right /></el-icon>
          </el-button>
        </div>
        <EChartPanel
          :option="errorCauseOption"
          height="310px"
          :empty="!dashboard?.error_cause_breakdown?.length"
          empty-text="暂无错因聚类统计数据"
        />
      </div>

      <!-- Panel 3: Three Subjects Comparison -->
      <div class="chart-card sf-card">
        <div class="chart-header">
          <div>
            <h3 class="chart-title">📚 三大学科（物理 / 数学 / 语文）学情与题库对比</h3>
            <p class="chart-desc">对比各学科入库题量、错题分布、平均正确率与复验攻克率</p>
          </div>
          <el-tag size="small" effect="plain" type="success">学科横向评测</el-tag>
        </div>
        <EChartPanel
          :option="subjectStatsOption"
          height="300px"
          :empty="!dashboard?.subject_stats?.length"
          empty-text="暂无学科对比数据"
        />
      </div>

      <!-- Panel 4: Human 6-Level Memory Funnel -->
      <div class="chart-card sf-card">
        <div class="chart-header">
          <div>
            <h3 class="chart-title">🧠 人类六级记忆巩固分布漏斗 (L0–L5)</h3>
            <p class="chart-desc">L0–L1 处于优先练习清单攻坚区；L2–L5 已退出优先清单进入长效记忆检索</p>
          </div>
          <el-tag size="small" effect="plain" type="warning">Ebbinghaus × FSRS</el-tag>
        </div>
        <EChartPanel
          :option="memoryFunnelOption"
          height="300px"
          :empty="!dashboard?.memory_funnel?.length"
          empty-text="暂无记忆等级分布数据"
        />
      </div>
    </section>

    <!-- Student Learning Leaderboard -->
    <section class="leaderboard-card sf-card">
      <div class="chart-header">
        <div>
          <h3 class="chart-title">🏅 学生学情活跃排行榜 & 360° 画像快速透视</h3>
          <p class="chart-desc">点击右侧「查看360°学情」可直达该生三科掌握度、优先攻坚清单与姐姐伴学寄语抽屉</p>
        </div>
        <el-button type="primary" plain size="small" @click="router.push('/admin/users')">
          查看全部用户管理 <el-icon class="el-icon--right"><Right /></el-icon>
        </el-button>
      </div>

      <el-table
        :data="dashboard?.student_leaderboard || []"
        stripe
        style="width: 100%"
        empty-text="暂无学生学习排行记录"
      >
        <el-table-column label="排名" width="76" align="center">
          <template #default="{ $index }">
            <span v-if="$index === 0" class="medal">🥇</span>
            <span v-else-if="$index === 1" class="medal">🥈</span>
            <span v-else-if="$index === 2" class="medal">🥉</span>
            <span v-else class="rank-num">#{{ $index + 1 }}</span>
          </template>
        </el-table-column>

        <el-table-column label="学生信息" min-width="190">
          <template #default="{ row }">
            <div class="student-cell">
              <div class="student-avatar">{{ (row.nickname || row.username || '学').slice(0, 1) }}</div>
              <div>
                <div class="student-name">
                  {{ row.nickname }}
                  <el-tag size="small" effect="light" type="info" class="grade-tag">
                    {{ row.grade || '初二(上)' }}
                  </el-tag>
                </div>
                <div class="student-username">@{{ row.username }}</div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="连续打卡" width="120" align="center">
          <template #default="{ row }">
            <span class="streak-pill">🔥 {{ row.streak_days }} 天</span>
          </template>
        </el-table-column>

        <el-table-column label="成长经验值" width="130" align="center">
          <template #default="{ row }">
            <span class="xp-text">✨ {{ row.xp }} XP</span>
          </template>
        </el-table-column>

        <el-table-column label="累计推练" width="115" align="center">
          <template #default="{ row }">
            <strong>{{ row.practice_count }}</strong> 题
          </template>
        </el-table-column>

        <el-table-column label="答题正确率" min-width="175">
          <template #default="{ row }">
            <div class="accuracy-cell">
              <el-progress
                :percentage="Math.min(100, Math.max(0, Number((row.accuracy || 0).toFixed(1))))"
                :stroke-width="8"
                :color="row.accuracy >= 80 ? '#10b981' : row.accuracy >= 60 ? '#4f46e5' : '#f59e0b'"
              />
            </div>
          </template>
        </el-table-column>

        <el-table-column label="已攻克错题" width="120" align="center">
          <template #default="{ row }">
            <el-tag type="success" effect="light" round>🏆 {{ row.conquered_count }} 道</el-tag>
          </template>
        </el-table-column>

        <el-table-column label="最近学习活跃" width="150" align="center">
          <template #default="{ row }">
            <span class="muted-time">{{ formatTimeAgo(row.last_active_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="学情透视" width="160" fixed="right" align="center">
          <template #default="{ row }">
            <el-button
              type="primary"
              size="small"
              plain
              :icon="Search"
              @click="inspectStudent(row.id)"
            >
              查看360°学情
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <!-- Cohort AI Teaching Research Agent Drawer -->
    <AdminAgentDrawer
      v-model="agentDrawerVisible"
      :target-user="null"
      @encouragement-sent="fetchDashboard(false)"
    />
  </div>
</template>

<style scoped>
.dashboard-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.health-banner {
  padding: 20px 24px;
  background: linear-gradient(135deg, #ffffff 0%, #f8fafc 60%, #eef2ff 100%);
}

.health-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.page-heading {
  margin: 0;
  font-size: 21px;
  font-weight: 800;
  color: #0f172a;
}

.page-subtitle {
  margin: 6px 0 0;
  font-size: 13px;
  color: #64748b;
}

.health-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.agent-launch-btn {
  background: linear-gradient(135deg, #4f46e5 0%, #7c3aed 55%, #ec4899 100%);
  border: none;
  font-weight: 700;
  box-shadow: 0 6px 16px rgba(124, 58, 237, 0.28);
}

.agent-launch-btn:hover {
  opacity: 0.93;
}

.health-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px dashed #e2e8f0;
}

.health-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 6px 13px;
  border-radius: 999px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  font-size: 12px;
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.03);
}

.health-pill.clickable {
  cursor: pointer;
  transition: border-color 0.15s ease, transform 0.15s ease;
}

.health-pill.clickable:hover {
  border-color: #6366f1;
  transform: translateY(-1px);
}

.pill-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #94a3b8;
}

.pill-dot.ok {
  background: #10b981;
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.18);
}

.pill-dot.amber {
  background: #f59e0b;
  box-shadow: 0 0 0 3px rgba(245, 158, 11, 0.18);
}

.pill-dot.indigo {
  background: #6366f1;
}

.pill-dot.cyan {
  background: #06b6d4;
}

.pill-label {
  color: #64748b;
}

.pill-val {
  color: #0f172a;
  font-weight: 700;
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 14px;
}

.kpi-card {
  padding: 16px;
  display: flex;
  align-items: flex-start;
  gap: 13px;
}

.kpi-icon {
  width: 44px;
  height: 44px;
  border-radius: 13px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 21px;
  flex-shrink: 0;
}

.kpi-body {
  min-width: 0;
  flex: 1;
}

.kpi-title {
  font-size: 12.5px;
  color: #64748b;
  font-weight: 600;
}

.kpi-number {
  margin-top: 4px;
  display: flex;
  align-items: baseline;
  gap: 3px;
}

.kpi-val {
  font-size: 24px;
  font-weight: 800;
  color: #0f172a;
  line-height: 1.15;
}

.kpi-unit {
  font-size: 12px;
  color: #64748b;
  font-weight: 600;
}

.kpi-sub {
  margin-top: 5px;
  font-size: 11.5px;
  color: #64748b;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.charts-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
}

.chart-card {
  padding: 18px 20px;
}

.chart-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.chart-title {
  margin: 0;
  font-size: 15.5px;
  font-weight: 700;
  color: #0f172a;
}

.chart-desc {
  margin: 4px 0 0;
  font-size: 12px;
  color: #64748b;
}

.leaderboard-card {
  padding: 20px 22px;
}

.medal {
  font-size: 20px;
}

.rank-num {
  font-size: 13px;
  font-weight: 700;
  color: #64748b;
}

.student-cell {
  display: flex;
  align-items: center;
  gap: 10px;
}

.student-avatar {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  background: linear-gradient(135deg, #4f46e5 0%, #7c3aed 100%);
  color: #ffffff;
  font-weight: 700;
  font-size: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.student-name {
  font-weight: 700;
  color: #0f172a;
  display: flex;
  align-items: center;
  gap: 6px;
}

.grade-tag {
  font-size: 11px;
}

.student-username {
  font-size: 11.5px;
  color: #64748b;
}

.streak-pill {
  display: inline-block;
  padding: 3px 10px;
  border-radius: 999px;
  background: #fff7ed;
  color: #ea580c;
  font-weight: 700;
  font-size: 12px;
}

.xp-text {
  font-weight: 700;
  color: #4f46e5;
  font-size: 13px;
}

.accuracy-cell {
  padding-right: 10px;
}

.muted-time {
  font-size: 12px;
  color: #64748b;
}

@media (max-width: 1440px) {
  .kpi-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 1024px) {
  .charts-grid {
    grid-template-columns: 1fr;
  }
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
