import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { authApi } from '@/api'
import type { UserDTO } from '@/types/api'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string>(localStorage.getItem('studyflow_token') || '')
  const savedUser = localStorage.getItem('studyflow_user')
  const user = ref<UserDTO | null>(savedUser ? JSON.parse(savedUser) : null)
  const badges = ref({
    due_review_count: 0,
    priority_queue_count: 0,
    unconquered_mistake_count: 0,
  })

  const isLoggedIn = computed(() => Boolean(token.value))
  const isAdmin = computed(() => user.value?.role === 'admin')

  function setSession(newToken: string, newUser: UserDTO) {
    token.value = newToken
    user.value = newUser
    localStorage.setItem('studyflow_token', newToken)
    localStorage.setItem('studyflow_user', JSON.stringify(newUser))
  }

  async function login(username: string, password: string) {
    const res = await authApi.login({ username, password })
    setSession(res.token, res.user)
    await refreshProfile()
    return res.user
  }

  async function register(payload: { username: string; password: string; nickname: string; grade?: string }) {
    const res = await authApi.register(payload)
    setSession(res.token, res.user)
    await refreshProfile()
    return res.user
  }

  async function refreshProfile() {
    if (!token.value) return null
    try {
      const res = await authApi.me()
      user.value = res.user
      badges.value = res.badges
      localStorage.setItem('studyflow_user', JSON.stringify(res.user))
      return res.user
    } catch {
      return null
    }
  }

  function logout() {
    token.value = ''
    user.value = null
    badges.value = { due_review_count: 0, priority_queue_count: 0, unconquered_mistake_count: 0 }
    localStorage.removeItem('studyflow_token')
    localStorage.removeItem('studyflow_user')
  }

  return {
    token,
    user,
    badges,
    isLoggedIn,
    isAdmin,
    setSession,
    login,
    register,
    refreshProfile,
    logout,
  }
})
