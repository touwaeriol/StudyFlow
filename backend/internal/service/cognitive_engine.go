package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"gorm.io/gorm"
)

type MemoryStageMeta struct {
	Level           int
	Name            string
	CognitiveStage  string
	IntervalLabel   string
	RetentionTarget string
	Description     string
	Color           string
	BaseDays        int
	StabilityDays   float64
}

var MemoryStages = []MemoryStageMeta{
	{
		Level:           0,
		Name:            "L0 易错警示期",
		CognitiveStage:  "工作记忆编码纠偏期",
		IntervalLabel:   "立即 / 当天重练",
		RetentionTarget: "< 45% (高遗忘风险)",
		Description:     "刚录入错题或复验未通过，处于优先练习清单，建议先看巩固微卡再立即完成变式重练。",
		Color:           "#EF4444",
		BaseDays:        0,
		StabilityDays:   0.9,
	},
	{
		Level:           1,
		Name:            "L1 初步唤醒期",
		CognitiveStage:  "海马体短期痕迹建立",
		IntervalLabel:   "+1天 复验挑战",
		RetentionTarget: "65% → 82%",
		Description:     "首次答对唤醒正确解题路径，仍在优先清单，隔日再对 1 题即可通过复验正式攻克。",
		Color:           "#F97316",
		BaseDays:        1,
		StabilityDays:   2.8,
	},
	{
		Level:           2,
		Name:            "L2 复验达标期",
		CognitiveStage:  "复验攻克 · 退出优先清单",
		IntervalLabel:   "+3天 首次巩固",
		RetentionTarget: "85%+",
		Description:     "连续答对通过复验，已移出优先练习清单，进入第 3 天抗艾宾浩斯陡降巩固节点。",
		Color:           "#EAB308",
		BaseDays:        3,
		StabilityDays:   8.5,
	},
	{
		Level:           3,
		Name:            "L3 中期稳固期",
		CognitiveStage:  "新皮层突触连接强化",
		IntervalLabel:   "+7天 中期巩固",
		RetentionTarget: "90%+",
		Description:     "跨过首周遗忘拐点，概念边界清晰稳定，按周检索保鲜即可维持高留存。",
		Color:           "#3B82F6",
		BaseDays:        7,
		StabilityDays:   21.0,
	},
	{
		Level:           4,
		Name:            "L4 深层内化期",
		CognitiveStage:  "长效图式自动化迁移",
		IntervalLabel:   "+15天 深层巩固",
		RetentionTarget: "94%+",
		Description:     "遇到北京各区期中/期末综合变式题可快速识别陷阱，进入半月周期巡检。",
		Color:           "#10B981",
		BaseDays:        15,
		StabilityDays:   48.0,
	},
	{
		Level:           5,
		Name:            "L5 殿堂大师期",
		CognitiveStage:  "考场条件反射级长效记忆",
		IntervalLabel:   "+30天 考前巡检",
		RetentionTarget: "97%+",
		Description:     "解题方法与避坑直觉已完全内化为长期记忆，仅需月度/考前轻量抽检。",
		Color:           "#8B5CF6",
		BaseDays:        30,
		StabilityDays:   95.0,
	},
}

func GetStageMeta(level int) MemoryStageMeta {
	if level < 0 {
		level = 0
	}
	if level >= len(MemoryStages) {
		level = len(MemoryStages) - 1
	}
	return MemoryStages[level]
}

type CognitiveService struct {
	DB     *gorm.DB
	Valkey *infra.ValkeyStore
	Cfg    config.Config
}

func NewCognitiveService(db *gorm.DB, vk *infra.ValkeyStore, cfg config.Config) *CognitiveService {
	return &CognitiveService{DB: db, Valkey: vk, Cfg: cfg}
}

func (s *CognitiveService) GetOrInitSettings() model.SystemSetting {
	var st model.SystemSetting
	if err := s.DB.First(&st).Error; err != nil {
		provider := strings.ToLower(strings.TrimSpace(s.Cfg.AIProvider))
		if provider != "anthropic" {
			provider = "openai"
		}
		ver := strings.TrimSpace(s.Cfg.AIAnthropicVersion)
		if ver == "" {
			ver = "2023-06-01"
		}
		authMode := strings.ToLower(strings.TrimSpace(s.Cfg.AIAuthMode))
		if authMode != "x-api-key" && authMode != "bearer" {
			authMode = "auto"
		}
		maxSteps := s.Cfg.AIMaxToolSteps
		if maxSteps < 1 || maxSteps > 12 {
			maxSteps = 6
		}
		temp := s.Cfg.AITemperature
		if temp <= 0 || temp > 2 {
			temp = 0.3
		}
		st = model.SystemSetting{
			AIProvider:          provider,
			AIBaseURL:           s.Cfg.AIBaseURL,
			AIModel:             s.Cfg.AIModel,
			AIAPIKey:            s.Cfg.AIAPIKey,
			AIEnabled:           true,
			AIAnthropicVersion:  ver,
			AIAuthMode:          authMode,
			AIMaxToolSteps:      maxSteps,
			AITemperature:       temp,
			MemoryIntervalsJSON: "[0,1,3,7,15,30]",
			DailyReviewCap:      15,
			StreakToConquer:     2,
			QuestionBankDir:     s.Cfg.QuestionBankDir,
		}
		_ = s.DB.Create(&st).Error
		return st
	}
	// Backfill new v2 columns on migrated DB rows if blank/zero
	dirty := false
	if strings.TrimSpace(st.AIProvider) == "" {
		st.AIProvider = "openai"
		dirty = true
	}
	if strings.TrimSpace(st.AIAnthropicVersion) == "" {
		st.AIAnthropicVersion = "2023-06-01"
		dirty = true
	}
	if strings.TrimSpace(st.AIAuthMode) == "" {
		st.AIAuthMode = "auto"
		dirty = true
	}
	if st.AIMaxToolSteps < 1 || st.AIMaxToolSteps > 12 {
		st.AIMaxToolSteps = 6
		dirty = true
	}
	if st.AITemperature <= 0 {
		st.AITemperature = 0.3
		dirty = true
	}
	if strings.TrimSpace(st.AIAPIKey) == "" && strings.TrimSpace(s.Cfg.AIAPIKey) != "" {
		st.AIAPIKey = strings.TrimSpace(s.Cfg.AIAPIKey)
		if strings.TrimSpace(s.Cfg.AIBaseURL) != "" {
			st.AIBaseURL = strings.TrimSpace(s.Cfg.AIBaseURL)
		}
		if strings.TrimSpace(s.Cfg.AIModel) != "" {
			st.AIModel = strings.TrimSpace(s.Cfg.AIModel)
		}
		if strings.TrimSpace(s.Cfg.AIProvider) != "" {
			st.AIProvider = strings.ToLower(strings.TrimSpace(s.Cfg.AIProvider))
		}
		dirty = true
	}
	if dirty {
		_ = s.DB.Save(&st).Error
	}
	return st
}

func (s *CognitiveService) GetIntervalsDays() ([]int, int) {
	st := s.GetOrInitSettings()
	intervals := model.DecodeIntSlice(st.MemoryIntervalsJSON)
	if len(intervals) < 6 {
		intervals = []int{0, 1, 3, 7, 15, 30}
	}
	streak := st.StreakToConquer
	if streak < 1 {
		streak = 2
	}
	return intervals, streak
}

func ComputeMistakePriorityScore(m model.Mistake, now time.Time) float64 {
	if m.Status == "conquered" && !m.InPriorityQueue {
		return Round1(math.Max(10.0, 35.0-float64(m.MemoryLevel)*5.0))
	}
	base := 54.0 + float64(m.Severity)*9.0
	maxWeight := 1.0
	for _, t := range m.ErrorTags {
		if t.SeverityWeight > maxWeight {
			maxWeight = t.SeverityWeight
		}
	}
	weightBonus := (maxWeight - 1.0) * 34.0
	wrongTimes := m.PracticeCount - m.CorrectCount
	if wrongTimes < 1 {
		wrongTimes = 1
	}
	freqBonus := math.Min(14.0, float64(wrongTimes)*4.2)

	overdueBonus := 0.0
	if m.NextReviewAt != nil && now.After(*m.NextReviewAt) {
		hours := now.Sub(*m.NextReviewAt).Hours()
		overdueBonus = math.Min(11.0, hours*0.25)
	}
	streakOffset := float64(m.ConsecutiveCorrect)*4.0 + float64(m.MemoryLevel)*2.5
	score := base + weightBonus + freqBonus + overdueBonus - streakOffset
	if score > 99.0 {
		score = 99.0
	}
	if score < 25.0 {
		score = 25.0
	}
	return Round1(score)
}

func EstimateRetention(m model.Mistake, now time.Time) float64 {
	meta := GetStageMeta(m.MemoryLevel)
	factor := 1.0
	if len(m.ErrorTags) > 0 {
		sum := 0.0
		for _, t := range m.ErrorTags {
			if t.MemoryIntervalFactor > 0 {
				sum += t.MemoryIntervalFactor
			} else {
				sum += 1.0
			}
		}
		factor = sum / float64(len(m.ErrorTags))
	}
	stability := meta.StabilityDays * factor
	if stability < 0.5 {
		stability = 0.5
	}
	anchor := m.CreatedAt
	if m.LastPracticedAt != nil && !m.LastPracticedAt.IsZero() {
		anchor = *m.LastPracticedAt
	} else if m.ConqueredAt != nil && !m.ConqueredAt.IsZero() {
		anchor = *m.ConqueredAt
	}
	elapsedDays := now.Sub(anchor).Hours() / 24.0
	if elapsedDays < 0 {
		elapsedDays = 0
	}
	r := 100.0 * math.Exp(-elapsedDays/stability)
	// Give higher baseline floor for higher memory levels
	floor := 34.0 + float64(m.MemoryLevel)*8.0
	if m.NextReviewAt != nil && now.After(*m.NextReviewAt) {
		floor -= math.Min(18.0, now.Sub(*m.NextReviewAt).Hours()*0.3)
	}
	if r < floor {
		r = floor
	}
	if r < 28.0 {
		r = 28.0
	}
	if r > 99.2 {
		r = 99.2
	}
	return Round1(r)
}

func ComputeNextReviewTime(now time.Time, level int, tags []model.ErrorTag, intervals []int) (time.Time, string) {
	if len(intervals) < 6 {
		intervals = []int{0, 1, 3, 7, 15, 30}
	}
	if level <= 0 {
		return now.Add(8 * time.Hour), "今日立即重练"
	}
	idx := level
	if idx >= len(intervals) {
		idx = len(intervals) - 1
	}
	baseDays := float64(intervals[idx])
	if baseDays <= 0 {
		baseDays = 1
	}
	factor := 1.0
	for _, t := range tags {
		if t.MemoryIntervalFactor > 0 && t.MemoryIntervalFactor < factor {
			factor = t.MemoryIntervalFactor
		}
	}
	hours := baseDays * 24.0 * factor
	if hours < 12 {
		hours = 12
	}
	nextAt := now.Add(time.Duration(hours * float64(time.Hour)))
	daysRounded := int(math.Max(1, math.Round(hours/24.0)))
	var label string
	switch level {
	case 1:
		label = fmt.Sprintf("%d天后复验挑战", daysRounded)
	case 2:
		label = fmt.Sprintf("%d天后首次记忆巩固", daysRounded)
	case 3:
		label = fmt.Sprintf("%d天后中期记忆巩固", daysRounded)
	case 4:
		label = fmt.Sprintf("%d天后深层内化巩固", daysRounded)
	default:
		label = fmt.Sprintf("%d天后考前长效巡检", daysRounded)
	}
	return nextAt, label
}

func (s *CognitiveService) BuildClusterAnalysis(ctx context.Context, userID uint, subject string) (dto.ClusterAnalysisDTO, error) {
	cacheKey := infra.ClusterCacheKey(userID, subject)
	var cached dto.ClusterAnalysisDTO
	if s.Valkey != nil && s.Valkey.GetJSON(ctx, cacheKey, &cached) {
		return cached, nil
	}

	now := time.Now()
	_, targetStreak := s.GetIntervalsDays()

	q := s.DB.Model(&model.Mistake{}).
		Preload("Question").
		Preload("Question.KnowledgePoints").
		Preload("Question.ProneErrorTags").
		Preload("ErrorTags").
		Preload("KnowledgePoints").
		Where("user_id = ?", userID)
	if subject != "" {
		q = q.Where("subject = ?", subject)
	}
	var mistakes []model.Mistake
	if err := q.Order("updated_at DESC").Find(&mistakes).Error; err != nil {
		return dto.ClusterAnalysisDTO{}, err
	}

	// Preload bank question counts for accurate matched_question_count & matched_true_questions
	var allQuestions []model.Question
	qb := s.DB.Model(&model.Question{}).Preload("KnowledgePoints").Preload("ProneErrorTags").Where("is_custom = ?", false)
	if subject != "" {
		qb = qb.Where("subject = ?", subject)
	}
	_ = qb.Find(&allQuestions).Error

	tagBankCount := map[string]int{}
	kpBankCount := map[string]int{}
	subjBankCount := map[string]int{}
	for _, qu := range allQuestions {
		subjBankCount[qu.Subject]++
		for _, et := range qu.ProneErrorTags {
			tagBankCount[et.Code]++
		}
		for _, kp := range qu.KnowledgePoints {
			kpBankCount[kp.Code]++
		}
	}

	// 1. Aggregate ErrorTagClusters
	type tagAgg struct {
		tag           model.ErrorTag
		mistakeCount  int
		unconquered   int
		totalPrac     int
		totalWrong    int
		maxScore      float64
		kpFreq        map[string]int
		subjectsFound map[string]bool
	}
	tagMap := map[string]*tagAgg{}
	totalTagMentions := 0

	for _, m := range mistakes {
		mScore := ComputeMistakePriorityScore(m, now)
		tags := m.ErrorTags
		if len(tags) == 0 && len(m.Question.ProneErrorTags) > 0 {
			tags = m.Question.ProneErrorTags[:1]
		}
		kps := m.KnowledgePoints
		if len(kps) == 0 && len(m.Question.KnowledgePoints) > 0 {
			kps = m.Question.KnowledgePoints
		}
		for _, et := range tags {
			totalTagMentions++
			agg, exists := tagMap[et.Code]
			if !exists {
				agg = &tagAgg{
					tag:           et,
					kpFreq:        map[string]int{},
					subjectsFound: map[string]bool{},
				}
				tagMap[et.Code] = agg
			}
			agg.mistakeCount++
			if m.Status != "conquered" && m.InPriorityQueue {
				agg.unconquered++
			}
			prac := m.PracticeCount
			if prac < 1 {
				prac = 1
			}
			wrong := prac - m.CorrectCount
			if wrong < 0 {
				wrong = 0
			}
			agg.totalPrac += prac
			agg.totalWrong += wrong
			if mScore > agg.maxScore {
				agg.maxScore = mScore
			}
			agg.subjectsFound[m.Subject] = true
			for _, kp := range kps {
				agg.kpFreq[kp.Name]++
			}
		}
	}

	errorClusters := make([]dto.ErrorTagClusterDTO, 0, len(tagMap))
	for _, agg := range tagMap {
		share := 0.0
		if totalTagMentions > 0 {
			share = Round1(float64(agg.mistakeCount) / float64(totalTagMentions) * 100.0)
		}
		errRate := 0.0
		if agg.totalPrac > 0 {
			errRate = Round1(float64(agg.totalWrong) / float64(agg.totalPrac) * 100.0)
		}
		type kv struct {
			name string
			cnt  int
		}
		kpList := make([]kv, 0, len(agg.kpFreq))
		for k, v := range agg.kpFreq {
			kpList = append(kpList, kv{k, v})
		}
		sort.Slice(kpList, func(i, j int) bool {
			if kpList[i].cnt == kpList[j].cnt {
				return kpList[i].name < kpList[j].name
			}
			return kpList[i].cnt > kpList[j].cnt
		})
		topKPs := make([]string, 0, 3)
		for i := 0; i < len(kpList) && i < 3; i++ {
			topKPs = append(topKPs, kpList[i].name)
		}

		pScore := agg.maxScore
		if agg.unconquered > 1 {
			pScore = math.Min(98.5, pScore+float64(agg.unconquered-1)*3.2)
		}
		if agg.unconquered == 0 {
			pScore = Round1(math.Max(18.0, pScore*0.45))
		} else {
			pScore = Round1(pScore)
		}

		matchedCnt := tagBankCount[agg.tag.Code]
		if matchedCnt == 0 {
			matchedCnt = len(allQuestions)
		}

		diagnosis := agg.tag.CoachAdvice
		if len(topKPs) > 0 && diagnosis != "" {
			diagnosis = fmt.Sprintf("高频集中于【%s】：%s", strings.Join(topKPs, "、"), diagnosis)
		} else if diagnosis == "" {
			diagnosis = "建议结合北京真题变式进行专项对比推练，先圈画题干关键限制条件再落笔。"
		}

		errorClusters = append(errorClusters, dto.ErrorTagClusterDTO{
			TagCode:              agg.tag.Code,
			TagName:              agg.tag.Name,
			Color:                agg.tag.Color,
			MistakeCount:         agg.mistakeCount,
			UnconqueredCount:     agg.unconquered,
			SharePercent:         share,
			RecentErrorRate:      errRate,
			PriorityScore:        pScore,
			TopKnowledgePoints:   topKPs,
			CoachDiagnosis:       diagnosis,
			MatchedQuestionCount: matchedCnt,
		})
	}

	sort.Slice(errorClusters, func(i, j int) bool {
		if (errorClusters[i].UnconqueredCount > 0) != (errorClusters[j].UnconqueredCount > 0) {
			return errorClusters[i].UnconqueredCount > 0
		}
		if errorClusters[i].PriorityScore == errorClusters[j].PriorityScore {
			return errorClusters[i].UnconqueredCount > errorClusters[j].UnconqueredCount
		}
		return errorClusters[i].PriorityScore > errorClusters[j].PriorityScore
	})

	// 2. Build Priority Queue (STRICTLY unconquered mistakes in priority queue!) & Conquered Archive
	type pqGroup struct {
		key                string
		subject            string
		kp                 model.KnowledgePoint
		tag                model.ErrorTag
		mistakeIDs         []uint
		minStreak          int
		minMemoryLevel     int
		maxScore           float64
		totalSeverity      int
	}
	pqMap := map[string]*pqGroup{}
	conqueredArchive := make([]dto.MistakeDTO, 0)

	for _, m := range mistakes {
		if m.Status == "conquered" || !m.InPriorityQueue {
			if m.Status == "conquered" {
				conqueredArchive = append(conqueredArchive, ToMistakeDTO(m, now))
			}
			continue
		}

		// Pick primary KnowledgePoint
		kp := model.KnowledgePoint{
			Code:    "GEN_" + m.Subject,
			Subject: m.Subject,
			Chapter: m.Subject + "综合考点",
			Name:    m.Subject + "核心易错考点",
		}
		if len(m.KnowledgePoints) > 0 {
			kp = m.KnowledgePoints[0]
		} else if len(m.Question.KnowledgePoints) > 0 {
			kp = m.Question.KnowledgePoints[0]
		}

		// Pick highest severity_weight ErrorTag on this mistake
		tag := model.ErrorTag{
			Code:           "CONCEPT_CONFUSION",
			Name:           "概念混淆",
			Color:          "#EF4444",
			SeverityWeight: 1.2,
		}
		tags := m.ErrorTags
		if len(tags) == 0 && len(m.Question.ProneErrorTags) > 0 {
			tags = m.Question.ProneErrorTags
		}
		if len(tags) > 0 {
			tag = tags[0]
			for _, candidate := range tags[1:] {
				if candidate.SeverityWeight > tag.SeverityWeight {
					tag = candidate
				}
			}
		}

		cKey := fmt.Sprintf("%s::%s::%s", m.Subject, kp.Code, tag.Code)
		mScore := ComputeMistakePriorityScore(m, now)

		grp, exists := pqMap[cKey]
		if !exists {
			grp = &pqGroup{
				key:            cKey,
				subject:        m.Subject,
				kp:             kp,
				tag:            tag,
				mistakeIDs:     []uint{m.ID},
				minStreak:      m.ConsecutiveCorrect,
				minMemoryLevel: m.MemoryLevel,
				maxScore:       mScore,
				totalSeverity:  m.Severity,
			}
			pqMap[cKey] = grp
		} else {
			grp.mistakeIDs = append(grp.mistakeIDs, m.ID)
			if m.ConsecutiveCorrect < grp.minStreak {
				grp.minStreak = m.ConsecutiveCorrect
			}
			if m.MemoryLevel < grp.minMemoryLevel {
				grp.minMemoryLevel = m.MemoryLevel
			}
			if mScore > grp.maxScore {
				grp.maxScore = mScore
			}
			grp.totalSeverity += m.Severity
		}
	}

	priorityQueue := make([]dto.PriorityQueueItemDTO, 0, len(pqMap))
	for _, grp := range pqMap {
		score := grp.maxScore + float64(len(grp.mistakeIDs)-1)*4.5
		if score > 99.0 {
			score = 99.0
		}
		score = Round1(score)

		needMore := targetStreak - grp.minStreak
		if needMore < 1 {
			needMore = 1
		}
		reason := fmt.Sprintf("待攻克 %d 题 · 高频错因【%s】 · 再连对 %d 次即可复验移出清单",
			len(grp.mistakeIDs), grp.tag.Name, needMore)

		matchedQ := kpBankCount[grp.kp.Code]
		if matchedQ < 2 {
			matchedQ = subjBankCount[grp.subject]
		}
		if matchedQ == 0 {
			matchedQ = 3
		}

		priorityQueue = append(priorityQueue, dto.PriorityQueueItemDTO{
			ClusterKey:            grp.key,
			Subject:               grp.subject,
			KnowledgePointCode:    grp.kp.Code,
			KnowledgePointName:    grp.kp.Name,
			Chapter:               grp.kp.Chapter,
			ErrorTagCode:          grp.tag.Code,
			ErrorTagName:          grp.tag.Name,
			ErrorTagColor:         grp.tag.Color,
			UnconqueredMistakeIDs: grp.mistakeIDs,
			MistakeCount:          len(grp.mistakeIDs),
			ConsecutiveCorrect:    grp.minStreak,
			TargetStreakToConquer: targetStreak,
			MemoryLevel:           grp.minMemoryLevel,
			PriorityScore:         score,
			PriorityReason:        reason,
			MatchedTrueQuestions:  matchedQ,
		})
	}

	sort.Slice(priorityQueue, func(i, j int) bool {
		if priorityQueue[i].PriorityScore == priorityQueue[j].PriorityScore {
			return priorityQueue[i].MistakeCount > priorityQueue[j].MistakeCount
		}
		return priorityQueue[i].PriorityScore > priorityQueue[j].PriorityScore
	})
	for i := range priorityQueue {
		priorityQueue[i].Rank = i + 1
	}

	result := dto.ClusterAnalysisDTO{
		ErrorTagClusters: errorClusters,
		PriorityQueue:    priorityQueue,
		ConqueredArchive: conqueredArchive,
	}
	if s.Valkey != nil {
		_ = s.Valkey.SetJSON(ctx, cacheKey, result, 5*time.Minute)
	}
	return result, nil
}

func (s *CognitiveService) BuildMemoryItemsAndDist(userID uint) ([]dto.MemoryLevelDistDTO, []dto.MemoryItemDTO, []dto.MemoryItemDTO, error) {
	now := time.Now()
	var mistakes []model.Mistake
	if err := s.DB.Model(&model.Mistake{}).
		Preload("Question").
		Preload("Question.KnowledgePoints").
		Preload("ErrorTags").
		Preload("KnowledgePoints").
		Where("user_id = ?", userID).
		Order("next_review_at ASC, updated_at DESC").
		Find(&mistakes).Error; err != nil {
		return nil, nil, nil, err
	}

	counts := make([]int, len(MemoryStages))
	allItems := make([]dto.MemoryItemDTO, 0, len(mistakes))
	dueToday := make([]dto.MemoryItemDTO, 0)
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())

	for _, m := range mistakes {
		lvl := m.MemoryLevel
		if lvl < 0 {
			lvl = 0
		}
		if lvl >= len(MemoryStages) {
			lvl = len(MemoryStages) - 1
		}
		counts[lvl]++
		stage := GetStageMeta(lvl)

		kpCode := "GEN_" + m.Subject
		kpName := m.Subject + "核心考点"
		if len(m.KnowledgePoints) > 0 {
			kpCode = m.KnowledgePoints[0].Code
			kpName = m.KnowledgePoints[0].Name
		} else if len(m.Question.KnowledgePoints) > 0 {
			kpCode = m.Question.KnowledgePoints[0].Code
			kpName = m.Question.KnowledgePoints[0].Name
		}

		tagNames := make([]string, 0, len(m.ErrorTags))
		for _, et := range m.ErrorTags {
			tagNames = append(tagNames, et.Name)
		}

		nextAt := now
		if m.NextReviewAt != nil && !m.NextReviewAt.IsZero() {
			nextAt = *m.NextReviewAt
		}
		isDue := !nextAt.After(endOfToday)
		overdueHours := 0.0
		if now.After(nextAt) {
			overdueHours = Round1(now.Sub(nextAt).Hours())
		}

		item := dto.MemoryItemDTO{
			ID:                 m.ID,
			MistakeID:          m.ID,
			Subject:            m.Subject,
			KnowledgePointCode: kpCode,
			KnowledgePointName: kpName,
			QuestionStem:       m.Question.Stem,
			MemoryLevel:        lvl,
			MemoryLevelName:    stage.Name,
			Status:             m.Status,
			ConsecutiveCorrect: m.ConsecutiveCorrect,
			RetentionEstimate:  EstimateRetention(m, now),
			LastReviewedAt:     FormatTimePtr(m.LastPracticedAt),
			NextReviewAt:       nextAt.Format(time.RFC3339),
			IsDue:              isDue,
			OverdueHours:       overdueHours,
			ErrorTagNames:      tagNames,
		}
		allItems = append(allItems, item)
		if isDue {
			dueToday = append(dueToday, item)
		}
	}

	sort.Slice(dueToday, func(i, j int) bool {
		// Conquered due memory reviews first (protect hard-won L2-L5), then high overdue
		iConq := dueToday[i].Status == "conquered"
		jConq := dueToday[j].Status == "conquered"
		if iConq != jConq {
			return iConq
		}
		return dueToday[i].OverdueHours > dueToday[j].OverdueHours
	})

	dist := make([]dto.MemoryLevelDistDTO, 0, len(MemoryStages))
	for _, st := range MemoryStages {
		dist = append(dist, dto.MemoryLevelDistDTO{
			Level:           st.Level,
			Name:            st.Name,
			CognitiveStage:  st.CognitiveStage,
			IntervalLabel:   st.IntervalLabel,
			RetentionTarget: st.RetentionTarget,
			Description:     st.Description,
			Count:           counts[st.Level],
			Color:           st.Color,
		})
	}
	return dist, allItems, dueToday, nil
}

func (s *CognitiveService) ComputeSubjectMastery(userID uint) []dto.SubjectMasteryDTO {
	subjects := []string{"物理", "数学", "语文"}

	var kps []model.KnowledgePoint
	_ = s.DB.Find(&kps).Error
	kpBySubj := map[string]int{}
	for _, kp := range kps {
		kpBySubj[kp.Subject]++
	}

	var mistakes []model.Mistake
	_ = s.DB.Preload("KnowledgePoints").Where("user_id = ?", userID).Find(&mistakes).Error

	var attempts []model.PracticeAttempt
	_ = s.DB.Where("user_id = ?", userID).Find(&attempts).Error

	out := make([]dto.SubjectMasteryDTO, 0, len(subjects))
	for _, subj := range subjects {
		totalKP := kpBySubj[subj]
		if totalKP == 0 {
			totalKP = 6
		}
		unconqueredKPs := map[string]bool{}
		mistakeCnt := 0
		conqueredCnt := 0
		for _, m := range mistakes {
			if m.Subject != subj {
				continue
			}
			mistakeCnt++
			if m.Status == "conquered" {
				conqueredCnt++
			} else {
				for _, kp := range m.KnowledgePoints {
					unconqueredKPs[kp.Code] = true
				}
				if len(m.KnowledgePoints) == 0 {
					unconqueredKPs[fmt.Sprintf("m_%d", m.ID)] = true
				}
			}
		}

		pracTotal := 0
		pracCorrect := 0
		for _, a := range attempts {
			if a.Subject == subj {
				pracTotal++
				if a.IsCorrect {
					pracCorrect++
				}
			}
		}
		acc := 78.0
		if pracTotal > 0 {
			acc = Round1(float64(pracCorrect) / float64(pracTotal) * 100.0)
		}

		masteredKP := totalKP - len(unconqueredKPs)
		if masteredKP < 0 {
			masteredKP = 0
		}
		// Realistic mastery score blending KP mastery ratio & recent practice accuracy
		kpRatio := float64(masteredKP) / float64(totalKP) * 100.0
		masteryScore := int(math.Round(kpRatio*0.55 + acc*0.45))
		if masteryScore > 98 {
			masteryScore = 98
		}
		if masteryScore < 35 {
			masteryScore = 35
		}

		out = append(out, dto.SubjectMasteryDTO{
			Subject:      subj,
			TotalKP:      totalKP,
			MasteredKP:   masteredKP,
			MistakeCount: mistakeCnt,
			Accuracy:     acc,
			MasteryScore: masteryScore,
		})
	}
	return out
}

func (s *CognitiveService) BuildMemoryOverview(ctx context.Context, userID uint, forceLLM bool) (dto.MemoryOverviewDTO, error) {
	now := time.Now()
	levels, allItems, dueToday, err := s.BuildMemoryItemsAndDist(userID)
	if err != nil {
		return dto.MemoryOverviewDTO{}, err
	}

	// Build upcoming 7 days schedule
	dayLabels := []string{"今天", "明天", "后天"}
	weekdays := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	upcoming := make([]dto.UpcomingDayDTO, 0, 7)
	startToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	for d := 0; d < 7; d++ {
		dayStart := startToday.AddDate(0, 0, d)
		dayEnd := dayStart.Add(24*time.Hour - time.Nanosecond)
		cnt := 0
		for _, item := range allItems {
			t, parseErr := time.Parse(time.RFC3339, item.NextReviewAt)
			if parseErr != nil {
				continue
			}
			if d == 0 {
				if !t.After(dayEnd) {
					cnt++
				}
			} else if !t.Before(dayStart) && !t.After(dayEnd) {
				cnt++
			}
		}
		lbl := weekdays[int(dayStart.Weekday())]
		if d < len(dayLabels) {
			lbl = dayLabels[d]
		}
		upcoming = append(upcoming, dto.UpcomingDayDTO{
			Date:  dayStart.Format("01-02"),
			Label: lbl,
			Count: cnt,
		})
	}

	curve := []dto.ForgettingCurvePointDTO{
		{Day: 0, Label: "初学当天", RawEbbinghaus: 100.0, StudyflowConsolidated: 100.0},
		{Day: 1, Label: "第1天(L1复验)", RawEbbinghaus: 33.7, StudyflowConsolidated: 92.0},
		{Day: 2, Label: "第2天", RawEbbinghaus: 27.8, StudyflowConsolidated: 88.5},
		{Day: 3, Label: "第3天(L2巩固)", RawEbbinghaus: 25.4, StudyflowConsolidated: 94.5},
		{Day: 7, Label: "第7天(L3稳固)", RawEbbinghaus: 21.1, StudyflowConsolidated: 94.0},
		{Day: 15, Label: "第15天(L4内化)", RawEbbinghaus: 17.5, StudyflowConsolidated: 96.0},
		{Day: 30, Label: "第30天(L5大师)", RawEbbinghaus: 14.2, StudyflowConsolidated: 97.4},
	}

	advice := s.GenerateAIScheduleAdvice(ctx, userID, allItems, dueToday, forceLLM)

	return dto.MemoryOverviewDTO{
		Levels:           levels,
		DueToday:         dueToday,
		Upcoming7Days:    upcoming,
		ForgettingCurve:  curve,
		AIScheduleAdvice: advice,
	}, nil
}

func (s *CognitiveService) GenerateAIScheduleAdvice(ctx context.Context, userID uint, allItems, dueToday []dto.MemoryItemDTO, tryLLM bool) dto.AIScheduleAdviceDTO {
	avgRetention := 89.5
	if len(allItems) > 0 {
		sum := 0.0
		for _, it := range allItems {
			sum += it.RetentionEstimate
		}
		avgRetention = Round1(sum / float64(len(allItems)))
	}

	recMinutes := len(dueToday) * 3
	if recMinutes < 6 {
		recMinutes = 8
	}
	if recMinutes > 25 {
		recMinutes = 25
	}

	strategies := []dto.ErrorTagMemoryStrategyDTO{
		{
			TagCode:   "MEMORY_DECAY",
			TagName:   "记忆遗忘（古诗文情景默写 / 物理常数规律）",
			Intervals: "12小时 → 2天 → 5天 → 12天 → 25天",
			Method:    "采用闭卷主动提取（Active Recall）短时高频抽测，前72小时加密复现跨越艾宾浩斯初期断崖。",
		},
		{
			TagCode:   "CONCEPT_CONFUSION",
			TagName:   "概念混淆（凸透镜动态光路 / 分式增根与无解边界）",
			Intervals: "1天 → 3天 → 7天 → 14天 → 30天",
			Method:    "严禁原题死记ABCD选项，每次巩固必须使用北京各区同类变式真题做正反边界对比辨析。",
		},
		{
			TagCode:   "MISREAD_CONDITION",
			TagName:   "审题漏条件（隐藏取值范围 / 单位换算陷阱）",
			Intervals: "1天 → 4天 → 10天 → 21天",
			Method:    "做题前强制圈画‘不正确/除外/分母不为0/焦点内外’等题干限定词，养成条件反射。",
		},
		{
			TagCode:   "INCOMPLETE_STEPS",
			TagName:   "步骤漏解 / 计算粗心（分式方程漏验根 / 移项变号）",
			Intervals: "2天 → 6天 → 15天 → 30天",
			Method:    "间隔可适度放宽，但每次复验必须在草稿纸规范书写完整步骤并强制执行最后一步验根。",
		},
	}

	personalRecs := make([]string, 0, 4)
	if len(dueToday) > 0 {
		personalRecs = append(personalRecs,
			fmt.Sprintf("你今天共有 %d 个知识点到达记忆临界点，建议先花 %d 分钟完成【今日到期记忆抽查】，把来之不易的攻克成果牢牢锁住！", len(dueToday), recMinutes))
		first := dueToday[0]
		personalRecs = append(personalRecs,
			fmt.Sprintf("重点保鲜：【%s · %s】当前处于 %s（预估留存率 %.1f%%），现在完成 1 道变式提取练习即可跃升至下一记忆等级，留存率提升至 95%%+！",
				first.Subject, first.KnowledgePointName, first.MemoryLevelName, first.RetentionEstimate))
	} else {
		personalRecs = append(personalRecs,
			"太棒了！今日到期巩固任务已全部清零，你的大脑突触固结节奏非常理想，现在可以去【优先练习清单】向新的未攻克错题发起冲击！")
	}

	l2Plus := 0
	l1Count := 0
	for _, it := range allItems {
		if it.MemoryLevel >= 2 {
			l2Plus++
		} else if it.MemoryLevel == 1 {
			l1Count++
		}
	}
	if l1Count > 0 {
		personalRecs = append(personalRecs,
			fmt.Sprintf("你有 %d 道处于【L1 初步唤醒期】的错题只差最后 1 次正确复验就能彻底移出优先清单，今天趁热打铁拿下它们吧！", l1Count))
	}
	if l2Plus > 0 {
		personalRecs = append(personalRecs,
			fmt.Sprintf("已有 %d 个核心考点进入 L2–L5 长效巩固轨道，建议每晚睡前花 2 分钟浏览知识点巩固微卡，利用睡眠海马体回放效应事半功倍。", l2Plus))
	}

	st := s.GetOrInitSettings()
	engineMode := "AI认知记忆规划引擎 (Ebbinghaus × FSRS 启发式双驱)"

	// Optional real Dual-Protocol (OpenAI / Anthropic) LLM enhancement if configured
	if tryLLM && st.AIEnabled && strings.TrimSpace(st.AIAPIKey) != "" {
		var llmTip string
		if strings.EqualFold(strings.TrimSpace(st.AIProvider), "anthropic") {
			llmTip = s.callAnthropicAdvisor(ctx, st, len(allItems), len(dueToday), avgRetention)
		} else {
			llmTip = s.callOpenAICompatibleAdvisor(ctx, st, len(allItems), len(dueToday), avgRetention)
		}
		if llmTip != "" {
			engineMode = fmt.Sprintf("AI大模型认知顾问 (%s/%s × FSRS)", strings.ToUpper(st.AIProvider), st.AIModel)
			personalRecs = append([]string{llmTip}, personalRecs...)
		}
	}

	return dto.AIScheduleAdviceDTO{
		EngineMode:              engineMode,
		EstimatedRetention:      avgRetention,
		DailyRecommendedMinutes: recMinutes,
		ScientificRationale:     "人类工作记忆在初学后 24 小时内会遗忘约 66%（艾宾浩斯陡降区），但经过第 1、3、7、15、30 天的五轮间隔主动检索提取（Testing Effect & Spaced Retrieval），海马体短期记忆痕迹将完成向大脑新皮层的长效突触固结，抗遗忘半衰期延长 30 倍以上。",
		StrategiesByErrorTag:    strategies,
		PersonalRecommendations: personalRecs,
	}
}

func normalizeOpenAIURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "https://api.openai.com/v1/chat/completions"
	}
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") || strings.HasSuffix(base, "/compatible-mode/v1") || strings.HasSuffix(base, "/v1beta/openai") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func normalizeAnthropicURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "https://api.anthropic.com/v1/messages"
	}
	if strings.HasSuffix(base, "/messages") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/messages"
	}
	return base + "/v1/messages"
}

func (s *CognitiveService) callOpenAICompatibleAdvisor(ctx context.Context, st model.SystemSetting, totalItems, dueCount int, retention float64) string {
	endpoint := normalizeOpenAIURL(st.AIBaseURL)
	reqBody := map[string]any{
		"model": st.AIModel,
		"messages": []map[string]string{
			{"role": "system", "content": "你是一位温暖鼓励型的初中认知记忆科学导师，请用一句话（60字以内）给初二学生给出今日错题记忆巩固建议。"},
			{"role": "user", "content": fmt.Sprintf("学生当前错题库共%d题，今日到期需巩固%d题，当前平均记忆留存率%.1f%%，主攻初二物理透镜、数学分式与语文古诗文。", totalItems, dueCount, retention)},
		},
		"max_tokens":  240,
		"temperature": 0.7,
	}
	b, _ := json.Marshal(reqBody)
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(st.AIAPIKey))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &parsed) == nil && len(parsed.Choices) > 0 {
		return strings.TrimSpace(parsed.Choices[0].Message.Content)
	}
	return ""
}

func (s *CognitiveService) callAnthropicAdvisor(ctx context.Context, st model.SystemSetting, totalItems, dueCount int, retention float64) string {
	endpoint := normalizeAnthropicURL(st.AIBaseURL)
	modelName := strings.TrimSpace(st.AIModel)
	if modelName == "" {
		modelName = "claude-sonnet-4-5-20250929"
	}
	reqBody := map[string]any{
		"model":      modelName,
		"system":     "你是一位温暖鼓励型的初中认知记忆科学导师，请用一句话（60字以内）给初二学生给出今日错题记忆巩固建议。",
		"max_tokens": 160,
		"messages": []map[string]string{
			{"role": "user", "content": fmt.Sprintf("学生当前错题库共%d题，今日到期需巩固%d题，当前平均记忆留存率%.1f%%，主攻初二物理透镜、数学分式与语文古诗文。", totalItems, dueCount, retention)},
		},
		"temperature": 0.5,
	}
	b, _ := json.Marshal(reqBody)
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return ""
	}
	apiKey := strings.TrimSpace(st.AIAPIKey)
	ver := strings.TrimSpace(st.AIAnthropicVersion)
	if ver == "" {
		ver = "2023-06-01"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", ver)
	req.Header.Set("x-api-key", apiKey)
	if strings.EqualFold(strings.TrimSpace(st.AIAuthMode), "bearer") {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		for _, blk := range parsed.Content {
			if blk.Type == "text" && strings.TrimSpace(blk.Text) != "" {
				return strings.TrimSpace(blk.Text)
			}
		}
	}
	return ""
}
