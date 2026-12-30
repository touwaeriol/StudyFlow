package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"gorm.io/gorm"
)

type GeneratePracticeReq struct {
	Mode               string `json:"mode"`
	Subject            string `json:"subject"`
	ErrorTagCode       string `json:"error_tag_code"`
	KnowledgePointCode string `json:"knowledge_point_code"`
	MistakeID          uint   `json:"mistake_id"`
	PaperID            uint   `json:"paper_id"`
	Count              int    `json:"count"`
}

type SubmitPracticeItemReq struct {
	SessionID             string   `json:"session_id"`
	QuestionID            uint     `json:"question_id"`
	UserAnswer            string   `json:"user_answer"`
	SelfAssessedCorrect   *bool    `json:"self_assessed_correct"`
	TimeSpentSec          int      `json:"time_spent_sec"`
	MistakeID             uint     `json:"mistake_id"`
	BackfillErrorTagCodes []string `json:"backfill_error_tag_codes"`
	WhyWrong              string   `json:"why_wrong"`
}

func newSessionID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("ps_%d_%s", time.Now().Unix(), hex.EncodeToString(b))
}

func (s *CognitiveService) GeneratePracticeSession(ctx context.Context, userID uint, req GeneratePracticeReq) (dto.PracticeSessionDTO, error) {
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = "priority_cluster"
	}
	count := req.Count
	if count <= 0 {
		count = 5
	}
	if count > 20 {
		count = 20
	}

	targetSubject := strings.TrimSpace(req.Subject)
	targetKPCode := strings.TrimSpace(req.KnowledgePointCode)
	targetTagCode := strings.TrimSpace(req.ErrorTagCode)
	targetDiff := 3
	var anchorMistake *model.Mistake

	if req.MistakeID > 0 {
		var m model.Mistake
		if err := s.DB.Preload("Question").Preload("KnowledgePoints").Preload("ErrorTags").
			Where("id = ? AND user_id = ?", req.MistakeID, userID).First(&m).Error; err == nil {
			anchorMistake = &m
			if targetSubject == "" {
				targetSubject = m.Subject
			}
			if targetKPCode == "" && len(m.KnowledgePoints) > 0 {
				targetKPCode = m.KnowledgePoints[0].Code
			}
			if targetTagCode == "" && len(m.ErrorTags) > 0 {
				targetTagCode = m.ErrorTags[0].Code
			}
			if m.Question.Difficulty > 0 {
				targetDiff = m.Question.Difficulty
			}
		}
	}

	// Paper drill mode: pull directly from paper if paper_id > 0
	if mode == "paper_drill" && req.PaperID > 0 {
		var paper model.ExamPaper
		_ = s.DB.First(&paper, req.PaperID).Error
		var pQuestions []model.Question
		_ = s.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").
			Where("paper_id = ?", req.PaperID).Order("id ASC").Find(&pQuestions).Error
		if len(pQuestions) > 0 {
			if req.Count <= 0 || req.Count > len(pQuestions) {
				count = len(pQuestions)
				if count > 20 {
					count = 20
				}
			}
			qDTOs := make([]dto.QuestionDTO, 0, count)
			qIDs := make([]uint, 0, count)
			for i := 0; i < len(pQuestions) && i < count; i++ {
				reason := fmt.Sprintf("套卷实战演练 · %s", paper.Title)
				qDTOs = append(qDTOs, ToQuestionDTO(pQuestions[i], reason))
				qIDs = append(qIDs, pQuestions[i].ID)
			}
			title := fmt.Sprintf("套卷实战：%s", paper.Title)
			banner := fmt.Sprintf("已载入《%s》共 %d 道北京初二真题，答错题目将自动同步至错题本并匹配记忆巩固计划。", paper.Title, len(qDTOs))
			return s.persistSession(ctx, userID, mode, paper.Subject, title, banner, qIDs, qDTOs)
		}
	}

	// Memory review mode without single mistake_id: pull due_today items
	dueKPSet := map[string]bool{}
	dueQIDSet := map[uint]bool{}
	if mode == "memory_review" && anchorMistake == nil {
		_, _, dueToday, _ := s.BuildMemoryItemsAndDist(userID)
		for _, d := range dueToday {
			if targetSubject != "" && d.Subject != targetSubject {
				continue
			}
			dueKPSet[d.KnowledgePointCode] = true
			if targetSubject == "" {
				targetSubject = d.Subject
			}
		}
		var dueMistakes []model.Mistake
		_ = s.DB.Where("user_id = ?", userID).Find(&dueMistakes).Error
		now := time.Now()
		endToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
		for _, dm := range dueMistakes {
			if dm.NextReviewAt == nil || !dm.NextReviewAt.After(endToday) {
				dueQIDSet[dm.QuestionID] = true
			}
		}
	}

	// Priority cluster fallback: auto-inspect top priority queue item if unspecified
	if (mode == "priority_cluster" || mode == "reverify") && targetKPCode == "" && targetTagCode == "" && anchorMistake == nil {
		analysis, err := s.BuildClusterAnalysis(ctx, userID, targetSubject)
		if err == nil && len(analysis.PriorityQueue) > 0 {
			top := analysis.PriorityQueue[0]
			targetSubject = top.Subject
			targetKPCode = top.KnowledgePointCode
			targetTagCode = top.ErrorTagCode
		}
	}

	// Recent right question IDs so we prefer fresh unmastered questions
	var recentRight []model.PracticeAttempt
	_ = s.DB.Where("user_id = ? AND is_correct = ? AND created_at >= ?",
		userID, true, time.Now().Add(-72*time.Hour)).Find(&recentRight).Error
	recentRightMap := map[uint]bool{}
	for _, a := range recentRight {
		recentRightMap[a.QuestionID] = true
	}

	// Load candidate questions
	var candidates []model.Question
	qb := s.DB.Preload("KnowledgePoints").Preload("ProneErrorTags")
	if targetSubject != "" {
		qb = qb.Where("subject = ?", targetSubject)
	}
	_ = qb.Find(&candidates).Error
	if len(candidates) == 0 {
		// Widen to all subjects so we never return empty if bank has questions
		_ = s.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").Find(&candidates).Error
	}

	// Lookup display names for KP and Tag
	kpDisplayName := targetKPCode
	var kpObj model.KnowledgePoint
	if targetKPCode != "" && s.DB.Where("code = ?", targetKPCode).First(&kpObj).Error == nil {
		kpDisplayName = kpObj.Name
		if targetSubject == "" {
			targetSubject = kpObj.Subject
		}
	}
	tagDisplayName := targetTagCode
	var tagObj model.ErrorTag
	if targetTagCode != "" && s.DB.Where("code = ?", targetTagCode).First(&tagObj).Error == nil {
		tagDisplayName = tagObj.Name
	}

	type scoredCandidate struct {
		q      model.Question
		score  int
		reason string
	}
	scored := make([]scoredCandidate, 0, len(candidates))

	for _, c := range candidates {
		// Skip unrelated custom questions unless directly linked to anchorMistake
		if c.IsCustom && (anchorMistake == nil || anchorMistake.QuestionID != c.ID) {
			continue
		}
		sc := 0
		reasons := make([]string, 0, 3)

		hasKP := false
		matchedKPName := ""
		for _, kp := range c.KnowledgePoints {
			if targetKPCode != "" && kp.Code == targetKPCode {
				hasKP = true
				matchedKPName = kp.Name
			} else if dueKPSet[kp.Code] {
				hasKP = true
				matchedKPName = kp.Name
			}
		}
		if hasKP {
			sc += 55
			reasons = append(reasons, fmt.Sprintf("同考点【%s】", matchedKPName))
		}

		hasTag := false
		matchedTagName := ""
		for _, et := range c.ProneErrorTags {
			if targetTagCode != "" && et.Code == targetTagCode {
				hasTag = true
				matchedTagName = et.Name
				break
			}
		}
		if hasTag {
			sc += 35
			reasons = append(reasons, fmt.Sprintf("针对高频错因【%s】", matchedTagName))
		}

		if targetSubject != "" && c.Subject == targetSubject {
			sc += 15
		}

		if int(math.Abs(float64(c.Difficulty-targetDiff))) <= 1 {
			sc += 10
		}

		if !recentRightMap[c.ID] {
			sc += 10
		}

		if dueQIDSet[c.ID] {
			sc += 30
			reasons = append(reasons, "今日到期记忆提取点")
		}

		if anchorMistake != nil && anchorMistake.QuestionID == c.ID {
			if mode == "reverify" || mode == "memory_review" {
				sc += 40
				reasons = append(reasons, "原错题核心复验")
			} else if mode == "mistake_similar" {
				// Prefer sibling variant questions first, keep original as fallback
				sc -= 12
			}
		}

		if len(reasons) == 0 {
			if len(c.KnowledgePoints) > 0 {
				reasons = append(reasons, fmt.Sprintf("%s核心考点【%s】巩固真题", c.Subject, c.KnowledgePoints[0].Name))
			} else {
				reasons = append(reasons, fmt.Sprintf("北京初二%s精选真题", c.Subject))
			}
		} else if c.SourcePaperTitle != "" {
			reasons = append(reasons, "北京真题变式")
		}

		scored = append(scored, scoredCandidate{
			q:      c,
			score:  sc,
			reason: strings.Join(reasons, " · "),
		})
	}

	// If targetSubject had < count items and other subjects exist, widen gracefully if needed
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].q.ID < scored[j].q.ID
		}
		return scored[i].score > scored[j].score
	})

	if len(scored) > count {
		scored = scored[:count]
	}

	qDTOs := make([]dto.QuestionDTO, 0, len(scored))
	qIDs := make([]uint, 0, len(scored))
	for _, item := range scored {
		qDTOs = append(qDTOs, ToQuestionDTO(item.q, item.reason))
		qIDs = append(qIDs, item.q.ID)
	}

	_, streakToConquer := s.GetIntervalsDays()
	title, banner := buildSessionHeader(mode, targetSubject, kpDisplayName, tagDisplayName, len(qDTOs), streakToConquer)
	return s.persistSession(ctx, userID, mode, targetSubject, title, banner, qIDs, qDTOs)
}

func buildSessionHeader(mode, subject, kpName, tagName string, count, streak int) (string, string) {
	switch mode {
	case "reverify":
		if kpName != "" {
			return fmt.Sprintf("攻克复验挑战：%s", kpName),
				fmt.Sprintf("已为你精选 %d 道【%s】复验真题，答对通过复验后该错题将正式标记为【已攻克】，移出优先练习清单并进入 L2–L5 记忆巩固计划！", count, kpName)
		}
		return "错题攻克复验挑战",
			fmt.Sprintf("完成 %d 道复验挑战题，检验你是否真正吃透错因本质，达标即刻移出优先练习清单！", count)
	case "memory_review":
		return "艾宾浩斯×FSRS 到期记忆保鲜抽查",
			fmt.Sprintf("今日共有 %d 道处于遗忘临界点的记忆巩固题，现在完成主动检索提取，记忆留存率将跃升至 95%%+ 并晋升下一记忆等级！", count)
	case "error_tag":
		if tagName != "" {
			return fmt.Sprintf("高频错因专项破壁：【%s】", tagName),
				fmt.Sprintf("系统已从北京初二真题库为你匹配 %d 道易触发【%s】陷阱的典型真题，练完即时回填掌握度！", count, tagName)
		}
		return "高频错因专项推练", "按错因聚类精准匹配北京各区期中期末真题，彻底打破同类失分惯性。"
	case "mistake_similar":
		if kpName != "" {
			return fmt.Sprintf("举一反三同类变式练：%s", kpName),
				fmt.Sprintf("围绕错题关联考点【%s】智能推荐 %d 道北京真题变式，避免死记原题答案，真正掌握迁移能力。", kpName, count)
		}
		return "错题同类变式举一反三", "基于错题知识点与易错标签精准匹配同类真题变式。"
	default: // priority_cluster
		if kpName != "" && tagName != "" {
			return fmt.Sprintf("优先清单定向攻克：%s × %s", kpName, tagName),
				fmt.Sprintf("系统已从北京初二真题库精准匹配 %d 道针对【%s】陷阱的同类真题，累计连对 %d 次即可触发复验攻克并移出优先清单！", count, tagName, streak)
		}
		if subject != "" {
			return fmt.Sprintf("%s优先清单智能推练", subject),
				fmt.Sprintf("按综合优先级为你精选 %d 道%s高频易错真题，答对自动提升记忆等级与经验值！", count, subject)
		}
		return "优先练习清单定向推练",
			fmt.Sprintf("已按综合优先级匹配 %d 道核心真题，连对 %d 次即可复验攻克！", count, streak)
	}
}

func (s *CognitiveService) persistSession(ctx context.Context, userID uint, mode, subject, title, banner string, qIDs []uint, qDTOs []dto.QuestionDTO) (dto.PracticeSessionDTO, error) {
	sid := newSessionID()
	snapBytes, _ := json.Marshal(qDTOs)
	sess := model.PracticeSession{
		SessionID:             sid,
		UserID:                userID,
		Mode:                  mode,
		Subject:               subject,
		Title:                 title,
		ReasonBanner:          banner,
		QuestionIDsJSON:       model.EncodeUintSlice(qIDs),
		QuestionsSnapshotJSON: string(snapBytes),
		TotalQuestions:        len(qDTOs),
	}
	if err := s.DB.Create(&sess).Error; err != nil {
		return dto.PracticeSessionDTO{}, err
	}
	out := dto.PracticeSessionDTO{
		SessionID:    sid,
		Mode:         mode,
		Title:        title,
		ReasonBanner: banner,
		Questions:    qDTOs,
	}
	if s.Valkey != nil {
		_ = s.Valkey.SetJSON(ctx, infra.SessionCacheKey(sid), out, 2*time.Hour)
	}
	return out, nil
}

func GradeAnswer(q model.Question, userAnswer string, selfAssessed *bool) (isCorrect bool, needsSelfAssess bool) {
	if selfAssessed != nil {
		return *selfAssessed, false
	}
	ua := strings.TrimSpace(userAnswer)
	sa := strings.TrimSpace(q.Answer)
	if ua == "" {
		return false, false
	}

	switch q.QuestionType {
	case "single_choice":
		uOpt := extractSingleChoiceLetter(ua)
		sOpt := extractSingleChoiceLetter(sa)
		if sOpt != "" && len(sOpt) == 1 {
			return strings.EqualFold(uOpt, sOpt), false
		}
		return strings.EqualFold(normalizeAnswerText(ua), normalizeAnswerText(sa)), false

	case "multi_choice":
		uLetters := extractSortedChoiceLetters(ua)
		sLetters := extractSortedChoiceLetters(sa)
		if sLetters != "" {
			return uLetters == sLetters, false
		}
		return strings.EqualFold(normalizeAnswerText(ua), normalizeAnswerText(sa)), false

	case "fill_blank":
		if strings.EqualFold(normalizeAnswerText(ua), normalizeAnswerText(sa)) {
			return true, false
		}
		// Also check stripped punctuation match (e.g. multi-blank separated by spaces vs semicolons)
		if stripAllPunctAndSpace(ua) != "" && strings.EqualFold(stripAllPunctAndSpace(ua), stripAllPunctAndSpace(sa)) {
			return true, false
		}
		return false, false

	default: // short_answer
		if strings.EqualFold(normalizeAnswerText(ua), normalizeAnswerText(sa)) {
			return true, false
		}
		if stripAllPunctAndSpace(ua) != "" && strings.EqualFold(stripAllPunctAndSpace(ua), stripAllPunctAndSpace(sa)) {
			return true, false
		}
		// Check key segment overlap >= 60%
		if computeKeyTermOverlap(ua, sa) >= 0.60 {
			return true, false
		}
		return false, true
	}
}

func extractSingleChoiceLetter(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r := rune(s[0])
	upper := unicode.ToUpper(r)
	if upper >= 'A' && upper <= 'G' {
		if len(s) == 1 {
			return string(upper)
		}
		rest := s[1:]
		if strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "、") || strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "．") {
			return string(upper)
		}
	}
	return strings.ToUpper(s)
}

func extractSortedChoiceLetters(s string) string {
	seen := map[rune]bool{}
	letters := make([]rune, 0, 4)
	for _, r := range strings.ToUpper(s) {
		if r >= 'A' && r <= 'G' && !seen[r] {
			seen[r] = true
			letters = append(letters, r)
		}
	}
	sort.Slice(letters, func(i, j int) bool { return letters[i] < letters[j] })
	return string(letters)
}

func normalizeAnswerText(s string) string {
	replacer := strings.NewReplacer(
		"（", "(", "）", ")",
		"，", ",", "；", ";",
		"：", ":", "。", ".",
		"　", " ", "\n", " ", "\r", " ", "\t", " ",
	)
	s = replacer.Replace(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}

func stripAllPunctAndSpace(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '+' || r == '/' || r == '=' {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func computeKeyTermOverlap(userAns, stdAns string) float64 {
	clean := func(s string) []rune {
		var out []rune
		for _, r := range strings.ToLower(s) {
			if unicode.IsPunct(r) || unicode.IsSpace(r) || strings.ContainsRune("，。；：、（）()[]{}\n\r“”‘’\"'的了着是在有和与及", r) {
				continue
			}
			out = append(out, r)
		}
		return out
	}
	stdRunes := clean(stdAns)
	usrRunes := clean(userAns)
	if len(stdRunes) == 0 || len(usrRunes) == 0 {
		return 0
	}
	if len(stdRunes) == 1 {
		for _, ur := range usrRunes {
			if ur == stdRunes[0] {
				return 1.0
			}
		}
		return 0
	}
	usrBigrams := make(map[string]bool, len(usrRunes))
	for i := 0; i < len(usrRunes)-1; i++ {
		usrBigrams[string(usrRunes[i:i+2])] = true
	}
	total := len(stdRunes) - 1
	hit := 0
	for i := 0; i < total; i++ {
		if usrBigrams[string(stdRunes[i:i+2])] {
			hit++
		}
	}
	return float64(hit) / float64(total)
}

func (s *CognitiveService) SubmitPracticeItem(ctx context.Context, userID uint, req SubmitPracticeItemReq) (dto.PracticeSubmitResultDTO, error) {
	var q model.Question
	if err := s.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").First(&q, req.QuestionID).Error; err != nil {
		return dto.PracticeSubmitResultDTO{}, fmt.Errorf("未找到对应题目 (id=%d)", req.QuestionID)
	}

	var sess model.PracticeSession
	sessionMode := "priority_cluster"
	hasSession := false
	if req.SessionID != "" {
		if err := s.DB.Where("session_id = ? AND user_id = ?", req.SessionID, userID).First(&sess).Error; err == nil {
			hasSession = true
			sessionMode = sess.Mode
		}
	}

	isCorrect, needsSelfAssess := GradeAnswer(q, req.UserAnswer, req.SelfAssessedCorrect)
	now := time.Now()
	intervals, streakToConquer := s.GetIntervalsDays()

	// Check if this is a self-assessment override on an existing attempt in the same session
	var existingAttempt model.PracticeAttempt
	isResubmitOverride := false
	if req.SessionID != "" && req.SelfAssessedCorrect != nil {
		if err := s.DB.Where("session_id = ? AND user_id = ? AND question_id = ?",
			req.SessionID, userID, q.ID).Order("id DESC").First(&existingAttempt).Error; err == nil {
			isResubmitOverride = true
		}
	}

	// Primary knowledge point metadata for consolidation card & mastery delta
	primaryKP := model.KnowledgePoint{
		Code:       "GEN_" + q.Subject,
		Subject:    q.Subject,
		Name:       q.Subject + "核心考点",
		FormulaTip: q.ConsolidationTip,
		PitfallTip: "做题时先圈画关键隐含条件，规范草稿书写与逆向验算。",
	}
	if len(q.KnowledgePoints) > 0 {
		primaryKP = q.KnowledgePoints[0]
	}
	consolidationCard := dto.ConsolidationCardDTO{
		KnowledgeName: primaryKP.Name,
		FormulaTip:    firstNonEmpty(primaryKP.FormulaTip, q.ConsolidationTip, "紧扣核心定义与公式适用条件进行推导。"),
		PitfallTip:    firstNonEmpty(q.ConsolidationTip, primaryKP.PitfallTip, "警惕偷换概念与临界取值范围陷阱！"),
	}

	// Locate matching student Mistake for backfill
	var targetMistake *model.Mistake
	if req.MistakeID > 0 {
		var m model.Mistake
		if err := s.DB.Preload("ErrorTags").Preload("KnowledgePoints").
			Where("id = ? AND user_id = ?", req.MistakeID, userID).First(&m).Error; err == nil {
			targetMistake = &m
		}
	}
	if targetMistake == nil {
		var m model.Mistake
		if err := s.DB.Preload("ErrorTags").Preload("KnowledgePoints").
			Where("user_id = ? AND question_id = ?", userID, q.ID).First(&m).Error; err == nil {
			targetMistake = &m
		}
	}
	if targetMistake == nil && len(q.KnowledgePoints) > 0 {
		// Find unconquered (or due conquered in memory_review) mistake sharing primary KP
		var kpMistakes []model.Mistake
		_ = s.DB.Preload("ErrorTags").Preload("KnowledgePoints").
			Where("user_id = ? AND subject = ?", userID, q.Subject).
			Order("status DESC, updated_at DESC").Find(&kpMistakes).Error
		for i := range kpMistakes {
			for _, mkp := range kpMistakes[i].KnowledgePoints {
				if mkp.Code == primaryKP.Code {
					if kpMistakes[i].Status != "conquered" || sessionMode == "memory_review" || isCorrect {
						targetMistake = &kpMistakes[i]
						break
					}
				}
			}
			if targetMistake != nil {
				break
			}
		}
	}

	masteryDelta := dto.MasteryDeltaDTO{
		KnowledgePointCode: primaryKP.Code,
		OldLevel:           0,
		NewLevel:           1,
		NextReviewAt:       now.Add(24 * time.Hour).Format(time.RFC3339),
		NextIntervalLabel:  "1天后巩固复验",
	}
	var autoRecordedMistakeID uint = 0
	xpDelta := 0
	conqueredNow := false
	var encouragement dto.EncouragementDTO

	if isCorrect {
		xpDelta = 25
		if targetMistake != nil {
			m := targetMistake
			oldLevel := m.MemoryLevel
			wasInQueue := m.InPriorityQueue && m.Status != "conquered"

			if !isResubmitOverride {
				m.PracticeCount++
			}
			m.CorrectCount++
			m.ConsecutiveCorrect++
			m.LastPracticedAt = &now

			newLevel := oldLevel
			if m.Status != "conquered" {
				if m.ConsecutiveCorrect >= streakToConquer || sessionMode == "reverify" {
					if oldLevel < 2 {
						newLevel = 2
					} else {
						newLevel = oldLevel + 1
					}
					m.Status = "conquered"
					m.InPriorityQueue = false
					m.ConqueredAt = &now
					conqueredNow = true
					xpDelta = 35
				} else {
					if oldLevel < 1 {
						newLevel = 1
					}
					m.Status = "unconquered"
					m.InPriorityQueue = true
				}
			} else {
				// Already conquered L2..L5 -> advance toward L5!
				if oldLevel < 5 {
					newLevel = oldLevel + 1
				} else {
					newLevel = 5
				}
			}
			if newLevel > 5 {
				newLevel = 5
			}
			m.MemoryLevel = newLevel

			nextAt, nextLabel := ComputeNextReviewTime(now, m.MemoryLevel, m.ErrorTags, intervals)
			m.NextReviewAt = &nextAt
			m.PriorityScore = ComputeMistakePriorityScore(*m, now)
			_ = s.DB.Save(m).Error

			masteryDelta = dto.MasteryDeltaDTO{
				KnowledgePointCode:  primaryKP.Code,
				OldLevel:            oldLevel,
				NewLevel:            m.MemoryLevel,
				ConqueredNow:        conqueredNow,
				ExitedPriorityQueue: conqueredNow && wasInQueue,
				RelapsedToPriority:  false,
				NextReviewAt:        nextAt.Format(time.RFC3339),
				NextIntervalLabel:   nextLabel,
			}

			tagHint := "核心易错陷阱"
			if len(m.ErrorTags) > 0 {
				tagHint = "【" + m.ErrorTags[0].Name + "】陷阱"
			} else if len(q.ProneErrorTags) > 0 {
				tagHint = "【" + q.ProneErrorTags[0].Name + "】陷阱"
			}

			if conqueredNow {
				encouragement = dto.EncouragementDTO{
					Tone:     "milestone",
					Badge:    fmt.Sprintf("🏆 复验攻克 · 晋升 L%d +%d XP", m.MemoryLevel, xpDelta),
					Headline: fmt.Sprintf("太棒了！正式攻克【%s】！", primaryKP.Name),
					Message:  fmt.Sprintf("你已精准避开%s，连续答对达标！该错题已移出优先练习清单，正式转入 %s 长效记忆计划！", tagHint, nextLabel),
				}
			} else if m.Status == "conquered" {
				encouragement = dto.EncouragementDTO{
					Tone:     "celebrate",
					Badge:    fmt.Sprintf("🧠 记忆固结 L%d→L%d +%d XP", oldLevel, m.MemoryLevel, xpDelta),
					Headline: fmt.Sprintf("记忆提取成功！【%s】升至 L%d！", primaryKP.Name, m.MemoryLevel),
					Message:  fmt.Sprintf("你的大脑新皮层突触连接又稳固了一层！下次仅需在 %s 轻量保鲜即可维持 95%%+ 留存率。", nextLabel),
				}
			} else {
				needMore := streakToConquer - m.ConsecutiveCorrect
				if needMore < 1 {
					needMore = 1
				}
				encouragement = dto.EncouragementDTO{
					Tone:     "celebrate",
					Badge:    fmt.Sprintf("🔥 连胜唤醒 +%d XP", xpDelta),
					Headline: fmt.Sprintf("漂亮！精准识破%s！", tagHint),
					Message:  fmt.Sprintf("【%s】已升入 L1 初步唤醒期，再连对 %d 次变式复验即可彻底移出优先练习清单！", primaryKP.Name, needMore),
				}
			}
		} else {
			encouragement = dto.EncouragementDTO{
				Tone:     "celebrate",
				Badge:    fmt.Sprintf("✨ 真题斩获 +%d XP", xpDelta),
				Headline: fmt.Sprintf("回答正确！稳稳拿下【%s】真题！", primaryKP.Name),
				Message:  "解题思路非常清晰，顺手看一眼下方 30 秒巩固微卡，把解题口诀刻进考场直觉吧！",
			}
		}
	} else {
		// Incorrect answer -> zero-shame warm encouragement + relapse guard or auto-record mistake
		xpDelta = 5
		// Only mutate an existing mistake if it's for the exact question, explicit mistake_id, or conquered relapse check
		var exactMistake *model.Mistake
		if targetMistake != nil && (targetMistake.QuestionID == q.ID || req.MistakeID == targetMistake.ID || sessionMode == "memory_review" || sessionMode == "reverify") {
			exactMistake = targetMistake
		}

		if exactMistake != nil {
			m := exactMistake
			oldLevel := m.MemoryLevel
			wasConquered := m.Status == "conquered" || oldLevel >= 2

			m.PracticeCount++
			m.ConsecutiveCorrect = 0
			m.LastPracticedAt = &now
			if strings.TrimSpace(req.UserAnswer) != "" {
				m.MyWrongAnswer = strings.TrimSpace(req.UserAnswer)
			}
			if strings.TrimSpace(req.WhyWrong) != "" {
				m.WhyWrong = strings.TrimSpace(req.WhyWrong)
			}

			var nextAt time.Time
			var nextLabel string
			relapsed := false
			if wasConquered {
				// Relapse Guard (防遗忘回潮保护): drop back to L1 and re-enter priority queue!
				m.Status = "unconquered"
				m.InPriorityQueue = true
				m.MemoryLevel = 1
				relapsed = true
				nextAt = now.Add(24 * time.Hour)
				nextLabel = "1天后优先清单复验"
			} else {
				m.Status = "unconquered"
				m.InPriorityQueue = true
				m.MemoryLevel = 0
				nextAt = now.Add(12 * time.Hour)
				nextLabel = "今日重点重练"
			}
			m.NextReviewAt = &nextAt
			m.PriorityScore = ComputeMistakePriorityScore(*m, now)

			if len(req.BackfillErrorTagCodes) > 0 {
				var extraTags []model.ErrorTag
				if err := s.DB.Where("code IN ?", req.BackfillErrorTagCodes).Find(&extraTags).Error; err == nil && len(extraTags) > 0 {
					_ = s.DB.Model(m).Association("ErrorTags").Replace(extraTags)
				}
			}
			_ = s.DB.Save(m).Error

			masteryDelta = dto.MasteryDeltaDTO{
				KnowledgePointCode:  primaryKP.Code,
				OldLevel:            oldLevel,
				NewLevel:            m.MemoryLevel,
				ConqueredNow:        false,
				ExitedPriorityQueue: false,
				RelapsedToPriority:  relapsed,
				NextReviewAt:        nextAt.Format(time.RFC3339),
				NextIntervalLabel:   nextLabel,
			}

			if relapsed {
				encouragement = dto.EncouragementDTO{
					Tone:     "warm_encourage",
					Badge:    "🛡️ 防遗忘回潮保护已启动 +5 XP",
					Headline: "别灰心！考前暴露出记忆回潮是件大好事！",
					Message:  fmt.Sprintf("系统已为【%s】触发防遗忘保护，从 L%d 调回 L1 并重新加入优先练习清单，咱们看清下方避坑口诀，明天再复验一次就能重新锁死它！", primaryKP.Name, oldLevel),
				}
			} else {
				encouragement = dto.EncouragementDTO{
					Tone:     "warm_encourage",
					Badge:    "🌱 定位提分突破口 +5 XP",
					Headline: "每一次排雷都在帮考场上的你少丢分！",
					Message:  fmt.Sprintf("这道【%s】真题正好戳中了易错细节，花 30 秒读懂解析和下方避坑微卡，下次遇到同类陷阱一定能一眼识破！", primaryKP.Name),
				}
			}
		} else {
			// Auto-record new mistake into student's Mistake Notebook!
			var tags []model.ErrorTag
			if len(req.BackfillErrorTagCodes) > 0 {
				_ = s.DB.Where("code IN ?", req.BackfillErrorTagCodes).Find(&tags).Error
			}
			if len(tags) == 0 && len(q.ProneErrorTags) > 0 {
				tags = q.ProneErrorTags
			}
			if len(tags) == 0 {
				_ = s.DB.Where("code = ?", "CONCEPT_CONFUSION").Find(&tags).Error
			}

			whyNote := strings.TrimSpace(req.WhyWrong)
			if whyNote == "" {
				tagTip := "概念边界细节"
				if len(tags) > 0 {
					tagTip = tags[0].Name
				}
				whyNote = fmt.Sprintf("真题推练答错自动收录：易错点涉及【%s】，建议对照解析补充你的第一反应反思。", tagTip)
			}
			nextAt := now.Add(12 * time.Hour)
			newM := model.Mistake{
				UserID:             userID,
				QuestionID:         q.ID,
				Subject:            q.Subject,
				MyWrongAnswer:      strings.TrimSpace(req.UserAnswer),
				WhyWrong:           whyNote,
				Severity:           2,
				Status:             "unconquered",
				MemoryLevel:        0,
				PracticeCount:      1,
				CorrectCount:       0,
				ConsecutiveCorrect: 0,
				InPriorityQueue:    true,
				LastPracticedAt:    &now,
				NextReviewAt:       &nextAt,
				ErrorTags:          tags,
				KnowledgePoints:    q.KnowledgePoints,
			}
			newM.PriorityScore = ComputeMistakePriorityScore(newM, now)
			if err := s.DB.Create(&newM).Error; err == nil {
				autoRecordedMistakeID = newM.ID
			}

			masteryDelta = dto.MasteryDeltaDTO{
				KnowledgePointCode:  primaryKP.Code,
				OldLevel:            0,
				NewLevel:            0,
				ConqueredNow:        false,
				ExitedPriorityQueue: false,
				RelapsedToPriority:  false,
				NextReviewAt:        nextAt.Format(time.RFC3339),
				NextIntervalLabel:   "已自动收入错题本与优先清单",
			}
			encouragement = dto.EncouragementDTO{
				Tone:     "warm_encourage",
				Badge:    "📒 已自动收入错题本 +5 XP",
				Headline: "发现一处新盲区，这就是最高效的提分机会！",
				Message:  fmt.Sprintf("已将这道【%s】真题自动归入错题本与优先练习清单，先看一下下方巩固微卡，稍后系统会安排同类变式帮你彻底攻克它！", primaryKP.Name),
			}
		}
	}

	// Persist or update PracticeAttempt
	timeSpent := req.TimeSpentSec
	if timeSpent <= 0 {
		timeSpent = 25
	}
	var attemptID uint
	if isResubmitOverride && existingAttempt.ID > 0 {
		existingAttempt.IsCorrect = isCorrect
		existingAttempt.UserAnswer = req.UserAnswer
		existingAttempt.XPDelta = xpDelta
		existingAttempt.ConqueredMistake = conqueredNow
		_ = s.DB.Save(&existingAttempt).Error
		attemptID = existingAttempt.ID
	} else {
		attempt := model.PracticeAttempt{
			SessionID:        req.SessionID,
			UserID:           userID,
			QuestionID:       q.ID,
			MistakeID:        req.MistakeID,
			Subject:          q.Subject,
			Mode:             sessionMode,
			UserAnswer:       req.UserAnswer,
			StandardAnswer:   q.Answer,
			IsCorrect:        isCorrect,
			TimeSpentSec:     timeSpent,
			XPDelta:          xpDelta,
			ConqueredMistake: conqueredNow,
			CreatedAt:        now,
		}
		_ = s.DB.Create(&attempt).Error
		attemptID = attempt.ID
	}

	// Update user XP & last_active_at
	_ = s.DB.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"xp":             gorm.Expr("xp + ?", xpDelta),
		"last_active_at": now,
	}).Error

	// Update session metrics
	if hasSession {
		sess.XPEarned += xpDelta
		if conqueredNow {
			conqList := model.DecodeStringSlice(sess.NewlyConqueredJSON)
			already := false
			for _, c := range conqList {
				if c == primaryKP.Name {
					already = true
					break
				}
			}
			if !already {
				conqList = append(conqList, primaryKP.Name)
				sess.NewlyConqueredJSON = model.EncodeStringSlice(conqList)
			}
		}
		if autoRecordedMistakeID > 0 {
			sess.NewMistakesRecorded++
		}
		_ = s.DB.Save(&sess).Error
	}

	if s.Valkey != nil {
		s.Valkey.InvalidateUserCaches(ctx, userID)
	}

	return dto.PracticeSubmitResultDTO{
		AttemptID:             attemptID,
		IsCorrect:             isCorrect,
		NeedsSelfAssess:       needsSelfAssess,
		UserAnswer:            req.UserAnswer,
		StandardAnswer:        q.Answer,
		Explanation:           q.Explanation,
		Encouragement:         encouragement,
		ConsolidationCard:     consolidationCard,
		MasteryDelta:          masteryDelta,
		AutoRecordedMistakeID: autoRecordedMistakeID,
	}, nil
}

func (s *CognitiveService) FinishPracticeSession(ctx context.Context, userID uint, sessionID string) (dto.PracticeFinishDTO, error) {
	var sess model.PracticeSession
	if err := s.DB.Where("session_id = ? AND user_id = ?", sessionID, userID).First(&sess).Error; err != nil {
		return dto.PracticeFinishDTO{}, fmt.Errorf("未找到该练习会话 (%s)", sessionID)
	}

	var attempts []model.PracticeAttempt
	_ = s.DB.Where("session_id = ? AND user_id = ?", sessionID, userID).Order("id ASC").Find(&attempts).Error

	// Deduplicate by question_id (keep latest attempt per question in case of self-assess resubmit)
	latestByQ := map[uint]model.PracticeAttempt{}
	orderQ := make([]uint, 0, len(attempts))
	for _, a := range attempts {
		if _, seen := latestByQ[a.QuestionID]; !seen {
			orderQ = append(orderQ, a.QuestionID)
		}
		latestByQ[a.QuestionID] = a
	}

	answered := len(orderQ)
	correct := 0
	xpSum := 0
	for _, qid := range orderQ {
		a := latestByQ[qid]
		if a.IsCorrect {
			correct++
		}
		xpSum += a.XPDelta
	}
	if sess.XPEarned > xpSum {
		xpSum = sess.XPEarned
	}
	total := sess.TotalQuestions
	if answered > total {
		total = answered
	}
	acc := 0.0
	if answered > 0 {
		acc = Round1(float64(correct) / float64(answered) * 100.0)
	}

	newlyConquered := model.DecodeStringSlice(sess.NewlyConqueredJSON)
	now := time.Now()
	sess.FinishedAt = &now
	_ = s.DB.Save(&sess).Error

	var summary, nextAction string
	switch {
	case len(newlyConquered) > 0:
		summary = fmt.Sprintf("太出色了！本轮练习正确率 %.1f%%，成功通过复验攻克了【%s】，它们已移出优先练习清单并进入艾宾浩斯长效记忆巩固轨道！",
			acc, strings.Join(newlyConquered, "、"))
		nextAction = "查看更新后的 L0–L5 记忆巩固时间表"
	case acc >= 80:
		summary = fmt.Sprintf("发挥稳健！本轮正确率高达 %.1f%%，收获 +%d XP！相关易错考点的检索强度已显著提升，距离彻底复验攻克只差临门一脚！", acc, xpSum)
		nextAction = "返回优先练习清单查看最新排位变化"
	default:
		summary = fmt.Sprintf("本轮完成 %d 题（正确率 %.1f%%），帮你精准排除了 %d 处考场失分隐患！系统已为你更新错题优先级与复习节点，稳扎稳打就是最快的捷径。",
			answered, acc, answered-correct)
		nextAction = "打开错题本查看巩固微卡与错因反思"
	}

	if s.Valkey != nil {
		_ = s.Valkey.Del(ctx, infra.SessionCacheKey(sessionID))
		s.Valkey.InvalidateUserCaches(ctx, userID)
	}

	return dto.PracticeFinishDTO{
		SessionID:           sessionID,
		Total:               total,
		Answered:            answered,
		Correct:             correct,
		Accuracy:            acc,
		XPEarned:            xpSum,
		NewlyConquered:      newlyConquered,
		NewMistakesRecorded: sess.NewMistakesRecorded,
		CoachSummary:        summary,
		NextAction:          nextAction,
	}, nil
}

func (s *CognitiveService) GetPracticeSession(ctx context.Context, userID uint, callerRole string, sessionID string) (dto.PracticeSessionDTO, error) {
	var sess model.PracticeSession
	if err := s.DB.Where("session_id = ?", sessionID).First(&sess).Error; err != nil {
		return dto.PracticeSessionDTO{}, fmt.Errorf("未找到该训练包会话 (%s)", sessionID)
	}
	if callerRole != "admin" && sess.UserID != userID {
		return dto.PracticeSessionDTO{}, fmt.Errorf("无权访问该训练包会话")
	}

	var qDTOs []dto.QuestionDTO
	if strings.TrimSpace(sess.QuestionsSnapshotJSON) != "" {
		_ = json.Unmarshal([]byte(sess.QuestionsSnapshotJSON), &qDTOs)
	}
	if len(qDTOs) == 0 {
		qIDs := model.DecodeUintSlice(sess.QuestionIDsJSON)
		if len(qIDs) > 0 {
			var dbQs []model.Question
			_ = s.DB.Preload("KnowledgePoints").Preload("ProneErrorTags").Where("id IN ?", qIDs).Find(&dbQs).Error
			qMap := map[uint]model.Question{}
			for _, q := range dbQs {
				qMap[q.ID] = q
			}
			for _, qid := range qIDs {
				if q, ok := qMap[qid]; ok {
					qDTOs = append(qDTOs, ToQuestionDTO(q, "AI 定制靶向精选真题"))
				}
			}
		}
	}
	if qDTOs == nil {
		qDTOs = []dto.QuestionDTO{}
	}

	out := dto.PracticeSessionDTO{
		SessionID:    sess.SessionID,
		Mode:         sess.Mode,
		Title:        sess.Title,
		ReasonBanner: sess.ReasonBanner,
		Questions:    qDTOs,
	}
	if s.Valkey != nil {
		_ = s.Valkey.SetJSON(ctx, infra.SessionCacheKey(sess.SessionID), out, 2*time.Hour)
	}
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
