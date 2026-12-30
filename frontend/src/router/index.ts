import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/views/auth/LoginView.vue'),
      meta: { public: true },
    },
    {
      path: '/',
      component: () => import('@/layouts/StudentLayout.vue'),
      redirect: '/dashboard',
      children: [
        {
          path: 'dashboard',
          name: 'StudentDashboard',
          component: () => import('@/views/student/DashboardView.vue'),
          meta: { title: '今日学习工作台' },
        },
        {
          path: 'mistakes',
          name: 'MistakeBook',
          component: () => import('@/views/student/MistakeBookView.vue'),
          meta: { title: '错题整理本' },
        },
        {
          path: 'clusters',
          name: 'ClusterPriority',
          component: () => import('@/views/student/ClusterPriorityView.vue'),
          meta: { title: '高频错因与优先清单' },
        },
        {
          path: 'practice',
          name: 'PracticeArena',
          component: () => import('@/views/student/PracticeArenaView.vue'),
          meta: { title: '定向推题与复验训练场' },
        },
        {
          path: 'memory',
          name: 'MemoryCenter',
          component: () => import('@/views/student/MemoryCenterView.vue'),
          meta: { title: 'AI 记忆巩固中心' },
        },
        {
          path: 'bank',
          name: 'QuestionBank',
          component: () => import('@/views/student/QuestionBankView.vue'),
          meta: { title: '北京初二真题馆' },
        },
        {
          path: 'ai-coach',
          name: 'AiCoachStudio',
          component: () => import('@/views/student/AiCoachView.vue'),
          meta: { title: 'AI 伴学诊断 Agent' },
        },
      ],
    },
    {
      path: '/admin',
      component: () => import('@/layouts/AdminLayout.vue'),
      redirect: '/admin/dashboard',
      meta: { requiresAdmin: true },
      children: [
        {
          path: 'dashboard',
          name: 'AdminDashboard',
          component: () => import('@/views/admin/AdminDashboardView.vue'),
          meta: { title: '数据总览驾驶舱', requiresAdmin: true },
        },
        {
          path: 'users',
          name: 'AdminUsers',
          component: () => import('@/views/admin/UserManagementView.vue'),
          meta: { title: '用户管理与学情画像', requiresAdmin: true },
        },
        {
          path: 'questions',
          name: 'AdminQuestions',
          component: () => import('@/views/admin/QuestionManageView.vue'),
          meta: { title: '真题库与试卷管理', requiresAdmin: true },
        },
        {
          path: 'taxonomy',
          name: 'AdminTaxonomy',
          component: () => import('@/views/admin/TaxonomyManageView.vue'),
          meta: { title: '知识图谱与错因体系', requiresAdmin: true },
        },
        {
          path: 'settings',
          name: 'AdminSettings',
          component: () => import('@/views/admin/SystemSettingsView.vue'),
          meta: { title: 'AI记忆引擎与权限管理', requiresAdmin: true },
        },
      ],
    },
    {
      path: '/:pathMatch(.*)*',
      redirect: '/dashboard',
    },
  ],
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  if (to.meta.public) {
    if (auth.isLoggedIn && to.path === '/login') {
      return auth.isAdmin ? '/admin/dashboard' : '/dashboard'
    }
    return true
  }
  if (!auth.isLoggedIn) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (to.meta.requiresAdmin && !auth.isAdmin) {
    return '/dashboard'
  }
  return true
})

export default router
