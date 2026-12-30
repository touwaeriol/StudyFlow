package dto

type PageResult[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

type UserDTO struct {
	ID               uint     `json:"id"`
	Username         string   `json:"username"`
	Nickname         string   `json:"nickname"`
	Role             string   `json:"role"`
	Grade            string   `json:"grade"`
	Avatar           string   `json:"avatar"`
	StreakDays       int      `json:"streak_days"`
	XP               int      `json:"xp"`
	LevelTitle       string   `json:"level_title"`
	DailyGoal        int      `json:"daily_goal"`
	ParentNote       string   `json:"parent_note"`
	ParentNoteAuthor string   `json:"parent_note_author"`
	Status           string   `json:"status"`
	CreatedAt        string   `json:"created_at,omitempty"`
	MistakeCount     *int     `json:"mistake_count,omitempty"`
	ConqueredCount   *int     `json:"conquered_count,omitempty"`
	PracticeCount    *int     `json:"practice_count,omitempty"`
	Accuracy         *float64 `json:"accuracy,omitempty"`
	LastActiveAt     string   `json:"last_active_at,omitempty"`
}

type AuthResponse struct {
	Token string  `json:"token"`
	User  UserDTO `json:"user"`
}

type MeBadges struct {
	DueReviewCount          int `json:"due_review_count"`
	PriorityQueueCount      int `json:"priority_queue_count"`
	UnconqueredMistakeCount int `json:"unconquered_mistake_count"`
}

type MeResponse struct {
	User   UserDTO  `json:"user"`
	Badges MeBadges `json:"badges"`
}

type KnowledgePointDTO struct {
	ID          uint   `json:"id"`
	Code        string `json:"code"`
	Subject     string `json:"subject"`
	Chapter     string `json:"chapter"`
	Name        string `json:"name"`
	Description string `json:"description"`
	FormulaTip  string `json:"formula_tip"`
	PitfallTip  string `json:"pitfall_tip"`
	Difficulty  int    `json:"difficulty"`
	Importance  int    `json:"importance"`
}

type ChapterTreeNode struct {
	Chapter string              `json:"chapter"`
	Points  []KnowledgePointDTO `json:"points"`
}

type SubjectTreeNode struct {
	Subject  string            `json:"subject"`
	Chapters []ChapterTreeNode `json:"chapters"`
}

type ErrorTagDTO struct {
	ID                   uint    `json:"id"`
	Code                 string  `json:"code"`
	Name                 string  `json:"name"`
	Category             string  `json:"category"`
	Color                string  `json:"color"`
	Icon                 string  `json:"icon"`
	SeverityWeight       float64 `json:"severity_weight"`
	MemoryIntervalFactor float64 `json:"memory_interval_factor"`
	RecommendedIntervals string  `json:"recommended_intervals"`
	CoachAdvice          string  `json:"coach_advice"`
}

type ExamPaperDTO struct {
	ID                uint   `json:"id"`
	Code              string `json:"code"`
	Title             string `json:"title"`
	Subject           string `json:"subject"`
	Year              string `json:"year"`
	District          string `json:"district"`
	School            string `json:"school"`
	PaperType         string `json:"paper_type"`
	FileName          string `json:"file_name"`
	HasOfficialAnswer bool   `json:"has_official_answer"`
	QuestionCount     int    `json:"question_count"`
	Summary           string `json:"summary"`
}

type QuestionDTO struct {
	ID               uint                `json:"id"`
	Code             string              `json:"code"`
	Subject          string              `json:"subject"`
	QuestionType     string              `json:"question_type"`
	Stem             string              `json:"stem"`
	Options          []string            `json:"options"`
	Images           []string            `json:"images"`
	Answer           string              `json:"answer"`
	Explanation      string              `json:"explanation"`
	ConsolidationTip string              `json:"consolidation_tip"`
	Difficulty       int                 `json:"difficulty"`
	Score            float64             `json:"score"`
	PaperID          uint                `json:"paper_id"`
	SourcePaperTitle string              `json:"source_paper_title"`
	KnowledgePoints  []KnowledgePointDTO `json:"knowledge_points"`
	ProneErrorTags   []ErrorTagDTO       `json:"prone_error_tags"`
	MatchReason      string              `json:"match_reason,omitempty"`
}

type MistakeDTO struct {
	ID                 uint                `json:"id"`
	UserID             uint                `json:"user_id"`
	QuestionID         uint                `json:"question_id"`
	Subject            string              `json:"subject"`
	QuestionStem       string              `json:"question_stem"`
	QuestionType       string              `json:"question_type"`
	QuestionOptions    []string            `json:"question_options"`
	QuestionImages     []string            `json:"question_images"`
	StandardAnswer     string              `json:"standard_answer"`
	Explanation        string              `json:"explanation"`
	ConsolidationTip   string              `json:"consolidation_tip"`
	SourcePaperTitle   string              `json:"source_paper_title"`
	MyWrongAnswer      string              `json:"my_wrong_answer"`
	WhyWrong           string              `json:"why_wrong"`
	ErrorTags          []ErrorTagDTO       `json:"error_tags"`
	KnowledgePoints    []KnowledgePointDTO `json:"knowledge_points"`
	Severity           int                 `json:"severity"`
	Status             string              `json:"status"`
	MemoryLevel        int                 `json:"memory_level"`
	PracticeCount      int                 `json:"practice_count"`
	CorrectCount       int                 `json:"correct_count"`
	ConsecutiveCorrect int                 `json:"consecutive_correct"`
	PriorityScore      float64             `json:"priority_score"`
	InPriorityQueue    bool                `json:"in_priority_queue"`
	ConqueredAt        *string             `json:"conquered_at"`
	LastPracticedAt    *string             `json:"last_practiced_at"`
	NextReviewAt       *string             `json:"next_review_at"`
	CreatedAt          string              `json:"created_at"`
}

type PracticeAttemptDTO struct {
	ID             uint   `json:"id"`
	SessionID      string `json:"session_id"`
	QuestionID     uint   `json:"question_id"`
	QuestionStem   string `json:"question_stem,omitempty"`
	Subject        string `json:"subject,omitempty"`
	UserAnswer     string `json:"user_answer"`
	StandardAnswer string `json:"standard_answer"`
	IsCorrect      bool   `json:"is_correct"`
	TimeSpentSec   int    `json:"time_spent_sec"`
	Mode           string `json:"mode"`
	CreatedAt      string `json:"created_at"`
}

type ErrorTagClusterDTO struct {
	TagCode              string   `json:"tag_code"`
	TagName              string   `json:"tag_name"`
	Color                string   `json:"color"`
	MistakeCount         int      `json:"mistake_count"`
	UnconqueredCount     int      `json:"unconquered_count"`
	SharePercent         float64  `json:"share_percent"`
	RecentErrorRate      float64  `json:"recent_error_rate"`
	PriorityScore        float64  `json:"priority_score"`
	TopKnowledgePoints   []string `json:"top_knowledge_points"`
	CoachDiagnosis       string   `json:"coach_diagnosis"`
	MatchedQuestionCount int      `json:"matched_question_count"`
}

type PriorityQueueItemDTO struct {
	Rank                  int     `json:"rank"`
	ClusterKey            string  `json:"cluster_key"`
	Subject               string  `json:"subject"`
	KnowledgePointCode    string  `json:"knowledge_point_code"`
	KnowledgePointName    string  `json:"knowledge_point_name"`
	Chapter               string  `json:"chapter"`
	ErrorTagCode          string  `json:"error_tag_code"`
	ErrorTagName          string  `json:"error_tag_name"`
	ErrorTagColor         string  `json:"error_tag_color"`
	UnconqueredMistakeIDs []uint  `json:"unconquered_mistake_ids"`
	MistakeCount          int     `json:"mistake_count"`
	ConsecutiveCorrect    int     `json:"consecutive_correct"`
	TargetStreakToConquer int     `json:"target_streak_to_conquer"`
	MemoryLevel           int     `json:"memory_level"`
	PriorityScore         float64 `json:"priority_score"`
	PriorityReason        string  `json:"priority_reason"`
	MatchedTrueQuestions  int     `json:"matched_true_questions"`
}

type MemoryItemDTO struct {
	ID                 uint     `json:"id"`
	MistakeID          uint     `json:"mistake_id"`
	Subject            string   `json:"subject"`
	KnowledgePointCode string   `json:"knowledge_point_code"`
	KnowledgePointName string   `json:"knowledge_point_name"`
	QuestionStem       string   `json:"question_stem"`
	MemoryLevel        int      `json:"memory_level"`
	MemoryLevelName    string   `json:"memory_level_name"`
	Status             string   `json:"status"`
	ConsecutiveCorrect int      `json:"consecutive_correct"`
	RetentionEstimate  float64  `json:"retention_estimate"`
	LastReviewedAt     *string  `json:"last_reviewed_at"`
	NextReviewAt       string   `json:"next_review_at"`
	IsDue              bool     `json:"is_due"`
	OverdueHours       float64  `json:"overdue_hours"`
	ErrorTagNames      []string `json:"error_tag_names"`
}

type SubjectMasteryDTO struct {
	Subject      string  `json:"subject"`
	TotalKP      int     `json:"total_kp"`
	MasteredKP   int     `json:"mastered_kp"`
	MistakeCount int     `json:"mistake_count"`
	Accuracy     float64 `json:"accuracy"`
	MasteryScore int     `json:"mastery_score"`
}

type MemoryLevelDistDTO struct {
	Level           int    `json:"level"`
	Name            string `json:"name"`
	CognitiveStage  string `json:"cognitive_stage,omitempty"`
	IntervalLabel   string `json:"interval_label,omitempty"`
	RetentionTarget string `json:"retention_target,omitempty"`
	Description     string `json:"description,omitempty"`
	Count           int    `json:"count"`
	Color           string `json:"color"`
}

type UserSummaryDTO struct {
	UserDTO
	TodayPracticed int     `json:"today_practiced"`
	TodayCorrect   int     `json:"today_correct"`
	TodayAccuracy  float64 `json:"today_accuracy"`
}

type StudentKPIDTO struct {
	TotalMistakes       int     `json:"total_mistakes"`
	UnconqueredMistakes int     `json:"unconquered_mistakes"`
	ConsolidatingCount  int     `json:"consolidating_count"`
	ConqueredMistakes   int     `json:"conquered_mistakes"`
	ConquestRate        float64 `json:"conquest_rate"`
	DueReviewsToday     int     `json:"due_reviews_today"`
	PriorityItemsCount  int     `json:"priority_items_count"`
}

type AIDailyAdviceDTO struct {
	Headline   string   `json:"headline"`
	Highlights []string `json:"highlights"`
}

type StudentDashboardDTO struct {
	UserSummary        UserSummaryDTO         `json:"user_summary"`
	KPI                StudentKPIDTO          `json:"kpi"`
	TopErrorClusters   []ErrorTagClusterDTO   `json:"top_error_clusters"`
	PriorityQueue      []PriorityQueueItemDTO `json:"priority_queue"`
	DueReviews         []MemoryItemDTO        `json:"due_reviews"`
	SubjectMastery     []SubjectMasteryDTO    `json:"subject_mastery"`
	MemoryDistribution []MemoryLevelDistDTO   `json:"memory_distribution"`
	AIDailyAdvice      AIDailyAdviceDTO       `json:"ai_daily_advice"`
}

type ClusterAnalysisDTO struct {
	ErrorTagClusters []ErrorTagClusterDTO   `json:"error_tag_clusters"`
	PriorityQueue    []PriorityQueueItemDTO `json:"priority_queue"`
	ConqueredArchive []MistakeDTO           `json:"conquered_archive"`
}

type PracticeSessionDTO struct {
	SessionID    string        `json:"session_id"`
	Mode         string        `json:"mode"`
	Title        string        `json:"title"`
	ReasonBanner string        `json:"reason_banner"`
	Questions    []QuestionDTO `json:"questions"`
}

type EncouragementDTO struct {
	Tone     string `json:"tone"`
	Badge    string `json:"badge"`
	Headline string `json:"headline"`
	Message  string `json:"message"`
}

type ConsolidationCardDTO struct {
	KnowledgeName string `json:"knowledge_name"`
	FormulaTip    string `json:"formula_tip"`
	PitfallTip    string `json:"pitfall_tip"`
}

type MasteryDeltaDTO struct {
	KnowledgePointCode  string `json:"knowledge_point_code"`
	OldLevel            int    `json:"old_level"`
	NewLevel            int    `json:"new_level"`
	ConqueredNow        bool   `json:"conquered_now"`
	ExitedPriorityQueue bool   `json:"exited_priority_queue"`
	RelapsedToPriority  bool   `json:"relapsed_to_priority"`
	NextReviewAt        string `json:"next_review_at"`
	NextIntervalLabel   string `json:"next_interval_label"`
}

type PracticeSubmitResultDTO struct {
	AttemptID             uint                 `json:"attempt_id"`
	IsCorrect             bool                 `json:"is_correct"`
	NeedsSelfAssess       bool                 `json:"needs_self_assess"`
	UserAnswer            string               `json:"user_answer"`
	StandardAnswer        string               `json:"standard_answer"`
	Explanation           string               `json:"explanation"`
	Encouragement         EncouragementDTO     `json:"encouragement"`
	ConsolidationCard     ConsolidationCardDTO `json:"consolidation_card"`
	MasteryDelta          MasteryDeltaDTO      `json:"mastery_delta"`
	AutoRecordedMistakeID uint                 `json:"auto_recorded_mistake_id"`
}

type PracticeFinishDTO struct {
	SessionID           string   `json:"session_id"`
	Total               int      `json:"total"`
	Answered            int      `json:"answered"`
	Correct             int      `json:"correct"`
	Accuracy            float64  `json:"accuracy"`
	XPEarned            int      `json:"xp_earned"`
	NewlyConquered      []string `json:"newly_conquered"`
	NewMistakesRecorded int      `json:"new_mistakes_recorded"`
	CoachSummary        string   `json:"coach_summary"`
	NextAction          string   `json:"next_action"`
}

type UpcomingDayDTO struct {
	Date  string `json:"date"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type ForgettingCurvePointDTO struct {
	Day                   int     `json:"day"`
	Label                 string  `json:"label"`
	RawEbbinghaus         float64 `json:"raw_ebbinghaus"`
	StudyflowConsolidated float64 `json:"studyflow_consolidated"`
}

type ErrorTagMemoryStrategyDTO struct {
	TagCode   string `json:"tag_code"`
	TagName   string `json:"tag_name"`
	Intervals string `json:"intervals"`
	Method    string `json:"method"`
}

type AIScheduleAdviceDTO struct {
	EngineMode              string                      `json:"engine_mode"`
	EstimatedRetention      float64                     `json:"estimated_retention"`
	DailyRecommendedMinutes int                         `json:"daily_recommended_minutes"`
	ScientificRationale     string                      `json:"scientific_rationale"`
	StrategiesByErrorTag    []ErrorTagMemoryStrategyDTO `json:"strategies_by_error_tag"`
	PersonalRecommendations []string                    `json:"personal_recommendations"`
}

type MemoryOverviewDTO struct {
	Levels           []MemoryLevelDistDTO      `json:"levels"`
	DueToday         []MemoryItemDTO           `json:"due_today"`
	Upcoming7Days    []UpcomingDayDTO          `json:"upcoming_7days"`
	ForgettingCurve  []ForgettingCurvePointDTO `json:"forgetting_curve"`
	AIScheduleAdvice AIScheduleAdviceDTO       `json:"ai_schedule_advice"`
}

type AdminKPIDTO struct {
	TotalStudents            int     `json:"total_students"`
	ActiveStudents7d         int     `json:"active_students_7d"`
	TotalMistakes            int     `json:"total_mistakes"`
	TotalConquered           int     `json:"total_conquered"`
	OverallConquestRate      float64 `json:"overall_conquest_rate"`
	TotalPracticeAttempts    int     `json:"total_practice_attempts"`
	OverallAccuracy          float64 `json:"overall_accuracy"`
	DueReviewsCompletionRate float64 `json:"due_reviews_completion_rate"`
	TotalQuestions           int     `json:"total_questions"`
	TotalPapers              int     `json:"total_papers"`
}

type DailyTrendPointDTO struct {
	Date           string  `json:"date"`
	PracticeCount  int     `json:"practice_count"`
	NewMistakes    int     `json:"new_mistakes"`
	ConqueredCount int     `json:"conquered_count"`
	Accuracy       float64 `json:"accuracy"`
}

type ErrorCauseBreakdownDTO struct {
	TagName      string  `json:"tag_name"`
	TagCode      string  `json:"tag_code"`
	Color        string  `json:"color"`
	Count        int     `json:"count"`
	SharePercent float64 `json:"share_percent"`
}

type SubjectStatDTO struct {
	Subject       string  `json:"subject"`
	QuestionCount int     `json:"question_count"`
	MistakeCount  int     `json:"mistake_count"`
	PracticeCount int     `json:"practice_count"`
	AvgAccuracy   float64 `json:"avg_accuracy"`
	ConquestRate  float64 `json:"conquest_rate"`
}

type StudentLeaderboardItemDTO struct {
	ID             uint    `json:"id"`
	Nickname       string  `json:"nickname"`
	Username       string  `json:"username"`
	Grade          string  `json:"grade"`
	StreakDays     int     `json:"streak_days"`
	XP             int     `json:"xp"`
	PracticeCount  int     `json:"practice_count"`
	Accuracy       float64 `json:"accuracy"`
	ConqueredCount int     `json:"conquered_count"`
	LastActiveAt   string  `json:"last_active_at"`
}

type SystemHealthDTO struct {
	DBDriver          string  `json:"db_driver"`
	DBStatus          string  `json:"db_status"`
	ValkeyMode        string  `json:"valkey_mode"`
	ValkeyStatus      string  `json:"valkey_status"`
	ValkeyLatencyMs   float64 `json:"valkey_latency_ms"`
	CasbinPolicyCount int     `json:"casbin_policy_count"`
	AIConfigured      bool    `json:"ai_configured"`
	QuestionBankDir   string  `json:"question_bank_dir"`
}

type AdminDashboardDTO struct {
	KPI                 AdminKPIDTO                 `json:"kpi"`
	DailyTrend14d       []DailyTrendPointDTO        `json:"daily_trend_14d"`
	ErrorCauseBreakdown []ErrorCauseBreakdownDTO    `json:"error_cause_breakdown"`
	SubjectStats        []SubjectStatDTO            `json:"subject_stats"`
	MemoryFunnel        []MemoryLevelDistDTO        `json:"memory_funnel"`
	StudentLeaderboard  []StudentLeaderboardItemDTO `json:"student_leaderboard"`
	SystemHealth        SystemHealthDTO             `json:"system_health"`
}

type StudentInsightsDTO struct {
	User               UserDTO                `json:"user"`
	SubjectMastery     []SubjectMasteryDTO    `json:"subject_mastery"`
	PriorityQueue      []PriorityQueueItemDTO `json:"priority_queue"`
	RecentMistakes     []MistakeDTO           `json:"recent_mistakes"`
	RecentAttempts     []PracticeAttemptDTO   `json:"recent_attempts"`
	MemoryDistribution []MemoryLevelDistDTO   `json:"memory_distribution"`
}

type SystemSettingsDTO struct {
	AIProvider          string  `json:"ai_provider"`
	AIBaseURL           string  `json:"ai_base_url"`
	AIModel             string  `json:"ai_model"`
	AIAPIKeyMasked      string  `json:"ai_api_key_masked"`
	AIEnabled           bool    `json:"ai_enabled"`
	AIAnthropicVersion  string  `json:"ai_anthropic_version"`
	AIAuthMode          string  `json:"ai_auth_mode"`
	AIMaxToolSteps      int     `json:"ai_max_tool_steps"`
	AITemperature       float64 `json:"ai_temperature"`
	MemoryIntervalsDays []int   `json:"memory_intervals_days"`
	DailyReviewCap      int     `json:"daily_review_cap"`
	StreakToConquer     int     `json:"streak_to_conquer"`
	QuestionBankDir     string  `json:"question_bank_dir"`
}

type CasbinPolicyDTO struct {
	Role   string `json:"role"`
	Path   string `json:"path"`
	Method string `json:"method"`
}

type AgentToolMetaDTO struct {
	Name        string         `json:"name"`
	DisplayName string         `json:"display_name"`
	Category    string         `json:"category"`
	Scope       string         `json:"scope"`
	IsAction    bool           `json:"is_action"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type AgentToolsOverviewDTO struct {
	Provider           string             `json:"provider"`
	ConfiguredProvider string             `json:"configured_provider"`
	Model              string             `json:"model"`
	LiveLLMConfigured  bool               `json:"live_llm_configured"`
	MaxToolSteps       int                `json:"max_tool_steps"`
	Tools              []AgentToolMetaDTO `json:"tools"`
}

type AgentToolCallStepDTO struct {
	CallID        string         `json:"call_id"`
	Step          int            `json:"step"`
	ToolName      string         `json:"tool_name"`
	DisplayName   string         `json:"display_name"`
	Arguments     map[string]any `json:"arguments"`
	DurationMs    int64          `json:"duration_ms"`
	IsError       bool           `json:"is_error"`
	Summary       string         `json:"summary"`
	ResultPreview string         `json:"result_preview,omitempty"`
}

type AgentAttachmentDTO struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"` // "image" | "document"
	MimeType      string   `json:"mime_type"`
	Ext           string   `json:"ext"`
	SizeBytes     int64    `json:"size_bytes"`
	URL           string   `json:"url"`
	ParseStatus   string   `json:"parse_status"`
	ParseSummary  string   `json:"parse_summary"`
	ExtractedText string   `json:"extracted_text,omitempty"`
	PreviewImages []string `json:"preview_images,omitempty"`
}

type AgentActionCardDTO struct {
	Type          string `json:"type"`
	Title         string `json:"title"`
	Description   string `json:"description,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	Subject       string `json:"subject,omitempty"`
	QuestionCount int    `json:"question_count,omitempty"`
	ReasonBanner  string `json:"reason_banner,omitempty"`
	MistakeID     uint   `json:"mistake_id,omitempty"`
	TargetUserID  uint   `json:"target_user_id,omitempty"`
}

type AgentConversationDTO struct {
	ID           uint   `json:"id"`
	UserID       uint   `json:"user_id"`
	TargetUserID uint   `json:"target_user_id"`
	MistakeID    uint   `json:"mistake_id"`
	Scene        string `json:"scene"`
	Title        string `json:"title"`
	ProviderUsed string `json:"provider_used"`
	ModelUsed    string `json:"model_used"`
	MessageCount int    `json:"message_count"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type AgentMessageDTO struct {
	ID             uint                   `json:"id"`
	ConversationID uint                   `json:"conversation_id"`
	Role           string                 `json:"role"`
	Content        string                 `json:"content"`
	Attachments    []AgentAttachmentDTO   `json:"attachments"`
	ToolCalls      []AgentToolCallStepDTO `json:"tool_calls"`
	ActionCards    []AgentActionCardDTO   `json:"action_cards"`
	Provider       string                 `json:"provider"`
	Model          string                 `json:"model"`
	LatencyMs      int64                  `json:"latency_ms"`
	CreatedAt      string                 `json:"created_at"`
}

type AgentRunRequestDTO struct {
	SessionID    uint                 `json:"session_id"`
	Scene        string               `json:"scene"`
	Prompt       string               `json:"prompt"`
	Attachments  []AgentAttachmentDTO `json:"attachments"`
	MistakeID    uint                 `json:"mistake_id"`
	TargetUserID uint                 `json:"target_user_id"`
}

type AgentRunResponseDTO struct {
	Session AgentConversationDTO `json:"session"`
	Message AgentMessageDTO      `json:"message"`
}

type AIConnectionTestResultDTO struct {
	OK               bool   `json:"ok"`
	Provider         string `json:"provider"`
	EndpointURL      string `json:"endpoint_url"`
	ModelEcho        string `json:"model_echo"`
	ToolCallVerified bool   `json:"tool_call_verified"`
	LatencyMs        int64  `json:"latency_ms"`
	ReplyPreview     string `json:"reply_preview"`
	ErrorDetail      string `json:"error_detail,omitempty"`
}
