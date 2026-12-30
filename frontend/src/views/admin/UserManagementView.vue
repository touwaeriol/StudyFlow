<script setup lang="ts">
import { ref, reactive, watch, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import {
  Search,
  Plus,
  Edit,
  View,
  Refresh,
  MagicStick,
} from '@element-plus/icons-vue'
import { adminApi } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type { UserDTO } from '@/types/api'
import StudentInsightsDrawer from '@/components/admin/StudentInsightsDrawer.vue'
import AdminAgentDrawer, { type TargetStudentBrief } from '@/components/admin/AdminAgentDrawer.vue'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const loading = ref(false)
const users = ref<UserDTO[]>([])
const total = ref(0)

const filters = reactive({
  keyword: '',
  role: '',
  page: 1,
  page_size: 15,
})

// 360° Insights Drawer state
const insightsVisible = ref(false)
const inspectingUserId = ref<number | null>(null)

// AI Agent Drawer state
const agentDrawerVisible = ref(false)
const agentTargetStudent = ref<TargetStudentBrief | null>(null)

function openAgentForStudent(row?: UserDTO) {
  agentTargetStudent.value = row
    ? {
        id: row.id,
        nickname: row.nickname,
        username: row.username,
        grade: row.grade,
      }
    : null
  agentDrawerVisible.value = true
}

// Create User Dialog
const createDialogVisible = ref(false)
const creating = ref(false)
const createFormRef = ref<FormInstance>()
const createForm = reactive({
  username: '',
  nickname: '',
  password: '',
  role: 'student' as 'student' | 'admin',
  grade: '初二(上)',
})

const createRules: FormRules = {
  username: [
    { required: true, message: '请输入登录用户名', trigger: 'blur' },
    { min: 3, max: 32, message: '用户名长度需在 3 到 32 个字符之间', trigger: 'blur' },
  ],
  nickname: [{ required: true, message: '请输入显示昵称', trigger: 'blur' }],
  password: [
    { required: true, message: '请设置初始登录密码', trigger: 'blur' },
    { min: 6, message: '密码至少 6 位字符', trigger: 'blur' },
  ],
  role: [{ required: true, message: '请选择账号角色', trigger: 'change' }],
}

// Edit User / Reset Password Dialog
const editDialogVisible = ref(false)
const savingEdit = ref(false)
const editForm = reactive({
  id: 0,
  username: '',
  nickname: '',
  role: 'student' as 'student' | 'admin',
  grade: '初二(上)',
  daily_goal: 10,
  status: 'active',
  password: '',
})

async function fetchUsers() {
  loading.value = true
  try {
    const res = await adminApi.listUsers({
      keyword: filters.keyword.trim() || undefined,
      role: filters.role || undefined,
      page: filters.page,
      page_size: filters.page_size,
    })
    users.value = res.items || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  filters.page = 1
  fetchUsers()
}

function handleReset() {
  filters.keyword = ''
  filters.role = ''
  filters.page = 1
  fetchUsers()
}

function openInsights(userId: number) {
  inspectingUserId.value = userId
  insightsVisible.value = true
}

watch(insightsVisible, (open) => {
  if (!open && route.query.inspect) {
    const nextQuery = { ...route.query }
    delete nextQuery.inspect
    router.replace({ path: route.path, query: nextQuery })
  }
})

watch(
  () => route.query.inspect,
  (inspectVal) => {
    if (inspectVal) {
      const parsed = Number(inspectVal)
      if (!Number.isNaN(parsed) && parsed > 0) {
        openInsights(parsed)
      }
    }
  },
  { immediate: true }
)

function openCreateDialog() {
  createForm.username = ''
  createForm.nickname = ''
  createForm.password = ''
  createForm.role = 'student'
  createForm.grade = '初二(上)'
  createDialogVisible.value = true
}

async function submitCreateUser() {
  if (!createFormRef.value) return
  const valid = await createFormRef.value.validate().catch(() => false)
  if (!valid) return

  creating.value = true
  try {
    await adminApi.createUser({
      username: createForm.username.trim(),
      nickname: createForm.nickname.trim(),
      password: createForm.password,
      role: createForm.role,
      grade: createForm.role === 'student' ? createForm.grade.trim() : '教研管理',
    })
    ElMessage.success(`账号 @${createForm.username} 创建成功`)
    createDialogVisible.value = false
    fetchUsers()
  } finally {
    creating.value = false
  }
}

function openEditDialog(row: UserDTO) {
  editForm.id = row.id
  editForm.username = row.username
  editForm.nickname = row.nickname
  editForm.role = row.role
  editForm.grade = row.grade || '初二(上)'
  editForm.daily_goal = row.daily_goal || 10
  editForm.status = row.status || 'active'
  editForm.password = ''
  editDialogVisible.value = true
}

async function submitEditUser() {
  if (!editForm.nickname.trim()) {
    ElMessage.warning('用户昵称不能为空')
    return
  }
  if (editForm.password && editForm.password.length < 6) {
    ElMessage.warning('重置的新密码长度不能少于 6 位')
    return
  }
  savingEdit.value = true
  try {
    await adminApi.updateUser(editForm.id, {
      nickname: editForm.nickname.trim(),
      role: editForm.role,
      grade: editForm.grade.trim(),
      daily_goal: editForm.daily_goal,
      status: editForm.status,
      password: editForm.password ? editForm.password : undefined,
    })
    ElMessage.success(`用户 @${editForm.username} 资料已更新`)
    editDialogVisible.value = false
    fetchUsers()
  } finally {
    savingEdit.value = false
  }
}

async function handleToggleStatus(row: UserDTO, val: string | number | boolean) {
  const nextStatus = val ? 'active' : 'disabled'
  const prevStatus = row.status
  row.status = nextStatus
  try {
    await adminApi.updateUser(row.id, { status: nextStatus })
    ElMessage.success(
      nextStatus === 'active'
        ? `已启用账号 @${row.username}`
        : `已停用账号 @${row.username}`
    )
  } catch {
    row.status = prevStatus
  }
}

function formatPct(val?: number): number {
  if (!val || Number.isNaN(val)) return 0
  return Math.min(100, Math.max(0, Number(val.toFixed(1))))
}

function formatDate(raw?: string): string {
  if (!raw) return '—'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return raw
  return d.toLocaleDateString('zh-CN')
}

onMounted(() => {
  fetchUsers()
})
</script>

<template>
  <div class="users-page">
    <!-- Top Header & Filter Toolbar -->
    <section class="page-header-card sf-card">
      <div class="header-top">
        <div>
          <h1 class="page-heading">👨‍🎓 用户管理与 360° 学情画像中心</h1>
          <p class="page-subtitle">
            管理学生与伴学管理员账号，一键透视任意学生的三科掌握度、高频优先练习清单并实时发送伴学鼓励寄语
          </p>
        </div>
        <div class="header-actions">
          <el-button
            type="warning"
            plain
            :icon="MagicStick"
            @click="openAgentForStudent()"
          >
            🤖 AI 全班督学诊断
          </el-button>
          <el-button :icon="Refresh" plain @click="fetchUsers">刷新列表</el-button>
          <el-button type="primary" :icon="Plus" @click="openCreateDialog">
            新增用户账号
          </el-button>
        </div>
      </div>

      <div class="filter-bar">
        <el-input
          v-model="filters.keyword"
          placeholder="搜索用户名、昵称或年级（如 xiaohang / 小航）..."
          clearable
          style="width: 300px"
          :prefix-icon="Search"
          @keyup.enter="handleSearch"
          @clear="handleSearch"
        />

        <el-radio-group v-model="filters.role" @change="handleSearch">
          <el-radio-button value="">全部角色</el-radio-button>
          <el-radio-button value="student">👨‍🎓 学生学习账号</el-radio-button>
          <el-radio-button value="admin">🛡️ 管理员 / 家长伴学</el-radio-button>
        </el-radio-group>

        <el-button type="primary" plain @click="handleSearch">查询</el-button>
        <el-button plain @click="handleReset">重置</el-button>
      </div>
    </section>

    <!-- Main Users Table -->
    <section class="table-card sf-card">
      <el-table
        v-loading="loading"
        :data="users"
        stripe
        style="width: 100%"
        empty-text="暂无符合条件的用户记录"
      >
        <el-table-column label="ID" prop="id" width="68" align="center" />

        <el-table-column label="用户信息" min-width="210">
          <template #default="{ row }">
            <div class="user-cell">
              <div class="user-avatar" :class="{ admin: row.role === 'admin' }">
                {{ (row.nickname || row.username || 'U').slice(0, 1) }}
              </div>
              <div class="user-meta">
                <div class="user-name-line">
                  <span class="user-nick">{{ row.nickname }}</span>
                  <el-tooltip
                    v-if="row.parent_note"
                    :content="`${row.parent_note_author || '伴学寄语'}：${row.parent_note}`"
                    placement="top"
                  >
                    <span class="note-indicator">💌</span>
                  </el-tooltip>
                </div>
                <div class="user-sub">
                  @{{ row.username }}
                  <span v-if="row.level_title" class="level-pill">· {{ row.level_title }}</span>
                </div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="角色权限" width="130" align="center">
          <template #default="{ row }">
            <el-tag
              :type="row.role === 'admin' ? 'warning' : 'primary'"
              effect="light"
              round
            >
              {{ row.role === 'admin' ? '🛡️ 管理员' : '👨‍🎓 学生端' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="年级" width="110" align="center">
          <template #default="{ row }">
            <span>{{ row.grade || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="连续打卡 / 经验" width="155" align="center">
          <template #default="{ row }">
            <div class="streak-xp">
              <span class="fire-badge">🔥 {{ row.streak_days || 0 }} 天</span>
              <span class="xp-badge">{{ row.xp || 0 }} XP</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="错题收录 / 已攻克" width="150" align="center">
          <template #default="{ row }">
            <div v-if="row.role === 'student'" class="mistake-stat">
              <span class="m-total">收录 <b>{{ row.mistake_count ?? 0 }}</b></span>
              <span class="m-divider">/</span>
              <span class="m-conq">攻克 <b>{{ row.conquered_count ?? 0 }}</b></span>
            </div>
            <span v-else class="muted-dash">—</span>
          </template>
        </el-table-column>

        <el-table-column label="真题推练与正确率" min-width="185">
          <template #default="{ row }">
            <div v-if="row.role === 'student'" class="practice-cell">
              <div class="prac-head">
                <span>累计 <b>{{ row.practice_count ?? 0 }}</b> 题次</span>
              </div>
              <el-progress
                :percentage="formatPct(row.accuracy)"
                :stroke-width="7"
                :color="(row.accuracy || 0) >= 80 ? '#10b981' : '#4f46e5'"
              />
            </div>
            <span v-else class="muted-dash">教研运营账号</span>
          </template>
        </el-table-column>

        <el-table-column label="账号状态" width="115" align="center">
          <template #default="{ row }">
            <el-switch
              :model-value="row.status !== 'disabled'"
              :disabled="row.id === authStore.user?.id"
              inline-prompt
              active-text="启用"
              inactive-text="停用"
              @change="(val: string | number | boolean) => handleToggleStatus(row, val)"
            />
          </template>
        </el-table-column>

        <el-table-column label="注册日期" width="115" align="center">
          <template #default="{ row }">
            <span class="date-text">{{ formatDate(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="315" fixed="right" align="center">
          <template #default="{ row }">
            <div class="action-btns">
              <el-button
                type="primary"
                size="small"
                :icon="View"
                @click="openInsights(row.id)"
              >
                360°透视
              </el-button>
              <el-button
                v-if="row.role === 'student'"
                type="warning"
                plain
                size="small"
                :icon="MagicStick"
                @click="openAgentForStudent(row)"
              >
                AI周报
              </el-button>
              <el-button
                size="small"
                plain
                :icon="Edit"
                @click="openEditDialog(row)"
              >
                编辑
              </el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="filters.page"
          v-model:page-size="filters.page_size"
          :total="total"
          :page-sizes="[10, 15, 30, 50]"
          layout="total, sizes, prev, pager, next"
          background
          @current-change="fetchUsers"
          @size-change="handleSearch"
        />
      </div>
    </section>

    <!-- Create User Dialog -->
    <el-dialog
      v-model="createDialogVisible"
      title="➕ 新增学习者或伴学管理员账号"
      width="480px"
      destroy-on-close
    >
      <el-form
        ref="createFormRef"
        :model="createForm"
        :rules="createRules"
        label-width="92px"
      >
        <el-form-item label="登录用户名" prop="username">
          <el-input
            v-model="createForm.username"
            placeholder="例如：xiaohang2026（字母与数字）"
          />
        </el-form-item>
        <el-form-item label="显示昵称" prop="nickname">
          <el-input
            v-model="createForm.nickname"
            placeholder="例如：小航 / 姐姐 黄丽"
          />
        </el-form-item>
        <el-form-item label="初始密码" prop="password">
          <el-input
            v-model="createForm.password"
            type="password"
            show-password
            placeholder="至少 6 位登录密码"
          />
        </el-form-item>
        <el-form-item label="账号角色" prop="role">
          <el-radio-group v-model="createForm.role">
            <el-radio value="student">👨‍🎓 学生端账号</el-radio>
            <el-radio value="admin">🛡️ 管理员 / 家长伴学</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="createForm.role === 'student'" label="所在年级">
          <el-select v-model="createForm.grade" style="width: 100%">
            <el-option label="初一(上)" value="初一(上)" />
            <el-option label="初一(下)" value="初一(下)" />
            <el-option label="初二(上)" value="初二(上)" />
            <el-option label="初二(下)" value="初二(下)" />
            <el-option label="初三(上)" value="初三(上)" />
            <el-option label="初三(下)" value="初三(下)" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreateUser">
          确认创建
        </el-button>
      </template>
    </el-dialog>

    <!-- Edit User / Reset Password Dialog -->
    <el-dialog
      v-model="editDialogVisible"
      :title="`✏️ 编辑账号资料与密码重置 (@${editForm.username})`"
      width="480px"
      destroy-on-close
    >
      <el-form :model="editForm" label-width="102px">
        <el-form-item label="显示昵称">
          <el-input v-model="editForm.nickname" />
        </el-form-item>
        <el-form-item label="账号角色">
          <el-select
            v-model="editForm.role"
            :disabled="editForm.id === authStore.user?.id"
            style="width: 100%"
          >
            <el-option label="👨‍🎓 学生学习账号 (student)" value="student" />
            <el-option label="🛡️ 教研与伴学管理员 (admin)" value="admin" />
          </el-select>
        </el-form-item>
        <el-form-item label="年级标识">
          <el-input v-model="editForm.grade" placeholder="如：初二(上)" />
        </el-form-item>
        <el-form-item label="每日目标题量">
          <el-input-number v-model="editForm.daily_goal" :min="1" :max="100" />
        </el-form-item>
        <el-form-item label="账号状态">
          <el-radio-group
            v-model="editForm.status"
            :disabled="editForm.id === authStore.user?.id"
          >
            <el-radio value="active">正常启用</el-radio>
            <el-radio value="disabled">冻结停用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="重置登录密码">
          <el-input
            v-model="editForm.password"
            type="password"
            show-password
            placeholder="留空则保持原密码不变（输入 >=6 位即重置）"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="savingEdit" @click="submitEditUser">
          保存修改
        </el-button>
      </template>
    </el-dialog>

    <!-- 360° Student Learning Profile Drawer -->
    <StudentInsightsDrawer
      v-model="insightsVisible"
      :user-id="inspectingUserId"
      @updated="fetchUsers"
    />

    <!-- AI Student Weekly Report / Cohort Teaching Research Agent Drawer -->
    <AdminAgentDrawer
      v-model="agentDrawerVisible"
      :target-user="agentTargetStudent"
      @encouragement-sent="fetchUsers"
    />
  </div>
</template>

<style scoped>
.users-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.page-header-card {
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
}

.header-actions {
  display: flex;
  gap: 10px;
}

.filter-bar {
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px dashed #e2e8f0;
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.table-card {
  padding: 18px 22px;
}

.user-cell {
  display: flex;
  align-items: center;
  gap: 11px;
}

.user-avatar {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  background: linear-gradient(135deg, #4f46e5 0%, #0ea5e9 100%);
  color: #ffffff;
  font-weight: 800;
  font-size: 15px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.user-avatar.admin {
  background: linear-gradient(135deg, #f59e0b 0%, #ea580c 100%);
}

.user-name-line {
  display: flex;
  align-items: center;
  gap: 6px;
}

.user-nick {
  font-weight: 700;
  color: #0f172a;
  font-size: 14px;
}

.note-indicator {
  cursor: pointer;
  font-size: 13px;
}

.user-sub {
  font-size: 11.5px;
  color: #64748b;
}

.level-pill {
  color: #4f46e5;
  font-weight: 600;
}

.streak-xp {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
}

.fire-badge {
  font-size: 12px;
  font-weight: 700;
  color: #ea580c;
}

.xp-badge {
  font-size: 11.5px;
  font-weight: 600;
  color: #4f46e5;
}

.mistake-stat {
  font-size: 12.5px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
}

.m-total b {
  color: #ef4444;
}

.m-conq b {
  color: #10b981;
}

.m-divider {
  color: #cbd5e1;
}

.practice-cell {
  padding-right: 10px;
}

.prac-head {
  font-size: 12px;
  color: #475569;
  margin-bottom: 3px;
}

.muted-dash {
  font-size: 12px;
  color: #94a3b8;
}

.date-text {
  font-size: 12px;
  color: #64748b;
}

.action-btns {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.pagination-bar {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}
</style>
