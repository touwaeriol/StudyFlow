package model

import (
	"encoding/json"
	"time"
)

type User struct {
	ID               uint       `gorm:"primaryKey"`
	Username         string     `gorm:"size:64;uniqueIndex;not null"`
	PasswordHash     string     `gorm:"size:255;not null"`
	Nickname         string     `gorm:"size:100;not null"`
	Role             string     `gorm:"size:32;not null;default:'student'"`
	Grade            string     `gorm:"size:64;not null;default:'初二(上)'"`
	Avatar           string     `gorm:"size:512;not null;default:''"`
	StreakDays       int        `gorm:"not null;default:1"`
	XP               int        `gorm:"not null;default:0"`
	DailyGoal        int        `gorm:"not null;default:10"`
	ParentNote       string     `gorm:"type:text;not null;default:''"`
	ParentNoteAuthor string     `gorm:"size:100;not null;default:''"`
	Status           string     `gorm:"size:32;not null;default:'active'"`
	LastActiveAt     *time.Time `gorm:"index"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type KnowledgePoint struct {
	ID          uint   `gorm:"primaryKey"`
	Code        string `gorm:"size:64;uniqueIndex;not null"`
	Subject     string `gorm:"size:32;index;not null"`
	Chapter     string `gorm:"size:128;not null"`
	Name        string `gorm:"size:128;not null"`
	Description string `gorm:"type:text;not null;default:''"`
	FormulaTip  string `gorm:"type:text;not null;default:''"`
	PitfallTip  string `gorm:"type:text;not null;default:''"`
	Difficulty  int    `gorm:"not null;default:3"`
	Importance  int    `gorm:"not null;default:4"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ErrorTag struct {
	ID                   uint    `gorm:"primaryKey"`
	Code                 string  `gorm:"size:64;uniqueIndex;not null"`
	Name                 string  `gorm:"size:64;not null"`
	Category             string  `gorm:"size:64;not null;default:'认知理解'"`
	Color                string  `gorm:"size:32;not null;default:'#EF4444'"`
	Icon                 string  `gorm:"size:64;not null;default:'Warning'"`
	SeverityWeight       float64 `gorm:"not null;default:1.0"`
	MemoryIntervalFactor float64 `gorm:"not null;default:1.0"`
	RecommendedIntervals string  `gorm:"size:255;not null;default:'1天 → 3天 → 7天 → 15天 → 30天'"`
	CoachAdvice          string  `gorm:"type:text;not null;default:''"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type ExamPaper struct {
	ID                uint   `gorm:"primaryKey"`
	Code              string `gorm:"size:100;uniqueIndex;not null"`
	Title             string `gorm:"size:255;not null"`
	Subject           string `gorm:"size:32;index;not null"`
	Year              string `gorm:"size:16;not null;default:'2026'"`
	District          string `gorm:"size:64;not null;default:'海淀区'"`
	School            string `gorm:"size:128;not null;default:''"`
	PaperType         string `gorm:"size:64;not null;default:'期中真题'"`
	FileName          string `gorm:"size:255;not null;default:''"`
	HasOfficialAnswer bool   `gorm:"not null;default:false"`
	QuestionCount     int    `gorm:"not null;default:0"`
	Summary           string `gorm:"type:text;not null;default:''"`
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type Question struct {
	ID               uint             `gorm:"primaryKey"`
	Code             string           `gorm:"size:100;uniqueIndex;not null"`
	Subject          string           `gorm:"size:32;index;not null"`
	QuestionType     string           `gorm:"size:32;index;not null;default:'single_choice'"`
	Stem             string           `gorm:"type:text;not null"`
	OptionsJSON      string           `gorm:"column:options_json;type:text;not null;default:'[]'"`
	ImagesJSON       string           `gorm:"column:images_json;type:text;not null;default:'[]'"`
	Answer           string           `gorm:"type:text;not null;default:''"`
	Explanation      string           `gorm:"type:text;not null;default:''"`
	ConsolidationTip string           `gorm:"type:text;not null;default:''"`
	Difficulty       int              `gorm:"not null;default:3"`
	Score            float64          `gorm:"not null;default:2"`
	PaperID          uint             `gorm:"index;not null;default:0"`
	SourcePaperTitle string           `gorm:"size:255;not null;default:''"`
	IsCustom         bool             `gorm:"not null;default:false"`
	KnowledgePoints  []KnowledgePoint `gorm:"many2many:question_knowledge_points;"`
	ProneErrorTags   []ErrorTag       `gorm:"many2many:question_error_tags;"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type Mistake struct {
	ID                 uint             `gorm:"primaryKey"`
	UserID             uint             `gorm:"index:idx_mistake_user_status;index:idx_mistake_user_subj;not null"`
	QuestionID         uint             `gorm:"index;not null"`
	Question           Question         `gorm:"foreignKey:QuestionID"`
	Subject            string           `gorm:"size:32;index:idx_mistake_user_subj;not null"`
	MyWrongAnswer      string           `gorm:"type:text;not null;default:''"`
	WhyWrong           string           `gorm:"type:text;not null;default:''"`
	ReverifyNote       string           `gorm:"type:text;not null;default:''"`
	Severity           int              `gorm:"not null;default:2"`
	Status             string           `gorm:"size:32;index:idx_mistake_user_status;not null;default:'unconquered'"`
	MemoryLevel        int              `gorm:"not null;default:0"`
	PracticeCount      int              `gorm:"not null;default:0"`
	CorrectCount       int              `gorm:"not null;default:0"`
	ConsecutiveCorrect int              `gorm:"not null;default:0"`
	PriorityScore      float64          `gorm:"not null;default:60"`
	InPriorityQueue    bool             `gorm:"not null;default:true"`
	ConqueredAt        *time.Time
	LastPracticedAt    *time.Time
	NextReviewAt       *time.Time       `gorm:"index"`
	ErrorTags          []ErrorTag       `gorm:"many2many:mistake_error_tags;"`
	KnowledgePoints    []KnowledgePoint `gorm:"many2many:mistake_knowledge_points;"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type PracticeSession struct {
	ID                    uint       `gorm:"primaryKey"`
	SessionID             string     `gorm:"size:64;uniqueIndex;not null"`
	UserID                uint       `gorm:"index;not null"`
	Mode                  string     `gorm:"size:32;not null"`
	Subject               string     `gorm:"size:32;not null;default:''"`
	Title                 string     `gorm:"size:255;not null;default:''"`
	ReasonBanner          string     `gorm:"type:text;not null;default:''"`
	QuestionIDsJSON       string     `gorm:"column:question_ids_json;type:text;not null;default:'[]'"`
	QuestionsSnapshotJSON string     `gorm:"column:questions_snapshot_json;type:text;not null;default:'[]'"`
	TotalQuestions        int        `gorm:"not null;default:0"`
	XPEarned              int        `gorm:"not null;default:0"`
	NewlyConqueredJSON    string     `gorm:"column:newly_conquered_json;type:text;not null;default:'[]'"`
	NewMistakesRecorded   int        `gorm:"not null;default:0"`
	FinishedAt            *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type PracticeAttempt struct {
	ID               uint      `gorm:"primaryKey"`
	SessionID        string    `gorm:"size:64;index;not null"`
	UserID           uint      `gorm:"index:idx_attempt_user_created;not null"`
	QuestionID       uint      `gorm:"index;not null"`
	MistakeID        uint      `gorm:"not null;default:0"`
	Subject          string    `gorm:"size:32;not null;default:''"`
	Mode             string    `gorm:"size:32;not null;default:'priority_cluster'"`
	UserAnswer       string    `gorm:"type:text;not null;default:''"`
	StandardAnswer   string    `gorm:"type:text;not null;default:''"`
	IsCorrect        bool      `gorm:"not null;default:false"`
	TimeSpentSec     int       `gorm:"not null;default:30"`
	XPDelta          int       `gorm:"not null;default:0"`
	ConqueredMistake bool      `gorm:"not null;default:false"`
	CreatedAt        time.Time `gorm:"index:idx_attempt_user_created"`
}

type SystemSetting struct {
	ID                  uint      `gorm:"primaryKey"`
	AIProvider          string    `gorm:"column:ai_provider;size:32;not null;default:'openai'"`
	AIBaseURL           string    `gorm:"column:ai_base_url;size:255;not null;default:'https://api.openai.com/v1'"`
	AIModel             string    `gorm:"column:ai_model;size:128;not null;default:'gpt-4o-mini'"`
	AIAPIKey            string    `gorm:"column:ai_api_key;size:512;not null;default:''"`
	AIEnabled           bool      `gorm:"column:ai_enabled;not null;default:true"`
	AIAnthropicVersion  string    `gorm:"column:ai_anthropic_version;size:32;not null;default:'2023-06-01'"`
	AIAuthMode          string    `gorm:"column:ai_auth_mode;size:32;not null;default:'auto'"`
	AIMaxToolSteps      int       `gorm:"column:ai_max_tool_steps;not null;default:6"`
	AITemperature       float64   `gorm:"column:ai_temperature;not null;default:0.3"`
	MemoryIntervalsJSON string    `gorm:"column:memory_intervals_json;size:255;not null;default:'[0,1,3,7,15,30]'"`
	DailyReviewCap      int       `gorm:"not null;default:15"`
	StreakToConquer     int       `gorm:"not null;default:2"`
	QuestionBankDir     string    `gorm:"size:512;not null;default:''"`
	UpdatedAt           time.Time
}

type AgentConversation struct {
	ID           uint      `gorm:"primaryKey"`
	UserID       uint      `gorm:"index;not null"`
	TargetUserID uint      `gorm:"index;not null;default:0"`
	MistakeID    uint      `gorm:"index;not null;default:0"`
	Scene        string    `gorm:"size:64;index;not null;default:'coach_chat'"`
	Title        string    `gorm:"size:255;not null;default:''"`
	ProviderUsed string    `gorm:"size:32;not null;default:'builtin'"`
	ModelUsed    string    `gorm:"size:128;not null;default:''"`
	MessageCount int       `gorm:"not null;default:0"`
	CreatedAt    time.Time
	UpdatedAt    time.Time `gorm:"index"`
}

type AgentMessage struct {
	ID              uint      `gorm:"primaryKey"`
	ConversationID  uint      `gorm:"index;not null"`
	Role            string    `gorm:"size:32;not null;default:'user'"`
	Content         string    `gorm:"type:text;not null;default:''"`
	AttachmentsJSON string    `gorm:"column:attachments_json;type:text;not null;default:'[]'"`
	ToolCallsJSON   string    `gorm:"column:tool_calls_json;type:text;not null;default:'[]'"`
	ActionCardsJSON string    `gorm:"column:action_cards_json;type:text;not null;default:'[]'"`
	Provider        string    `gorm:"size:32;not null;default:''"`
	Model           string    `gorm:"size:128;not null;default:''"`
	LatencyMs       int64     `gorm:"not null;default:0"`
	CreatedAt       time.Time
}

func EncodeStringSlice(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func DecodeStringSlice(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func EncodeIntSlice(items []int) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func DecodeIntSlice(raw string) []int {
	if raw == "" {
		return []int{}
	}
	var out []int
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []int{}
	}
	return out
}

func EncodeUintSlice(items []uint) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func DecodeUintSlice(raw string) []uint {
	if raw == "" {
		return []uint{}
	}
	var out []uint
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []uint{}
	}
	return out
}
