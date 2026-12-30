<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Promotion, Refresh, MagicStick } from '@element-plus/icons-vue'
import type { EChartsCoreOption } from 'echarts'
import { adminApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type { StudentInsightsDTO } from '@/types/api'
import MathText from '@/components/common/MathText.vue'
import EChartPanel from '@/components/admin/EChartPanel.vue'
import AdminAgentDrawer from '@/components/admin/AdminAgentDrawer.vue'

const props = defineProps<{
  modelValue: boolean
  userId: number | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
  (e: 'updated'): void
}>()

const authStore = useAuthStore()
const loading = ref(false)
const sendingNote = ref(false)
const insights = ref<StudentInsightsDTO | null>(null)
const activeHistoryTab = ref<'mistakes' | 'attempts'>('mistakes')
const studentAgentVisible = ref(false)

function handleAgentEncouragementSent() {
  loadInsights()
  emit('updated')
}

const encourageForm = ref({
  author: '姐姐 黄丽',
  note: '',
})

const presetNotes = [
  '小航加油！期末物理凸透镜和数学分式咱们一点点啃下来，攻克完优先清单周末姐姐请你吃大餐！',
  '看到你连续打卡和正确率稳步提升特别替你开心！错题不可怕，每复验攻克一道就是实打实的提分！',
  '今天到期的几个记忆巩固点花 10 分钟闭卷过一遍就好，注意劳逸结合，不懂的随时问姐姐~',
]

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

async function loadInsights() {
  if (!props.userId) return
  loading.value = true
  try {
    const data = await adminApi.getUserInsights(props.userId)
    insights.value = data
    encourageForm.value.author =
      data.user.parent_note_author || authStore.user?.nickname || '姐姐 黄丽'
    encourageForm.value.note = data.user.parent_note || ''
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.userId],
  ([open, id]) => {
    if (open && id) {
      loadInsights()
    }
  },
  { immediate: true }
)

function applyPreset(text: string) {
  encourageForm.value.note = text
}

async function handleSendEncouragement() {
  if (!insights.value?.user?.id) return
  const note = encourageForm.value.note.trim()
  const author = encourageForm.value.author.trim() || '姐姐 黄丽'
  if (!note) {
    ElMessage.warning('请先输入温暖鼓励寄语内容')
    return
  }
  sendingNote.value = true
  try {
    const updatedUser = await adminApi.encourageUser(insights.value.user.id, {
      note,
      author,
    })
    insights.value.user = {
      ...insights.value.user,
      parent_note: updatedUser.parent_note || note,
      parent_note_author: updatedUser.parent_note_author || author,
    }
    ElMessage.success('💌 伴学鼓励寄语已实时同步到学生端工作台！')
    emit('updated')
  } finally {
    sendingNote.value = false
  }
}

const subjectRadarOption = computed<EChartsCoreOption>(() => {
  const list = insights.value?.subject_mastery || []
  const indicators = list.length
    ? list.map((s) => ({ name: s.subject, max: 100 }))
    : [
        { name: '物理', max: 100 },
        { name: '数学', max: 100 },
        { name: '语文', max: 100 },
      ]
  return {
    tooltip: {
      trigger: 'item',
      backgroundColor: 'rgba(15, 23, 42, 0.92)',
      borderWidth: 0,
      textStyle: { color: '#f8fafc', fontSize: 12 },
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11.5 },
    },
    radar: {
      radius: '64%',
      center: ['50%', '46%'],
      indicator: indicators,
      axisName: { color: '#1e293b', fontWeight: 700, fontSize: 12.5 },
      splitArea: {
        areaStyle: { color: ['#f8fafc', '#eef2ff'] },
      },
    },
    series: [
      {
        type: 'radar',
        data: [
          {
            value: list.map((s) => Number((s.mastery_score ?? 0).toFixed(1))),
            name: '综合掌握度',
            lineStyle: { color: '#4f46e5', width: 2.5 },
            itemStyle: { color: '#4f46e5' },
            areaStyle: { color: 'rgba(79, 70, 229, 0.22)' },
          },
          {
            value: list.map((s) => Number((s.accuracy ?? 0).toFixed(1))),
            name: '练习正确率',
            lineStyle: { color: '#10b981', width: 2 },
            itemStyle: { color: '#10b981' },
            areaStyle: { color: 'rgba(16, 185, 129, 0.16)' },
          },
        ],
      },
    ],
  }
})

const totalMemoryItems = computed(() => {
  return (insights.value?.memory_distribution || []).reduce((acc, cur) => acc + (cur.count || 0), 0)
})

function modeLabel(mode?: string): string {
  const map: Record<string, string> = {
    priority_cluster: '优先清单攻坚',
    error_tag: '专项错因突破',
    mistake_similar: '错题同类变式',
    reverify: '攻克复验挑战',
    memory_review: '艾宾浩斯巩固',
    paper_drill: '整卷真题演练',
  }
  return (mode && map[mode]) || mode || '定向练习'
}

function formatDateTime(raw?: string | null): string {
  if (!raw) return '—'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return raw
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}
</script>

<template>
  <el-drawer
    v-model="visible"
    size="880px"
    destroy-on-close
    class="insights-drawer"
  >
    <template #header>
      <div class="drawer-header-bar">
        <div>
          <div class="drawer-title">
            🔍 学生 360° 学情深度透视与家庭伴学工作台
          </div>
          <div class="drawer-sub">
            全面掌握三科薄弱考点、高频优先攻坚队列、L0–L5 记忆留存分布，并实时下发温暖鼓励寄语
          </div>
        </div>
        <div class="drawer-head-actions">
          <el-button
            v-if="insights?.user"
            class="student-agent-btn"
            type="primary"
            size="small"
            :icon="MagicStick"
            @click="studentAgentVisible = true"
          >
            🤖 AI 学情周报与伴学 Agent
          </el-button>
          <el-button
            circle
            plain
            size="small"
            :icon="Refresh"
            :loading="loading"
            title="刷新该生实时学情"
            @click="loadInsights"
          />
        </div>
      </div>
    </template>

    <div v-loading="loading" class="insights-body">
      <template v-if="insights">
        <!-- 1. Student Hero Summary Card -->
        <section class="hero-profile-card">
          <div class="hero-main">
            <div class="hero-avatar">
              {{ (insights.user.nickname || insights.user.username || '学').slice(0, 1) }}
            </div>
            <div class="hero-info">
              <div class="hero-name-row">
                <span class="hero-name">{{ insights.user.nickname }}</span>
                <span class="hero-handle">@{{ insights.user.username }}</span>
                <el-tag size="small" type="primary" effect="dark">
                  {{ insights.user.grade || '初二(上)' }}
                </el-tag>
                <el-tag size="small" type="warning" effect="light">
                  {{ insights.user.level_title || '进阶学习者' }}
                </el-tag>
              </div>
              <div class="hero-metrics">
                <span>🔥 连续打卡 <strong>{{ insights.user.streak_days }}</strong> 天</span>
                <span>✨ 经验值 <strong>{{ insights.user.xp }}</strong> XP</span>
                <span>🎯 每日目标 <strong>{{ insights.user.daily_goal || 10 }}</strong> 题</span>
                <span>
                  📌 当前优先攻坚 <strong>{{ insights.priority_queue?.length || 0 }}</strong> 项
                </span>
              </div>
            </div>
          </div>

          <div v-if="insights.user.parent_note" class="current-note-preview">
            <span class="note-quote">💌 当前工作台展示寄语（来自 {{ insights.user.parent_note_author || '家人伴学' }}）：</span>
            <p class="note-content">“{{ insights.user.parent_note }}”</p>
          </div>
        </section>

        <!-- 2. Family / Sister Warm Encouragement Form -->
        <section class="panel-box encourage-box">
          <div class="panel-title-row">
            <h4 class="panel-title">💌 发送伴学鼓励寄语（实时更新学生端首页横幅）</h4>
            <el-button
              text
              type="primary"
              size="small"
              :icon="MagicStick"
              @click="studentAgentVisible = true"
            >
              🤖 让 AI 结合近期突破自动写并推送寄语
            </el-button>
          </div>

          <div class="preset-chips">
            <span class="preset-label">快捷模板：</span>
            <button
              v-for="(tpl, idx) in presetNotes"
              :key="idx"
              type="button"
              class="preset-chip"
              @click="applyPreset(tpl)"
            >
              模板 {{ idx + 1 }}
            </button>
          </div>

          <el-input
            v-model="encourageForm.note"
            type="textarea"
            :rows="2"
            maxlength="220"
            show-word-limit
            placeholder="写下对弟弟/学生的鼓励、阶段小目标或周末奖励约定..."
          />

          <div class="encourage-footer">
            <div class="author-field">
              <span class="author-label">署名：</span>
              <el-input
                v-model="encourageForm.author"
                size="small"
                style="width: 170px"
                placeholder="例如：姐姐 黄丽"
              />
            </div>
            <el-button
              type="primary"
              :icon="Promotion"
              :loading="sendingNote"
              @click="handleSendEncouragement"
            >
              推送寄语至学习工作台
            </el-button>
          </div>
        </section>

        <!-- 3. Three-Subject Mastery Radar & Progress Cards -->
        <section class="panel-box">
          <div class="panel-title-row">
            <h4 class="panel-title">📊 三大学科（物理 / 数学 / 语文）掌握度与正确率画像</h4>
          </div>
          <div class="mastery-split">
            <div class="mastery-radar">
              <EChartPanel
                :option="subjectRadarOption"
                height="245px"
                :empty="!insights.subject_mastery?.length"
                empty-text="暂无学科掌握度数据"
              />
            </div>
            <div class="mastery-cards">
              <div
                v-for="sub in insights.subject_mastery"
                :key="sub.subject"
                class="sub-card"
              >
                <div class="sub-card-top">
                  <span class="sub-name">{{ sub.subject }}</span>
                  <span class="sub-kp">
                    已掌握考点 <strong>{{ sub.mastered_kp }}</strong> / {{ sub.total_kp }}
                  </span>
                </div>
                <div class="sub-stats-row">
                  <span>收录错题：<b>{{ sub.mistake_count }}</b> 道</span>
                  <span>练习正确率：<b>{{ Number(sub.accuracy || 0).toFixed(1) }}%</b></span>
                  <span>掌握评分：<b>{{ Number(sub.mastery_score || 0).toFixed(0) }}</b> 分</span>
                </div>
                <el-progress
                  :percentage="Math.min(100, Math.max(0, Number(sub.mastery_score || 0)))"
                  :stroke-width="8"
                  :color="sub.mastery_score >= 80 ? '#10b981' : sub.mastery_score >= 65 ? '#4f46e5' : '#f59e0b'"
                />
              </div>
              <el-empty
                v-if="!insights.subject_mastery?.length"
                description="暂无三科掌握度明细"
                :image-size="60"
              />
            </div>
          </div>
        </section>

        <!-- 4. L0-L5 Memory Level Distribution -->
        <section class="panel-box">
          <div class="panel-title-row">
            <h4 class="panel-title">🧠 人类六级记忆巩固等级分布 (L0–L5)</h4>
            <span class="panel-hint">共计 {{ totalMemoryItems }} 个追踪知识点/错题节点</span>
          </div>
          <div class="memory-grid">
            <div
              v-for="lv in insights.memory_distribution"
              :key="lv.level"
              class="memory-tile"
              :style="{ borderTopColor: lv.color || '#6366f1' }"
            >
              <div class="mem-level-head">
                <span class="mem-dot" :style="{ backgroundColor: lv.color || '#6366f1' }" />
                <span class="mem-name">{{ lv.name }}</span>
              </div>
              <div class="mem-count">
                <strong>{{ lv.count }}</strong>
                <span>项</span>
              </div>
              <div class="mem-stage-hint">
                {{ lv.level <= 1 ? '🔥 优先清单攻坚中' : '🌿 已移出清单·长效巩固' }}
              </div>
            </div>
          </div>
        </section>

        <!-- 5. Current High-Frequency Priority Queue -->
        <section class="panel-box">
          <div class="panel-title-row">
            <h4 class="panel-title">🎯 当前高频优先练习清单（待复验攻克）</h4>
            <el-tag size="small" type="danger" effect="plain">
              共 {{ insights.priority_queue?.length || 0 }} 个高优聚类项
            </el-tag>
          </div>

          <div v-if="insights.priority_queue?.length" class="priority-list">
            <div
              v-for="item in insights.priority_queue"
              :key="item.cluster_key"
              class="priority-item"
            >
              <div class="prio-rank">#{{ item.rank }}</div>
              <div class="prio-main">
                <div class="prio-head">
                  <el-tag size="small" effect="dark" type="primary">{{ item.subject }}</el-tag>
                  <span class="prio-kp">{{ item.knowledge_point_name }}</span>
                  <span
                    class="prio-err-badge"
                    :style="{
                      backgroundColor: (item.error_tag_color || '#ef4444') + '18',
                      color: item.error_tag_color || '#ef4444',
                      borderColor: (item.error_tag_color || '#ef4444') + '45',
                    }"
                  >
                    {{ item.error_tag_name }}
                  </span>
                  <el-tag size="small" type="info" effect="plain">L{{ item.memory_level }}</el-tag>
                </div>
                <div class="prio-reason">{{ item.priority_reason }}</div>
              </div>
              <div class="prio-side">
                <div class="prio-score">优先级 {{ Number(item.priority_score || 0).toFixed(0) }}</div>
                <div class="prio-streak">
                  连对进度 {{ item.consecutive_correct }} / {{ item.target_streak_to_conquer }}
                </div>
                <div class="prio-match">匹配真题 {{ item.matched_true_questions }} 道</div>
              </div>
            </div>
          </div>
          <el-empty
            v-else
            description="太棒了！当前优先练习清单已全部清零或暂无待攻克项"
            :image-size="64"
          />
        </section>

        <!-- 6. Recent Mistakes & Recent Practice Logs -->
        <section class="panel-box">
          <el-tabs v-model="activeHistoryTab">
            <el-tab-pane
              :label="`📓 近期收录错题 (${insights.recent_mistakes?.length || 0})`"
              name="mistakes"
            >
              <div v-if="insights.recent_mistakes?.length" class="history-list">
                <div
                  v-for="m in insights.recent_mistakes"
                  :key="m.id"
                  class="mistake-item"
                >
                  <div class="mistake-top">
                    <div class="mistake-badges">
                      <el-tag size="small" type="primary" effect="light">{{ m.subject }}</el-tag>
                      <el-tag
                        size="small"
                        :type="m.status === 'conquered' ? 'success' : 'danger'"
                        effect="light"
                      >
                        {{ m.status === 'conquered' ? '🏆 已复验攻克' : '🔥 待攻克' }}
                      </el-tag>
                      <el-tag size="small" type="warning" effect="plain">
                        记忆 L{{ m.memory_level }}
                      </el-tag>
                      <span
                        v-for="tag in m.error_tags"
                        :key="tag.code"
                        class="mini-err-tag"
                        :style="{ color: tag.color || '#ef4444', borderColor: tag.color || '#ef4444' }"
                      >
                        #{{ tag.name }}
                      </span>
                    </div>
                    <span class="time-label">{{ formatDateTime(m.created_at) }}</span>
                  </div>

                  <div class="mistake-stem">
                    <MathText :text="m.question_stem" />
                  </div>

                  <div class="mistake-compare">
                    <span class="wrong-ans">❌ 学生错解：{{ m.my_wrong_answer || '未记录' }}</span>
                    <span class="right-ans">✅ 标准答案：{{ m.standard_answer || '见解析' }}</span>
                  </div>
                  <div v-if="m.why_wrong" class="mistake-why">
                    💡 错因反思：{{ m.why_wrong }}
                  </div>
                </div>
              </div>
              <el-empty v-else description="暂无近期错题记录" :image-size="60" />
            </el-tab-pane>

            <el-tab-pane
              :label="`🎯 近期真题推练流水 (${insights.recent_attempts?.length || 0})`"
              name="attempts"
            >
              <el-table
                :data="insights.recent_attempts || []"
                size="small"
                stripe
                empty-text="暂无近期推练作答记录"
              >
                <el-table-column label="时间" width="115">
                  <template #default="{ row }">
                    {{ formatDateTime(row.created_at) }}
                  </template>
                </el-table-column>
                <el-table-column label="学科 / 模式" width="150">
                  <template #default="{ row }">
                    <div>
                      <el-tag v-if="row.subject" size="small" effect="plain">{{ row.subject }}</el-tag>
                      <span class="attempt-mode">{{ modeLabel(row.mode) }}</span>
                    </div>
                  </template>
                </el-table-column>
                <el-table-column label="题目摘要" min-width="230">
                  <template #default="{ row }">
                    <div class="stem-clamp">
                      <MathText :text="row.question_stem || `真题 ID #${row.question_id}`" />
                    </div>
                  </template>
                </el-table-column>
                <el-table-column label="作答对比" width="150">
                  <template #default="{ row }">
                    <div class="ans-pair">
                      <span>作答: <b>{{ row.user_answer || '—' }}</b></span>
                      <span>标答: <b>{{ row.standard_answer || '—' }}</b></span>
                    </div>
                  </template>
                </el-table-column>
                <el-table-column label="结果 / 耗时" width="120" align="center">
                  <template #default="{ row }">
                    <el-tag :type="row.is_correct ? 'success' : 'danger'" size="small">
                      {{ row.is_correct ? '✓ 正确' : '✗ 答错' }}
                    </el-tag>
                    <div class="spent-sec">{{ row.time_spent_sec }}s</div>
                  </template>
                </el-table-column>
              </el-table>
            </el-tab-pane>
          </el-tabs>
        </section>
      </template>
    </div>

    <!-- Scoped Student AI Weekly Report & Companion Agent Drawer -->
    <AdminAgentDrawer
      v-model="studentAgentVisible"
      :target-user="
        insights?.user
          ? {
              id: insights.user.id,
              nickname: insights.user.nickname,
              username: insights.user.username,
              grade: insights.user.grade,
            }
          : null
      "
      @encouragement-sent="handleAgentEncouragementSent"
    />
  </el-drawer>
</template>

<style scoped>
.drawer-header-bar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
}

.drawer-head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.student-agent-btn {
  background: linear-gradient(135deg, #4f46e5 0%, #7c3aed 60%, #ec4899 100%);
  border: none;
  font-weight: 700;
}

.drawer-title {
  font-size: 17px;
  font-weight: 800;
  color: #0f172a;
}

.drawer-sub {
  font-size: 12px;
  color: #64748b;
  margin-top: 3px;
}

.insights-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding-bottom: 24px;
}

.hero-profile-card {
  background: linear-gradient(135deg, #1e1b4b 0%, #312e81 60%, #4338ca 100%);
  color: #ffffff;
  border-radius: 14px;
  padding: 18px 20px;
}

.hero-main {
  display: flex;
  align-items: center;
  gap: 15px;
}

.hero-avatar {
  width: 52px;
  height: 52px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.16);
  border: 1px solid rgba(255, 255, 255, 0.28);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 22px;
  font-weight: 800;
  flex-shrink: 0;
}

.hero-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.hero-name {
  font-size: 18px;
  font-weight: 800;
}

.hero-handle {
  font-size: 12.5px;
  color: #c7d2fe;
}

.hero-metrics {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  margin-top: 8px;
  font-size: 12.5px;
  color: #e0e7ff;
}

.current-note-preview {
  margin-top: 14px;
  padding: 10px 14px;
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.18);
}

.note-quote {
  font-size: 11.5px;
  color: #fde68a;
  font-weight: 600;
}

.note-content {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.55;
  color: #ffffff;
}

.panel-box {
  background: #ffffff;
  border: 1px solid #e2e8f0;
  border-radius: 14px;
  padding: 16px 18px;
}

.encourage-box {
  background: linear-gradient(180deg, #fffbeb 0%, #ffffff 65%);
  border-color: #fde68a;
}

.panel-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.panel-title {
  margin: 0;
  font-size: 14.5px;
  font-weight: 700;
  color: #0f172a;
}

.panel-hint {
  font-size: 12px;
  color: #64748b;
}

.preset-chips {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}

.preset-label {
  font-size: 12px;
  color: #92400e;
  font-weight: 600;
}

.preset-chip {
  border: 1px solid #fcd34d;
  background: #fef3c7;
  color: #92400e;
  border-radius: 999px;
  padding: 3px 11px;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s ease;
}

.preset-chip:hover {
  background: #fde68a;
}

.encourage-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 10px;
  flex-wrap: wrap;
}

.author-field {
  display: flex;
  align-items: center;
  gap: 6px;
}

.author-label {
  font-size: 12.5px;
  color: #475569;
  font-weight: 600;
}

.mastery-split {
  display: grid;
  grid-template-columns: 280px 1fr;
  gap: 16px;
  align-items: center;
}

.mastery-cards {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sub-card {
  padding: 11px 14px;
  border-radius: 11px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.sub-card-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 5px;
}

.sub-name {
  font-size: 14px;
  font-weight: 800;
  color: #0f172a;
}

.sub-kp {
  font-size: 12px;
  color: #475569;
}

.sub-stats-row {
  display: flex;
  gap: 14px;
  font-size: 12px;
  color: #64748b;
  margin-bottom: 6px;
}

.memory-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
}

.memory-tile {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-top-width: 4px;
  border-radius: 10px;
  padding: 10px;
}

.mem-level-head {
  display: flex;
  align-items: center;
  gap: 5px;
}

.mem-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}

.mem-name {
  font-size: 11.5px;
  font-weight: 700;
  color: #1e293b;
}

.mem-count {
  margin-top: 6px;
  display: flex;
  align-items: baseline;
  gap: 3px;
}

.mem-count strong {
  font-size: 20px;
  font-weight: 800;
  color: #0f172a;
}

.mem-count span {
  font-size: 11px;
  color: #64748b;
}

.mem-stage-hint {
  margin-top: 4px;
  font-size: 10.5px;
  color: #64748b;
}

.priority-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.priority-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 11px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.prio-rank {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  background: #eef2ff;
  color: #4f46e5;
  font-weight: 800;
  font-size: 13px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.prio-main {
  flex: 1;
  min-width: 0;
}

.prio-head {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}

.prio-kp {
  font-weight: 700;
  font-size: 13.5px;
  color: #0f172a;
}

.prio-err-badge {
  font-size: 11.5px;
  font-weight: 700;
  padding: 1px 8px;
  border-radius: 999px;
  border: 1px solid;
}

.prio-reason {
  margin-top: 4px;
  font-size: 12px;
  color: #64748b;
}

.prio-side {
  text-align: right;
  flex-shrink: 0;
  font-size: 11.5px;
  color: #475569;
  line-height: 1.5;
}

.prio-score {
  font-weight: 800;
  color: #ef4444;
  font-size: 12.5px;
}

.history-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mistake-item {
  border: 1px solid #e2e8f0;
  border-radius: 11px;
  padding: 12px 14px;
  background: #fcfdff;
}

.mistake-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}

.mistake-badges {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.mini-err-tag {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 6px;
  border: 1px solid;
  font-weight: 600;
}

.time-label {
  font-size: 11.5px;
  color: #94a3b8;
}

.mistake-stem {
  font-size: 13px;
  color: #1e293b;
  margin-bottom: 8px;
}

.mistake-compare {
  display: flex;
  gap: 18px;
  font-size: 12px;
  flex-wrap: wrap;
}

.wrong-ans {
  color: #dc2626;
  font-weight: 600;
}

.right-ans {
  color: #059669;
  font-weight: 600;
}

.mistake-why {
  margin-top: 6px;
  padding: 6px 10px;
  border-radius: 8px;
  background: #fffbeb;
  color: #92400e;
  font-size: 12px;
}

.attempt-mode {
  margin-left: 5px;
  font-size: 12px;
  color: #475569;
}

.stem-clamp {
  max-height: 44px;
  overflow: hidden;
  font-size: 12.5px;
}

.ans-pair {
  display: flex;
  flex-direction: column;
  font-size: 11.5px;
}

.spent-sec {
  font-size: 11px;
  color: #64748b;
  margin-top: 2px;
}

@media (max-width: 820px) {
  .mastery-split {
    grid-template-columns: 1fr;
  }
  .memory-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
