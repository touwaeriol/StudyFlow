import http, { unwrap } from '@/utils/request'
import type {
  AdminDashboardDTO,
  AgentActionCardDTO,
  AgentAttachmentDTO,
  AgentConversationDTO,
  AgentMessageDTO,
  AgentRunRequestDTO,
  AgentRunResponseDTO,
  AgentToolCallStepDTO,
  AgentToolsOverviewDTO,
  AIConnectionTestResultDTO,
  AuthResponse,
  CasbinPolicyDTO,
  ClusterAnalysisDTO,
  ErrorTagDTO,
  ExamPaperDTO,
  KnowledgePointDTO,
  MemoryOverviewDTO,
  MeResponse,
  MistakeDTO,
  PageResult,
  PracticeAttemptDTO,
  PracticeFinishDTO,
  PracticeSessionDTO,
  PracticeSubmitResultDTO,
  QuestionDTO,
  StudentDashboardDTO,
  StudentInsightsDTO,
  SubjectTreeNode,
  SystemSettingsDTO,
  UserDTO,
} from '@/types/api'

export const authApi = {
  publicConfig: () => unwrap<{ demo_quick_login: boolean }>(http.get('/auth/public-config')),
  login: (payload: { username: string; password: string }) =>
    unwrap<AuthResponse>(http.post('/auth/login', payload)),
  register: (payload: { username: string; password: string; nickname: string; grade?: string }) =>
    unwrap<AuthResponse>(http.post('/auth/register', payload)),
  me: () => unwrap<MeResponse>(http.get('/auth/me')),
}

export const taxonomyApi = {
  getKnowledgeTree: (subject?: string) =>
    unwrap<{ tree: SubjectTreeNode[]; flat: KnowledgePointDTO[] }>(
      http.get('/taxonomy/knowledge-tree', { params: { subject } })
    ),
  getErrorTags: () => unwrap<ErrorTagDTO[]>(http.get('/taxonomy/error-tags')),
}

export const studentApi = {
  getDashboard: () => unwrap<StudentDashboardDTO>(http.get('/student/dashboard')),
}

export const mistakeApi = {
  list: (params?: {
    subject?: string
    status?: string
    error_tag_code?: string
    knowledge_point_code?: string
    keyword?: string
    page?: number
    page_size?: number
  }) => unwrap<PageResult<MistakeDTO>>(http.get('/mistakes', { params })),
  detail: (id: number) =>
    unwrap<{ mistake: MistakeDTO; attempts: PracticeAttemptDTO[]; similar_questions: QuestionDTO[] }>(
      http.get(`/mistakes/${id}`)
    ),
  create: (payload: {
    question_id?: number
    subject: string
    custom_stem?: string
    custom_type?: string
    custom_options?: string[]
    custom_images?: string[]
    custom_answer?: string
    custom_explanation?: string
    my_wrong_answer: string
    why_wrong: string
    error_tag_codes: string[]
    knowledge_point_codes: string[]
    severity?: number
  }) => unwrap<MistakeDTO>(http.post('/mistakes', payload)),
  update: (
    id: number,
    payload: {
      my_wrong_answer?: string
      why_wrong?: string
      error_tag_codes?: string[]
      knowledge_point_codes?: string[]
      severity?: number
    }
  ) => unwrap<MistakeDTO>(http.put(`/mistakes/${id}`, payload)),
  remove: (id: number) => unwrap<{ deleted: boolean }>(http.delete(`/mistakes/${id}`)),
  reverify: (id: number, payload: { passed: boolean; note?: string }) =>
    unwrap<{ mistake: MistakeDTO; encouragement: { headline: string; message: string }; next_review_plan: string }>(
      http.post(`/mistakes/${id}/reverify`, payload)
    ),
}

export const clusterApi = {
  getAnalysis: (subject?: string) =>
    unwrap<ClusterAnalysisDTO>(http.get('/clusters/analysis', { params: { subject } })),
}

export const bankApi = {
  listPapers: (subject?: string) =>
    unwrap<ExamPaperDTO[]>(http.get('/papers', { params: { subject } })),
  getPaper: (id: number) =>
    unwrap<{ paper: ExamPaperDTO; questions: QuestionDTO[] }>(http.get(`/papers/${id}`)),
  listQuestions: (params?: {
    subject?: string
    question_type?: string
    knowledge_point_code?: string
    error_tag_code?: string
    paper_id?: number
    difficulty?: number
    keyword?: string
    page?: number
    page_size?: number
  }) => unwrap<PageResult<QuestionDTO>>(http.get('/questions', { params })),
  getQuestion: (id: number) => unwrap<QuestionDTO>(http.get(`/questions/${id}`)),
}

export const practiceApi = {
  generate: (payload: {
    mode: 'priority_cluster' | 'error_tag' | 'mistake_similar' | 'reverify' | 'memory_review' | 'paper_drill'
    subject?: string
    error_tag_code?: string
    knowledge_point_code?: string
    mistake_id?: number
    paper_id?: number
    count?: number
  }) => unwrap<PracticeSessionDTO>(http.post('/practice/generate', payload)),
  getSession: (sessionId: string) =>
    unwrap<PracticeSessionDTO>(http.get(`/practice/session/${sessionId}`)),
  submitItem: (payload: {
    session_id: string
    question_id: number
    user_answer: string
    self_assessed_correct?: boolean | null
    time_spent_sec?: number
    mistake_id?: number
    backfill_error_tag_codes?: string[]
    why_wrong?: string
  }) => unwrap<PracticeSubmitResultDTO>(http.post('/practice/submit-item', payload)),
  finish: (sessionId: string) =>
    unwrap<PracticeFinishDTO>(http.post(`/practice/finish/${sessionId}`)),
}

export const memoryApi = {
  getOverview: () => unwrap<MemoryOverviewDTO>(http.get('/memory/overview')),
  refreshAiPlan: () =>
    unwrap<MemoryOverviewDTO['ai_schedule_advice']>(http.post('/memory/ai-plan')),
}

export const adminApi = {
  getDashboard: () => unwrap<AdminDashboardDTO>(http.get('/admin/dashboard')),
  listUsers: (params?: { keyword?: string; role?: string; page?: number; page_size?: number }) =>
    unwrap<PageResult<UserDTO>>(http.get('/admin/users', { params })),
  createUser: (payload: {
    username: string
    password: string
    nickname: string
    role: 'student' | 'admin'
    grade?: string
  }) => unwrap<UserDTO>(http.post('/admin/users', payload)),
  updateUser: (
    id: number,
    payload: {
      nickname?: string
      role?: 'student' | 'admin'
      grade?: string
      status?: string
      password?: string
      daily_goal?: number
    }
  ) => unwrap<UserDTO>(http.put(`/admin/users/${id}`, payload)),
  getUserInsights: (id: number) => unwrap<StudentInsightsDTO>(http.get(`/admin/users/${id}/insights`)),
  encourageUser: (id: number, payload: { note: string; author: string }) =>
    unwrap<UserDTO>(http.post(`/admin/users/${id}/encourage`, payload)),
  createQuestion: (payload: Partial<QuestionDTO> & { knowledge_point_codes?: string[]; prone_error_tag_codes?: string[] }) =>
    unwrap<QuestionDTO>(http.post('/admin/questions', payload)),
  updateQuestion: (id: number, payload: Partial<QuestionDTO> & { knowledge_point_codes?: string[]; prone_error_tag_codes?: string[] }) =>
    unwrap<QuestionDTO>(http.put(`/admin/questions/${id}`, payload)),
  deleteQuestion: (id: number) => unwrap<{ deleted: boolean }>(http.delete(`/admin/questions/${id}`)),
  scanLocalBank: (dirPath?: string) =>
    unwrap<{ scanned_files: number; papers_synced: number; questions_total: number; message?: string }>(
      http.post('/admin/import/scan-local', { dir_path: dirPath || '' })
    ),
  createKnowledgePoint: (payload: Partial<KnowledgePointDTO>) =>
    unwrap<KnowledgePointDTO>(http.post('/admin/taxonomy/knowledge-points', payload)),
  updateKnowledgePoint: (id: number, payload: Partial<KnowledgePointDTO>) =>
    unwrap<KnowledgePointDTO>(http.put(`/admin/taxonomy/knowledge-points/${id}`, payload)),
  deleteKnowledgePoint: (id: number) =>
    unwrap<{ deleted: boolean }>(http.delete(`/admin/taxonomy/knowledge-points/${id}`)),
  createErrorTag: (payload: Partial<ErrorTagDTO>) =>
    unwrap<ErrorTagDTO>(http.post('/admin/taxonomy/error-tags', payload)),
  updateErrorTag: (id: number, payload: Partial<ErrorTagDTO>) =>
    unwrap<ErrorTagDTO>(http.put(`/admin/taxonomy/error-tags/${id}`, payload)),
  getSettings: () => unwrap<SystemSettingsDTO>(http.get('/admin/settings')),
  updateSettings: (payload: Partial<SystemSettingsDTO> & { ai_api_key?: string }) =>
    unwrap<SystemSettingsDTO>(http.put('/admin/settings', payload)),
  testAiConnection: (payload: Partial<SystemSettingsDTO> & { ai_api_key?: string }) =>
    unwrap<AIConnectionTestResultDTO>(http.post('/admin/ai/test-connection', payload, { timeout: 35000 })),
  listCasbinPolicies: () => unwrap<CasbinPolicyDTO[]>(http.get('/admin/casbin/policies')),
  addCasbinPolicy: (payload: CasbinPolicyDTO) =>
    unwrap<CasbinPolicyDTO[]>(http.post('/admin/casbin/policies', payload)),
  removeCasbinPolicy: (payload: CasbinPolicyDTO) =>
    unwrap<CasbinPolicyDTO[]>(http.delete('/admin/casbin/policies', { data: payload })),
}

export interface AgentStreamCallbacks {
  onSession?: (info: { session_id: number; title: string; provider: string; model: string }) => void
  onToolStart?: (step: {
    call_id: string
    step: number
    tool_name: string
    display_name: string
    arguments: Record<string, unknown>
  }) => void
  onToolEnd?: (step: AgentToolCallStepDTO) => void
  onActionCard?: (card: AgentActionCardDTO) => void
  onDelta?: (chunk: string) => void
  onDone?: (finalData: AgentRunResponseDTO) => void
  onError?: (message: string) => void
}

export const agentApi = {
  getTools: () => unwrap<AgentToolsOverviewDTO>(http.get('/agent/tools')),
  uploadFiles: (files: File[]) => {
    const fd = new FormData()
    for (const f of files) {
      fd.append('files', f)
    }
    return unwrap<AgentAttachmentDTO[]>(
      http.post('/agent/upload', fd, {
        headers: { 'Content-Type': 'multipart/form-data' },
        timeout: 60000,
      })
    )
  },
  listSessions: (params?: { scene?: string; mistake_id?: number; target_user_id?: number }) =>
    unwrap<AgentConversationDTO[]>(http.get('/agent/sessions', { params })),
  getSession: (id: number) =>
    unwrap<{ session: AgentConversationDTO; messages: AgentMessageDTO[] }>(http.get(`/agent/sessions/${id}`)),
  deleteSession: (id: number) => unwrap<{ deleted: boolean }>(http.delete(`/agent/sessions/${id}`)),
  run: (payload: AgentRunRequestDTO) =>
    unwrap<AgentRunResponseDTO>(http.post('/agent/run', payload, { timeout: 90000 })),
  stream: async (
    payload: AgentRunRequestDTO,
    callbacks: AgentStreamCallbacks,
    signal?: AbortSignal
  ): Promise<void> => {
    const token = localStorage.getItem('studyflow_token') || ''
    const res = await fetch('/api/v1/agent/stream', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify(payload),
      signal,
    })
    if (!res.ok || !res.body) {
      let msg = `Agent 请求失败 (HTTP ${res.status})`
      try {
        const errJson = await res.json()
        if (errJson?.message) msg = errJson.message
      } catch {
        // ignore
      }
      callbacks.onError?.(msg)
      throw new Error(msg)
    }

    const reader = res.body.getReader()
    const decoder = new TextDecoder('utf-8')
    let buffer = ''

    const processFrame = (frame: string) => {
      const lines = frame.split(/\r?\n/)
      let eventName = 'message'
      const dataLines: string[] = []
      for (const line of lines) {
        if (line.startsWith('event:')) {
          eventName = line.slice(6).trim()
        } else if (line.startsWith('data:')) {
          dataLines.push(line.slice(5).trim())
        }
      }
      if (dataLines.length === 0) return
      const rawData = dataLines.join('\n')
      try {
        const parsed = JSON.parse(rawData)
        switch (eventName) {
          case 'session':
            callbacks.onSession?.(parsed)
            break
          case 'tool_start':
            callbacks.onToolStart?.(parsed)
            break
          case 'tool_end':
            callbacks.onToolEnd?.(parsed)
            break
          case 'action_card':
            callbacks.onActionCard?.(parsed)
            break
          case 'delta':
            callbacks.onDelta?.(parsed.content || '')
            break
          case 'done':
            callbacks.onDone?.(parsed)
            break
          case 'error':
            callbacks.onError?.(parsed.message || 'Agent 执行出错')
            break
        }
      } catch {
        // ignore malformed partial frame
      }
    }

    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      let boundary = buffer.indexOf('\n\n')
      while (boundary !== -1) {
        const frame = buffer.slice(0, boundary).trim()
        buffer = buffer.slice(boundary + 2)
        if (frame) processFrame(frame)
        boundary = buffer.indexOf('\n\n')
      }
    }
    if (buffer.trim()) {
      processFrame(buffer.trim())
    }
  },
}
