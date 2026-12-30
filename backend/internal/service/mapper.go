package service

import (
	"math"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
)

func ComputeLevelTitle(xp int) string {
	switch {
	case xp < 200:
		return "启航新星 Lv.1"
	case xp < 500:
		return "专注探索者 Lv.2"
	case xp < 1000:
		return "稳健攻坚者 Lv.3"
	case xp < 1800:
		return "进阶破壁者 Lv.4"
	case xp < 3000:
		return "真题猎手 Lv.5"
	default:
		return "殿堂学霸 Lv.6"
	}
}

func FormatTimePtr(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}

func Round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func ToUserDTO(u model.User) dto.UserDTO {
	lastActive := ""
	if u.LastActiveAt != nil && !u.LastActiveAt.IsZero() {
		lastActive = u.LastActiveAt.Format(time.RFC3339)
	}
	createdAt := ""
	if !u.CreatedAt.IsZero() {
		createdAt = u.CreatedAt.Format(time.RFC3339)
	}
	return dto.UserDTO{
		ID:               u.ID,
		Username:         u.Username,
		Nickname:         u.Nickname,
		Role:             u.Role,
		Grade:            u.Grade,
		Avatar:           u.Avatar,
		StreakDays:       u.StreakDays,
		XP:               u.XP,
		LevelTitle:       ComputeLevelTitle(u.XP),
		DailyGoal:        u.DailyGoal,
		ParentNote:       u.ParentNote,
		ParentNoteAuthor: u.ParentNoteAuthor,
		Status:           u.Status,
		CreatedAt:        createdAt,
		LastActiveAt:     lastActive,
	}
}

func ToKnowledgePointDTO(kp model.KnowledgePoint) dto.KnowledgePointDTO {
	return dto.KnowledgePointDTO{
		ID:          kp.ID,
		Code:        kp.Code,
		Subject:     kp.Subject,
		Chapter:     kp.Chapter,
		Name:        kp.Name,
		Description: kp.Description,
		FormulaTip:  kp.FormulaTip,
		PitfallTip:  kp.PitfallTip,
		Difficulty:  kp.Difficulty,
		Importance:  kp.Importance,
	}
}

func ToKnowledgePointDTOs(items []model.KnowledgePoint) []dto.KnowledgePointDTO {
	out := make([]dto.KnowledgePointDTO, 0, len(items))
	for _, item := range items {
		out = append(out, ToKnowledgePointDTO(item))
	}
	return out
}

func ToErrorTagDTO(et model.ErrorTag) dto.ErrorTagDTO {
	return dto.ErrorTagDTO{
		ID:                   et.ID,
		Code:                 et.Code,
		Name:                 et.Name,
		Category:             et.Category,
		Color:                et.Color,
		Icon:                 et.Icon,
		SeverityWeight:       et.SeverityWeight,
		MemoryIntervalFactor: et.MemoryIntervalFactor,
		RecommendedIntervals: et.RecommendedIntervals,
		CoachAdvice:          et.CoachAdvice,
	}
}

func ToErrorTagDTOs(items []model.ErrorTag) []dto.ErrorTagDTO {
	out := make([]dto.ErrorTagDTO, 0, len(items))
	for _, item := range items {
		out = append(out, ToErrorTagDTO(item))
	}
	return out
}

func ToExamPaperDTO(p model.ExamPaper, liveQuestionCount int) dto.ExamPaperDTO {
	qCount := p.QuestionCount
	if liveQuestionCount > qCount {
		qCount = liveQuestionCount
	}
	return dto.ExamPaperDTO{
		ID:                p.ID,
		Code:              p.Code,
		Title:             p.Title,
		Subject:           p.Subject,
		Year:              p.Year,
		District:          p.District,
		School:            p.School,
		PaperType:         p.PaperType,
		FileName:          p.FileName,
		HasOfficialAnswer: p.HasOfficialAnswer,
		QuestionCount:     qCount,
		Summary:           p.Summary,
	}
}

func ToQuestionDTO(q model.Question, matchReason string) dto.QuestionDTO {
	return dto.QuestionDTO{
		ID:               q.ID,
		Code:             q.Code,
		Subject:          q.Subject,
		QuestionType:     q.QuestionType,
		Stem:             q.Stem,
		Options:          model.DecodeStringSlice(q.OptionsJSON),
		Images:           model.DecodeStringSlice(q.ImagesJSON),
		Answer:           q.Answer,
		Explanation:      q.Explanation,
		ConsolidationTip: q.ConsolidationTip,
		Difficulty:       q.Difficulty,
		Score:            q.Score,
		PaperID:          q.PaperID,
		SourcePaperTitle: q.SourcePaperTitle,
		KnowledgePoints:  ToKnowledgePointDTOs(q.KnowledgePoints),
		ProneErrorTags:   ToErrorTagDTOs(q.ProneErrorTags),
		MatchReason:      matchReason,
	}
}

func ToMistakeDTO(m model.Mistake, now time.Time) dto.MistakeDTO {
	q := m.Question
	kps := m.KnowledgePoints
	if len(kps) == 0 && len(q.KnowledgePoints) > 0 {
		kps = q.KnowledgePoints
	}
	pScore := ComputeMistakePriorityScore(m, now)
	sourceTitle := q.SourcePaperTitle
	if sourceTitle == "" {
		sourceTitle = "错题本录入"
	}
	return dto.MistakeDTO{
		ID:                 m.ID,
		UserID:             m.UserID,
		QuestionID:         m.QuestionID,
		Subject:            m.Subject,
		QuestionStem:       q.Stem,
		QuestionType:       q.QuestionType,
		QuestionOptions:    model.DecodeStringSlice(q.OptionsJSON),
		QuestionImages:     model.DecodeStringSlice(q.ImagesJSON),
		StandardAnswer:     q.Answer,
		Explanation:        q.Explanation,
		ConsolidationTip:   q.ConsolidationTip,
		SourcePaperTitle:   sourceTitle,
		MyWrongAnswer:      m.MyWrongAnswer,
		WhyWrong:           m.WhyWrong,
		ErrorTags:          ToErrorTagDTOs(m.ErrorTags),
		KnowledgePoints:    ToKnowledgePointDTOs(kps),
		Severity:           m.Severity,
		Status:             m.Status,
		MemoryLevel:        m.MemoryLevel,
		PracticeCount:      m.PracticeCount,
		CorrectCount:       m.CorrectCount,
		ConsecutiveCorrect: m.ConsecutiveCorrect,
		PriorityScore:      pScore,
		InPriorityQueue:    m.InPriorityQueue && m.Status != "conquered",
		ConqueredAt:        FormatTimePtr(m.ConqueredAt),
		LastPracticedAt:    FormatTimePtr(m.LastPracticedAt),
		NextReviewAt:       FormatTimePtr(m.NextReviewAt),
		CreatedAt:          m.CreatedAt.Format(time.RFC3339),
	}
}

func ToPracticeAttemptDTO(a model.PracticeAttempt, stem string) dto.PracticeAttemptDTO {
	return dto.PracticeAttemptDTO{
		ID:             a.ID,
		SessionID:      a.SessionID,
		QuestionID:     a.QuestionID,
		QuestionStem:   stem,
		Subject:        a.Subject,
		UserAnswer:     a.UserAnswer,
		StandardAnswer: a.StandardAnswer,
		IsCorrect:      a.IsCorrect,
		TimeSpentSec:   a.TimeSpentSec,
		Mode:           a.Mode,
		CreatedAt:      a.CreatedAt.Format(time.RFC3339),
	}
}
