<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Compass,
  Notebook,
  DataAnalysis,
  Aim,
  Cpu,
  Collection,
  SwitchButton,
  Setting,
  Menu,
  Lightning,
  MagicStick,
} from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const mobileDrawer = ref(false)

interface NavItem {
  path: string
  label: string
  sub: string
  icon: typeof Compass
  badge?: number
  badgeText?: string
  badgeType?: 'rose' | 'indigo' | 'emerald' | 'ai'
}

const navItems = computed<NavItem[]>(() => [
  {
    path: '/dashboard',
    label: '今日学习工作台',
    sub: '学情总览与姐姐寄语',
    icon: Compass,
  },
  {
    path: '/ai-coach',
    label: '🤖 AI 伴学 Agent',
    sub: '深度诊断与自动组真题包',
    icon: MagicStick,
    badgeText: 'AI',
    badgeType: 'ai',
  },
  {
    path: '/mistakes',
    label: '错题整理本',
    sub: '错解归因与复验攻克',
    icon: Notebook,
    badge: authStore.badges.unconquered_mistake_count,
    badgeType: 'rose',
  },
  {
    path: '/clusters',
    label: '高频错因与优先清单',
    sub: '靶向聚类与移出归档',
    icon: DataAnalysis,
    badge: authStore.badges.priority_queue_count,
    badgeType: 'indigo',
  },
  {
    path: '/practice',
    label: '定向推题训练场',
    sub: '真题推练与正向回填',
    icon: Aim,
  },
  {
    path: '/memory',
    label: 'AI 记忆巩固中心',
    sub: 'L0-L5 抗遗忘科学排期',
    icon: Cpu,
    badge: authStore.badges.due_review_count,
    badgeType: 'emerald',
  },
  {
    path: '/bank',
    label: '北京初二真题馆',
    sub: '21套名校真题分类检阅',
    icon: Collection,
  },
])

const currentPageTitle = computed(() => {
  return (route.meta.title as string) || '智学流学习工作台'
})

function isActive(path: string) {
  return route.path === path || route.path.startsWith(`${path}/`)
}

function goNav(path: string) {
  mobileDrawer.value = false
  router.push(path)
}

function goQuickPractice() {
  mobileDrawer.value = false
  router.push({ path: '/practice', query: { mode: 'priority_cluster' } })
}

function goAdminConsole() {
  router.push('/admin/dashboard')
}

function handleLogout() {
  authStore.logout()
  ElMessage.success('已安全退出登录')
  router.replace('/login')
}

onMounted(() => {
  authStore.refreshProfile()
})

watch(
  () => route.path,
  () => {
    authStore.refreshProfile()
  }
)
</script>

<template>
  <div class="student-shell">
    <!-- Desktop Sidebar -->
    <aside class="sidebar">
      <div class="sidebar__brand" @click="goNav('/dashboard')">
        <div class="brand-mark">SF</div>
        <div class="brand-text">
          <div class="brand-text__title">StudyFlow 智学流</div>
          <div class="brand-text__tag">初二错题攻克与真题舱</div>
        </div>
      </div>

      <nav class="sidebar__nav">
        <button
          v-for="item in navItems"
          :key="item.path"
          type="button"
          class="nav-item"
          :class="{ 'nav-item--active': isActive(item.path) }"
          @click="goNav(item.path)"
        >
          <div class="nav-item__icon">
            <el-icon :size="19"><component :is="item.icon" /></el-icon>
          </div>
          <div class="nav-item__content">
            <div class="nav-item__label">{{ item.label }}</div>
            <div class="nav-item__sub">{{ item.sub }}</div>
          </div>
          <span
            v-if="item.badgeText || (item.badge && item.badge > 0)"
            class="nav-badge"
            :class="`nav-badge--${item.badgeType || 'indigo'}`"
          >
            {{ item.badgeText || item.badge }}
          </span>
        </button>
      </nav>

      <div class="sidebar__cta">
        <div class="cta-card">
          <div class="cta-card__title">🚀 黄金 15 分钟破壁流</div>
          <p class="cta-card__desc">
            先清今日到期巩固，再突击优先清单 #1 薄弱簇，连对达标即刻移出清单！
          </p>
          <el-button type="primary" class="cta-card__btn" @click="goQuickPractice">
            <el-icon style="margin-right: 4px"><Lightning /></el-icon>
            一键开启优先突击
          </el-button>
        </div>
      </div>
    </aside>

    <!-- Main Content Shell -->
    <div class="main-area">
      <!-- Top Status Header -->
      <header class="topbar">
        <div class="topbar__left">
          <button type="button" class="mobile-menu-btn" @click="mobileDrawer = true">
            <el-icon :size="20"><Menu /></el-icon>
          </button>
          <div>
            <h1 class="topbar__title">{{ currentPageTitle }}</h1>
          </div>
        </div>

        <div class="topbar__right">
          <div class="stat-pill stat-pill--streak" title="连续学习打卡天数">
            <span>🔥</span>
            <strong>{{ authStore.user?.streak_days ?? 0 }}</strong>
            <span>天连胜</span>
          </div>

          <div class="stat-pill stat-pill--xp" title="累计经验值与当前段位">
            <span>⭐</span>
            <strong>{{ authStore.user?.xp ?? 0 }} XP</strong>
            <span class="stat-pill__divider">·</span>
            <span class="stat-pill__level">{{ authStore.user?.level_title || '进阶破壁者' }}</span>
          </div>

          <el-button
            v-if="authStore.isAdmin"
            type="primary"
            plain
            size="small"
            class="admin-switch-btn"
            @click="goAdminConsole"
          >
            <el-icon style="margin-right: 4px"><Setting /></el-icon>
            进入管理后台 (/admin)
          </el-button>

          <div class="user-chip">
            <div class="user-chip__avatar">
              {{ (authStore.user?.nickname || '航').slice(0, 1) }}
            </div>
            <div class="user-chip__info">
              <div class="user-chip__name">{{ authStore.user?.nickname || '小航' }}</div>
              <div class="user-chip__grade">{{ authStore.user?.grade || '初二(上)' }}</div>
            </div>
          </div>

          <el-tooltip content="退出登录" placement="bottom">
            <button type="button" class="logout-btn" @click="handleLogout">
              <el-icon :size="17"><SwitchButton /></el-icon>
            </button>
          </el-tooltip>
        </div>
      </header>

      <!-- Route View Container -->
      <main class="page-viewport">
        <router-view />
      </main>
    </div>

    <!-- Mobile Navigation Drawer -->
    <el-drawer v-model="mobileDrawer" direction="ltr" size="280px" :with-header="false">
      <div class="mobile-nav">
        <div class="sidebar__brand" style="padding: 8px 4px 20px" @click="goNav('/dashboard')">
          <div class="brand-mark">SF</div>
          <div class="brand-text">
            <div class="brand-text__title">StudyFlow 智学流</div>
            <div class="brand-text__tag">初二错题攻克与真题舱</div>
          </div>
        </div>
        <div class="sidebar__nav" style="padding: 0">
          <button
            v-for="item in navItems"
            :key="item.path"
            type="button"
            class="nav-item"
            :class="{ 'nav-item--active': isActive(item.path) }"
            @click="goNav(item.path)"
          >
            <div class="nav-item__icon">
              <el-icon :size="18"><component :is="item.icon" /></el-icon>
            </div>
            <div class="nav-item__content">
              <div class="nav-item__label">{{ item.label }}</div>
            </div>
            <span
              v-if="item.badgeText || (item.badge && item.badge > 0)"
              class="nav-badge"
              :class="`nav-badge--${item.badgeType || 'indigo'}`"
            >
              {{ item.badgeText || item.badge }}
            </span>
          </button>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<style scoped>
.student-shell {
  min-height: 100vh;
  display: flex;
  background: var(--sf-bg);
}

.sidebar {
  width: 264px;
  flex-shrink: 0;
  background: #ffffff;
  border-right: 1px solid var(--sf-border);
  display: flex;
  flex-direction: column;
  position: sticky;
  top: 0;
  height: 100vh;
  z-index: 20;
}

.sidebar__brand {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 22px 20px 18px;
  cursor: pointer;
}

.brand-mark {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: linear-gradient(135deg, #4f46e5 0%, #10b981 100%);
  color: #ffffff;
  font-weight: 900;
  font-size: 16px;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 8px 18px -4px rgba(79, 70, 229, 0.38);
}

.brand-text__title {
  font-size: 16.5px;
  font-weight: 850;
  color: #0f172a;
  letter-spacing: -0.01em;
}

.brand-text__tag {
  font-size: 11.5px;
  color: #64748b;
  margin-top: 1px;
}

.sidebar__nav {
  flex: 1;
  padding: 6px 12px;
  display: flex;
  flex-direction: column;
  gap: 5px;
  overflow-y: auto;
}

.nav-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 11px 12px;
  border-radius: 13px;
  border: 1px solid transparent;
  background: transparent;
  cursor: pointer;
  text-align: left;
  transition: all 0.18s ease;
}

.nav-item:hover {
  background: #f8fafc;
}

.nav-item--active {
  background: linear-gradient(135deg, #eef2ff 0%, #f5f3ff 100%);
  border-color: #c7d2fe;
}

.nav-item__icon {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  background: #f1f5f9;
  color: #475569;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  transition: all 0.18s ease;
}

.nav-item--active .nav-item__icon {
  background: #4f46e5;
  color: #ffffff;
  box-shadow: 0 6px 14px -3px rgba(79, 70, 229, 0.4);
}

.nav-item__content {
  flex: 1;
  min-width: 0;
}

.nav-item__label {
  font-size: 13.8px;
  font-weight: 700;
  color: #1e293b;
}

.nav-item--active .nav-item__label {
  color: #3730a3;
}

.nav-item__sub {
  font-size: 11.5px;
  color: #94a3b8;
  margin-top: 1px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav-item--active .nav-item__sub {
  color: #6366f1;
}

.nav-badge {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 800;
  line-height: 1.4;
}

.nav-badge--rose {
  background: #fef2f2;
  color: #ef4444;
  border: 1px solid #fecaca;
}

.nav-badge--indigo {
  background: #eef2ff;
  color: #4f46e5;
  border: 1px solid #c7d2fe;
}

.nav-badge--ai {
  background: linear-gradient(135deg, #4f46e5 0%, #10b981 100%);
  color: #ffffff;
  border: none;
  box-shadow: 0 3px 10px -2px rgba(79, 70, 229, 0.55);
  letter-spacing: 0.04em;
}

.nav-badge--emerald {
  background: #ecfdf5;
  color: #059669;
  border: 1px solid #a7f3d0;
}

.sidebar__cta {
  padding: 14px 14px 18px;
}

.cta-card {
  padding: 14px;
  border-radius: 15px;
  background: linear-gradient(135deg, #1e1b4b 0%, #312e81 100%);
  color: #ffffff;
}

.cta-card__title {
  font-size: 13px;
  font-weight: 800;
  margin-bottom: 5px;
}

.cta-card__desc {
  margin: 0 0 12px;
  font-size: 11.5px;
  line-height: 1.55;
  color: rgba(226, 232, 240, 0.84);
}

.cta-card__btn {
  width: 100%;
  border-radius: 10px;
  font-weight: 700;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  border: none;
}

.main-area {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.topbar {
  height: 68px;
  padding: 0 28px;
  background: rgba(255, 255, 255, 0.86);
  backdrop-filter: blur(12px);
  border-bottom: 1px solid var(--sf-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  position: sticky;
  top: 0;
  z-index: 15;
}

.topbar__left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.mobile-menu-btn {
  display: none;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.topbar__title {
  margin: 0;
  font-size: 18px;
  font-weight: 800;
  color: #0f172a;
}

.topbar__right {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.stat-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border-radius: 999px;
  font-size: 12.5px;
  font-weight: 600;
}

.stat-pill--streak {
  background: #fff7ed;
  color: #c2410c;
  border: 1px solid #fed7aa;
}

.stat-pill--xp {
  background: #fefce8;
  color: #a16207;
  border: 1px solid #fef08a;
}

.stat-pill__divider {
  opacity: 0.5;
}

.stat-pill__level {
  color: #854d0e;
  font-weight: 700;
}

.admin-switch-btn {
  border-radius: 999px;
  font-weight: 700;
}

.user-chip {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 4px 10px 4px 5px;
  border-radius: 999px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
}

.user-chip__avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: linear-gradient(135deg, #4f46e5, #6366f1);
  color: #ffffff;
  font-size: 13.5px;
  font-weight: 800;
  display: flex;
  align-items: center;
  justify-content: center;
}

.user-chip__name {
  font-size: 13px;
  font-weight: 700;
  color: #0f172a;
  line-height: 1.15;
}

.user-chip__grade {
  font-size: 11px;
  color: #64748b;
}

.logout-btn {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  color: #64748b;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: all 0.16s ease;
}

.logout-btn:hover {
  color: #ef4444;
  border-color: #fecaca;
  background: #fef2f2;
}

.page-viewport {
  flex: 1;
  padding: 24px 28px 40px;
  max-width: 1440px;
  width: 100%;
  margin: 0 auto;
}

@media (max-width: 1024px) {
  .sidebar {
    display: none;
  }
  .mobile-menu-btn {
    display: inline-flex;
  }
  .topbar {
    padding: 0 16px;
  }
  .stat-pill__level,
  .stat-pill__divider {
    display: none;
  }
  .page-viewport {
    padding: 16px 16px 32px;
  }
}
</style>
