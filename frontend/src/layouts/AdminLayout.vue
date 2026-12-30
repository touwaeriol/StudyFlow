<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Fold,
  Expand,
  SwitchButton,
  Promotion,
  Refresh,
} from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/auth'
import { agentApi } from '@/api'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const isCollapsed = ref(false)
const refreshing = ref(false)
const agentToolCount = ref(11)

interface NavItem {
  path: string
  emoji: string
  label: string
  subtitle: string
}

const navItems = computed<NavItem[]>(() => [
  {
    path: '/admin/dashboard',
    emoji: '📊',
    label: '数据总览驾驶舱',
    subtitle: '全量学情与系统健康度',
  },
  {
    path: '/admin/users',
    emoji: '👨‍🎓',
    label: '用户管理与学情画像',
    subtitle: '360°透视与伴学鼓励寄语',
  },
  {
    path: '/admin/questions',
    emoji: '📚',
    label: '真题库与试卷管理',
    subtitle: '21套京考真题与LaTeX编辑',
  },
  {
    path: '/admin/taxonomy',
    emoji: '🏷️',
    label: '知识图谱与错因体系',
    subtitle: '三科考点树与衰减系数',
  },
  {
    path: '/admin/settings',
    emoji: '🛡️',
    label: 'AI记忆引擎与权限管理',
    subtitle: `OpenAI/Claude·${agentToolCount.value}工具·Casbin`,
  },
])

const currentNav = computed(() => {
  return navItems.value.find((item) => route.path.startsWith(item.path)) || navItems.value[0]
})

const currentPageTitle = computed(() => {
  return (route.meta.title as string) || currentNav.value.label
})

const adminInitial = computed(() => {
  const name = authStore.user?.nickname || authStore.user?.username || '管'
  return name.slice(0, 1).toUpperCase()
})

function navigateTo(path: string) {
  if (route.path !== path) {
    router.push(path)
  }
}

function goStudentWorkbench() {
  router.push('/dashboard')
}

async function handleRefreshSession() {
  refreshing.value = true
  try {
    await authStore.refreshProfile()
    ElMessage.success('管理员会话与权限状态已同步')
  } finally {
    refreshing.value = false
  }
}

async function handleLogout() {
  try {
    await ElMessageBox.confirm('确定退出当前教研与伴学管理后台吗？', '退出确认', {
      confirmButtonText: '退出登录',
      cancelButtonText: '取消',
      type: 'warning',
    })
    authStore.logout()
    router.push('/login')
  } catch {
    // cancelled
  }
}

onMounted(() => {
  if (authStore.isLoggedIn) {
    authStore.refreshProfile()
    agentApi
      .getTools()
      .then((res) => {
        if (res?.tools?.length) {
          agentToolCount.value = res.tools.length
        }
      })
      .catch(() => {
        // fallback 11
      })
  }
})
</script>

<template>
  <div class="admin-shell">
    <!-- Left Dark Executive Sidebar -->
    <aside class="admin-sidebar" :class="{ collapsed: isCollapsed }">
      <div class="brand-area" @click="navigateTo('/admin/dashboard')">
        <div class="brand-logo">
          <span class="brand-spark">⚡</span>
        </div>
        <div v-if="!isCollapsed" class="brand-text">
          <div class="brand-title">
            StudyFlow <span class="brand-tag">CONSOLE</span>
          </div>
          <div class="brand-sub">智学流 · 教研与伴学数据中台</div>
        </div>
      </div>

      <div v-if="!isCollapsed" class="sidebar-section-label">核心运营模块</div>

      <nav class="sidebar-nav">
        <button
          v-for="item in navItems"
          :key="item.path"
          type="button"
          class="nav-pill"
          :class="{ active: route.path.startsWith(item.path) }"
          :title="isCollapsed ? item.label : ''"
          @click="navigateTo(item.path)"
        >
          <span class="nav-emoji">{{ item.emoji }}</span>
          <span v-if="!isCollapsed" class="nav-body">
            <span class="nav-label">{{ item.label }}</span>
            <span class="nav-sub">{{ item.subtitle }}</span>
          </span>
          <span v-if="!isCollapsed && route.path.startsWith(item.path)" class="nav-glow-dot" />
        </button>
      </nav>

      <div class="sidebar-footer">
        <div v-if="!isCollapsed" class="companion-card">
          <div class="companion-header">
            <span class="companion-badge">家庭伴学双端联动</span>
          </div>
          <p class="companion-desc">
            支持实时查看弟弟错题攻克曲线、下发伴学寄语，或一键切换至学生端预览推题体验。
          </p>
          <button type="button" class="sidebar-switch-btn" @click="goStudentWorkbench">
            <span>🎓 切换预览学生学习端</span>
          </button>
        </div>
        <button
          v-else
          type="button"
          class="sidebar-switch-icon"
          title="切换预览学生学习端 (/dashboard)"
          @click="goStudentWorkbench"
        >
          🎓
        </button>
      </div>
    </aside>

    <!-- Right Clean Light Workspace -->
    <div class="admin-main">
      <header class="admin-topbar">
        <div class="topbar-left">
          <button
            type="button"
            class="collapse-btn"
            :title="isCollapsed ? '展开导航栏' : '收起导航栏'"
            @click="isCollapsed = !isCollapsed"
          >
            <el-icon :size="18">
              <Expand v-if="isCollapsed" />
              <Fold v-else />
            </el-icon>
          </button>

          <el-breadcrumb separator="/" class="admin-breadcrumb">
            <el-breadcrumb-item>智学流管理中台</el-breadcrumb-item>
            <el-breadcrumb-item>
              <span class="breadcrumb-current">{{ currentNav.emoji }} {{ currentPageTitle }}</span>
            </el-breadcrumb-item>
          </el-breadcrumb>
        </div>

        <div class="topbar-right">
          <div class="status-indicator" title="Casbin RBAC 权限策略与记忆引擎实时守护中">
            <span class="pulse-dot" />
            <span>Casbin RBAC · 伴学引擎在线</span>
          </div>

          <el-button
            class="preview-student-btn"
            type="primary"
            @click="goStudentWorkbench"
          >
            <el-icon class="el-icon--left"><Promotion /></el-icon>
            🎓 预览弟弟学习工作台
          </el-button>

          <el-tooltip content="刷新管理员会话状态" placement="bottom">
            <el-button
              circle
              plain
              size="small"
              :icon="Refresh"
              :loading="refreshing"
              @click="handleRefreshSession"
            />
          </el-tooltip>

          <div class="admin-profile">
            <div class="admin-avatar">{{ adminInitial }}</div>
            <div class="admin-meta">
              <div class="admin-name">{{ authStore.user?.nickname || '教研管理员' }}</div>
              <div class="admin-role">@{{ authStore.user?.username || 'admin' }} · ADMIN</div>
            </div>
          </div>

          <el-tooltip content="退出登录" placement="bottom">
            <el-button
              circle
              plain
              type="danger"
              size="small"
              :icon="SwitchButton"
              @click="handleLogout"
            />
          </el-tooltip>
        </div>
      </header>

      <main class="admin-content">
        <router-view />
      </main>
    </div>
  </div>
</template>

<style scoped>
.admin-shell {
  display: flex;
  min-height: 100vh;
  background: #f4f7fb;
  color: #0f172a;
}

.admin-sidebar {
  width: 268px;
  flex-shrink: 0;
  background: linear-gradient(180deg, #0f172a 0%, #161a38 56%, #1e1b4b 100%);
  color: #e2e8f0;
  display: flex;
  flex-direction: column;
  padding: 18px 14px;
  box-shadow: 4px 0 24px rgba(15, 23, 42, 0.18);
  transition: width 0.24s cubic-bezier(0.4, 0, 0.2, 1);
  position: sticky;
  top: 0;
  height: 100vh;
  z-index: 30;
}

.admin-sidebar.collapsed {
  width: 78px;
  padding: 18px 10px;
}

.brand-area {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 10px 18px;
  border-bottom: 1px solid rgba(148, 163, 184, 0.14);
  cursor: pointer;
}

.brand-logo {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  flex-shrink: 0;
  background: linear-gradient(135deg, #6366f1 0%, #8b5cf6 55%, #06b6d4 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 8px 18px rgba(99, 102, 241, 0.38);
}

.brand-spark {
  font-size: 20px;
}

.brand-text {
  overflow: hidden;
}

.brand-title {
  font-size: 16px;
  font-weight: 800;
  letter-spacing: 0.3px;
  color: #ffffff;
  display: flex;
  align-items: center;
  gap: 6px;
}

.brand-tag {
  font-size: 10px;
  font-weight: 700;
  padding: 2px 6px;
  border-radius: 6px;
  background: rgba(99, 102, 241, 0.28);
  border: 1px solid rgba(129, 140, 248, 0.45);
  color: #c7d2fe;
}

.brand-sub {
  font-size: 11.5px;
  color: #94a3b8;
  margin-top: 2px;
  white-space: nowrap;
}

.sidebar-section-label {
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.8px;
  text-transform: uppercase;
  color: #64748b;
  padding: 16px 12px 8px;
}

.sidebar-nav {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin-top: 4px;
  flex: 1;
  overflow-y: auto;
}

.nav-pill {
  width: 100%;
  border: 1px solid transparent;
  background: transparent;
  color: #cbd5e1;
  border-radius: 13px;
  padding: 11px 12px;
  display: flex;
  align-items: center;
  gap: 12px;
  cursor: pointer;
  text-align: left;
  transition: all 0.2s ease;
  position: relative;
}

.admin-sidebar.collapsed .nav-pill {
  justify-content: center;
  padding: 12px 0;
}

.nav-pill:hover {
  background: rgba(255, 255, 255, 0.06);
  color: #ffffff;
}

.nav-pill.active {
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.28) 0%, rgba(124, 58, 237, 0.24) 100%);
  border-color: rgba(129, 140, 248, 0.42);
  color: #ffffff;
  box-shadow: 0 8px 20px -4px rgba(79, 70, 229, 0.38);
}

.nav-emoji {
  font-size: 19px;
  line-height: 1;
  flex-shrink: 0;
}

.nav-body {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.nav-label {
  font-size: 13.5px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav-sub {
  font-size: 11px;
  color: #94a3b8;
  margin-top: 2px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav-pill.active .nav-sub {
  color: #c7d2fe;
}

.nav-glow-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #38bdf8;
  box-shadow: 0 0 10px #38bdf8;
  flex-shrink: 0;
}

.sidebar-footer {
  margin-top: auto;
  padding-top: 12px;
}

.companion-card {
  background: linear-gradient(145deg, rgba(30, 41, 59, 0.85) 0%, rgba(49, 46, 129, 0.65) 100%);
  border: 1px solid rgba(129, 140, 248, 0.25);
  border-radius: 14px;
  padding: 13px;
}

.companion-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.companion-badge {
  font-size: 11px;
  font-weight: 700;
  color: #a5f3fc;
  background: rgba(6, 182, 212, 0.18);
  border: 1px solid rgba(34, 211, 238, 0.3);
  padding: 2px 8px;
  border-radius: 999px;
}

.companion-desc {
  font-size: 11.5px;
  line-height: 1.55;
  color: #cbd5e1;
  margin: 0 0 10px;
}

.sidebar-switch-btn {
  width: 100%;
  border: none;
  border-radius: 10px;
  padding: 9px 12px;
  font-size: 12.5px;
  font-weight: 700;
  color: #0f172a;
  background: linear-gradient(135deg, #34d399 0%, #38bdf8 100%);
  cursor: pointer;
  transition: transform 0.15s ease, box-shadow 0.15s ease;
}

.sidebar-switch-btn:hover {
  transform: translateY(-1px);
  box-shadow: 0 6px 16px rgba(52, 211, 153, 0.35);
}

.sidebar-switch-icon {
  width: 100%;
  height: 42px;
  border-radius: 12px;
  border: 1px solid rgba(52, 211, 153, 0.4);
  background: rgba(16, 185, 129, 0.18);
  font-size: 18px;
  cursor: pointer;
}

.admin-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.admin-topbar {
  height: 64px;
  background: rgba(255, 255, 255, 0.9);
  backdrop-filter: blur(12px);
  border-bottom: 1px solid #e2e8f0;
  padding: 0 24px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  position: sticky;
  top: 0;
  z-index: 20;
}

.topbar-left {
  display: flex;
  align-items: center;
  gap: 14px;
}

.collapse-btn {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  color: #475569;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: all 0.15s ease;
}

.collapse-btn:hover {
  border-color: #6366f1;
  color: #4f46e5;
  background: #eef2ff;
}

.breadcrumb-current {
  font-weight: 700;
  color: #0f172a;
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 12px;
}

.status-indicator {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 5px 12px;
  border-radius: 999px;
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
  color: #047857;
  font-size: 12px;
  font-weight: 600;
}

.pulse-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #10b981;
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.22);
}

.preview-student-btn {
  background: linear-gradient(135deg, #4f46e5 0%, #0ea5e9 100%);
  border: none;
  font-weight: 700;
  border-radius: 10px;
  box-shadow: 0 4px 12px rgba(79, 70, 229, 0.25);
}

.preview-student-btn:hover {
  opacity: 0.94;
}

.admin-profile {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 4px 10px 4px 5px;
  border-radius: 999px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.admin-avatar {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  background: linear-gradient(135deg, #312e81 0%, #4f46e5 100%);
  color: #ffffff;
  font-size: 13px;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: center;
}

.admin-meta {
  line-height: 1.2;
}

.admin-name {
  font-size: 12.5px;
  font-weight: 700;
  color: #0f172a;
}

.admin-role {
  font-size: 10.5px;
  color: #64748b;
}

.admin-content {
  flex: 1;
  padding: 22px 26px 36px;
  max-width: 1600px;
  width: 100%;
  margin: 0 auto;
}

@media (max-width: 1100px) {
  .status-indicator {
    display: none;
  }
}

@media (max-width: 820px) {
  .admin-topbar {
    padding: 0 14px;
  }
  .admin-content {
    padding: 16px;
  }
  .admin-meta {
    display: none;
  }
}
</style>
