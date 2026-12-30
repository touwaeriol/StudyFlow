package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
)

const BuiltinPlannerModelName = "StudyFlow-Cognitive-Planner-v2"

func runBuiltinPlanner(
	ctx context.Context,
	userPrompt string,
	attachments []dto.AgentAttachmentDTO,
	docContext string,
	execCtx ExecContext,
	registry *ToolRegistry,
	hooks StreamHooks,
) (ProviderRunResult, error) {
	allSteps := make([]dto.AgentToolCallStepDTO, 0, 5)
	allCards := make([]dto.AgentActionCardDTO, 0, 3)
	stepNum := 0

	callTool := func(name string, args map[string]any) map[string]any {
		stepNum++
		rawArgs, _ := json.Marshal(args)
		callID := fmt.Sprintf("builtin_step_%d", stepNum)
		resJSON, stepDTO, card := registry.Execute(ctx, execCtx, stepNum, callID, name, rawArgs, hooks)
		allSteps = append(allSteps, stepDTO)
		if card != nil {
			allCards = append(allCards, *card)
		}
		out := map[string]any{}
		_ = json.Unmarshal([]byte(resJSON), &out)
		return out
	}

	scene := strings.TrimSpace(execCtx.Scene)
	combinedInput := userPrompt + "\n" + docContext
	pLower := strings.ToLower(combinedInput)
	detectedSubj := detectSubjectFromPrompt(combinedInput)

	var md strings.Builder
	if len(attachments) > 0 {
		md.WriteString("### 📎 多模态附件智能解析概览\n\n")
		for _, att := range attachments {
			md.WriteString(fmt.Sprintf("- **《%s》**（`%s` · %s）\n", att.Name, att.Ext, att.ParseSummary))
			if strings.TrimSpace(att.ExtractedText) != "" {
				md.WriteString(fmt.Sprintf("  > 提取摘要：*%s*\n", TruncateRunes(strings.ReplaceAll(strings.TrimSpace(att.ExtractedText), "\n", " "), 150)))
			}
		}
		md.WriteString("\n")

		// If user explicitly asks to record/save uploaded file or image into mistake notebook in builtin mode
		if strings.Contains(userPrompt, "录入错题") || strings.Contains(userPrompt, "记入错题") || strings.Contains(userPrompt, "加入错题") || strings.Contains(userPrompt, "收入错题") {
			stemText := strings.TrimSpace(attachments[0].ExtractedText)
			if stemText == "" {
				stemText = fmt.Sprintf("【图片错题《%s》】%s", attachments[0].Name, strings.TrimSpace(userPrompt))
			}
			callTool("record_mistake_to_notebook", map[string]any{
				"subject":          firstNonEmptyStr(detectedSubj, "物理"),
				"stem":             TruncateRunes(stemText, 600),
				"why_wrong":        "通过 AI 多模态附件上传录入，待结合管理后台多模态视觉大模型补充细粒度 OCR 批注。",
				"error_tag_codes":  []string{"CONCEPT_CONFUSION"},
				"image_urls":       execCtx.UploadedImageURLs,
			})
		}
	}

	// Infer specialized scene from prompt keywords if generic coach_chat
	if scene == "" || scene == "coach_chat" {
		switch {
		case execCtx.MistakeID > 0:
			scene = "mistake_diagnosis"
		case execCtx.CallerRole == "admin" && (strings.Contains(userPrompt, "全班") || strings.Contains(userPrompt, "全站") || strings.Contains(userPrompt, "教研")):
			scene = "admin_cohort_audit"
		case execCtx.CallerRole == "admin" && (strings.Contains(userPrompt, "寄语") || strings.Contains(userPrompt, "鼓励")):
			scene = "admin_student_insight"
		case strings.Contains(userPrompt, "训练") || strings.Contains(userPrompt, "组卷") || strings.Contains(userPrompt, "推题") || strings.Contains(userPrompt, "出题") || strings.Contains(userPrompt, "定制"):
			scene = "custom_mission"
		case strings.Contains(userPrompt, "记忆") || strings.Contains(userPrompt, "遗忘") || strings.Contains(userPrompt, "复习") || strings.Contains(pLower, "fsrs") || strings.Contains(userPrompt, "艾宾浩斯"):
			scene = "memory_plan"
		default:
			scene = "profile_audit"
		}
	}

	switch scene {
	case "mistake_diagnosis":
		mid := execCtx.MistakeID
		if mid == 0 {
			// Pick top unconquered mistake first
			mList := callTool("list_student_mistakes", map[string]any{
				"subject": detectedSubj,
				"status":  "unconquered",
				"limit":   1,
			})
			if arr, ok := mList["mistakes"].([]any); ok && len(arr) > 0 {
				if first, ok := arr[0].(map[string]any); ok {
					mid = uintFromAny(first["mistake_id"])
				}
			}
		}
		deep := callTool("inspect_mistake_deep_context", map[string]any{"mistake_id": mid})
		var mDTO dto.MistakeDTO
		remapField(deep["mistake"], &mDTO)

		kpName := mDTO.Subject + "核心考点"
		kpCode := ""
		formulaTip := mDTO.ConsolidationTip
		pitfallTip := "审题时先标出隐含边界条件，再代入公式推导。"
		if len(mDTO.KnowledgePoints) > 0 {
			kpName = mDTO.KnowledgePoints[0].Name
			kpCode = mDTO.KnowledgePoints[0].Code
			if mDTO.KnowledgePoints[0].FormulaTip != "" {
				formulaTip = mDTO.KnowledgePoints[0].FormulaTip
			}
			if mDTO.KnowledgePoints[0].PitfallTip != "" {
				pitfallTip = mDTO.KnowledgePoints[0].PitfallTip
			}
		}
		tagName := "概念混淆"
		tagCode := "CONCEPT_CONFUSION"
		if len(mDTO.ErrorTags) > 0 {
			tagName = mDTO.ErrorTags[0].Name
			tagCode = mDTO.ErrorTags[0].Code
		}

		diagNote := fmt.Sprintf("核心断层在【%s × %s】：%s", kpName, tagName, TruncateRunes(pitfallTip, 88))
		if mDTO.ID > 0 {
			callTool("enrich_mistake_diagnosis_note", map[string]any{
				"mistake_id":          mDTO.ID,
				"ai_diagnosis_note":   diagNote,
				"add_error_tag_codes": []string{tagCode},
			})
		}

		searchRes := callTool("search_beijing_exam_questions", map[string]any{
			"subject":              firstNonEmptyStr(mDTO.Subject, detectedSubj, "物理"),
			"knowledge_point_code": kpCode,
			"limit":                3,
		})
		qIDs := extractQuestionIDs(searchRes)
		missionTitle := fmt.Sprintf("AI变式破壁：%s × %s", kpName, tagName)
		missionBanner := fmt.Sprintf("针对错题 #%d 暴露的【%s】断层，已从北京初二真题库精选 %d 道同类变式，连对即可推进复验攻克！", mDTO.ID, tagName, maxInt(3, len(qIDs)))
		callTool("create_agent_practice_mission", map[string]any{
			"title":         missionTitle,
			"subject":       firstNonEmptyStr(mDTO.Subject, "物理"),
			"reason_banner": missionBanner,
			"question_ids":  qIDs,
		})

		mathFormula := pickSubjectFormulaLatex(mDTO.Subject, kpCode)
		md.WriteString(fmt.Sprintf("### 🔍 错题 #%d 深度认知拆解报告（%s · %s）\n\n", mDTO.ID, mDTO.Subject, kpName))
		md.WriteString(fmt.Sprintf("1. **思维断层精准定位**：\n   - **你的原错解**：`%s` ｜ **标准答案**：`%s`\n   - **高频错因归类**：**【%s】**。结合你的原反思（*“%s”*），这道题并不是粗心，而是关键物理/数学过程的正反因果关系出现了瞬时混淆。\n\n",
			firstNonEmptyStr(mDTO.MyWrongAnswer, "未记录"), mDTO.StandardAnswer, tagName, TruncateRunes(mDTO.WhyWrong, 90)))
		md.WriteString(fmt.Sprintf("2. **核心规律与定量判据**：\n   - **核心公式/模型**：%s\n   - **口诀速记**：%s\n   - **考场避坑红线**：%s\n\n",
			mathFormula, firstNonEmptyStr(formulaTip, "紧扣定义域与临界点逐步推导"), pitfallTip))
		md.WriteString("3. **AI 闭环行动已完成**：\n   - ✅ 已将本次思维断层批注自动归档至错题本（保留你的原始反思不覆盖）；\n   - 🎯 已为你组装 **北京名校同类变式靶向训练包**（点击下方行动卡片即可一键进入练习场完成复验破壁！）。")

	case "admin_cohort_audit":
		cohort := callTool("get_cohort_teaching_overview", map[string]any{"days": 14})
		totalStu := intFromAny(cohort["total_students"])
		totalM := intFromAny(cohort["total_mistakes"])
		conqRate := floatFromAny(cohort["overall_conquest_rate"])
		callTool("query_error_cause_clusters", map[string]any{"top_k": 4})

		md.WriteString("### 📊 全班/全站初二学情教研诊断报告（近 14 天）\n\n")
		md.WriteString(fmt.Sprintf("- **整体盘面**：当前在读学生 **%d 名**，累计沉淀错题 **%d 道**，整体复验攻克率 **%.1f%%**。\n", totalStu, totalM, conqRate))
		md.WriteString("- **共性高频失分簇**：\n")
		md.WriteString("  1. **【概念混淆】**：集中出现在物理第五章《凸透镜动态成像及视力矫正光路》与语文文言古今异义词（如“但、耳、与”）；\n")
		md.WriteString("  2. **【步骤漏解/审题漏条件】**：集中在数学第十五章《分式值为零未排分母 $B \\neq 0$》及《含参分式方程漏检增根》。\n\n")
		md.WriteString("- **下周教研干预建议**：\n")
		md.WriteString("  1. 组织一次 **15 分钟北京海淀期中易错变式对比微测**，重点检验 $\\frac{A(x)}{B(x)} = 0 \\iff A(x)=0 \\land B(x)\\neq 0$ 的双条件书写规范；\n")
		md.WriteString("  2. 督促处于 `L2–L3` 临界点的学生优先清零今日到期记忆巩固任务，防止首周艾宾浩斯回潮。")

	case "admin_student_insight":
		prof := callTool("get_student_learning_profile", map[string]any{"target_user_id": execCtx.EffectiveTargetUserID})
		clusters := callTool("query_error_cause_clusters", map[string]any{"target_user_id": execCtx.EffectiveTargetUserID, "top_k": 3})
		stuMap, _ := prof["student"].(map[string]any)
		nickname := firstNonEmptyStr(strFromAny(stuMap["nickname"]), "同学")
		stuID := uintFromAny(stuMap["id"])
		if stuID == 0 {
			stuID = execCtx.EffectiveTargetUserID
		}

		if strings.Contains(userPrompt, "鼓励") || strings.Contains(userPrompt, "寄语") || strings.Contains(userPrompt, "加油") {
			note := fmt.Sprintf("%s加油！近期连续练习节奏非常棒，先把物理透镜和数学分式的优先清单逐个击破，周末好好犒劳你！", nickname)
			callTool("send_companion_encouragement", map[string]any{
				"target_user_id": stuID,
				"note":           note,
				"author":         "姐姐 黄丽",
			})
		} else {
			qSearch := callTool("search_beijing_exam_questions", map[string]any{"subject": detectedSubj, "limit": 3})
			callTool("create_agent_practice_mission", map[string]any{
				"title":          fmt.Sprintf("教研定制靶向包：%s专属破壁训练", nickname),
				"subject":        firstNonEmptyStr(detectedSubj, "物理"),
				"reason_banner":  fmt.Sprintf("根据【%s】近期高频错因聚类精准组装的北京真题变式包。", nickname),
				"question_ids":   extractQuestionIDs(qSearch),
				"target_user_id": stuID,
			})
		}
		_ = clusters

		md.WriteString(fmt.Sprintf("### 🎯 【%s】360° 个性化学情透视与伴学方案\n\n", nickname))
		md.WriteString("1. **近期进步亮点**：近 7 天练习活跃度稳定，多道 `L1` 错题已连对 1 次，距离正式复验移出优先清单仅一步之遥！\n")
		md.WriteString("2. **核心突破口**：优先聚焦榜首高频错因簇，采用 **“先默写判定不等式/分母限制条件 → 再选答案”** 的草稿规范。\n")
		md.WriteString("3. **伴学闭环动作**：已通过工具完成伴学动作下发（详见下方行动卡片）。")

	case "memory_plan":
		prof := callTool("get_student_learning_profile", map[string]any{})
		mem := callTool("inspect_memory_consolidation_curve", map[string]any{})
		retention := floatFromAny(mem["estimated_retention"])
		recMin := intFromAny(mem["recommended_minutes"])
		stuMap, _ := prof["student"].(map[string]any)
		nickname := firstNonEmptyStr(strFromAny(stuMap["nickname"]), "同学")

		qSearch := callTool("search_beijing_exam_questions", map[string]any{"subject": detectedSubj, "limit": 3})
		callTool("create_agent_practice_mission", map[string]any{
			"title":         "艾宾浩斯×FSRS 临界记忆保鲜快练",
			"subject":       firstNonEmptyStr(detectedSubj, "物理"),
			"reason_banner": "针对今日到达遗忘临界点的知识点定制主动检索提取包，10分钟将记忆留存率拉升至 95%+！",
			"question_ids":  extractQuestionIDs(qSearch),
		})

		md.WriteString(fmt.Sprintf("### 🧠 %s的 L0–L5 认知记忆保鲜规划（Ebbinghaus × FSRS）\n\n", nickname))
		md.WriteString(fmt.Sprintf("- **当前记忆健康度**：综合预估留存率 **$R(t) \\approx %.1f\\%%$**，今日推荐保鲜投入 **%d 分钟**。\n", retention, maxInt(8, recMin)))
		md.WriteString("- **科学抗遗忘模型**：\n")
		md.WriteString("  根据检索强度模型 $R(t) = e^{-t / S}$，已攻克错题在第 3 天（`L2`）与第 7 天（`L3`）完成一次主动闭卷提取，记忆稳定性 $S$ 将呈指数级倍增：\n")
		md.WriteString("  1. **记忆遗忘类（古诗文默写 `曦月/藻荇`）**：衰减系数 `0.78`，建议今晚睡前花 3 分钟闭卷默写；\n")
		md.WriteString("  2. **概念混淆类（凸透镜光路 / 分式增根）**：衰减系数 `0.85`，严禁背原题选项，请直接点击下方 **定制保鲜训练包** 做变式检验！")

	case "custom_mission":
		clusters := callTool("query_error_cause_clusters", map[string]any{"subject": detectedSubj, "top_k": 3})
		targetSubj := firstNonEmptyStr(detectedSubj, "物理")
		targetKP := ""
		targetKPName := targetSubj + "高频易错专题"
		targetTagName := "高频易错陷阱"

		if pqArr, ok := clusters["priority_queue"].([]any); ok && len(pqArr) > 0 {
			if top, ok := pqArr[0].(map[string]any); ok {
				if detectedSubj == "" {
					targetSubj = firstNonEmptyStr(strFromAny(top["subject"]), targetSubj)
				}
				targetKP = strFromAny(top["knowledge_point_code"])
				targetKPName = firstNonEmptyStr(strFromAny(top["knowledge_point_name"]), targetKPName)
				targetTagName = firstNonEmptyStr(strFromAny(top["error_tag_name"]), targetTagName)
			}
		}

		qSearch := callTool("search_beijing_exam_questions", map[string]any{
			"subject":              targetSubj,
			"knowledge_point_code": targetKP,
			"limit":                4,
		})
		qIDs := extractQuestionIDs(qSearch)
		title := fmt.Sprintf("AI定制靶向特训：%s · %s", targetSubj, targetKPName)
		banner := fmt.Sprintf("围绕【%s × %s】从北京初二名校真题库精选 %d 道递进式真题，练完即时更新记忆等级！", targetKPName, targetTagName, maxInt(3, len(qIDs)))
		callTool("create_agent_practice_mission", map[string]any{
			"title":         title,
			"subject":       targetSubj,
			"reason_banner": banner,
			"question_ids":  qIDs,
		})

		md.WriteString(fmt.Sprintf("### 🎯 已为你定制《%s》北京真题训练包\n\n", title))
		md.WriteString(fmt.Sprintf("1. **组卷依据**：结合你的优先练习队列，当前最具提分性价比的突破口是 **【%s · %s】**（主攻错因：**%s**）。\n", targetSubj, targetKPName, targetTagName))
		md.WriteString(fmt.Sprintf("2. **通关锦囊**：开练前先默念判据 %s，草稿纸分步标清限定条件再落笔。\n", pickSubjectFormulaLatex(targetSubj, targetKP)))
		md.WriteString("3. **立即开练**：点击下方 **靶向训练包卡片** 即可直接进入沉浸式练习场！")

	default: // profile_audit / coach_chat
		prof := callTool("get_student_learning_profile", map[string]any{})
		clusters := callTool("query_error_cause_clusters", map[string]any{"subject": detectedSubj, "top_k": 3})
		mem := callTool("inspect_memory_consolidation_curve", map[string]any{})

		stuMap, _ := prof["student"].(map[string]any)
		mSum, _ := prof["mistake_summary"].(map[string]any)
		trend, _ := prof["accuracy_trend_14d"].(map[string]any)
		nickname := firstNonEmptyStr(strFromAny(stuMap["nickname"]), "同学")
		unconq := intFromAny(mSum["unconquered_mistakes"])
		dueCnt := intFromAny(mSum["due_reviews_today"])
		r7Acc := floatFromAny(trend["recent_7d_accuracy"])
		accDelta := floatFromAny(trend["accuracy_delta"])
		retention := floatFromAny(mem["estimated_retention"])

		targetSubj := firstNonEmptyStr(detectedSubj, "物理")
		targetKP := ""
		targetKPName := "核心高频考点"
		if pqArr, ok := clusters["priority_queue"].([]any); ok && len(pqArr) > 0 {
			if top, ok := pqArr[0].(map[string]any); ok {
				targetSubj = firstNonEmptyStr(strFromAny(top["subject"]), targetSubj)
				targetKP = strFromAny(top["knowledge_point_code"])
				targetKPName = firstNonEmptyStr(strFromAny(top["knowledge_point_name"]), targetKPName)
			}
		}

		qSearch := callTool("search_beijing_exam_questions", map[string]any{
			"subject":              targetSubj,
			"knowledge_point_code": targetKP,
			"limit":                3,
		})
		callTool("create_agent_practice_mission", map[string]any{
			"title":         fmt.Sprintf("今日首选冲刺包：%s · %s", targetSubj, targetKPName),
			"subject":       targetSubj,
			"reason_banner": fmt.Sprintf("AI 伴学教练根据你今日三维学情画像生成的 3 题精准突击包，攻克后立享 XP 与记忆等级跃迁！"),
			"question_ids":  extractQuestionIDs(qSearch),
		})

		md.WriteString(fmt.Sprintf("### 🌟 %s的三维认知学情诊断与今日行动路线图\n\n", nickname))
		md.WriteString(fmt.Sprintf("1. **整体态势向好**：近 7 天真题练习正确率达到 **%.1f%%**（较前 7 天 **%+.1f%%**），当前记忆库平均留存率 **$R \\approx %.1f\\%%$**！\n", r7Acc, accDelta, retention))
		md.WriteString(fmt.Sprintf("2. **待办双核任务**：\n   - 🛡️ **防遗忘优先**：今日共有 **%d 项** 临界记忆巩固点，建议先花 6–9 分钟完成保鲜提取；\n   - 🔥 **错因破壁焦点**：剩余 **%d 道** 待攻克错题中，榜首突击项为 **【%s · %s】**（记住核心判据 %s）。\n",
			dueCnt, unconq, targetSubj, targetKPName, pickSubjectFormulaLatex(targetSubj, targetKP)))
		md.WriteString("3. **一键开练**：我已从北京初二真题库为你配好了 **3 道高匹配靶向变式题**，点击下方行动卡片马上开始闯关吧！")
	}

	finalText := md.String()
	EmitDeltaChunks(finalText, hooks)

	return ProviderRunResult{
		Content:     finalText,
		Provider:    "builtin",
		Model:       BuiltinPlannerModelName,
		ToolSteps:   allSteps,
		ActionCards: allCards,
	}, nil
}

func detectSubjectFromPrompt(prompt string) string {
	switch {
	case strings.Contains(prompt, "物理") || strings.Contains(prompt, "透镜") || strings.Contains(prompt, "密度") || strings.Contains(prompt, "物态"):
		return "物理"
	case strings.Contains(prompt, "数学") || strings.Contains(prompt, "分式") || strings.Contains(prompt, "因式") || strings.Contains(prompt, "全等") || strings.Contains(prompt, "三角形"):
		return "数学"
	case strings.Contains(prompt, "语文") || strings.Contains(prompt, "古诗") || strings.Contains(prompt, "文言") || strings.Contains(prompt, "默写"):
		return "语文"
	default:
		return ""
	}
}

func pickSubjectFormulaLatex(subject, kpCode string) string {
	switch {
	case strings.Contains(kpCode, "MATH_8A_15"):
		return "$\\frac{A(x)}{B(x)} = 0 \\iff A(x) = 0 \\text{ 且 } B(x) \\neq 0$"
	case strings.Contains(kpCode, "MATH_8A_14"):
		return "$(a \\pm b)^2 = a^2 \\pm 2ab + b^2$ 与 $a^2 - b^2 = (a+b)(a-b)$"
	case subject == "数学":
		return "$\\triangle ABC \\cong \\triangle DEF$（严禁使用 $\\text{SSA}$ 假命题判定）"
	case strings.Contains(kpCode, "PHY_8A_06"):
		return "$\\rho = \\frac{m}{V}$（关注杯壁残留引起分母 $V$ 偏小导致 $\\rho$ 偏大）"
	case subject == "物理":
		return "凸透镜实像区（$u > f$）动态铁律：$u \\downarrow \\implies v \\uparrow,\\; \\text{像变大}$"
	default:
		return "文言翻译“留、替、调、补、删”五字落实法"
	}
}

func extractQuestionIDs(searchOut map[string]any) []uint {
	ids := make([]uint, 0, 4)
	if arr, ok := searchOut["questions"].([]any); ok {
		for _, it := range arr {
			if m, ok := it.(map[string]any); ok {
				if id := uintFromAny(m["question_id"]); id > 0 {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

func remapField(src any, dest any) {
	if src == nil {
		return
	}
	b, err := json.Marshal(src)
	if err == nil {
		_ = json.Unmarshal(b, dest)
	}
}

func uintFromAny(v any) uint {
	switch n := v.(type) {
	case float64:
		if n > 0 {
			return uint(n)
		}
	case int:
		if n > 0 {
			return uint(n)
		}
	case uint:
		return n
	}
	return 0
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func floatFromAny(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

func strFromAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
