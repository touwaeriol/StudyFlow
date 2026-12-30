<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox, ElNotification } from 'element-plus'
import {
  Check,
  Refresh,
  Plus,
  Delete,
  FolderOpened,
  MagicStick,
} from '@element-plus/icons-vue'
import { adminApi } from '@/api'
import type { CasbinPolicyDTO } from '@/types/api'

const loading = ref(false)
const savingSettings = ref(false)
const scanningBank = ref(false)

// Settings form state
const settingsForm = reactive({
  ai_enabled: true,
  ai_base_url: 'https://api.openai.com/v1',
  ai_model: 'gpt-4o-mini',
  ai_api_key_masked: '',
  ai_api_key_new: '',
  memory_intervals_days: [1, 3, 7, 15, 30] as number[],
  daily_review_cap: 15,
  streak_to_conquer: 2,
  question_bank_dir: 'C:\\Users\\16790\\Downloads\\Downloads',
})

const memoryStageMeta = [
  { level: 'L1', title: '初步唤醒期', desc: '首次答对后次日快速复验检索', color: '#f97316' },
  { level: 'L2', title: '复验达标期', desc: '退出优先清单后的首次巩固提取', color: '#eab308' },
  { level: 'L3', title: '中期稳固期', desc: '跨周海马体向新皮层过渡固结', color: '#3b82f6' },
  { level: 'L4', title: '深层内化期', desc: '半月周期变式辨析抗干扰巩固', color: '#10b981' },
  { level: 'L5', title: '殿堂大师期', desc: '考前月度巡检形成条件反射', color: '#8b5cf6' },
]

const llmPresets = [
  { label: 'OpenAI 官方', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
  { label: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  {
    label: '通义千问 DashScope',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    model: 'qwen-plus',
  },
]

// Casbin RBAC policies state
const policies = ref<CasbinPolicyDTO[]>([])
const policyRoleFilter = ref('')
const addingPolicy = ref(false)
const addPolicyDialogVisible = ref(false)

const newPolicy = reactive<CasbinPolicyDTO>({
  role: 'student',
  path: '/api/v1/',
  method: 'GET',
})

async function loadAll(showToast = false) {
  loading.value = true
  try {
    const [s, pList] = await Promise.all([
      adminApi.getSettings(),
      adminApi.listCasbinPolicies(),
    ])
    settingsForm.ai_enabled = Boolean(s.ai_enabled)
    settingsForm.ai_base_url = s.ai_base_url || 'https://api.openai.com/v1'
    settingsForm.ai_model = s.ai_model || 'gpt-4o-mini'
    settingsForm.ai_api_key_masked = s.ai_api_key_masked || ''
    settingsForm.ai_api_key_new = ''
    const intervals =
      Array.isArray(s.memory_intervals_days) && s.memory_intervals_days.length === 5
        ? [...s.memory_intervals_days]
        : [1, 3, 7, 15, 30]
    settingsForm.memory_intervals_days = intervals
    settingsForm.daily_review_cap = s.daily_review_cap || 15
    settingsForm.streak_to_conquer = s.streak_to_conquer || 2
    settingsForm.question_bank_dir =
      s.question_bank_dir || 'C:\\Users\\16790\\Downloads\\Downloads'

    policies.value = pList || []
    if (showToast) {
      ElMessage.success('系统参数与 Casbin 权限策略表已同步')
    }
  } finally {
    loading.value = false
  }
}

function applyLlmPreset(preset: { baseUrl: string; model: string }) {
  settingsForm.ai_base_url = preset.baseUrl
  settingsForm.ai_model = preset.model
}

function resetEbbinghausDefaults() {
  settingsForm.memory_intervals_days = [1, 3, 7, 15, 30]
  settingsForm.daily_review_cap = 15
  settingsForm.streak_to_conquer = 2
  ElMessage.info('已恢复艾宾浩斯 L1–L5 标准五轮记忆间隔 [1, 3, 7, 15, 30] 天')
}

async function handleSaveSettings() {
  const days = settingsForm.memory_intervals_days.map((n) => Math.max(1, Math.round(Number(n) || 1)))
  for (let i = 1; i < days.length; i++) {
    if (days[i] < days[i - 1]) {
      ElMessage.warning('L1 至 L5 的记忆复习间隔天数需保持递增顺序（例如 1 → 3 → 7 → 15 → 30）')
      return
    }
  }

  savingSettings.value = true
  try {
    const updated = await adminApi.updateSettings({
      ai_enabled: settingsForm.ai_enabled,
      ai_base_url: settingsForm.ai_base_url.trim(),
      ai_model: settingsForm.ai_model.trim(),
      ai_api_key: settingsForm.ai_api_key_new.trim() || undefined,
      memory_intervals_days: days,
      daily_review_cap: settingsForm.daily_review_cap,
      streak_to_conquer: settingsForm.streak_to_conquer,
      question_bank_dir: settingsForm.question_bank_dir.trim(),
    })
    settingsForm.ai_api_key_masked = updated.ai_api_key_masked || settingsForm.ai_api_key_masked
    settingsForm.ai_api_key_new = ''
    settingsForm.memory_intervals_days =
      updated.memory_intervals_days?.length === 5 ? [...updated.memory_intervals_days] : days
    ElMessage.success('💾 AI 伴学大模型与六级记忆曲线配置已保存生效')
  } finally {
    savingSettings.value = false
  }
}

async function handleTriggerScan() {
  scanningBank.value = true
  try {
    const res = await adminApi.scanLocalBank(settingsForm.question_bank_dir.trim())
    ElNotification.success({
      title: '📂 本地真题目录扫描完成',
      message:
        res.message ||
        `扫描文件 ${res.scanned_files} 个，同步试卷 ${res.papers_synced} 套，当前在库真题 ${res.questions_total} 道。`,
    })
  } finally {
    scanningBank.value = false
  }
}

const filteredPolicies = computed(() => {
  if (!policyRoleFilter.value) return policies.value
  return policies.value.filter((p) => p.role === policyRoleFilter.value)
})

const adminPolicyCount = computed(() => policies.value.filter((p) => p.role === 'admin').length)
const studentPolicyCount = computed(() => policies.value.filter((p) => p.role === 'student').length)

function isCriticalAdminPolicy(row: CasbinPolicyDTO): boolean {
  return row.role === 'admin' && row.path.includes('/admin')
}

function methodTagType(method: string): 'success' | 'primary' | 'warning' | 'danger' | 'info' {
  const m = method.toUpperCase()
  if (m === 'GET') return 'success'
  if (m === 'POST') return 'primary'
  if (m === 'PUT') return 'warning'
  if (m === 'DELETE') return 'danger'
  return 'info'
}

function openAddPolicyDialog() {
  newPolicy.role = 'student'
  newPolicy.path = '/api/v1/papers*'
  newPolicy.method = 'GET'
  addPolicyDialogVisible.value = true
}

async function handleAddPolicy() {
  if (!newPolicy.role.trim() || !newPolicy.path.trim() || !newPolicy.method.trim()) {
    ElMessage.warning('请完整填写角色、API 路径规则与 HTTP 方法')
    return
  }
  addingPolicy.value = true
  try {
    policies.value = await adminApi.addCasbinPolicy({
      role: newPolicy.role.trim(),
      path: newPolicy.path.trim(),
      method: newPolicy.method.trim().toUpperCase(),
    })
    ElMessage.success('新增 Casbin 访问控制规则已即时热加载生效')
    addPolicyDialogVisible.value = false
  } finally {
    addingPolicy.value = false
  }
}

async function handleRemovePolicy(row: CasbinPolicyDTO) {
  const warnMsg = isCriticalAdminPolicy(row)
    ? `⚠️ 注意：规则 (${row.role}, ${row.path}, ${row.method}) 属于管理后台核心访问权限！移除后可能导致管理员无法访问后台接口。确定继续移除吗？`
    : `确定从 Casbin 策略引擎中移除规则 (${row.role} → ${row.method} ${row.path}) 吗？`

  try {
    await ElMessageBox.confirm(warnMsg, 'Casbin RBAC 策略变更确认', {
      type: isCriticalAdminPolicy(row) ? 'error' : 'warning',
      confirmButtonText: '确认移除策略',
      cancelButtonText: '取消',
    })
    policies.value = await adminApi.removeCasbinPolicy({
      role: row.role,
      path: row.path,
      method: row.method,
    })
    ElMessage.success('Casbin 权限策略已移除')
  } catch {
    // cancelled
  }
}

onMounted(() => {
  loadAll()
})
</script>

<template>
  <div v-loading="loading" class="settings-page">
    <!-- Top Executive Header -->
    <section class="header-card sf-card">
      <div class="header-top">
        <div>
          <h1 class="page-heading">🛡️ AI 记忆规划引擎配置与 Casbin RBAC 权限审计</h1>
          <p class="page-subtitle">
            统一管控 OpenAI 兼容大模型伴学顾问、艾宾浩斯 L1–L5 人类记忆巩固间隔曲线，以及基于 Casbin 的角色接口访问控制矩阵
          </p>
        </div>
        <div class="header-btns">
          <el-button :icon="Refresh" plain @click="loadAll(true)">刷新配置</el-button>
          <el-button
            type="primary"
            :icon="Check"
            :loading="savingSettings"
            @click="handleSaveSettings"
          >
            保存 AI 与记忆引擎配置
          </el-button>
        </div>
      </div>
    </section>

    <div class="settings-grid">
      <!-- SECTION 1: AI Companion & LLM Config -->
      <section class="panel-card sf-card">
        <div class="section-head">
          <div>
            <h2 class="section-title">🤖 Section 1 · AI 伴学与记忆顾问大模型配置</h2>
            <p class="section-desc">
              支持任意 OpenAI 兼容接口；当关闭开关或未填写 API Key 时，系统无缝切换至内置认知科学启发式引擎（零故障降级）
            </p>
          </div>
          <el-switch
            v-model="settingsForm.ai_enabled"
            active-text="启用 LLM 增强"
            inactive-text="仅内置引擎"
          />
        </div>

        <div class="preset-bar">
          <span class="preset-lbl">一键填入网关预设：</span>
          <button
            v-for="p in llmPresets"
            :key="p.label"
            type="button"
            class="preset-pill"
            @click="applyLlmPreset(p)"
          >
            {{ p.label }}
          </button>
        </div>

        <el-form :model="settingsForm" label-position="top" class="compact-form">
          <div class="row-2">
            <el-form-item label="OpenAI 兼容 API Base URL">
              <el-input
                v-model="settingsForm.ai_base_url"
                placeholder="https://api.openai.com/v1"
              />
            </el-form-item>

            <el-form-item label="主力推理模型名称 (ai_model)">
              <el-input
                v-model="settingsForm.ai_model"
                placeholder="gpt-4o-mini / deepseek-chat / qwen-plus"
              />
            </el-form-item>
          </div>

          <el-form-item>
            <template #label>
              <span>API 密钥 (ai_api_key)</span>
              <el-tag
                v-if="settingsForm.ai_api_key_masked"
                size="small"
                type="success"
                effect="light"
                class="masked-tag"
              >
                当前已配置：{{ settingsForm.ai_api_key_masked }}
              </el-tag>
              <el-tag v-else size="small" type="info" effect="plain" class="masked-tag">
                当前未配置外部密钥（使用内置认知引擎）
              </el-tag>
            </template>
            <el-input
              v-model="settingsForm.ai_api_key_new"
              type="password"
              show-password
              placeholder="输入新 API Key 覆盖更新；留空则保持现有密钥不变"
            />
          </el-form-item>

          <el-form-item label="📂 本地北京初二真题库源目录 (question_bank_dir)">
            <div class="dir-row">
              <el-input
                v-model="settingsForm.question_bank_dir"
                placeholder="C:\Users\16790\Downloads\Downloads"
              />
              <el-button
                type="warning"
                plain
                :icon="FolderOpened"
                :loading="scanningBank"
                @click="handleTriggerScan"
              >
                立即扫描同步
              </el-button>
            </div>
          </el-form-item>
        </el-form>
      </section>

      <!-- SECTION 2: Human 6-Level Memory Curve Parameters -->
      <section class="panel-card sf-card">
        <div class="section-head">
          <div>
            <h2 class="section-title">🧠 Section 2 · 人类六级记忆曲线 (L1–L5) 间隔参数配置</h2>
            <p class="section-desc">
              错题首次进入 L0 易错警示期（当日立即推练），随后依次按以下五轮基准天数 × 错因调节系数调度记忆巩固
            </p>
          </div>
          <el-button
            size="small"
            plain
            :icon="MagicStick"
            @click="resetEbbinghausDefaults"
          >
            恢复艾宾浩斯默认值
          </el-button>
        </div>

        <div class="intervals-timeline">
          <div
            v-for="(stage, idx) in memoryStageMeta"
            :key="stage.level"
            class="stage-card"
            :style="{ borderTopColor: stage.color }"
          >
            <div class="stage-top">
              <span class="stage-badge" :style="{ backgroundColor: stage.color }">
                {{ stage.level }}
              </span>
              <span class="stage-title">{{ stage.title }}</span>
            </div>
            <div class="stage-input">
              <span class="plus-sign">+</span>
              <el-input-number
                v-model="settingsForm.memory_intervals_days[idx]"
                :min="1"
                :max="180"
                size="small"
                controls-position="right"
                style="width: 92px"
              />
              <span class="day-unit">天</span>
            </div>
            <div class="stage-desc">{{ stage.desc }}</div>
          </div>
        </div>

        <div class="thresholds-box">
          <div class="threshold-item">
            <div>
              <div class="th-title">🛡️ 每日最大记忆巩固题量上限 (daily_review_cap)</div>
              <div class="th-sub">防止到期复习堆积造成初二学生疲劳，超出部分顺延至次日高优队列</div>
            </div>
            <div class="th-ctrl">
              <el-input-number
                v-model="settingsForm.daily_review_cap"
                :min="3"
                :max="100"
              />
              <span>题 / 天</span>
            </div>
          </div>

          <div class="threshold-item">
            <div>
              <div class="th-title">🏆 复验攻克所需连对次数 (streak_to_conquer)</div>
              <div class="th-sub">在定向推练中连续答对该次数后正式标记「已攻克」并自动移出优先练习清单</div>
            </div>
            <div class="th-ctrl">
              <el-input-number
                v-model="settingsForm.streak_to_conquer"
                :min="1"
                :max="10"
              />
              <span>次连对</span>
            </div>
          </div>
        </div>

        <div class="save-footer">
          <el-button
            type="primary"
            :icon="Check"
            :loading="savingSettings"
            @click="handleSaveSettings"
          >
            💾 保存 AI 与记忆曲线参数
          </el-button>
        </div>
      </section>
    </div>

    <!-- SECTION 3: Casbin RBAC Policy Table -->
    <section class="panel-card sf-card">
      <div class="section-head">
        <div>
          <h2 class="section-title">🔐 Section 3 · Casbin RBAC 访问控制策略表</h2>
          <p class="section-desc">
            实时审计与动态热更新 `(sub: role, obj: path, act: method)` 权限规则，严格隔离学生学习端与教研伴学管理后台接口
          </p>
        </div>

        <div class="casbin-toolbar">
          <el-radio-group v-model="policyRoleFilter" size="small">
            <el-radio-button value="">
              全部规则 ({{ policies.length }})
            </el-radio-button>
            <el-radio-button value="admin">
              🛡️ admin ({{ adminPolicyCount }})
            </el-radio-button>
            <el-radio-button value="student">
              👨‍🎓 student ({{ studentPolicyCount }})
            </el-radio-button>
          </el-radio-group>

          <el-button
            type="primary"
            size="small"
            :icon="Plus"
            @click="openAddPolicyDialog"
          >
            新增 Casbin 策略
          </el-button>
        </div>
      </div>

      <el-table
        :data="filteredPolicies"
        stripe
        border
        size="small"
        style="width: 100%"
        empty-text="当前暂无 Casbin 权限策略记录"
      >
        <el-table-column label="#" type="index" width="58" align="center" />

        <el-table-column label="主体角色 (sub / role)" width="170">
          <template #default="{ row }">
            <el-tag
              :type="row.role === 'admin' ? 'warning' : 'primary'"
              effect="dark"
              size="small"
            >
              {{ row.role === 'admin' ? '🛡️ admin (管理员)' : row.role === 'student' ? '👨‍🎓 student (学生)' : row.role }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="受控 API 资源路径规则 (obj / path)" min-width="280">
          <template #default="{ row }">
            <code class="path-code">{{ row.path }}</code>
          </template>
        </el-table-column>

        <el-table-column label="允许 HTTP 方法 (act / method)" width="180" align="center">
          <template #default="{ row }">
            <el-tag :type="methodTagType(row.method)" effect="light" size="small">
              {{ row.method }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="策略安全级别" min-width="190">
          <template #default="{ row }">
            <el-tag
              v-if="isCriticalAdminPolicy(row)"
              type="danger"
              effect="plain"
              size="small"
            >
              🔒 后台核心管控规则
            </el-tag>
            <el-tag v-else type="success" effect="plain" size="small">
              ✓ 业务授权规则
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="130" align="center" fixed="right">
          <template #default="{ row }">
            <el-button
              link
              type="danger"
              size="small"
              :icon="Delete"
              @click="handleRemovePolicy(row)"
            >
              移除规则
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <!-- Add Casbin Policy Dialog -->
    <el-dialog
      v-model="addPolicyDialogVisible"
      title="➕ 新增 Casbin RBAC 访问控制策略"
      width="480px"
      destroy-on-close
    >
      <el-form :model="newPolicy" label-width="110px">
        <el-form-item label="授权角色 (role)" required>
          <el-select
            v-model="newPolicy.role"
            allow-create
            filterable
            style="width: 100%"
          >
            <el-option label="👨‍🎓 student (学生端角色)" value="student" />
            <el-option label="🛡️ admin (管理员与伴学角色)" value="admin" />
          </el-select>
        </el-form-item>

        <el-form-item label="资源路径 (path)" required>
          <el-input
            v-model="newPolicy.path"
            placeholder="例如 /api/v1/papers* 或 /api/v1/mistakes/*"
          />
          <div class="field-tip">支持 Casbin keyMatch2 通配符 `*` 与 `:id` 路由参数匹配</div>
        </el-form-item>

        <el-form-item label="HTTP 方法" required>
          <el-select
            v-model="newPolicy.method"
            allow-create
            filterable
            style="width: 100%"
          >
            <el-option label="GET (只读查询)" value="GET" />
            <el-option label="POST (创建/提交)" value="POST" />
            <el-option label="PUT (更新修改)" value="PUT" />
            <el-option label="DELETE (删除操作)" value="DELETE" />
            <el-option label="* (全部方法通配)" value="*" />
          </el-select>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="addPolicyDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="addingPolicy" @click="handleAddPolicy">
          立即写入并热生效
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.settings-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.header-card {
  padding: 20px 24px;
}

.header-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.page-heading {
  margin: 0;
  font-size: 20px;
  font-weight: 800;
  color: #0f172a;
}

.page-subtitle {
  margin: 6px 0 0;
  font-size: 13px;
  color: #64748b;
  max-width: 900px;
}

.header-btns {
  display: flex;
  gap: 10px;
}

.settings-grid {
  display: grid;
  grid-template-columns: 1fr 1.1fr;
  gap: 18px;
  align-items: stretch;
}

.panel-card {
  padding: 20px 22px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
}

.section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 800;
  color: #0f172a;
}

.section-desc {
  margin: 4px 0 0;
  font-size: 12px;
  color: #64748b;
  line-height: 1.5;
}

.preset-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 9px 12px;
  background: #f8fafc;
  border-radius: 10px;
  border: 1px solid #e2e8f0;
}

.preset-lbl {
  font-size: 12px;
  color: #64748b;
  font-weight: 600;
}

.preset-pill {
  border: 1px solid #c7d2fe;
  background: #eef2ff;
  color: #4338ca;
  border-radius: 999px;
  padding: 3px 11px;
  font-size: 11.5px;
  font-weight: 700;
  cursor: pointer;
}

.preset-pill:hover {
  background: #e0e7ff;
}

.row-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.masked-tag {
  margin-left: 8px;
}

.dir-row {
  display: flex;
  gap: 10px;
  width: 100%;
}

.intervals-timeline {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
}

.stage-card {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-top-width: 4px;
  border-radius: 11px;
  padding: 11px 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.stage-top {
  display: flex;
  align-items: center;
  gap: 6px;
}

.stage-badge {
  color: #ffffff;
  font-size: 11px;
  font-weight: 800;
  padding: 2px 6px;
  border-radius: 6px;
}

.stage-title {
  font-size: 12px;
  font-weight: 700;
  color: #0f172a;
}

.stage-input {
  display: flex;
  align-items: center;
  gap: 4px;
}

.plus-sign,
.day-unit {
  font-size: 12px;
  font-weight: 700;
  color: #475569;
}

.stage-desc {
  font-size: 11px;
  color: #64748b;
  line-height: 1.4;
}

.thresholds-box {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.threshold-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 12px 14px;
  border-radius: 11px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.th-title {
  font-size: 13px;
  font-weight: 700;
  color: #0f172a;
}

.th-sub {
  font-size: 11.5px;
  color: #64748b;
  margin-top: 2px;
}

.th-ctrl {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: #475569;
}

.save-footer {
  margin-top: auto;
  display: flex;
  justify-content: flex-end;
}

.casbin-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.path-code {
  font-family: 'JetBrains Mono', Consolas, monospace;
  font-size: 12.5px;
  background: #f1f5f9;
  color: #1e293b;
  padding: 3px 8px;
  border-radius: 6px;
}

.field-tip {
  font-size: 11.5px;
  color: #64748b;
  margin-top: 4px;
}

@media (max-width: 1280px) {
  .settings-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 860px) {
  .intervals-timeline {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .row-2 {
    grid-template-columns: 1fr;
  }
}
</style>
