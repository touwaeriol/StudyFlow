export interface ApiEnvelope<T> {
  code: number
  message: string
  data: T
}

export interface PageResult<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface UserDTO {
  id: number
  username: string
  nickname: string
  role: 'student' | 'admin'
  grade: string
  avatar?: string
  streak_days: number
  xp: number
  level_title: string
  daily_goal: number
  parent_note: string
  parent_note_author: string
  status: string
  created_at?: string
  // Optional admin metrics fields
  mistake_count?: number
  conquered_count?: number
  practice_count?: number
  accuracy?: number
  last_active_at?: string
}

export interface AuthResponse {
  token: string
  user: UserDTO
}

export interface MeResponse {
  user: UserDTO
  badges: {
    due_review_count: number
    priority_queue_count: number
    unconquered_mistake_count: number
  }
}

export interface KnowledgePointDTO {
  id: number
  code: string
  subject: string
  chapter: string
  name: string
  description: string
  formula_tip: string
  pitfall_tip: string
  difficulty: number
  importance: number
}

export interface SubjectTreeNode {
  subject: string
  chapters: {
    chapter: string
    points: KnowledgePointDTO[]
  }[]
}

export interface ErrorTagDTO {
  id: number
  code: string
  name: string
  category: string
  color: string
  icon: string
  severity_weight: number
  memory_interval_factor: number
  recommended_intervals: string
  coach_advice: string
}

export interface ExamPaperDTO {
  id: number
  code: string
  title: string
  subject: string
  year: string
  district: string
  school: string
  paper_type: string
  file_name: string
  has_official_answer: boolean
  question_count: number
  summary: string
}

export interface QuestionDTO {
  id: number
  code: string
  subject: string
  question_type: 'single_choice' | 'multi_choice' | 'fill_blank' | 'short_answer'
  stem: string
  options: string[]
  images: string[]
  answer: string
  explanation: string
  consolidation_tip: string
  difficulty: number
  score: number
  paper_id: number
  source_paper_title: string
  knowledge_points: KnowledgePointDTO[]
  prone_error_tags: ErrorTagDTO[]
  match_reason?: string
}

export interface MistakeDTO {
  id: number
  user_id: number
  question_id: number
  subject: string
  question_stem: string
  question_type: string
  question_options: string[]
  question_images: string[]
  standard_answer: string
  explanation: string
  consolidation_tip?: string
  source_paper_title: string
  my_wrong_answer: string
  why_wrong: string
  error_tags: ErrorTagDTO[]
  knowledge_points: KnowledgePointDTO[]
  severity: number
  status: 'unconquered' | 'conquered'
  memory_level: number
  practice_count: number
  correct_count: number
  consecutive_correct: number
  priority_score: number
  in_priority_queue: boolean
  conquered_at?: string | null
  last_practiced_at?: string | null
  next_review_at?: string | null
  created_at: string
}

export interface PracticeAttemptDTO {
  id: number
  session_id: string
  question_id: number
  question_stem?: string
  subject?: string
  user_answer: string
  standard_answer: string
  is_correct: boolean
  time_spent_sec: number
  mode: string
  created_at: string
}

export interface ErrorTagClusterDTO {
  tag_code: string
  tag_name: string
  color: string
  mistake_count: number
  unconquered_count: number
  share_percent: number
  recent_error_rate: number
  priority_score: number
  top_knowledge_points: string[]
  coach_diagnosis: string
  matched_question_count: number
}

export interface PriorityQueueItemDTO {
  rank: number
  cluster_key: string
  subject: string
  knowledge_point_code: string
  knowledge_point_name: string
  chapter: string
  error_tag_code: string
  error_tag_name: string
  error_tag_color: string
  unconquered_mistake_ids: number[]
  mistake_count: number
  consecutive_correct: number
  target_streak_to_conquer: number
  memory_level: number
  priority_score: number
  priority_reason: string
  matched_true_questions: number
}

export interface MemoryItemDTO {
  id: number
  mistake_id: number
  subject: string
  knowledge_point_code: string
  knowledge_point_name: string
  question_stem: string
  memory_level: number
  memory_level_name: string
  status: string
  consecutive_correct: number
  retention_estimate: number
  last_reviewed_at?: string | null
  next_review_at: string
  is_due: boolean
  overdue_hours: number
  error_tag_names: string[]
}

export interface SubjectMasteryDTO {
  subject: string
  total_kp: number
  mastered_kp: number
  mistake_count: number
  accuracy: number
  mastery_score: number
}

export interface MemoryLevelDistDTO {
  level: number
  name: string
  cognitive_stage?: string
  interval_label?: string
  retention_target?: string
  description?: string
  count: number
  color: string
}

export interface StudentDashboardDTO {
  user_summary: UserDTO & {
    today_practiced: number
    today_correct: number
    today_accuracy: number
  }
  kpi: {
    total_mistakes: number
    unconquered_mistakes: number
    consolidating_count: number
    conquered_mistakes: number
    conquest_rate: number
    due_reviews_today: number
    priority_items_count: number
  }
  top_error_clusters: ErrorTagClusterDTO[]
  priority_queue: PriorityQueueItemDTO[]
  due_reviews: MemoryItemDTO[]
  subject_mastery: SubjectMasteryDTO[]
  memory_distribution: MemoryLevelDistDTO[]
  ai_daily_advice: {
    headline: string
    highlights: string[]
  }
}

export interface ClusterAnalysisDTO {
  error_tag_clusters: ErrorTagClusterDTO[]
  priority_queue: PriorityQueueItemDTO[]
  conquered_archive: MistakeDTO[]
}

export interface PracticeSessionDTO {
  session_id: string
  mode: string
  title: string
  reason_banner: string
  questions: QuestionDTO[]
}

export interface EncouragementDTO {
  tone: 'celebrate' | 'warm_encourage' | 'milestone'
  badge: string
  headline: string
  message: string
}

export interface PracticeSubmitResultDTO {
  attempt_id: number
  is_correct: boolean
  needs_self_assess: boolean
  user_answer: string
  standard_answer: string
  explanation: string
  encouragement: EncouragementDTO
  consolidation_card: {
    knowledge_name: string
    formula_tip: string
    pitfall_tip: string
  }
  mastery_delta: {
    knowledge_point_code: string
    old_level: number
    new_level: number
    conquered_now: boolean
    exited_priority_queue: boolean
    relapsed_to_priority: boolean
    next_review_at: string
    next_interval_label: string
  }
  auto_recorded_mistake_id: number
}

export interface PracticeFinishDTO {
  session_id: string
  total: number
  answered: number
  correct: number
  accuracy: number
  xp_earned: number
  newly_conquered: string[]
  new_mistakes_recorded: number
  coach_summary: string
  next_action: string
}

export interface MemoryOverviewDTO {
  levels: MemoryLevelDistDTO[]
  due_today: MemoryItemDTO[]
  upcoming_7days: { date: string; label: string; count: number }[]
  forgetting_curve: { day: number; label?: string; raw_ebbinghaus: number; studyflow_consolidated: number }[]
  ai_schedule_advice: {
    engine_mode: string
    estimated_retention: number
    daily_recommended_minutes: number
    scientific_rationale: string
    strategies_by_error_tag: {
      tag_code: string
      tag_name: string
      intervals: string
      method: string
    }[]
    personal_recommendations: string[]
  }
}

export interface AdminDashboardDTO {
  kpi: {
    total_students: number
    active_students_7d: number
    total_mistakes: number
    total_conquered: number
    overall_conquest_rate: number
    total_practice_attempts: number
    overall_accuracy: number
    due_reviews_completion_rate: number
    total_questions: number
    total_papers: number
  }
  daily_trend_14d: {
    date: string
    practice_count: number
    new_mistakes: number
    conquered_count: number
    accuracy: number
  }[]
  error_cause_breakdown: {
    tag_name: string
    tag_code: string
    color: string
    count: number
    share_percent: number
  }[]
  subject_stats: {
    subject: string
    question_count: number
    mistake_count: number
    practice_count: number
    avg_accuracy: number
    conquest_rate: number
  }[]
  memory_funnel: MemoryLevelDistDTO[]
  student_leaderboard: {
    id: number
    nickname: string
    username: string
    grade: string
    streak_days: number
    xp: number
    practice_count: number
    accuracy: number
    conquered_count: number
    last_active_at: string
  }[]
  system_health: {
    db_driver: string
    db_status: string
    valkey_mode: string
    valkey_status: string
    valkey_latency_ms: number
    casbin_policy_count: number
    ai_configured: boolean
    question_bank_dir: string
  }
}

export interface StudentInsightsDTO {
  user: UserDTO
  subject_mastery: SubjectMasteryDTO[]
  priority_queue: PriorityQueueItemDTO[]
  recent_mistakes: MistakeDTO[]
  recent_attempts: PracticeAttemptDTO[]
  memory_distribution: MemoryLevelDistDTO[]
}

export interface SystemSettingsDTO {
  ai_provider?: 'openai' | 'anthropic'
  ai_base_url: string
  ai_model: string
  ai_api_key_masked: string
  ai_enabled: boolean
  ai_anthropic_version?: string
  ai_auth_mode?: 'auto' | 'x-api-key' | 'bearer'
  ai_max_tool_steps?: number
  ai_temperature?: number
  memory_intervals_days: number[]
  daily_review_cap: number
  streak_to_conquer: number
  question_bank_dir: string
}

export interface CasbinPolicyDTO {
  role: string
  path: string
  method: string
}

export interface AgentToolMetaDTO {
  name: string
  display_name: string
  category: string
  scope: 'student' | 'admin'
  is_action: boolean
  description: string
  input_schema: Record<string, unknown>
}

export interface AgentToolsOverviewDTO {
  provider: 'openai' | 'anthropic' | 'builtin'
  configured_provider: 'openai' | 'anthropic'
  model: string
  live_llm_configured: boolean
  max_tool_steps: number
  tools: AgentToolMetaDTO[]
}

export interface AgentToolCallStepDTO {
  call_id: string
  step: number
  tool_name: string
  display_name: string
  arguments: Record<string, unknown>
  duration_ms: number
  is_error: boolean
  summary: string
  result_preview?: string
}

export interface AgentAttachmentDTO {
  id: string
  name: string
  kind: 'image' | 'document'
  mime_type: string
  ext: string
  size_bytes: number
  url: string
  parse_status: string
  parse_summary: string
  extracted_text?: string
  preview_images?: string[]
}

export interface AgentActionCardDTO {
  type: 'practice_mission' | 'mistake_enriched' | 'encouragement_sent' | 'mistake_recorded'
  title: string
  description?: string
  session_id?: string
  subject?: string
  question_count?: number
  reason_banner?: string
  mistake_id?: number
  target_user_id?: number
}

export interface AgentConversationDTO {
  id: number
  user_id: number
  target_user_id: number
  mistake_id: number
  scene: string
  title: string
  provider_used: string
  model_used: string
  message_count: number
  created_at: string
  updated_at: string
}

export interface AgentMessageDTO {
  id: number
  conversation_id: number
  role: 'user' | 'assistant'
  content: string
  attachments?: AgentAttachmentDTO[]
  tool_calls: AgentToolCallStepDTO[]
  action_cards: AgentActionCardDTO[]
  provider: string
  model: string
  latency_ms: number
  created_at: string
}

export interface AgentRunRequestDTO {
  session_id?: number
  scene?:
    | 'coach_chat'
    | 'mistake_diagnosis'
    | 'profile_audit'
    | 'custom_mission'
    | 'memory_plan'
    | 'admin_student_insight'
    | 'admin_cohort_audit'
  prompt: string
  attachments?: AgentAttachmentDTO[]
  mistake_id?: number
  target_user_id?: number
}

export interface AgentRunResponseDTO {
  session: AgentConversationDTO
  message: AgentMessageDTO
}

export interface AIConnectionTestResultDTO {
  ok: boolean
  provider: string
  endpoint_url: string
  model_echo: string
  tool_call_verified: boolean
  latency_ms: number
  reply_preview: string
  error_detail?: string
}
