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
  Connection,
  ArrowDown,
  ArrowRight,
} from '@element-plus/icons-vue'
import { adminApi, agentApi } from '@/api'
import type {
  AIConnectionTestResultDTO,
  AgentToolMetaDTO,
  AgentToolsOverviewDTO,
  CasbinPolicyDTO,
} from '@/types/api'

const loading = ref(false)
const savingSettings = ref(false)
const testingConnection = ref(false)
const scanningBank = ref(false)

// Live Connection & Tool-Calling Handshake Test Result
const testResult = ref<AIConnectionTestResultDTO | null>(null)

// Domain Tool Registry State
const toolsOverview = ref<AgentToolsOverviewDTO | null>(null)
const toolScopeFilter = ref<'all' | 'student' | 'admin' | 'action'>('all')
const expandedToolSchemas = reactive<Record<string, boolean>>({})

// Settings form state (Dual-Provider OpenAI + Anthropic)
const settingsForm = reactive({
  ai_enabled: true,
  ai_provider: 'openai' as 'openai' | 'anthropic',
  ai_base_url: 'https://api.openai.com/v1',
  ai_model: 'gpt-4o-mini',
  ai_api_key_masked: '',
  ai_api_key_new: '',
  ai_anthropic_version: '2023-06-01',
  ai_auth_mode: 'auto' as 'auto' | 'x-api-key' | 'bearer',
  ai_max_tool_steps: 6,
  ai_temperature: 0.3,
  memory_intervals_days: [1, 3, 7, 15, 30] as number[],
  daily_review_cap: 15,
  streak_to_conquer: 2,
  question_bank_dir: 'C:\\Users\\16790\\Downloads\\Downloads',
})

interface ProviderPreset {
  label: string
  tag: string
  ai_provider: 'openai' | 'anthropic'
  ai_base_url: string
  ai_model: string
  ai_auth_mode: 'auto' | 'x-api-key' | 'bearer'
  ai_anthropic_version?: string
}

const providerPresets: ProviderPreset[] = [
  {
    label: 'Anthropic Claude Sonnet 4.5',
    tag: 'Anthropic 官方',
    ai_provider: 'anthropic',
    ai_base_url: 'https://api.anthropic.com',
    ai_model: 'claude-sonnet-4-5-20250929',
    ai_auth_mode: 'x-api-key',
    ai_anthropic_version: '2023-06-01',
  },
  {
    label: 'Anthropic Claude 3.7 Sonnet',
    tag: 'Anthropic 官方',
    ai_provider: 'anthropic',
    ai_base_url: 'https://api.anthropic.com',
    ai_model: 'claude-3-7-sonnet-20250219',
    ai_auth_mode: 'x-api-key',
    ai_anthropic_version: '2023-06-01',
  },
  {
    label: 'Claude 代理网关 (Bearer 兼容)',
    tag: 'Bridge / 网关',
    ai_provider: 'anthropic',
    ai_base_url: 'https://api.anthropic.com',
    ai_model: 'claude-sonnet-4-5-20250929',
    ai_auth_mode: 'bearer',
    ai_anthropic_version: '2023-06-01',
  },
  {
    label: 'CodingPlus GPT-6.3-Astra',
    tag: '推荐 · OpenAI 协议',
    ai_provider: 'openai',
    ai_base_url: 'https://api.codingplus.ai/',
    ai_model: 'gpt-6.3-astra',
    ai_auth_mode: 'auto',
  },
  {
    label: 'OpenAI GPT-4o-mini / GPT-4.1',
    tag: 'OpenAI 协议',
    ai_provider: 'openai',
    ai_base_url: 'https://api.openai.com/v1',
    ai_model: 'gpt-4o-mini',
    ai_auth_mode: 'auto',
  },
  {
    label: 'DeepSeek-V3',
    tag: 'OpenAI 协议',
    ai_provider: 'openai',
    ai_base_url: 'https://api.deepseek.com/v1',
    ai_model: 'deepseek-chat',
    ai_auth_mode: 'auto',
  },
  {
    label: '阿里云百炼 Qwen-Plus',
    tag: 'OpenAI 协议',
    ai_provider: 'openai',
    ai_base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    ai_model: 'qwen-plus',
    ai_auth_mode: 'auto',
  },
]

const memoryStageMeta = [
  { level: 'L1', title: '初步唤醒期', desc: '首次答对后次日快速复验检索', color: '#f97316' },
  { level: 'L2', title: '复验达标期', desc: '退出优先清单后的首次巩固提取', color: '#eab308' },
  { level: 'L3', title: '中期稳固期', desc: '跨周海马体向新皮层过渡固结', color: '#3b82f6' },
  { level: 'L4', title: '深层内化期', desc: '半月周期变式辨析抗干扰巩固', color: '#10b981' },
  { level: 'L5', title: '殿堂大师期', desc: '考前月度巡检形成条件反射', color: '#8b5cf6' },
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
    const [s, pList, toolsData] = await Promise.all([
      adminApi.getSettings(),
      adminApi.listCasbinPolicies(),
      agentApi.getTools().catch(() => null),
    ])
    settingsForm.ai_enabled = Boolean(s.ai_enabled)
    settingsForm.ai_provider = s.ai_provider === 'anthropic' ? 'anthropic' : 'openai'
    settingsForm.ai_base_url =
      s.ai_base_url ||
      (settingsForm.ai_provider === 'anthropic'
        ? 'https://api.anthropic.com'
        : 'https://api.openai.com/v1')
    settingsForm.ai_model =
      s.ai_model ||
      (settingsForm.ai_provider === 'anthropic'
        ? 'claude-sonnet-4-5-20250929'
        : 'gpt-4o-mini')
    settingsForm.ai_api_key_masked = s.ai_api_key_masked || ''
    settingsForm.ai_api_key_new = ''
    settingsForm.ai_anthropic_version = s.ai_anthropic_version || '2023-06-01'
    settingsForm.ai_auth_mode = s.ai_auth_mode || 'auto'
    settingsForm.ai_max_tool_steps = s.ai_max_tool_steps || 6
    settingsForm.ai_temperature =
      s.ai_temperature !== undefined && s.ai_temperature !== null ? s.ai_temperature : 0.3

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
    if (toolsData) {
      toolsOverview.value = toolsData
    }
    if (showToast) {
      ElMessage.success(
        `双协议 AI Agent 参数、${toolsData?.tools?.length || 11} 项领域工具与 Casbin 策略表已同步`
      )
    }
  } finally {
    loading.value = false
  }
}

function selectProtocol(provider: 'openai' | 'anthropic') {
  if (settingsForm.ai_provider === provider) return
  settingsForm.ai_provider = provider
  testResult.value = null
  if (provider === 'anthropic') {
    if (settingsForm.ai_base_url.includes('openai.com')) {
      settingsForm.ai_base_url = 'https://api.anthropic.com'
    }
    if (settingsForm.ai_model.startsWith('gpt-')) {
      settingsForm.ai_model = 'claude-sonnet-4-5-20250929'
    }
    if (settingsForm.ai_auth_mode === 'auto') {
      settingsForm.ai_auth_mode = 'x-api-key'
    }
  } else {
    if (settingsForm.ai_base_url.includes('anthropic.com')) {
      settingsForm.ai_base_url = 'https://api.openai.com/v1'
    }
    if (settingsForm.ai_model.startsWith('claude-')) {
      settingsForm.ai_model = 'gpt-4o-mini'
    }
    settingsForm.ai_auth_mode = 'auto'
  }
}

function applyProviderPreset(preset: ProviderPreset) {
  settingsForm.ai_provider = preset.ai_provider
  settingsForm.ai_base_url = preset.ai_base_url
  settingsForm.ai_model = preset.ai_model
  settingsForm.ai_auth_mode = preset.ai_auth_mode
  if (preset.ai_anthropic_version) {
    settingsForm.ai_anthropic_version = preset.ai_anthropic_version
  }
  testResult.value = null
  ElMessage.success(`已载入「${preset.label}」协议预设，请确认 API Key 后测试或保存`)
}

async function handleTestAiConnection() {
  if (!settingsForm.ai_base_url.trim() || !settingsForm.ai_model.trim()) {
    ElMessage.warning('请先填写 API Base URL 与模型名称')
    return
  }
  testingConnection.value = true
  testResult.value = null
  try {
    const res = await adminApi.testAiConnection({
      ai_enabled: settingsForm.ai_enabled,
      ai_provider: settingsForm.ai_provider,
      ai_base_url: settingsForm.ai_base_url.trim(),
      ai_model: settingsForm.ai_model.trim(),
      ai_api_key: settingsForm.ai_api_key_new.trim() || undefined,
      ai_anthropic_version: settingsForm.ai_anthropic_version.trim() || '2023-06-01',
      ai_auth_mode: settingsForm.ai_auth_mode,
      ai_max_tool_steps: settingsForm.ai_max_tool_steps,
      ai_temperature: settingsForm.ai_temperature,
    })
    testResult.value = res
    if (res.ok) {
      ElMessage.success(
        `✅ ${res.provider.toUpperCase()} 连通性与 Tool-Calling 握手通过 (${res.latency_ms} ms)`
      )
    } else {
      ElMessage.warning('连通性探测未通过，请查看下方诊断详情')
    }
  } finally {
    testingConnection.value = false
  }
}

function resetEbbinghausDefaults() {
  settingsForm.memory_intervals_days = [1, 3, 7, 15, 30]
  settingsForm.daily_review_cap = 15
  settingsForm.streak_to_conquer = 2
  ElMessage.info('已恢复艾宾浩斯 L1–L5 标准五轮记忆间隔 [1, 3, 7, 15, 30] 天')
}

async function handleSaveSettings() {
  const days = settingsForm.memory_intervals_days.map((n) =>
    Math.max(1, Math.round(Number(n) || 1))
  )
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
      ai_provider: settingsForm.ai_provider,
      ai_base_url: settingsForm.ai_base_url.trim(),
      ai_model: settingsForm.ai_model.trim(),
      ai_api_key: settingsForm.ai_api_key_new.trim() || undefined,
      ai_anthropic_version: settingsForm.ai_anthropic_version.trim() || '2023-06-01',
      ai_auth_mode: settingsForm.ai_auth_mode,
      ai_max_tool_steps: settingsForm.ai_max_tool_steps,
      ai_temperature: settingsForm.ai_temperature,
      memory_intervals_days: days,
      daily_review_cap: settingsForm.daily_review_cap,
      streak_to_conquer: settingsForm.streak_to_conquer,
      question_bank_dir: settingsForm.question_bank_dir.trim(),
    })
    settingsForm.ai_api_key_masked = updated.ai_api_key_masked || settingsForm.ai_api_key_masked
    settingsForm.ai_api_key_new = ''
    settingsForm.memory_intervals_days =
      updated.memory_intervals_days?.length === 5 ? [...updated.memory_intervals_days] : days

    const refreshedTools = await agentApi.getTools().catch(() => null)
    if (refreshedTools) {
      toolsOverview.value = refreshedTools
    }
    ElMessage.success('💾 双协议 AI Agent 引擎与六级记忆曲线配置已保存生效')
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

// Tool Registry Computed Helpers
const allTools = computed<AgentToolMetaDTO[]>(() => toolsOverview.value?.tools || [])
const studentToolCount = computed(() => allTools.value.filter((t) => t.scope === 'student').length)
const adminToolCount = computed(() => allTools.value.filter((t) => t.scope === 'admin').length)
const actionToolCount = computed(() => allTools.value.filter((t) => t.is_action).length)

const filteredTools = computed<AgentToolMetaDTO[]>(() => {
  if (toolScopeFilter.value === 'student') {
    return allTools.value.filter((t) => t.scope === 'student')
  }
  if (toolScopeFilter.value === 'admin') {
    return allTools.value.filter((t) => t.scope === 'admin')
  }
  if (toolScopeFilter.value === 'action') {
    return allTools.value.filter((t) => t.is_action)
  }
  return allTools.value
})

function toggleToolSchema(toolName: string) {
  expandedToolSchemas[toolName] = !expandedToolSchemas[toolName]
}

function formatSchema(schema: Record<string, unknown>): string {
  try {
    return JSON.stringify(schema || {}, null, 2)
  } catch {
    return '{}'
  }
}

// Casbin RBAC Computed & Handlers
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
          <h1 class="page-heading">
            🛡️ 双协议 AI Agent 引擎、自建领域工具箱 ({{ toolsOverview?.tools?.length || 11 }} Tools) 与 Casbin 权限审计中台
          </h1>
          <p class="page-subtitle">
            原生支持 OpenAI (/v1/chat/completions) 与 Anthropic (/v1/messages) 双协议多步 Tool-Calling 闭环、实时连通性握手实测、艾宾浩斯 L1–L5 记忆曲线与 RBAC 策略管控
          </p>
        </div>
        <div class="header-btns">
          <el-button :icon="Refresh" plain @click="loadAll(true)">刷新配置</el-button>
          <el-button
            type="success"
            plain
            :icon="Connection"
            :loading="testingConnection"
            @click="handleTestAiConnection"
          >
            🔌 一键连通性与 Tool-Calling 握手实测
          </el-button>
          <el-button
            type="primary"
            :icon="Check"
            :loading="savingSettings"
            @click="handleSaveSettings"
          >
            保存全部引擎配置
          </el-button>
        </div>
      </div>
    </section>

    <!-- SECTION 1: Dual-Protocol OpenAI & Anthropic Agent Engine Console -->
    <section class="panel-card sf-card">
      <div class="section-head">
        <div>
          <h2 class="section-title">
            🤖 Section 1 · 双协议 (OpenAI + Anthropic) 自建多步推理 Agent 引擎配置
          </h2>
          <p class="section-desc">
            纯 Go 自研 ReAct 工具调用循环：未填 API Key 时自动启用内置认知规划器回退驱动；填入密钥即走真实大模型多轮 Tool-Calling
          </p>
        </div>
        <el-switch
          v-model="settingsForm.ai_enabled"
          active-text="启用外部 LLM Agent"
          inactive-text="内置认知规划回退"
        />
      </div>

      <!-- Visual Dual-Protocol Selector Cards -->
      <div class="protocol-cards">
        <div
          class="protocol-card openai"
          :class="{ active: settingsForm.ai_provider === 'openai' }"
          @click="selectProtocol('openai')"
        >
          <div class="proto-head">
            <span class="proto-title">🟢 OpenAI 协议 (/v1/chat/completions)</span>
            <el-tag
              v-if="settingsForm.ai_provider === 'openai'"
              size="small"
              type="success"
              effect="dark"
            >
              当前选中协议
            </el-tag>
          </div>
          <p class="proto-desc">
            标准 <code>tools</code> + <code>tool_calls</code> + <code>role: "tool"</code> 多轮工具推理闭环。原生支持
            OpenAI GPT-4o/4.1、DeepSeek-V3、阿里云百炼 Qwen-Plus、OpenRouter 与 New-API 网关。
          </p>
        </div>

        <div
          class="protocol-card anthropic"
          :class="{ active: settingsForm.ai_provider === 'anthropic' }"
          @click="selectProtocol('anthropic')"
        >
          <div class="proto-head">
            <span class="proto-title">🟣 Anthropic 原生协议 (/v1/messages)</span>
            <el-tag
              v-if="settingsForm.ai_provider === 'anthropic'"
              size="small"
              color="#7c3aed"
              effect="dark"
              style="border-color: #7c3aed"
            >
              当前选中协议
            </el-tag>
          </div>
          <p class="proto-desc">
            原生 <code>input_schema</code> + <code>stop_reason: "tool_use"</code> +
            <code>tool_use / tool_result</code> 闭环。支持官方 Claude Sonnet 4.5 / 3.7 / Opus 4、Claude-Messages-Bridge 及双鉴权代理网关。
          </p>
        </div>
      </div>

      <!-- 6 One-Click Provider Presets -->
      <div class="preset-bar">
        <span class="preset-lbl">⚡ 一键载入厂商预设 (6 Presets)：</span>
        <button
          v-for="p in providerPresets"
          :key="p.label"
          type="button"
          class="preset-pill"
          :class="{ anthropic: p.ai_provider === 'anthropic' }"
          @click="applyProviderPreset(p)"
        >
          {{ p.ai_provider === 'anthropic' ? '🟣' : '🟢' }} {{ p.label }}
        </button>
      </div>

      <!-- Form Controls & Agent Hyperparameters -->
      <el-form :model="settingsForm" label-position="top" class="agent-config-form">
        <div class="grid-3">
          <el-form-item label="API 服务端点 (ai_base_url)">
            <el-input
              v-model="settingsForm.ai_base_url"
              :placeholder="
                settingsForm.ai_provider === 'anthropic'
                  ? 'https://api.anthropic.com'
                  : 'https://api.openai.com/v1'
              "
            />
          </el-form-item>

          <el-form-item label="推理模型标识 (ai_model)">
            <el-input
              v-model="settingsForm.ai_model"
              :placeholder="
                settingsForm.ai_provider === 'anthropic'
                  ? 'claude-sonnet-4-5-20250929'
                  : 'gpt-4o-mini / deepseek-chat / qwen-plus'
              "
            />
          </el-form-item>

          <el-form-item>
            <template #label>
              <span>API 访问密钥 (ai_api_key)</span>
              <el-tag
                v-if="settingsForm.ai_api_key_masked"
                size="small"
                type="success"
                effect="light"
                class="masked-tag"
              >
                已存: {{ settingsForm.ai_api_key_masked }}
              </el-tag>
              <el-tag v-else size="small" type="info" effect="plain" class="masked-tag">
                未填密钥 · 回退内置规划器
              </el-tag>
            </template>
            <el-input
              v-model="settingsForm.ai_api_key_new"
              type="password"
              show-password
              placeholder="输入新密钥覆盖；留空则沿用已保存密钥"
            />
          </el-form-item>
        </div>

        <!-- Anthropic-Specific Headers Config -->
        <div v-if="settingsForm.ai_provider === 'anthropic'" class="anthropic-extra-box">
          <div class="grid-2">
            <el-form-item label="Anthropic 鉴权请求头模式 (ai_auth_mode)">
              <el-select v-model="settingsForm.ai_auth_mode" style="width: 100%">
                <el-option
                  label="标准 x-api-key 模式 (官方 api.anthropic.com 推荐)"
                  value="x-api-key"
                />
                <el-option
                  label="Bearer 代理网关兼容模式 (同时发送 Authorization: Bearer + x-api-key)"
                  value="bearer"
                />
                <el-option
                  label="Auto 自动适配 (等同标准 x-api-key + anthropic-version)"
                  value="auto"
                />
              </el-select>
            </el-form-item>

            <el-form-item label="Anthropic 协议版本号 (anthropic-version Header)">
              <el-input
                v-model="settingsForm.ai_anthropic_version"
                placeholder="2023-06-01"
              />
            </el-form-item>
          </div>
        </div>

        <!-- Agent Loop Hyperparameters + Local Question Bank Dir -->
        <div class="grid-3">
          <el-form-item label="最大工具推理轮数 (ai_max_tool_steps: 1 ~ 12)">
            <div class="slider-row">
              <el-slider
                v-model="settingsForm.ai_max_tool_steps"
                :min="1"
                :max="12"
                :step="1"
                style="flex: 1"
              />
              <el-input-number
                v-model="settingsForm.ai_max_tool_steps"
                :min="1"
                :max="12"
                size="small"
                style="width: 92px"
              />
            </div>
          </el-form-item>

          <el-form-item label="采样温度系数 (ai_temperature: 0.0 ~ 1.0)">
            <div class="slider-row">
              <el-slider
                v-model="settingsForm.ai_temperature"
                :min="0"
                :max="1"
                :step="0.05"
                style="flex: 1"
              />
              <el-input-number
                v-model="settingsForm.ai_temperature"
                :min="0"
                :max="1"
                :step="0.05"
                :precision="2"
                size="small"
                style="width: 96px"
              />
            </div>
          </el-form-item>

          <el-form-item label="📂 本地北京真题源目录 (question_bank_dir)">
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
                扫描
              </el-button>
            </div>
          </el-form-item>
        </div>
      </el-form>

      <!-- Action Footer: Handshake Test + Save -->
      <div class="agent-action-bar">
        <div class="action-hint">
          💡 支持在不保存表单的情况下直接点击右侧按钮，向目标端点发送真实带工具定义 (`ping_studyflow_diagnostics`) 的握手探测请求
        </div>
        <div class="action-buttons">
          <el-button
            type="success"
            :icon="Connection"
            :loading="testingConnection"
            @click="handleTestAiConnection"
          >
            🔌 一键连通性与 Tool-Calling 握手实测
          </el-button>
          <el-button
            type="primary"
            :icon="Check"
            :loading="savingSettings"
            @click="handleSaveSettings"
          >
            💾 保存 Agent 引擎设置
          </el-button>
        </div>
      </div>

      <!-- Live Handshake Diagnostic Result Banner -->
      <div
        v-if="testResult"
        class="handshake-banner"
        :class="testResult.ok ? 'pass' : 'fail'"
      >
        <div class="hb-top">
          <div class="hb-badges">
            <span class="hb-status" :class="testResult.ok ? 'pass' : 'fail'">
              {{ testResult.ok ? '✅ 连通性与协议握手成功' : '❌ 连通性握手未通过' }}
            </span>
            <el-tag size="small" effect="dark" :type="testResult.provider === 'anthropic' ? 'warning' : 'primary'">
              协议: {{ testResult.provider.toUpperCase() }}
            </el-tag>
            <el-tag
              size="small"
              :type="testResult.tool_call_verified ? 'success' : 'info'"
              effect="light"
            >
              {{
                testResult.tool_call_verified
                  ? '🛠️ Tool-Calling 协议验证通过'
                  : 'ℹ️ 基础对话响应（未触发 Tool-Call）'
              }}
            </el-tag>
            <el-tag size="small" type="info" effect="plain">
              ⏱️ 实测延迟 {{ testResult.latency_ms }} ms
            </el-tag>
          </div>
          <el-button link size="small" @click="testResult = null">收起诊断</el-button>
        </div>

        <div class="hb-grid">
          <div>
            <span class="hb-lbl">探测目标端点：</span>
            <code class="hb-code">{{ testResult.endpoint_url }}</code>
          </div>
          <div>
            <span class="hb-lbl">远端回显模型：</span>
            <code class="hb-code">{{ testResult.model_echo || settingsForm.ai_model }}</code>
          </div>
        </div>

        <div v-if="testResult.reply_preview" class="hb-reply">
          <strong>模型握手响应：</strong>{{ testResult.reply_preview }}
        </div>

        <div v-if="testResult.error_detail" class="hb-error">
          <strong>错误诊断详情：</strong>{{ testResult.error_detail }}
        </div>
      </div>
    </section>

    <!-- Domain Tools Registry Inspector -->
    <section class="panel-card sf-card">
      <div class="section-head">
        <div>
          <h2 class="section-title">
            🛠️ 自建 Agent 领域工具注册表 ({{ toolsOverview?.tools?.length || 11 }} Tools)
          </h2>
          <p class="section-desc">
            供 OpenAI <code>tools</code> 与 Anthropic <code>input_schema</code> 双协议共享调用的真实数据库与认知记忆引擎工具集
          </p>
        </div>

        <div class="registry-toolbar">
          <div v-if="toolsOverview" class="runtime-pill">
            <span>当前激活驱动：</span>
            <strong>
              {{
                toolsOverview.provider === 'anthropic'
                  ? '🟣 Anthropic'
                  : toolsOverview.provider === 'openai'
                  ? '🟢 OpenAI'
                  : '🧠 Builtin 认知引擎'
              }}
            </strong>
            <span>· {{ toolsOverview.model }}</span>
            <span>· 上限 {{ toolsOverview.max_tool_steps }} 步</span>
          </div>

          <el-radio-group v-model="toolScopeFilter" size="small">
            <el-radio-button value="all">全部 ({{ allTools.length }})</el-radio-button>
            <el-radio-button value="student">
              👨‍🎓 学生/通用 ({{ studentToolCount }})
            </el-radio-button>
            <el-radio-button value="admin">
              🛡️ 教研管理专属 ({{ adminToolCount }})
            </el-radio-button>
            <el-radio-button value="action">
              ⚡ Action 写入型 ({{ actionToolCount }})
            </el-radio-button>
          </el-radio-group>
        </div>
      </div>

      <div class="tools-grid">
        <div
          v-for="tool in filteredTools"
          :key="tool.name"
          class="tool-card"
          :class="{ action: tool.is_action, admin: tool.scope === 'admin' }"
        >
          <div class="tc-top">
            <div class="tc-badges">
              <span class="tc-scope" :class="tool.scope">
                {{ tool.scope === 'admin' ? '🛡️ Admin 教研专属' : '👨‍🎓 Student & Admin' }}
              </span>
              <span class="tc-kind" :class="tool.is_action ? 'write' : 'read'">
                {{ tool.is_action ? '⚡ Action 写入型工具' : '🔎 Read 查询型工具' }}
              </span>
              <el-tag size="small" type="info" effect="plain">{{ tool.category }}</el-tag>
            </div>
          </div>

          <div class="tc-title-row">
            <span class="tc-display">{{ tool.display_name }}</span>
            <code class="tc-name">{{ tool.name }}</code>
          </div>

          <p class="tc-desc">{{ tool.description }}</p>

          <div class="tc-schema-toggle" @click="toggleToolSchema(tool.name)">
            <el-icon>
              <ArrowDown v-if="expandedToolSchemas[tool.name]" />
              <ArrowRight v-else />
            </el-icon>
            <span>
              {{ expandedToolSchemas[tool.name] ? '收起 JSON Schema 参数契约' : '查看 JSON Schema 参数契约' }}
            </span>
          </div>

          <pre v-if="expandedToolSchemas[tool.name]" class="tc-schema-pre">{{
            formatSchema(tool.input_schema)
          }}</pre>
        </div>
      </div>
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

      <div class="grid-2">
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
          💾 保存记忆曲线与全局参数
        </el-button>
      </div>
    </section>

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
              {{
                row.role === 'admin'
                  ? '🛡️ admin (管理员)'
                  : row.role === 'student'
                  ? '👨‍🎓 student (学生)'
                  : row.role
              }}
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
            placeholder="例如 /api/v1/agent/* 或 /api/v1/papers*"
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
  max-width: 880px;
}

.header-btns {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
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
  font-size: 12.5px;
  color: #64748b;
  line-height: 1.5;
}

.protocol-cards {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.protocol-card {
  border: 2px solid #e2e8f0;
  border-radius: 14px;
  padding: 15px 18px;
  background: #f8fafc;
  cursor: pointer;
  transition: all 0.18s ease;
}

.protocol-card:hover {
  border-color: #94a3b8;
}

.protocol-card.openai.active {
  background: linear-gradient(135deg, #ecfdf5 0%, #ffffff 70%);
  border-color: #10b981;
  box-shadow: 0 8px 22px -8px rgba(16, 185, 129, 0.35);
}

.protocol-card.anthropic.active {
  background: linear-gradient(135deg, #f5f3ff 0%, #ffffff 70%);
  border-color: #7c3aed;
  box-shadow: 0 8px 22px -8px rgba(124, 58, 237, 0.35);
}

.proto-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}

.proto-title {
  font-size: 14.5px;
  font-weight: 800;
  color: #0f172a;
}

.proto-desc {
  margin: 0;
  font-size: 12px;
  color: #475569;
  line-height: 1.55;
}

.preset-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 10px 14px;
  background: #f8fafc;
  border-radius: 11px;
  border: 1px solid #e2e8f0;
}

.preset-lbl {
  font-size: 12px;
  color: #334155;
  font-weight: 700;
}

.preset-pill {
  border: 1px solid #a7f3d0;
  background: #ecfdf5;
  color: #065f46;
  border-radius: 999px;
  padding: 4px 12px;
  font-size: 11.5px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.15s ease;
}

.preset-pill.anthropic {
  border-color: #ddd6fe;
  background: #f5f3ff;
  color: #5b21b6;
}

.preset-pill:hover {
  transform: translateY(-1px);
  filter: brightness(0.97);
}

.grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

.grid-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.masked-tag {
  margin-left: 8px;
}

.anthropic-extra-box {
  padding: 14px 16px 2px;
  margin-bottom: 12px;
  border-radius: 12px;
  background: #faf5ff;
  border: 1px dashed #c4b5fd;
}

.slider-row {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
}

.dir-row {
  display: flex;
  gap: 8px;
  width: 100%;
}

.agent-action-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  padding-top: 10px;
  border-top: 1px dashed #e2e8f0;
}

.action-hint {
  font-size: 12px;
  color: #64748b;
}

.action-buttons {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

.handshake-banner {
  border-radius: 13px;
  padding: 15px 18px;
  border: 1px solid;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.handshake-banner.pass {
  background: #f0fdf4;
  border-color: #86efac;
}

.handshake-banner.fail {
  background: #fef2f2;
  border-color: #fca5a5;
}

.hb-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.hb-badges {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.hb-status {
  font-size: 14px;
  font-weight: 800;
}

.hb-status.pass {
  color: #15803d;
}

.hb-status.fail {
  color: #b91c1c;
}

.hb-grid {
  display: flex;
  gap: 24px;
  flex-wrap: wrap;
  font-size: 12.5px;
}

.hb-lbl {
  color: #64748b;
}

.hb-code {
  background: rgba(255, 255, 255, 0.85);
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid #cbd5e1;
  font-family: Consolas, monospace;
}

.hb-reply {
  font-size: 13px;
  color: #166534;
  background: rgba(255, 255, 255, 0.7);
  padding: 9px 12px;
  border-radius: 8px;
}

.hb-error {
  font-size: 12.5px;
  color: #991b1b;
  background: rgba(255, 255, 255, 0.75);
  padding: 9px 12px;
  border-radius: 8px;
  word-break: break-all;
}

.registry-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.runtime-pill {
  font-size: 12px;
  color: #334155;
  background: #f1f5f9;
  border: 1px solid #cbd5e1;
  padding: 4px 12px;
  border-radius: 999px;
  display: flex;
  align-items: center;
  gap: 5px;
}

.tools-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.tool-card {
  border: 1px solid #e2e8f0;
  border-left: 4px solid #6366f1;
  border-radius: 12px;
  padding: 14px 16px;
  background: #fcfdff;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.tool-card.action {
  border-left-color: #10b981;
  background: linear-gradient(180deg, #f0fdf4 0%, #ffffff 55%);
}

.tool-card.admin {
  border-left-color: #f59e0b;
}

.tc-badges {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}

.tc-scope {
  font-size: 11px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
  background: #eef2ff;
  color: #4338ca;
}

.tc-scope.admin {
  background: #fef3c7;
  color: #b45309;
}

.tc-kind {
  font-size: 11px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
}

.tc-kind.read {
  background: #e0f2fe;
  color: #0369a1;
}

.tc-kind.write {
  background: #dcfce7;
  color: #15803d;
}

.tc-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.tc-display {
  font-size: 14.5px;
  font-weight: 800;
  color: #0f172a;
}

.tc-name {
  font-family: Consolas, monospace;
  font-size: 11.5px;
  background: #f1f5f9;
  color: #334155;
  padding: 2px 7px;
  border-radius: 5px;
}

.tc-desc {
  margin: 0;
  font-size: 12.5px;
  color: #475569;
  line-height: 1.55;
}

.tc-schema-toggle {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 700;
  color: #4f46e5;
  cursor: pointer;
  user-select: none;
  margin-top: 2px;
}

.tc-schema-pre {
  margin: 4px 0 0;
  padding: 10px 12px;
  border-radius: 9px;
  background: #0f172a;
  color: #e2e8f0;
  font-size: 11.5px;
  font-family: Consolas, monospace;
  overflow-x: auto;
  max-height: 200px;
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
  font-family: Consolas, monospace;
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

@media (max-width: 1100px) {
  .protocol-cards,
  .grid-3,
  .tools-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 860px) {
  .intervals-timeline {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .grid-2 {
    grid-template-columns: 1fr;
  }
}
</style>
