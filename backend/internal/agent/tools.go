package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"gorm.io/gorm"
)

func BuildDomainToolRegistry(db *gorm.DB, vk *infra.ValkeyStore, cog *service.CognitiveService) *ToolRegistry {
	resolveTargetUser := func(execCtx ExecContext, requestedID uint) (model.User, error) {
		var targetID uint
		if execCtx.CallerRole != "admin" {
			if requestedID > 0 && requestedID != execCtx.CallerUserID {
				return model.User{}, fmt.Errorf("权限拒绝：学生角色仅允许访问本人学情数据")
			}
			targetID = execCtx.CallerUserID
		} else {
			switch {
			case requestedID > 0:
				targetID = requestedID
			case execCtx.EffectiveTargetUserID > 0:
				targetID = execCtx.EffectiveTargetUserID
			default:
				var firstStudent model.User
				if err := db.Where("role = ?", "student").Order("id ASC").First(&firstStudent).Error; err == nil {
					return firstStudent, nil
				}
				targetID = execCtx.CallerUserID
			}
		}
		var u model.User
		if err := db.First(&u, targetID).Error; err != nil {
			return model.User{}, fmt.Errorf("未找到目标学生账号 (id=%d)", targetID)
		}
		return u, nil
	}

	defs := []ToolDefinition{
		// 1. get_student_learning_profile
		{
			Name:        "get_student_learning_profile",
			DisplayName: "获取三维学情与掌握度画像",
			Category:    "学情诊断",
			Scope:       "student",
			IsAction:    false,
			Description: "获取目标学生的基本信息、物理/数学/语文三科掌握度与正确率、近7天对比前7天的正确率变化趋势、待攻克与已攻克错题统计、今日待记忆巩固项数。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target_user_id": map[string]any{
						"type":        "integer",
						"description": "目标学生ID（学生端自动使用本人ID；教研管理员可指定任意学生ID）",
					},
				},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					TargetUserID uint `json:"target_user_id"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}

				now := time.Now()
				subjMastery := cog.ComputeSubjectMastery(u.ID)
				_, _, dueToday, _ := cog.BuildMemoryItemsAndDist(u.ID)

				var mistakes []model.Mistake
				_ = db.Where("user_id = ?", u.ID).Find(&mistakes).Error
				unconquered := 0
				conquered := 0
				for _, m := range mistakes {
					if m.Status == "conquered" {
						conquered++
					} else {
						unconquered++
					}
				}
				conquestRate := 0.0
				if len(mistakes) > 0 {
					conquestRate = service.Round1(float64(conquered) / float64(len(mistakes)) * 100.0)
				}

				// Compare recent 7d vs previous 7d practice accuracy
				var attempts []model.PracticeAttempt
				_ = db.Where("user_id = ? AND created_at >= ?", u.ID, now.AddDate(0, 0, -14)).Find(&attempts).Error
				split := now.AddDate(0, 0, -7)
				r7Total, r7Right := 0, 0
				p7Total, p7Right := 0, 0
				for _, a := range attempts {
					if a.CreatedAt.After(split) {
						r7Total++
						if a.IsCorrect {
							r7Right++
						}
					} else {
						p7Total++
						if a.IsCorrect {
							p7Right++
						}
					}
				}
				r7Acc := 0.0
				if r7Total > 0 {
					r7Acc = service.Round1(float64(r7Right) / float64(r7Total) * 100.0)
				}
				p7Acc := 0.0
				if p7Total > 0 {
					p7Acc = service.Round1(float64(p7Right) / float64(p7Total) * 100.0)
				}
				accDelta := service.Round1(r7Acc - p7Acc)

				data := map[string]any{
					"student": map[string]any{
						"id":                 u.ID,
						"username":           u.Username,
						"nickname":           u.Nickname,
						"grade":              u.Grade,
						"streak_days":        u.StreakDays,
						"xp":                 u.XP,
						"level_title":        service.ComputeLevelTitle(u.XP),
						"parent_note":        u.ParentNote,
						"parent_note_author": u.ParentNoteAuthor,
					},
					"mistake_summary": map[string]any{
						"total_mistakes":       len(mistakes),
						"unconquered_mistakes": unconquered,
						"conquered_mistakes":   conquered,
						"conquest_rate":        conquestRate,
						"due_reviews_today":    len(dueToday),
					},
					"accuracy_trend_14d": map[string]any{
						"recent_7d_attempts": r7Total,
						"recent_7d_accuracy": r7Acc,
						"prev_7d_attempts":   p7Total,
						"prev_7d_accuracy":   p7Acc,
						"accuracy_delta":     accDelta,
					},
					"subject_mastery": subjMastery,
				}
				summary := fmt.Sprintf("已提取【%s】三维学情画像：总错题 %d 道（待攻克 %d / 已攻克 %d），近7天正确率 %.1f%%（变化 %+.1f%%），今日待巩固 %d 项",
					u.Nickname, len(mistakes), unconquered, conquered, r7Acc, accDelta, len(dueToday))
				return ToolOutput{Data: data, Summary: summary}, nil
			},
		},

		// 2. query_error_cause_clusters
		{
			Name:        "query_error_cause_clusters",
			DisplayName: "聚类高频错因与优先突击队列",
			Category:    "错因聚类",
			Scope:       "student",
			IsAction:    false,
			Description: "按错因标签与(学科×知识点×错因)自动聚类学生的未攻克错题，返回高频错因簇占比排行与 Top 优先练习清单（含优先级得分、连对进度与诊断建议）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"subject": map[string]any{
						"type":        "string",
						"description": "可选学科过滤：物理、数学、语文（为空则全科聚类）",
					},
					"top_k": map[string]any{
						"type":        "integer",
						"description": "返回的优先练习队列前 K 项（默认 5）",
					},
					"target_user_id": map[string]any{
						"type":        "integer",
						"description": "可选目标学生ID（仅管理员可用）",
					},
				},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					Subject      string `json:"subject"`
					TopK         int    `json:"top_k"`
					TargetUserID uint   `json:"target_user_id"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}
				if args.TopK <= 0 {
					args.TopK = 5
				}

				analysis, err := cog.BuildClusterAnalysis(ctx, u.ID, strings.TrimSpace(args.Subject))
				if err != nil {
					return ToolOutput{}, err
				}
				pq := analysis.PriorityQueue
				if len(pq) > args.TopK {
					pq = pq[:args.TopK]
				}
				clusters := analysis.ErrorTagClusters
				if len(clusters) > args.TopK {
					clusters = clusters[:args.TopK]
				}

				topTag := "无"
				if len(clusters) > 0 {
					topTag = fmt.Sprintf("%s(%.1f%%)", clusters[0].TagName, clusters[0].SharePercent)
				}
				summary := fmt.Sprintf("已完成【%s】错因聚类：识别 %d 个错因簇（头号错因：%s），锁定 Top %d 优先突击项",
					u.Nickname, len(analysis.ErrorTagClusters), topTag, len(pq))
				return ToolOutput{
					Data: map[string]any{
						"student_id":         u.ID,
						"student_nickname":   u.Nickname,
						"subject_filter":     args.Subject,
						"error_tag_clusters": clusters,
						"priority_queue":     pq,
						"conquered_count":    len(analysis.ConqueredArchive),
					},
					Summary: summary,
				}, nil
			},
		},

		// 3. list_student_mistakes
		{
			Name:        "list_student_mistakes",
			DisplayName: "检索错题本明细与反思记录",
			Category:    "错题检索",
			Scope:       "student",
			IsAction:    false,
			Description: "按学科、攻克状态(unconquered/conquered)、错因标签代码或关键词检索学生错题本明细，含题干、学生原错解、标准答案、学生反思及记忆等级 L0-L5。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"subject":        map[string]any{"type": "string", "description": "学科过滤：物理、数学、语文"},
					"status":         map[string]any{"type": "string", "description": "攻克状态：unconquered | conquered | 空字符串(全部)"},
					"error_tag_code": map[string]any{"type": "string", "description": "错因标签代码，如 CONCEPT_CONFUSION、MISREAD_CONDITION、INCOMPLETE_STEPS、MEMORY_DECAY"},
					"keyword":        map[string]any{"type": "string", "description": "题干或反思关键词"},
					"limit":          map[string]any{"type": "integer", "description": "返回条数上限（默认 8，最大 20）"},
					"target_user_id": map[string]any{"type": "integer", "description": "目标学生ID（仅管理员可用）"},
				},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					Subject      string `json:"subject"`
					Status       string `json:"status"`
					ErrorTagCode string `json:"error_tag_code"`
					Keyword      string `json:"keyword"`
					Limit        int    `json:"limit"`
					TargetUserID uint   `json:"target_user_id"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}
				if args.Limit <= 0 {
					args.Limit = 8
				}
				if args.Limit > 20 {
					args.Limit = 20
				}

				q := db.Model(&model.Mistake{}).Where("mistakes.user_id = ?", u.ID)
				if s := strings.TrimSpace(args.Subject); s != "" {
					q = q.Where("mistakes.subject = ?", s)
				}
				if st := strings.TrimSpace(args.Status); st != "" {
					q = q.Where("mistakes.status = ?", st)
				}
				if tc := strings.TrimSpace(args.ErrorTagCode); tc != "" {
					q = q.Where("mistakes.id IN (?)",
						db.Table("mistake_error_tags").
							Select("mistake_error_tags.mistake_id").
							Joins("JOIN error_tags ON error_tags.id = mistake_error_tags.error_tag_id").
							Where("error_tags.code = ?", tc))
				}
				if kw := strings.TrimSpace(args.Keyword); kw != "" {
					like := "%" + kw + "%"
					q = q.Joins("LEFT JOIN questions ON questions.id = mistakes.question_id").
						Where("mistakes.why_wrong LIKE ? OR questions.stem LIKE ?", like, like)
				}

				var rows []model.Mistake
				if err := q.Preload("Question").Preload("ErrorTags").Preload("KnowledgePoints").
					Order("mistakes.status DESC, mistakes.priority_score DESC, mistakes.updated_at DESC").
					Limit(args.Limit).Find(&rows).Error; err != nil {
					return ToolOutput{}, err
				}

				items := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					tagNames := make([]string, 0, len(r.ErrorTags))
					for _, et := range r.ErrorTags {
						tagNames = append(tagNames, fmt.Sprintf("%s(%s)", et.Name, et.Code))
					}
					kpNames := make([]string, 0, len(r.KnowledgePoints))
					for _, kp := range r.KnowledgePoints {
						kpNames = append(kpNames, fmt.Sprintf("%s(%s)", kp.Name, kp.Code))
					}
					items = append(items, map[string]any{
						"mistake_id":          r.ID,
						"question_id":         r.QuestionID,
						"subject":             r.Subject,
						"question_stem":       TruncateRunes(r.Question.Stem, 160),
						"my_wrong_answer":     r.MyWrongAnswer,
						"standard_answer":     r.Question.Answer,
						"why_wrong":           r.WhyWrong,
						"error_tags":          tagNames,
						"knowledge_points":    kpNames,
						"status":              r.Status,
						"memory_level":        r.MemoryLevel,
						"consecutive_correct": r.ConsecutiveCorrect,
						"priority_score":      r.PriorityScore,
					})
				}
				summary := fmt.Sprintf("从【%s】错题本检索到 %d 道匹配错题记录", u.Nickname, len(items))
				return ToolOutput{
					Data:    map[string]any{"count": len(items), "mistakes": items},
					Summary: summary,
				}, nil
			},
		},

		// 4. inspect_mistake_deep_context
		{
			Name:        "inspect_mistake_deep_context",
			DisplayName: "深度透视单道错题与作答轨迹",
			Category:    "错题深潜",
			Scope:       "student",
			IsAction:    false,
			Description: "读取单道错题的完整题干、选项、标准答案、详解、30秒巩固口诀、学生错答与反思、关联知识点的公式与避坑提示、历次练习轨迹，以及3道同考点候选北京真题。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mistake_id": map[string]any{
						"type":        "integer",
						"description": "错题记录 ID",
					},
				},
				"required": []string{"mistake_id"},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					MistakeID uint `json:"mistake_id"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				mid := args.MistakeID
				if mid == 0 {
					mid = execCtx.MistakeID
				}
				if mid == 0 {
					return ToolOutput{}, fmt.Errorf("请提供有效的 mistake_id")
				}

				var m model.Mistake
				if err := db.Preload("Question").
					Preload("Question.KnowledgePoints").
					Preload("Question.ProneErrorTags").
					Preload("ErrorTags").
					Preload("KnowledgePoints").
					First(&m, mid).Error; err != nil {
					return ToolOutput{}, fmt.Errorf("未找到错题记录 #%d", mid)
				}
				if execCtx.CallerRole != "admin" && m.UserID != execCtx.CallerUserID {
					return ToolOutput{}, fmt.Errorf("权限拒绝：无法访问非本人的错题 #%d", mid)
				}

				var attempts []model.PracticeAttempt
				_ = db.Where("user_id = ? AND (mistake_id = ? OR question_id = ?)", m.UserID, m.ID, m.QuestionID).
					Order("created_at DESC").Limit(8).Find(&attempts).Error
				attList := make([]map[string]any, 0, len(attempts))
				for _, a := range attempts {
					attList = append(attList, map[string]any{
						"user_answer": a.UserAnswer,
						"is_correct":  a.IsCorrect,
						"mode":        a.Mode,
						"created_at":  a.CreatedAt.Format("2006-01-02 15:04"),
					})
				}

				kps := m.KnowledgePoints
				if len(kps) == 0 {
					kps = m.Question.KnowledgePoints
				}
				var candidateQs []model.Question
				if len(kps) > 0 {
					_ = db.Preload("KnowledgePoints").Preload("ProneErrorTags").
						Where("is_custom = ? AND id != ? AND id IN (?)",
							false, m.QuestionID,
							db.Table("question_knowledge_points").Select("question_id").Where("knowledge_point_id = ?", kps[0].ID)).
						Limit(4).Find(&candidateQs).Error
				}
				if len(candidateQs) < 3 {
					var extra []model.Question
					_ = db.Preload("KnowledgePoints").Preload("ProneErrorTags").
						Where("is_custom = ? AND subject = ? AND id != ?", false, m.Subject, m.QuestionID).
						Limit(4).Find(&extra).Error
					seen := map[uint]bool{m.QuestionID: true}
					for _, cq := range candidateQs {
						seen[cq.ID] = true
					}
					for _, eq := range extra {
						if !seen[eq.ID] && len(candidateQs) < 4 {
							seen[eq.ID] = true
							candidateQs = append(candidateQs, eq)
						}
					}
				}
				candSimple := make([]map[string]any, 0, len(candidateQs))
				for _, cq := range candidateQs {
					candSimple = append(candSimple, map[string]any{
						"question_id":        cq.ID,
						"code":               cq.Code,
						"question_type":      cq.QuestionType,
						"stem":               TruncateRunes(cq.Stem, 140),
						"source_paper_title": cq.SourcePaperTitle,
						"difficulty":         cq.Difficulty,
					})
				}

				kpName := m.Subject + "核心考点"
				if len(kps) > 0 {
					kpName = kps[0].Name
				}
				summary := fmt.Sprintf("已深度拆解错题 #%d（%s·%s），提取 %d 次历史作答轨迹与 %d 道同类北京真题",
					m.ID, m.Subject, kpName, len(attList), len(candSimple))

				return ToolOutput{
					Data: map[string]any{
						"mistake":             service.ToMistakeDTO(m, time.Now()),
						"attempt_history":     attList,
						"candidate_questions": candSimple,
					},
					Summary: summary,
				}, nil
			},
		},

		// 5. search_beijing_exam_questions
		{
			Name:        "search_beijing_exam_questions",
			DisplayName: "检索北京初二名校真题库",
			Category:    "真题检索",
			Scope:       "student",
			IsAction:    false,
			Description: "从北京各区（海淀理工附分、东城、西城等）初二真题库中按学科、知识点代码、易错标签代码、题型、难度或关键词精准检索真题，返回 question_id 供组卷推练使用。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"subject":              map[string]any{"type": "string", "description": "学科：物理、数学、语文"},
					"knowledge_point_code": map[string]any{"type": "string", "description": "知识点代码，如 PHY_8A_05_02、MATH_8A_15_01"},
					"error_tag_code":       map[string]any{"type": "string", "description": "易错标签代码，如 CONCEPT_CONFUSION、INCOMPLETE_STEPS"},
					"question_type":        map[string]any{"type": "string", "description": "题型：single_choice | multi_choice | fill_blank | short_answer"},
					"keyword":              map[string]any{"type": "string", "description": "题干或解析关键词"},
					"difficulty":           map[string]any{"type": "integer", "description": "难度 1-5"},
					"limit":                map[string]any{"type": "integer", "description": "返回题数上限（默认 5，最大 12）"},
				},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					Subject            string `json:"subject"`
					KnowledgePointCode string `json:"knowledge_point_code"`
					ErrorTagCode       string `json:"error_tag_code"`
					QuestionType       string `json:"question_type"`
					Keyword            string `json:"keyword"`
					Difficulty         int    `json:"difficulty"`
					Limit              int    `json:"limit"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				if args.Limit <= 0 {
					args.Limit = 5
				}
				if args.Limit > 12 {
					args.Limit = 12
				}

				buildQuery := func(strict bool) *gorm.DB {
					q := db.Model(&model.Question{}).Where("questions.is_custom = ?", false)
					if s := strings.TrimSpace(args.Subject); s != "" {
						q = q.Where("questions.subject = ?", s)
					}
					if strict {
						if qt := strings.TrimSpace(args.QuestionType); qt != "" {
							q = q.Where("questions.question_type = ?", qt)
						}
						if args.Difficulty > 0 {
							q = q.Where("questions.difficulty = ?", args.Difficulty)
						}
						if kc := strings.TrimSpace(args.KnowledgePointCode); kc != "" {
							q = q.Where("questions.id IN (?)",
								db.Table("question_knowledge_points").
									Select("question_knowledge_points.question_id").
									Joins("JOIN knowledge_points ON knowledge_points.id = question_knowledge_points.knowledge_point_id").
									Where("knowledge_points.code = ?", kc))
						}
						if tc := strings.TrimSpace(args.ErrorTagCode); tc != "" {
							q = q.Where("questions.id IN (?)",
								db.Table("question_error_tags").
									Select("question_error_tags.question_id").
									Joins("JOIN error_tags ON error_tags.id = question_error_tags.error_tag_id").
									Where("error_tags.code = ?", tc))
						}
						if kw := strings.TrimSpace(args.Keyword); kw != "" {
							like := "%" + kw + "%"
							q = q.Where("questions.stem LIKE ? OR questions.explanation LIKE ?", like, like)
						}
					}
					return q
				}

				var rows []model.Question
				_ = buildQuery(true).Preload("KnowledgePoints").Preload("ProneErrorTags").
					Order("questions.difficulty DESC, questions.id ASC").Limit(args.Limit).Find(&rows).Error

				// Gracefully widen to subject level if strict combination had fewer than 2 matches
				if len(rows) < 2 {
					var wider []model.Question
					_ = buildQuery(false).Preload("KnowledgePoints").Preload("ProneErrorTags").
						Order("questions.id ASC").Limit(args.Limit).Find(&wider).Error
					seen := map[uint]bool{}
					for _, r := range rows {
						seen[r.ID] = true
					}
					for _, w := range wider {
						if !seen[w.ID] && len(rows) < args.Limit {
							seen[w.ID] = true
							rows = append(rows, w)
						}
					}
				}

				outList := make([]map[string]any, 0, len(rows))
				for _, q := range rows {
					kpCodes := make([]string, 0, len(q.KnowledgePoints))
					for _, kp := range q.KnowledgePoints {
						kpCodes = append(kpCodes, kp.Name+"("+kp.Code+")")
					}
					outList = append(outList, map[string]any{
						"question_id":        q.ID,
						"code":               q.Code,
						"subject":            q.Subject,
						"question_type":      q.QuestionType,
						"stem":               q.Stem,
						"options":            model.DecodeStringSlice(q.OptionsJSON),
						"answer":             q.Answer,
						"consolidation_tip":  q.ConsolidationTip,
						"source_paper_title": q.SourcePaperTitle,
						"difficulty":         q.Difficulty,
						"knowledge_points":   kpCodes,
					})
				}

				subjLabel := args.Subject
				if subjLabel == "" {
					subjLabel = "全科"
				}
				summary := fmt.Sprintf("从北京初二真题库检索出 %d 道【%s】高匹配真题", len(outList), subjLabel)
				return ToolOutput{
					Data:    map[string]any{"count": len(outList), "questions": outList},
					Summary: summary,
				}, nil
			},
		},

		// 6. inspect_memory_consolidation_curve
		{
			Name:        "inspect_memory_consolidation_curve",
			DisplayName: "诊断L0-L5记忆留存曲线与逾期项",
			Category:    "记忆科学",
			Scope:       "student",
			IsAction:    false,
			Description: "基于艾宾浩斯遗忘曲线与FSRS检索强度模型，诊断学生L0-L5六级人类记忆分布、今日到期/逾期需保鲜巩固的知识点明细及各错因标签的衰减系数。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target_user_id": map[string]any{
						"type":        "integer",
						"description": "可选目标学生ID（仅管理员可用）",
					},
				},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					TargetUserID uint `json:"target_user_id"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}

				overview, err := cog.BuildMemoryOverview(ctx, u.ID, false)
				if err != nil {
					return ToolOutput{}, err
				}

				var tags []model.ErrorTag
				_ = db.Order("memory_interval_factor ASC").Find(&tags).Error
				tagFactors := make([]map[string]any, 0, len(tags))
				for _, t := range tags {
					tagFactors = append(tagFactors, map[string]any{
						"code":                   t.Code,
						"name":                   t.Name,
						"memory_interval_factor": t.MemoryIntervalFactor,
						"recommended_intervals":  t.RecommendedIntervals,
					})
				}

				summary := fmt.Sprintf("已诊断【%s】L0–L5 记忆留存曲线：平均留存率 %.1f%%，今日到期需保鲜 %d 项（建议用时 %d 分钟）",
					u.Nickname, overview.AIScheduleAdvice.EstimatedRetention, len(overview.DueToday), overview.AIScheduleAdvice.DailyRecommendedMinutes)

				return ToolOutput{
					Data: map[string]any{
						"levels":                 overview.Levels,
						"due_today":              overview.DueToday,
						"upcoming_7days":         overview.Upcoming7Days,
						"estimated_retention":    overview.AIScheduleAdvice.EstimatedRetention,
						"recommended_minutes":    overview.AIScheduleAdvice.DailyRecommendedMinutes,
						"error_tag_decay_params": tagFactors,
					},
					Summary: summary,
				}, nil
			},
		},

		// 7. enrich_mistake_diagnosis_note (Action Tool)
		{
			Name:        "enrich_mistake_diagnosis_note",
			DisplayName: "写入AI错因批注与标签补全",
			Category:    "闭环行动",
			Scope:       "student",
			IsAction:    true,
			Description: "将AI提炼的核心思维断层小结与避坑口诀追加写入指定错题的诊断批注（保留学生原反思不覆盖），并可补充关联错因标签代码。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mistake_id": map[string]any{
						"type":        "integer",
						"description": "要写入诊断批注的错题记录 ID",
					},
					"ai_diagnosis_note": map[string]any{
						"type":        "string",
						"description": "精炼的AI思维断层诊断与避坑要点（建议40-120字）",
					},
					"add_error_tag_codes": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "可选补充绑定的错因标签代码列表，如 [\"CONCEPT_CONFUSION\"]",
					},
				},
				"required": []string{"mistake_id", "ai_diagnosis_note"},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					MistakeID        uint     `json:"mistake_id"`
					AIDiagnosisNote  string   `json:"ai_diagnosis_note"`
					AddErrorTagCodes []string `json:"add_error_tag_codes"`
				}
				if err := json.Unmarshal(rawArgs, &args); err != nil {
					return ToolOutput{}, fmt.Errorf("参数解析失败: %w", err)
				}
				mid := args.MistakeID
				if mid == 0 {
					mid = execCtx.MistakeID
				}
				note := strings.TrimSpace(args.AIDiagnosisNote)
				if mid == 0 || note == "" {
					return ToolOutput{}, fmt.Errorf("mistake_id 与 ai_diagnosis_note 不能为空")
				}

				var m model.Mistake
				if err := db.Preload("ErrorTags").Preload("KnowledgePoints").First(&m, mid).Error; err != nil {
					return ToolOutput{}, fmt.Errorf("未找到错题 #%d", mid)
				}
				if execCtx.CallerRole != "admin" && m.UserID != execCtx.CallerUserID {
					return ToolOutput{}, fmt.Errorf("权限拒绝：无权修改非本人的错题 #%d", mid)
				}

				const marker = "\n【AI诊断批注】"
				baseWhy := m.WhyWrong
				if idx := strings.Index(baseWhy, marker); idx >= 0 {
					baseWhy = strings.TrimSpace(baseWhy[:idx])
				} else if strings.HasPrefix(baseWhy, "【AI诊断批注】") {
					baseWhy = ""
				}
				if baseWhy == "" {
					m.WhyWrong = "【AI诊断批注】" + note
				} else {
					m.WhyWrong = baseWhy + marker + note
				}
				m.ReverifyNote = note

				addedTags := []string{}
				if len(args.AddErrorTagCodes) > 0 {
					var extra []model.ErrorTag
					if err := db.Where("code IN ?", args.AddErrorTagCodes).Find(&extra).Error; err == nil && len(extra) > 0 {
						existingMap := map[string]bool{}
						merged := append([]model.ErrorTag{}, m.ErrorTags...)
						for _, et := range m.ErrorTags {
							existingMap[et.Code] = true
						}
						for _, et := range extra {
							if !existingMap[et.Code] {
								existingMap[et.Code] = true
								merged = append(merged, et)
								addedTags = append(addedTags, et.Name)
							}
						}
						_ = db.Model(&m).Association("ErrorTags").Replace(merged)
						m.ErrorTags = merged
					}
				}

				m.PriorityScore = service.ComputeMistakePriorityScore(m, time.Now())
				if err := db.Save(&m).Error; err != nil {
					return ToolOutput{}, err
				}
				if vk != nil {
					vk.InvalidateUserCaches(ctx, m.UserID)
				}

				card := &dto.AgentActionCardDTO{
					Type:         "mistake_enriched",
					Title:        fmt.Sprintf("已为错题 #%d 写入 AI 思维断层批注", m.ID),
					Description:  note,
					Subject:      m.Subject,
					MistakeID:    m.ID,
					TargetUserID: m.UserID,
				}
				summary := fmt.Sprintf("已将 AI 思维断层批注写入错题 #%d（%s）", m.ID, m.Subject)
				if len(addedTags) > 0 {
					summary += fmt.Sprintf("，并补全标签【%s】", strings.Join(addedTags, "、"))
				}
				return ToolOutput{
					Data: map[string]any{
						"updated":        true,
						"mistake_id":     m.ID,
						"updated_why":    m.WhyWrong,
						"added_tag_list": addedTags,
					},
					Summary:    summary,
					ActionCard: card,
				}, nil
			},
		},

		// 8. create_agent_practice_mission (Action Tool)
		{
			Name:        "create_agent_practice_mission",
			DisplayName: "组装AI定制北京真题靶向训练包",
			Category:    "闭环行动",
			Scope:       "student",
			IsAction:    true,
			Description: "根据诊断出的薄弱知识点与错因，传入检索好的北京真题 question_ids，为学生创建可一键开练的定制靶向训练会话（生成练习跳转卡片）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{
						"type":        "string",
						"description": "定制训练包标题，如 'AI靶向破壁：凸透镜动态光路 × 概念混淆'",
					},
					"subject": map[string]any{
						"type":        "string",
						"description": "主攻学科：物理、数学、语文",
					},
					"reason_banner": map[string]any{
						"type":        "string",
						"description": "向学生展示的组卷理由与闯关提示语",
					},
					"question_ids": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "integer"},
						"description": "选入训练包的真题 question_id 列表（建议 3-6 题）",
					},
					"target_user_id": map[string]any{
						"type":        "integer",
						"description": "可选目标学生ID（仅管理员可用）",
					},
				},
				"required": []string{"title", "reason_banner", "question_ids"},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					Title        string `json:"title"`
					Subject      string `json:"subject"`
					ReasonBanner string `json:"reason_banner"`
					QuestionIDs  []uint `json:"question_ids"`
					TargetUserID uint   `json:"target_user_id"`
				}
				if err := json.Unmarshal(rawArgs, &args); err != nil {
					return ToolOutput{}, fmt.Errorf("参数解析失败: %w", err)
				}
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}

				selected := make([]model.Question, 0, len(args.QuestionIDs))
				seen := map[uint]bool{}
				if len(args.QuestionIDs) > 0 {
					var dbQs []model.Question
					_ = db.Preload("KnowledgePoints").Preload("ProneErrorTags").
						Where("id IN ?", args.QuestionIDs).Find(&dbQs).Error
					qMap := map[uint]model.Question{}
					for _, q := range dbQs {
						qMap[q.ID] = q
					}
					for _, id := range args.QuestionIDs {
						if q, ok := qMap[id]; ok && !seen[id] {
							seen[id] = true
							selected = append(selected, q)
						}
					}
				}

				subj := strings.TrimSpace(args.Subject)
				if subj == "" && len(selected) > 0 {
					subj = selected[0].Subject
				}

				// Auto-supplement if fewer than 3 valid questions were passed
				if len(selected) < 3 {
					var extra []model.Question
					qb := db.Preload("KnowledgePoints").Preload("ProneErrorTags").Where("is_custom = ?", false)
					if subj != "" {
						qb = qb.Where("subject = ?", subj)
					}
					_ = qb.Order("difficulty DESC, id ASC").Limit(6).Find(&extra).Error
					if len(extra) == 0 {
						_ = db.Preload("KnowledgePoints").Preload("ProneErrorTags").
							Where("is_custom = ?", false).Limit(4).Find(&extra).Error
					}
					for _, eq := range extra {
						if !seen[eq.ID] && len(selected) < 4 {
							seen[eq.ID] = true
							selected = append(selected, eq)
							if subj == "" {
								subj = eq.Subject
							}
						}
					}
				}
				if len(selected) == 0 {
					return ToolOutput{}, fmt.Errorf("题库中暂无可用真题")
				}

				title := strings.TrimSpace(args.Title)
				if title == "" {
					title = fmt.Sprintf("AI 靶向定制特训：%s高频易错破壁", subj)
				}
				banner := strings.TrimSpace(args.ReasonBanner)
				if banner == "" {
					banner = fmt.Sprintf("AI 伴学教练已为你从北京初二真题库精选 %d 道靶向变式题，练完自动更新记忆等级！", len(selected))
				}

				qIDs := make([]uint, 0, len(selected))
				qDTOs := make([]dto.QuestionDTO, 0, len(selected))
				for _, q := range selected {
					reason := "AI 伴学教练靶向精选真题"
					if len(q.KnowledgePoints) > 0 {
						reason = fmt.Sprintf("AI 靶向精选 · 考点【%s】", q.KnowledgePoints[0].Name)
					}
					qIDs = append(qIDs, q.ID)
					qDTOs = append(qDTOs, service.ToQuestionDTO(q, reason))
				}

				b := make([]byte, 5)
				_, _ = rand.Read(b)
				sid := fmt.Sprintf("ps_agent_%d_%s", time.Now().Unix(), hex.EncodeToString(b))
				snapBytes, _ := json.Marshal(qDTOs)

				sessModel := model.PracticeSession{
					SessionID:             sid,
					UserID:                u.ID,
					Mode:                  "agent_mission",
					Subject:               subj,
					Title:                 title,
					ReasonBanner:          banner,
					QuestionIDsJSON:       model.EncodeUintSlice(qIDs),
					QuestionsSnapshotJSON: string(snapBytes),
					TotalQuestions:        len(qDTOs),
				}
				if err := db.Create(&sessModel).Error; err != nil {
					return ToolOutput{}, fmt.Errorf("创建训练包会话失败: %w", err)
				}

				sessDTO := dto.PracticeSessionDTO{
					SessionID:    sid,
					Mode:         "agent_mission",
					Title:        title,
					ReasonBanner: banner,
					Questions:    qDTOs,
				}
				if vk != nil {
					_ = vk.SetJSON(ctx, infra.SessionCacheKey(sid), sessDTO, 2*time.Hour)
				}

				card := &dto.AgentActionCardDTO{
					Type:          "practice_mission",
					Title:         title,
					Description:   banner,
					SessionID:     sid,
					Subject:       subj,
					QuestionCount: len(qDTOs),
					ReasonBanner:  banner,
					TargetUserID:  u.ID,
				}
				summary := fmt.Sprintf("已为【%s】生成 %d 道北京真题靶向训练包《%s》(%s)", u.Nickname, len(qDTOs), title, sid)
				return ToolOutput{
					Data: map[string]any{
						"session_id":     sid,
						"title":          title,
						"subject":        subj,
						"question_count": len(qDTOs),
						"question_ids":   qIDs,
						"launch_url":     "/practice?session_id=" + sid,
					},
					Summary:    summary,
					ActionCard: card,
				}, nil
			},
		},

		// 9. get_cohort_teaching_overview (Admin Only)
		{
			Name:        "get_cohort_teaching_overview",
			DisplayName: "获取全站/全班学情教研统计快照",
			Category:    "教研管理",
			Scope:       "admin",
			IsAction:    false,
			Description: "（仅教研管理员可用）获取全站所有学生的整体活跃度、总攻克率、三科正确率排行、共性高频错因 Top 榜以及各学生学情对比快照。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"days": map[string]any{
						"type":        "integer",
						"description": "统计周期天数（默认 14 天）",
					},
				},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					Days int `json:"days"`
				}
				_ = json.Unmarshal(rawArgs, &args)
				if args.Days <= 0 {
					args.Days = 14
				}
				since := time.Now().AddDate(0, 0, -args.Days)

				var students []model.User
				_ = db.Where("role = ?", "student").Order("xp DESC").Find(&students).Error

				var mistakes []model.Mistake
				_ = db.Preload("ErrorTags").Find(&mistakes).Error

				var attempts []model.PracticeAttempt
				_ = db.Where("created_at >= ?", since).Find(&attempts).Error

				totalM := len(mistakes)
				conqM := 0
				tagFreq := map[string]int{}
				for _, m := range mistakes {
					if m.Status == "conquered" {
						conqM++
					}
					for _, et := range m.ErrorTags {
						tagFreq[et.Name+"("+et.Code+")"]++
					}
				}
				overallConqRate := 0.0
				if totalM > 0 {
					overallConqRate = service.Round1(float64(conqM) / float64(totalM) * 100.0)
				}

				type tagStat struct {
					Tag   string `json:"tag"`
					Count int    `json:"count"`
				}
				topTags := make([]tagStat, 0, len(tagFreq))
				for k, v := range tagFreq {
					topTags = append(topTags, tagStat{k, v})
				}
				sort.Slice(topTags, func(i, j int) bool { return topTags[i].Count > topTags[j].Count })

				studentRows := make([]map[string]any, 0, len(students))
				for _, st := range students {
					uM, uConq := 0, 0
					for _, m := range mistakes {
						if m.UserID == st.ID {
							uM++
							if m.Status == "conquered" {
								uConq++
							}
						}
					}
					uP, uRight := 0, 0
					for _, a := range attempts {
						if a.UserID == st.ID {
							uP++
							if a.IsCorrect {
								uRight++
							}
						}
					}
					acc := 0.0
					if uP > 0 {
						acc = service.Round1(float64(uRight) / float64(uP) * 100.0)
					}
					studentRows = append(studentRows, map[string]any{
						"user_id":             st.ID,
						"nickname":            st.Nickname,
						"username":            st.Username,
						"grade":               st.Grade,
						"streak_days":         st.StreakDays,
						"xp":                  st.XP,
						"total_mistakes":      uM,
						"unconquered":         uM - uConq,
						"conquered":           uConq,
						"period_attempts":     uP,
						"period_accuracy_pct": acc,
					})
				}

				topSharedTag := "无"
				if len(topTags) > 0 {
					topSharedTag = fmt.Sprintf("%s(%d次)", topTags[0].Tag, topTags[0].Count)
				}
				summary := fmt.Sprintf("已汇总全班 %d 名学生近 %d 天教研快照：总错题 %d 道（总攻克率 %.1f%%），共性头号错因 %s",
					len(students), args.Days, totalM, overallConqRate, topSharedTag)

				return ToolOutput{
					Data: map[string]any{
						"period_days":           args.Days,
						"total_students":        len(students),
						"total_mistakes":        totalM,
						"total_conquered":       conqM,
						"overall_conquest_rate": overallConqRate,
						"top_shared_error_tags": topTags,
						"student_comparisons":   studentRows,
					},
					Summary: summary,
				}, nil
			},
		},

		// 10. send_companion_encouragement (Admin Only, Action Tool)
		{
			Name:        "send_companion_encouragement",
			DisplayName: "推送家庭/教研伴学鼓励寄语",
			Category:    "教研管理",
			Scope:       "admin",
			IsAction:    true,
			Description: "（仅教研管理员/家长可用）向目标学生的工作台顶部推送温暖个性化的伴学鼓励寄语与阶段小目标。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target_user_id": map[string]any{
						"type":        "integer",
						"description": "目标学生用户 ID",
					},
					"note": map[string]any{
						"type":        "string",
						"description": "温暖具体的鼓励寄语内容",
					},
					"author": map[string]any{
						"type":        "string",
						"description": "寄语署名，例如 '姐姐 黄丽'",
					},
				},
				"required": []string{"target_user_id", "note"},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					TargetUserID uint   `json:"target_user_id"`
					Note         string `json:"note"`
					Author       string `json:"author"`
				}
				if err := json.Unmarshal(rawArgs, &args); err != nil {
					return ToolOutput{}, fmt.Errorf("参数解析失败: %w", err)
				}
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}
				note := strings.TrimSpace(args.Note)
				if note == "" {
					return ToolOutput{}, fmt.Errorf("鼓励寄语 note 不能为空")
				}
				author := strings.TrimSpace(args.Author)
				if author == "" {
					author = "姐姐 黄丽"
				}

				u.ParentNote = note
				u.ParentNoteAuthor = author
				if err := db.Save(&u).Error; err != nil {
					return ToolOutput{}, err
				}
				if vk != nil {
					vk.InvalidateUserCaches(ctx, u.ID)
				}

				card := &dto.AgentActionCardDTO{
					Type:         "encouragement_sent",
					Title:        fmt.Sprintf("已向【%s】工作台推送伴学鼓励寄语", u.Nickname),
					Description:  fmt.Sprintf("“%s” —— %s", note, author),
					TargetUserID: u.ID,
				}
				summary := fmt.Sprintf("已向【%s】发送伴学鼓励寄语（署名：%s）", u.Nickname, author)
				return ToolOutput{
					Data: map[string]any{
						"sent":           true,
						"target_user_id": u.ID,
						"nickname":       u.Nickname,
						"note":           note,
						"author":         author,
					},
					Summary:    summary,
					ActionCard: card,
				}, nil
			},
		},

		// 11. record_mistake_to_notebook (Multimodal / Conversational Mistake Capture Action Tool)
		{
			Name:        "record_mistake_to_notebook",
			DisplayName: "将图片或对话中的错题录入错题本",
			Category:    "闭环行动",
			Scope:       "student",
			IsAction:    true,
			Description: "将用户上传的错题照片、试卷文档中的错题或对话中描述的错题结构化录入到错题本与优先练习清单（支持携带 LaTeX 题干公式、选项、原图 image_urls、错因标签与知识点）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"subject": map[string]any{
						"type":        "string",
						"description": "学科：物理、数学、语文",
					},
					"question_type": map[string]any{
						"type":        "string",
						"description": "题型：single_choice | multi_choice | fill_blank | short_answer",
					},
					"stem": map[string]any{
						"type":        "string",
						"description": "识别或提炼出的完整题干文本（数学/物理公式使用 $LaTeX$ 格式）",
					},
					"options": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "选择题选项数组，如 [\"A. ...\", \"B. ...\", \"C. ...\", \"D. ...\"]",
					},
					"standard_answer": map[string]any{
						"type":        "string",
						"description": "标准答案（选择题填字母如 D 或 BC，填空/解答题填完整答案）",
					},
					"explanation": map[string]any{
						"type":        "string",
						"description": "完整解析与分步推导过程",
					},
					"consolidation_tip": map[string]any{
						"type":        "string",
						"description": "30秒避坑口诀或核心判据小结",
					},
					"my_wrong_answer": map[string]any{
						"type":        "string",
						"description": "学生的原错答（若未知可填 '待补充' 或图片中识别出的学生手写答案）",
					},
					"why_wrong": map[string]any{
						"type":        "string",
						"description": "错因反思与思维断层诊断小结",
					},
					"error_tag_codes": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "错因标签代码列表，如 [\"CONCEPT_CONFUSION\", \"MISREAD_CONDITION\", \"INCOMPLETE_STEPS\", \"MEMORY_DECAY\", \"CALCULATION_SLIP\", \"FORMULA_MISUSE\", \"DIAGRAM_ANALYSIS\"]",
					},
					"knowledge_point_codes": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "关联知识点代码列表，如 [\"PHY_8A_05_02\"]",
					},
					"image_urls": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "题目配图或拍照原图 URL 列表（如 [\"/uploads/chat_files/...\"]；留空时自动关联本轮上传图片）",
					},
					"severity": map[string]any{
						"type":        "integer",
						"description": "严重度 1-3（默认 2）",
					},
					"target_user_id": map[string]any{
						"type":        "integer",
						"description": "可选目标学生ID（仅管理员可用）",
					},
				},
				"required": []string{"subject", "stem"},
			},
			Handler: func(ctx context.Context, execCtx ExecContext, rawArgs json.RawMessage) (ToolOutput, error) {
				var args struct {
					Subject             string   `json:"subject"`
					QuestionType        string   `json:"question_type"`
					Stem                string   `json:"stem"`
					Options             []string `json:"options"`
					StandardAnswer      string   `json:"standard_answer"`
					Explanation         string   `json:"explanation"`
					ConsolidationTip    string   `json:"consolidation_tip"`
					MyWrongAnswer       string   `json:"my_wrong_answer"`
					WhyWrong            string   `json:"why_wrong"`
					ErrorTagCodes       []string `json:"error_tag_codes"`
					KnowledgePointCodes []string `json:"knowledge_point_codes"`
					ImageURLs           []string `json:"image_urls"`
					Severity            int      `json:"severity"`
					TargetUserID        uint     `json:"target_user_id"`
				}
				if err := json.Unmarshal(rawArgs, &args); err != nil {
					return ToolOutput{}, fmt.Errorf("参数解析失败: %w", err)
				}
				u, err := resolveTargetUser(execCtx, args.TargetUserID)
				if err != nil {
					return ToolOutput{}, err
				}

				stem := strings.TrimSpace(args.Stem)
				if stem == "" {
					return ToolOutput{}, fmt.Errorf("错题题干 stem 不能为空")
				}
				subj := strings.TrimSpace(args.Subject)
				if subj == "" {
					subj = firstNonEmptyStr(detectSubjectFromPrompt(stem), "物理")
				}
				qType := strings.TrimSpace(args.QuestionType)
				if qType == "" {
					if len(args.Options) > 0 {
						qType = "single_choice"
					} else {
						qType = "short_answer"
					}
				}

				rawImgs := args.ImageURLs
				if len(rawImgs) == 0 && len(execCtx.UploadedImageURLs) > 0 {
					rawImgs = execCtx.UploadedImageURLs
				}
				cleanImgs := make([]string, 0, len(rawImgs))
				seenImg := map[string]bool{}
				for _, img := range rawImgs {
					img = strings.TrimSpace(strings.ReplaceAll(img, "\\", "/"))
					if img == "" {
						continue
					}
					if !strings.HasPrefix(img, "/uploads/") && !strings.HasPrefix(img, "http://") && !strings.HasPrefix(img, "https://") {
						if strings.HasPrefix(img, "uploads/") {
							img = "/" + img
						} else {
							img = "/uploads/" + strings.TrimLeft(img, "/")
						}
					}
					if !seenImg[img] {
						seenImg[img] = true
						cleanImgs = append(cleanImgs, img)
					}
				}

				var tags []model.ErrorTag
				if len(args.ErrorTagCodes) > 0 {
					_ = db.Where("code IN ?", args.ErrorTagCodes).Find(&tags).Error
				}
				if len(tags) == 0 {
					_ = db.Where("code = ?", "CONCEPT_CONFUSION").Find(&tags).Error
				}

				var kps []model.KnowledgePoint
				if len(args.KnowledgePointCodes) > 0 {
					_ = db.Where("code IN ?", args.KnowledgePointCodes).Find(&kps).Error
				}
				if len(kps) == 0 {
					_ = db.Where("subject = ?", subj).Order("importance DESC, id ASC").Limit(1).Find(&kps).Error
				}

				tip := strings.TrimSpace(args.ConsolidationTip)
				if tip == "" && len(kps) > 0 && kps[0].PitfallTip != "" {
					tip = kps[0].PitfallTip
				}
				if tip == "" {
					tip = "审题先圈隐含限定条件，完成后通过变式真题复验巩固。"
				}

				q := model.Question{
					Code:             fmt.Sprintf("Q_AGENT_U%d_%d", u.ID, time.Now().UnixNano()),
					Subject:          subj,
					QuestionType:     qType,
					Stem:             stem,
					OptionsJSON:      model.EncodeStringSlice(args.Options),
					ImagesJSON:       model.EncodeStringSlice(cleanImgs),
					Answer:           strings.TrimSpace(args.StandardAnswer),
					Explanation:      strings.TrimSpace(args.Explanation),
					ConsolidationTip: tip,
					Difficulty:       3,
					Score:            2,
					SourcePaperTitle: "AI 多模态识题录入",
					IsCustom:         true,
					KnowledgePoints:  kps,
					ProneErrorTags:   tags,
				}
				if err := db.Create(&q).Error; err != nil {
					return ToolOutput{}, fmt.Errorf("保存识别题目失败: %w", err)
				}

				severity := args.Severity
				if severity < 1 || severity > 3 {
					severity = 2
				}
				whyNote := strings.TrimSpace(args.WhyWrong)
				if whyNote == "" {
					whyNote = "由 AI 伴学教练从上传图片/文档智能识别录入，建议结合解析补充你的第一反应反思。"
				}
				now := time.Now()
				nextAt := now.Add(12 * time.Hour)
				m := model.Mistake{
					UserID:             u.ID,
					QuestionID:         q.ID,
					Question:           q,
					Subject:            subj,
					MyWrongAnswer:      strings.TrimSpace(args.MyWrongAnswer),
					WhyWrong:           whyNote,
					Severity:           severity,
					Status:             "unconquered",
					MemoryLevel:        0,
					PracticeCount:      1,
					CorrectCount:       0,
					ConsecutiveCorrect: 0,
					InPriorityQueue:    true,
					LastPracticedAt:    &now,
					NextReviewAt:       &nextAt,
					ErrorTags:          tags,
					KnowledgePoints:    kps,
				}
				m.PriorityScore = service.ComputeMistakePriorityScore(m, now)
				if err := db.Create(&m).Error; err != nil {
					return ToolOutput{}, fmt.Errorf("录入错题本失败: %w", err)
				}
				if vk != nil {
					vk.InvalidateUserCaches(ctx, u.ID)
				}

				card := &dto.AgentActionCardDTO{
					Type:         "mistake_recorded",
					Title:        fmt.Sprintf("已将【%s】错题录入错题本 (#%d)", subj, m.ID),
					Description:  TruncateRunes(stem, 86),
					Subject:      subj,
					MistakeID:    m.ID,
					TargetUserID: u.ID,
				}
				summary := fmt.Sprintf("已成功将【%s】题目结构化录入【%s】的错题本 (#%d) 并加入优先练习清单", subj, u.Nickname, m.ID)
				if len(cleanImgs) > 0 {
					summary += fmt.Sprintf("（附 %d 张题目原图）", len(cleanImgs))
				}
				return ToolOutput{
					Data: map[string]any{
						"recorded":         true,
						"mistake_id":       m.ID,
						"question_id":      q.ID,
						"subject":          subj,
						"in_priority_list": true,
						"image_urls":       cleanImgs,
					},
					Summary:    summary,
					ActionCard: card,
				}, nil
			},
		},
	}

	return NewToolRegistry(defs)
}
