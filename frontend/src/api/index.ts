import http, { unwrap } from '@/utils/request'
import type {
  AdminDashboardDTO,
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
  listCasbinPolicies: () => unwrap<CasbinPolicyDTO[]>(http.get('/admin/casbin/policies')),
  addCasbinPolicy: (payload: CasbinPolicyDTO) =>
    unwrap<CasbinPolicyDTO[]>(http.post('/admin/casbin/policies', payload)),
  removeCasbinPolicy: (payload: CasbinPolicyDTO) =>
    unwrap<CasbinPolicyDTO[]>(http.delete('/admin/casbin/policies', { data: payload })),
}
