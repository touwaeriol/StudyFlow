<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Lock, User, MagicStick, ArrowRight, Promotion } from '@element-plus/icons-vue'
import { authApi } from '@/api'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const activeTab = ref<'login' | 'register'>('login')
const loading = ref(false)
const quickTarget = ref<'student' | 'admin' | null>(null)
const showDemoQuickLogin = ref(false)

onMounted(async () => {
  try {
    const cfg = await authApi.publicConfig()
    showDemoQuickLogin.value = Boolean(cfg?.demo_quick_login)
  } catch {
    showDemoQuickLogin.value = false
  }
})

const loginForm = reactive({
  username: '',
  password: '',
})

const registerForm = reactive({
  username: '',
  nickname: '',
  grade: '初二(上)',
  password: '',
})

const loopSteps = [
  {
    step: '01',
    title: '错题深度归因',
    desc: '记录我的错解与“为什么错”，精准标注概念混淆、审题漏条件等多维错因。',
    accent: '#818CF8',
  },
  {
    step: '02',
    title: '智能聚类优先清单',
    desc: '自动识别高频错因×薄弱考点生成优先突击榜，复验达标即攻克并退出清单！',
    accent: '#34D399',
  },
  {
    step: '03',
    title: '北京名校真题推练',
    desc: '21套理工附分、十一、海淀、东城、西城真题定向匹配，附30秒避坑微卡。',
    accent: '#38BDF8',
  },
  {
    step: '04',
    title: '艾宾浩斯6级记忆巩固',
    desc: 'L0→L5科学间隔提取训练 + 遗忘回退保护，把易错点锤炼成考场条件反射。',
    accent: '#FBBF24',
  },
]

async function handleLogin() {
  if (!loginForm.username.trim() || !loginForm.password.trim()) {
    ElMessage.warning('请输入账号和密码')
    return
  }
  loading.value = true
  try {
    const user = await authStore.login(loginForm.username.trim(), loginForm.password)
    ElMessage.success(`欢迎回来，${user.nickname}！`)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : ''
    if (redirect && redirect !== '/login') {
      await router.replace(redirect)
    } else {
      await router.replace(user.role === 'admin' ? '/admin/dashboard' : '/dashboard')
    }
  } finally {
    loading.value = false
  }
}

async function handleQuickExperience(role: 'student' | 'admin') {
  if (loading.value) return
  activeTab.value = 'login'
  quickTarget.value = role
  loading.value = true
  try {
    if (role === 'student') {
      loginForm.username = 'xiaohang'
      loginForm.password = 'student123'
      try {
        const user = await authStore.login('xiaohang', 'student123')
        ElMessage.success(`已进入 ${user.nickname} 的初二专属学习工作台！`)
      } catch {
        loginForm.username = 'student'
        const user = await authStore.login('student', 'student123')
        ElMessage.success(`已进入 ${user.nickname} 的学习工作台！`)
      }
      await router.replace('/dashboard')
    } else {
      loginForm.username = 'admin'
      loginForm.password = 'admin123'
      const user = await authStore.login('admin', 'admin123')
      ElMessage.success(`欢迎进入教研与姐姐伴学管理后台，${user.nickname}！`)
      await router.replace('/admin/dashboard')
    }
  } finally {
    loading.value = false
    quickTarget.value = null
  }
}

async function handleRegister() {
  if (!registerForm.username.trim() || !registerForm.password.trim() || !registerForm.nickname.trim()) {
    ElMessage.warning('请完整填写用户名、昵称和登录密码')
    return
  }
  if (registerForm.password.length < 6) {
    ElMessage.warning('密码长度请至少设置 6 位')
    return
  }
  loading.value = true
  try {
    const user = await authStore.register({
      username: registerForm.username.trim(),
      nickname: registerForm.nickname.trim(),
      grade: registerForm.grade,
      password: registerForm.password,
    })
    ElMessage.success(`注册成功！开启你的破壁之旅吧，${user.nickname}！`)
    await router.replace('/dashboard')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <!-- Left Brand Showcase -->
    <section class="login-showcase">
      <div class="showcase-glow showcase-glow--1" />
      <div class="showcase-glow showcase-glow--2" />

      <div class="showcase-inner">
        <div class="brand-header">
          <div class="brand-logo">SF</div>
          <div>
            <div class="brand-name">StudyFlow · 智学流</div>
            <div class="brand-sub">初中错题攻克与北京真题推练工作台</div>
          </div>
        </div>

        <div class="hero-copy">
          <span class="hero-pill">✨ 物理 · 数学 · 语文 三科靶向提分引擎</span>
          <h1 class="hero-title">
            把每一道错题，<br />
            变成考场上的<span>满分底气</span>。
          </h1>
          <p class="hero-desc">
            告别盲目刷题与抄题式无效整理。用「错因归因 → 优先清单靶向推练 → 复验退出 → 艾宾浩斯 L0–L5 记忆巩固」四步科学闭环，真正吃透每一个薄弱点。
          </p>
        </div>

        <div class="loop-grid">
          <div v-for="item in loopSteps" :key="item.step" class="loop-card">
            <div class="loop-card__top">
              <span class="loop-step" :style="{ color: item.accent, borderColor: `${item.accent}55` }">
                STEP {{ item.step }}
              </span>
              <span class="loop-title">{{ item.title }}</span>
            </div>
            <p class="loop-desc">{{ item.desc }}</p>
          </div>
        </div>

        <div class="showcase-footer">
          <span>🏛️ 内置海淀 · 东城 · 西城 · 理工附分 · 十一学校等 21 套北京初二精选真题</span>
        </div>
      </div>
    </section>

    <!-- Right Auth Card -->
    <section class="login-panel">
      <div class="auth-card sf-card">
        <div class="auth-card__header">
          <h2>欢迎来到智学流学习舱</h2>
          <p>登录账号同步错题本、优先练习清单与今日记忆保鲜任务</p>
        </div>

        <!-- 1-Click Quick Experience Cards (Shown only when demo_quick_login is enabled) -->
        <div v-if="showDemoQuickLogin" class="quick-exp-box">
          <div class="quick-exp-title">
            <el-icon><MagicStick /></el-icon>
            <span>一键免输快速体验（预置完整学情与北京真题数据）</span>
          </div>
          <div class="quick-exp-grid">
            <button
              type="button"
              class="quick-btn quick-btn--student"
              :disabled="loading"
              @click="handleQuickExperience('student')"
            >
              <div class="quick-btn__avatar">👨‍🎓</div>
              <div class="quick-btn__body">
                <div class="quick-btn__name">弟弟学习端体验</div>
                <div class="quick-btn__meta">小航 (xiaohang / student123)</div>
              </div>
              <el-icon class="quick-btn__arrow">
                <ArrowRight />
              </el-icon>
            </button>

            <button
              type="button"
              class="quick-btn quick-btn--admin"
              :disabled="loading"
              @click="handleQuickExperience('admin')"
            >
              <div class="quick-btn__avatar">👩‍💻</div>
              <div class="quick-btn__body">
                <div class="quick-btn__name">姐姐 / 教研管理后台</div>
                <div class="quick-btn__meta">管理员 (admin / admin123)</div>
              </div>
              <el-icon class="quick-btn__arrow">
                <ArrowRight />
              </el-icon>
            </button>
          </div>
        </div>

        <el-tabs v-model="activeTab" class="auth-tabs" stretch>
          <el-tab-pane label="账号密码登录" name="login">
            <el-form class="auth-form" @submit.prevent="handleLogin">
              <el-form-item>
                <label class="field-label">登录账号</label>
                <el-input
                  v-model="loginForm.username"
                  size="large"
                  placeholder="请输入用户名，例如 xiaohang 或 admin"
                  :prefix-icon="User"
                  clearable
                />
              </el-form-item>

              <el-form-item>
                <label class="field-label">登录密码</label>
                <el-input
                  v-model="loginForm.password"
                  type="password"
                  size="large"
                  placeholder="请输入密码"
                  :prefix-icon="Lock"
                  show-password
                  @keyup.enter="handleLogin"
                />
              </el-form-item>

              <el-button
                type="primary"
                size="large"
                class="submit-btn"
                :loading="loading && !quickTarget"
                @click="handleLogin"
              >
                <el-icon style="margin-right: 6px"><Promotion /></el-icon>
                立即进入学习舱
              </el-button>
            </el-form>
          </el-tab-pane>

          <el-tab-pane label="注册新同学账号" name="register">
            <el-form class="auth-form" @submit.prevent="handleRegister">
              <div class="form-row-2">
                <el-form-item>
                  <label class="field-label">登录用户名</label>
                  <el-input
                    v-model="registerForm.username"
                    size="large"
                    placeholder="字母或数字"
                    :prefix-icon="User"
                  />
                </el-form-item>

                <el-form-item>
                  <label class="field-label">同学昵称</label>
                  <el-input
                    v-model="registerForm.nickname"
                    size="large"
                    placeholder="例如：小航"
                  />
                </el-form-item>
              </div>

              <el-form-item>
                <label class="field-label">当前年级</label>
                <el-select v-model="registerForm.grade" size="large" style="width: 100%">
                  <el-option label="初二(上) · 八年级上册" value="初二(上)" />
                  <el-option label="初二(下) · 八年级下册" value="初二(下)" />
                  <el-option label="初一(上/下) · 七年级" value="初一" />
                  <el-option label="初三 · 九年级冲刺" value="初三" />
                </el-select>
              </el-form-item>

              <el-form-item>
                <label class="field-label">设置密码</label>
                <el-input
                  v-model="registerForm.password"
                  type="password"
                  size="large"
                  placeholder="请设置至少 6 位登录密码"
                  :prefix-icon="Lock"
                  show-password
                  @keyup.enter="handleRegister"
                />
              </el-form-item>

              <el-button
                type="primary"
                size="large"
                class="submit-btn"
                :loading="loading"
                @click="handleRegister"
              >
                创建专属错题攻克账号
              </el-button>
            </el-form>
          </el-tab-pane>
        </el-tabs>
      </div>
    </section>
  </div>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  display: grid;
  grid-template-columns: 1.12fr 0.88fr;
  background: #f6f8fc;
}

.login-showcase {
  position: relative;
  overflow: hidden;
  background: linear-gradient(135deg, #1e1b4b 0%, #312e81 48%, #0f172a 100%);
  color: #ffffff;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 48px 56px;
}

.showcase-glow {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  pointer-events: none;
}

.showcase-glow--1 {
  width: 380px;
  height: 380px;
  background: rgba(99, 102, 241, 0.36);
  top: -80px;
  right: -60px;
}

.showcase-glow--2 {
  width: 340px;
  height: 340px;
  background: rgba(16, 185, 129, 0.24);
  bottom: -90px;
  left: -70px;
}

.showcase-inner {
  position: relative;
  z-index: 1;
  max-width: 600px;
  width: 100%;
}

.brand-header {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 36px;
}

.brand-logo {
  width: 48px;
  height: 48px;
  border-radius: 14px;
  background: linear-gradient(135deg, #6366f1 0%, #10b981 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 900;
  font-size: 20px;
  letter-spacing: 0.5px;
  box-shadow: 0 10px 25px rgba(99, 102, 241, 0.4);
}

.brand-name {
  font-size: 20px;
  font-weight: 800;
  letter-spacing: 0.3px;
}

.brand-sub {
  font-size: 12.5px;
  color: rgba(226, 232, 240, 0.78);
  margin-top: 2px;
}

.hero-pill {
  display: inline-block;
  padding: 6px 14px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.18);
  font-size: 13px;
  font-weight: 600;
  color: #a5b4fc;
  margin-bottom: 18px;
}

.hero-title {
  margin: 0 0 16px;
  font-size: 38px;
  line-height: 1.24;
  font-weight: 850;
  letter-spacing: -0.01em;
}

.hero-title span {
  background: linear-gradient(90deg, #6ee7b7 0%, #fde68a 100%);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
}

.hero-desc {
  margin: 0 0 30px;
  font-size: 15px;
  line-height: 1.72;
  color: rgba(226, 232, 240, 0.85);
}

.loop-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 14px;
  margin-bottom: 28px;
}

.loop-card {
  padding: 16px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.07);
  border: 1px solid rgba(255, 255, 255, 0.12);
  backdrop-filter: blur(10px);
  transition: transform 0.2s ease, background 0.2s ease;
}

.loop-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.11);
}

.loop-card__top {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.loop-step {
  font-size: 11px;
  font-weight: 800;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid;
  letter-spacing: 0.04em;
}

.loop-title {
  font-size: 14.5px;
  font-weight: 700;
  color: #f8fafc;
}

.loop-desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.6;
  color: rgba(203, 213, 225, 0.85);
}

.showcase-footer {
  font-size: 12.5px;
  color: rgba(165, 180, 252, 0.9);
  padding-top: 16px;
  border-top: 1px solid rgba(255, 255, 255, 0.12);
}

.login-panel {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 36px 28px;
}

.auth-card {
  width: 100%;
  max-width: 470px;
  padding: 34px 32px;
  border-radius: 22px;
  box-shadow: 0 20px 50px -15px rgba(15, 23, 42, 0.09);
}

.auth-card__header h2 {
  margin: 0 0 6px;
  font-size: 24px;
  font-weight: 800;
  color: #0f172a;
}

.auth-card__header p {
  margin: 0 0 20px;
  font-size: 13.5px;
  color: #64748b;
}

.quick-exp-box {
  background: linear-gradient(135deg, #f8fafc 0%, #eef2ff 100%);
  border: 1px solid #c7d2fe;
  border-radius: 16px;
  padding: 14px;
  margin-bottom: 22px;
}

.quick-exp-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 700;
  color: #4338ca;
  margin-bottom: 10px;
}

.quick-exp-grid {
  display: flex;
  flex-direction: column;
  gap: 9px;
}

.quick-btn {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 11px 14px;
  border-radius: 12px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  cursor: pointer;
  text-align: left;
  transition: all 0.18s ease;
}

.quick-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  border-color: #6366f1;
  box-shadow: 0 8px 18px -6px rgba(79, 70, 229, 0.18);
}

.quick-btn:disabled {
  opacity: 0.65;
  cursor: not-allowed;
}

.quick-btn--student .quick-btn__avatar {
  background: #eef2ff;
}

.quick-btn--admin .quick-btn__avatar {
  background: #ecfdf5;
}

.quick-btn__avatar {
  width: 40px;
  height: 40px;
  border-radius: 11px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 21px;
  flex-shrink: 0;
}

.quick-btn__body {
  flex: 1;
  min-width: 0;
}

.quick-btn__name {
  font-size: 14px;
  font-weight: 700;
  color: #0f172a;
}

.quick-btn__meta {
  font-size: 12px;
  color: #64748b;
  margin-top: 2px;
}

.quick-btn__arrow {
  color: #6366f1;
  font-size: 16px;
}

.auth-tabs :deep(.el-tabs__item) {
  font-weight: 700;
  font-size: 14.5px;
}

.auth-form {
  margin-top: 8px;
}

.field-label {
  display: block;
  font-size: 13px;
  font-weight: 600;
  color: #334155;
  margin-bottom: 6px;
}

.form-row-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.submit-btn {
  width: 100%;
  margin-top: 8px;
  height: 46px;
  border-radius: 12px;
  font-weight: 700;
  font-size: 15px;
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border: none;
}

@media (max-width: 1024px) {
  .login-page {
    grid-template-columns: 1fr;
  }
  .login-showcase {
    padding: 36px 24px;
  }
  .hero-title {
    font-size: 30px;
  }
  .loop-grid {
    grid-template-columns: 1fr;
  }
}
</style>
