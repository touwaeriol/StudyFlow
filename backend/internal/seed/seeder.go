package seed

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// FlexStr cleanly unmarshals JSON string, number, or array (e.g. [1,3,7,15,30] -> "1天 → 3天 → 7天 → 15天 → 30天").
type FlexStr string

func (f *FlexStr) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*f = FlexStr(s)
		return nil
	}
	if trimmed[0] == '[' {
		var arr []any
		if err := json.Unmarshal(trimmed, &arr); err == nil {
			parts := make([]string, 0, len(arr))
			for _, item := range arr {
				s := fmt.Sprintf("%v", item)
				if !strings.Contains(s, "天") && !strings.Contains(s, "时") {
					s += "天"
				}
				parts = append(parts, s)
			}
			*f = FlexStr(strings.Join(parts, " → "))
			return nil
		}
	}
	*f = FlexStr(string(trimmed))
	return nil
}

type SyncStats struct {
	SeedDirUsed    string `json:"seed_dir_used"`
	ScannedFiles   int    `json:"scanned_files"`
	PapersSynced   int    `json:"papers_synced"`
	QuestionsTotal int    `json:"questions_total"`
	Message        string `json:"message"`
}

func ResolveSeedDir(configured string) string {
	candidates := []string{}
	if strings.TrimSpace(configured) != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates,
		"./data/seed",
		"./backend/data/seed",
		"../data/seed",
		"../backend/data/seed",
		"../../data/seed",
		"../../backend/data/seed",
	)
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			// Check if at least one seed json exists in this directory
			for _, fn := range []string{"questions.json", "exam_papers.json", "knowledge_points.json", "error_tags.json"} {
				if _, fErr := os.Stat(filepath.Join(dir, fn)); fErr == nil {
					return dir
				}
			}
		}
	}
	return ""
}

func decodeSeedSlice[T any](path string) ([]T, bool) {
	raw, err := os.ReadFile(path)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil, false
	}
	// Strip UTF-8 BOM if present
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false
	}
	if trimmed[0] == '[' {
		var list []T
		if err := json.Unmarshal(trimmed, &list); err == nil {
			return list, true
		}
	}
	var wrapped struct {
		Items []T `json:"items"`
		Data  []T `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &wrapped); err == nil {
		if len(wrapped.Items) > 0 {
			return wrapped.Items, true
		}
		if len(wrapped.Data) > 0 {
			return wrapped.Data, true
		}
	}
	return nil, false
}

func SeedAll(db *gorm.DB, cfg config.Config) error {
	_, err := SyncQuestionBank(db, cfg.SeedDir, cfg.QuestionBankDir)
	if err != nil {
		return err
	}
	return SeedDemoUsersAndHistoryWithConfig(db, cfg)
}

func SyncQuestionBank(db *gorm.DB, configuredSeedDir, scanDir string) (SyncStats, error) {
	seedDir := ResolveSeedDir(configuredSeedDir)

	// 1. Error Tags: prefer rich disk error_tags.json when present; fall back to builtin baseline
	var tagSeeds []SeedErrorTag
	if seedDir != "" {
		if diskTags, ok := decodeSeedSlice[SeedErrorTag](filepath.Join(seedDir, "error_tags.json")); ok && len(diskTags) >= 6 {
			tagSeeds = diskTags
		}
	}
	if len(tagSeeds) == 0 {
		tagSeeds = BuiltinErrorTags()
	}
	for _, ts := range tagSeeds {
		code := strings.TrimSpace(ts.Code)
		if code == "" {
			continue
		}
		intervals := strings.TrimSpace(string(ts.RecommendedIntervals))
		if intervals == "" {
			intervals = "1天 → 3天 → 7天 → 15天 → 30天"
		}
		sw := ts.SeverityWeight
		if sw <= 0 {
			sw = 1.15
		}
		mf := ts.MemoryIntervalFactor
		if mf <= 0 {
			mf = 0.95
		}
		color := ts.Color
		if color == "" {
			color = "#EF4444"
		}
		icon := ts.Icon
		if icon == "" {
			icon = "Warning"
		}
		cat := ts.Category
		if cat == "" {
			cat = "认知理解"
		}
		var existing model.ErrorTag
		if err := db.Where("code = ?", code).First(&existing).Error; err == nil {
			existing.Name = ts.Name
			existing.Category = cat
			existing.Color = color
			existing.Icon = icon
			existing.SeverityWeight = sw
			existing.MemoryIntervalFactor = mf
			existing.RecommendedIntervals = intervals
			if ts.CoachAdvice != "" {
				existing.CoachAdvice = ts.CoachAdvice
			}
			_ = db.Save(&existing).Error
		} else {
			_ = db.Create(&model.ErrorTag{
				Code:                 code,
				Name:                 ts.Name,
				Category:             cat,
				Color:                color,
				Icon:                 icon,
				SeverityWeight:       sw,
				MemoryIntervalFactor: mf,
				RecommendedIntervals: intervals,
				CoachAdvice:          ts.CoachAdvice,
			}).Error
		}
	}

	// 2. Knowledge Points: prefer rich disk knowledge_points.json when present; fall back to builtin baseline
	var kpSeeds []SeedKnowledgePoint
	if seedDir != "" {
		if diskKPs, ok := decodeSeedSlice[SeedKnowledgePoint](filepath.Join(seedDir, "knowledge_points.json")); ok && len(diskKPs) >= 10 {
			kpSeeds = diskKPs
		}
	}
	if len(kpSeeds) == 0 {
		kpSeeds = BuiltinKnowledgePoints()
	}
	for _, ks := range kpSeeds {
		code := strings.TrimSpace(ks.Code)
		if code == "" {
			continue
		}
		diff := ks.Difficulty
		if diff <= 0 {
			diff = 3
		}
		imp := ks.Importance
		if imp <= 0 {
			imp = 4
		}
		var existing model.KnowledgePoint
		if err := db.Where("code = ?", code).First(&existing).Error; err == nil {
			existing.Subject = ks.Subject
			existing.Chapter = ks.Chapter
			existing.Name = ks.Name
			if ks.Description != "" {
				existing.Description = ks.Description
			}
			if ks.FormulaTip != "" {
				existing.FormulaTip = ks.FormulaTip
			}
			if ks.PitfallTip != "" {
				existing.PitfallTip = ks.PitfallTip
			}
			existing.Difficulty = diff
			existing.Importance = imp
			_ = db.Save(&existing).Error
		} else {
			_ = db.Create(&model.KnowledgePoint{
				Code:        code,
				Subject:     ks.Subject,
				Chapter:     ks.Chapter,
				Name:        ks.Name,
				Description: ks.Description,
				FormulaTip:  ks.FormulaTip,
				PitfallTip:  ks.PitfallTip,
				Difficulty:  diff,
				Importance:  imp,
			}).Error
		}
	}

	// 3. Exam Papers & Questions: prefer rich disk JSON if >=10 questions exist; else use builtin fallback
	var paperSeeds []SeedExamPaper
	var questionSeeds []SeedQuestion
	usedDiskBank := false

	if seedDir != "" {
		diskPapers, okP := decodeSeedSlice[SeedExamPaper](filepath.Join(seedDir, "exam_papers.json"))
		diskQuestions, okQ := decodeSeedSlice[SeedQuestion](filepath.Join(seedDir, "questions.json"))
		if okQ && len(diskQuestions) >= 10 {
			usedDiskBank = true
			if okP && len(diskPapers) > 0 {
				paperSeeds = diskPapers
			} else {
				paperSeeds = BuiltinExamPapers()
			}
			questionSeeds = diskQuestions
		}
	}
	if !usedDiskBank {
		paperSeeds = BuiltinExamPapers()
		questionSeeds = BuiltinQuestions()
	}

	paperByCode := map[string]model.ExamPaper{}
	for _, ps := range paperSeeds {
		code := strings.TrimSpace(ps.Code)
		if code == "" {
			continue
		}
		yr := strings.TrimSpace(string(ps.Year))
		if yr == "" {
			yr = "2026"
		}
		var existing model.ExamPaper
		if err := db.Where("code = ?", code).First(&existing).Error; err == nil {
			existing.Title = ps.Title
			existing.Subject = ps.Subject
			existing.Year = yr
			existing.District = ps.District
			existing.School = ps.School
			existing.PaperType = ps.PaperType
			existing.FileName = ps.FileName
			existing.HasOfficialAnswer = ps.HasOfficialAnswer
			existing.QuestionCount = ps.QuestionCount
			existing.Summary = ps.Summary
			_ = db.Save(&existing).Error
			paperByCode[code] = existing
		} else {
			created := model.ExamPaper{
				Code:              code,
				Title:             ps.Title,
				Subject:           ps.Subject,
				Year:              yr,
				District:          ps.District,
				School:            ps.School,
				PaperType:         ps.PaperType,
				FileName:          ps.FileName,
				HasOfficialAnswer: ps.HasOfficialAnswer,
				QuestionCount:     ps.QuestionCount,
				Summary:           ps.Summary,
			}
			_ = db.Create(&created).Error
			paperByCode[code] = created
		}
	}
	// Reload all papers into map
	var allPapers []model.ExamPaper
	_ = db.Find(&allPapers).Error
	for _, p := range allPapers {
		paperByCode[p.Code] = p
	}

	// Build lookup maps for KPs and ErrorTags
	var allKPs []model.KnowledgePoint
	_ = db.Find(&allKPs).Error
	kpByCode := map[string]model.KnowledgePoint{}
	for _, kp := range allKPs {
		kpByCode[kp.Code] = kp
	}

	var allTags []model.ErrorTag
	_ = db.Find(&allTags).Error
	tagByCode := map[string]model.ErrorTag{}
	for _, et := range allTags {
		tagByCode[et.Code] = et
	}

	for _, qs := range questionSeeds {
		code := strings.TrimSpace(qs.Code)
		if code == "" || strings.TrimSpace(qs.Stem) == "" {
			continue
		}
		qType := strings.TrimSpace(qs.QuestionType)
		if qType == "" {
			qType = "single_choice"
		}
		diff := qs.Difficulty
		if diff <= 0 {
			diff = 3
		}
		score := qs.Score
		if score <= 0 {
			score = 2
		}

		var paperID uint = 0
		paperTitle := ""
		if p, ok := paperByCode[qs.PaperCode]; ok {
			paperID = p.ID
			paperTitle = p.Title
		}

		kps := make([]model.KnowledgePoint, 0, len(qs.KnowledgePointCodes))
		for _, kc := range qs.KnowledgePointCodes {
			if kp, ok := kpByCode[kc]; ok {
				kps = append(kps, kp)
			}
		}
		tagCodes := qs.ProneErrorTagCodes
		if len(tagCodes) == 0 {
			tagCodes = qs.ErrorTagCodesAlt
		}
		tags := make([]model.ErrorTag, 0, len(tagCodes))
		for _, tc := range tagCodes {
			if et, ok := tagByCode[tc]; ok {
				tags = append(tags, et)
			}
		}

		normalizedImages := make([]string, 0, len(qs.Images))
		for _, img := range qs.Images {
			img = strings.TrimSpace(strings.ReplaceAll(img, "\\", "/"))
			if img == "" {
				continue
			}
			switch {
			case strings.HasPrefix(img, "http://"), strings.HasPrefix(img, "https://"), strings.HasPrefix(img, "/uploads/"):
				// keep as-is
			case strings.HasPrefix(img, "uploads/"):
				img = "/" + img
			case strings.HasPrefix(img, "exam_media/"):
				img = "/uploads/" + img
			case !strings.HasPrefix(img, "/"):
				img = "/uploads/exam_media/" + img
			}
			normalizedImages = append(normalizedImages, img)
		}

		var existing model.Question
		if err := db.Where("code = ?", code).First(&existing).Error; err == nil {
			existing.Subject = qs.Subject
			existing.QuestionType = qType
			existing.Stem = qs.Stem
			existing.OptionsJSON = model.EncodeStringSlice(qs.Options)
			existing.ImagesJSON = model.EncodeStringSlice(normalizedImages)
			existing.Answer = qs.Answer
			existing.Explanation = qs.Explanation
			existing.ConsolidationTip = qs.ConsolidationTip
			existing.Difficulty = diff
			existing.Score = score
			existing.PaperID = paperID
			existing.SourcePaperTitle = paperTitle
			_ = db.Save(&existing).Error
			if len(kps) > 0 {
				_ = db.Model(&existing).Association("KnowledgePoints").Replace(kps)
			}
			if len(tags) > 0 {
				_ = db.Model(&existing).Association("ProneErrorTags").Replace(tags)
			}
		} else {
			newQ := model.Question{
				Code:             code,
				Subject:          qs.Subject,
				QuestionType:     qType,
				Stem:             qs.Stem,
				OptionsJSON:      model.EncodeStringSlice(qs.Options),
				ImagesJSON:       model.EncodeStringSlice(normalizedImages),
				Answer:           qs.Answer,
				Explanation:      qs.Explanation,
				ConsolidationTip: qs.ConsolidationTip,
				Difficulty:       diff,
				Score:            score,
				PaperID:          paperID,
				SourcePaperTitle: paperTitle,
				KnowledgePoints:  kps,
				ProneErrorTags:   tags,
			}
			_ = db.Create(&newQ).Error
		}
	}

	// Count total papers & questions in DB
	var papersCount int64
	var questionsCount int64
	_ = db.Model(&model.ExamPaper{}).Count(&papersCount).Error
	_ = db.Model(&model.Question{}).Where("is_custom = ?", false).Count(&questionsCount).Error

	scannedFiles := countLocalExamFiles(scanDir)
	if scannedFiles == 0 {
		scannedFiles = int(papersCount)
	}

	srcLabel := "内置北京初二真题种子库"
	if usedDiskBank && seedDir != "" {
		srcLabel = fmt.Sprintf("本地真题种子目录 (%s)", seedDir)
	}
	log.Printf("[Seed] Question bank ready from %s: %d papers, %d questions", srcLabel, papersCount, questionsCount)

	return SyncStats{
		SeedDirUsed:    seedDir,
		ScannedFiles:   scannedFiles,
		PapersSynced:   int(papersCount),
		QuestionsTotal: int(questionsCount),
		Message:        fmt.Sprintf("已扫描 %d 份本地试卷文件，同步 %d 套结构化真题卷、共 %d 道真题入库！", scannedFiles, papersCount, questionsCount),
	}, nil
}

func countLocalExamFiles(scanDir string) int {
	scanDir = strings.TrimSpace(scanDir)
	if scanDir == "" {
		return 0
	}
	entries, err := os.ReadDir(scanDir)
	if err != nil {
		return 0
	}
	cnt := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".docx" || ext == ".doc" || ext == ".pdf" {
			cnt++
		}
	}
	return cnt
}

func SeedDemoUsersAndHistory(db *gorm.DB) error {
	return SeedDemoUsersAndHistoryWithConfig(db, config.Config{
		AdminInitPassword:       "admin123",
		XiaohangInitPassword:    "student123",
		PeerStudentInitPassword: "student123",
	})
}

func SeedDemoUsersAndHistoryWithConfig(db *gorm.DB, cfg config.Config) error {
	var userCount int64
	if err := db.Model(&model.User{}).Count(&userCount).Error; err != nil {
		return err
	}
	if userCount > 0 {
		return nil
	}

	xhPwd := strings.TrimSpace(cfg.XiaohangInitPassword)
	if xhPwd == "" {
		xhPwd = "student123"
	}
	peerPwd := strings.TrimSpace(cfg.PeerStudentInitPassword)
	if peerPwd == "" {
		peerPwd = xhPwd
	}
	admPwd := strings.TrimSpace(cfg.AdminInitPassword)
	if admPwd == "" {
		admPwd = "admin123"
	}

	now := time.Now()
	xiaohangHash, _ := bcrypt.GenerateFromPassword([]byte(xhPwd), bcrypt.DefaultCost)
	peerHash, _ := bcrypt.GenerateFromPassword([]byte(peerPwd), bcrypt.DefaultCost)
	adminHash, _ := bcrypt.GenerateFromPassword([]byte(admPwd), bcrypt.DefaultCost)

	activeNow := now.Add(-12 * time.Minute)
	activeYesterday := now.Add(-18 * time.Hour)
	activeTwoHours := now.Add(-2 * time.Hour)

	xiaohang := model.User{
		Username:         "xiaohang",
		PasswordHash:     string(xiaohangHash),
		Nickname:         "小航",
		Role:             "student",
		Grade:            "初二(上) · 理工附分",
		StreakDays:       6,
		XP:               1280,
		DailyGoal:        10,
		ParentNote:       "小航加油！期末物理透镜和数学分式咱们一点点啃下来，攻克完这周清单姐姐周末带你去吃烤肉！",
		ParentNoteAuthor: "姐姐 黄丽",
		Status:           "active",
		LastActiveAt:     &activeNow,
	}
	lin := model.User{
		Username:         "student",
		PasswordHash:     string(peerHash),
		Nickname:         "林宇轩",
		Role:             "student",
		Grade:            "初二(上) · 海淀实验",
		StreakDays:       4,
		XP:               860,
		DailyGoal:        10,
		ParentNote:       "宇轩这周数学全等辅助线进步很大，注意分式去分母别漏乘常数项！",
		ParentNoteAuthor: "教研导师",
		Status:           "active",
		LastActiveAt:     &activeYesterday,
	}
	chenmo := model.User{
		Username:         "chenmo",
		PasswordHash:     string(peerHash),
		Nickname:         "陈默",
		Role:             "student",
		Grade:            "初二(上) · 东城二中分",
		StreakDays:       8,
		XP:               1540,
		DailyGoal:        12,
		ParentNote:       "连续打卡8天非常稳！继续保持到期记忆抽查清零节奏！",
		ParentNoteAuthor: "教研导师",
		Status:           "active",
		LastActiveAt:     &activeTwoHours,
	}
	admin := model.User{
		Username:     "admin",
		PasswordHash: string(adminHash),
		Nickname:     "黄丽 (教研与伴学管理)",
		Role:         "admin",
		Grade:        "教研伴学组",
		StreakDays:   14,
		XP:           3200,
		DailyGoal:    10,
		Status:       "active",
		LastActiveAt: &activeNow,
	}

	for _, u := range []*model.User{&xiaohang, &lin, &chenmo, &admin} {
		if err := db.Create(u).Error; err != nil {
			return err
		}
	}

	// Load all non-custom questions, tags, and KPs for realistic mistake binding
	var allQuestions []model.Question
	_ = db.Preload("KnowledgePoints").Preload("ProneErrorTags").Where("is_custom = ?", false).Order("id ASC").Find(&allQuestions).Error
	if len(allQuestions) == 0 {
		return nil
	}

	var allTags []model.ErrorTag
	_ = db.Find(&allTags).Error
	tagMap := map[string]model.ErrorTag{}
	for _, t := range allTags {
		tagMap[t.Code] = t
	}

	var allKPs []model.KnowledgePoint
	_ = db.Find(&allKPs).Error
	kpMap := map[string]model.KnowledgePoint{}
	for _, kp := range allKPs {
		kpMap[kp.Code] = kp
	}

	type mistakeSpec struct {
		subject          string
		keywords         []string
		fallbackKP       string
		tagCodes         []string
		whyWrong         string
		wrongTextHint    string
		severity         int
		status           string // "unconquered" | "conquered"
		memoryLevel      int
		practiceCount    int
		correctCount     int
		consecutive      int
		createdAgoHours  float64
		lastPracAgoHours float64
		nextRevHours     float64 // negative = due/overdue today!
	}

	// 12 realistic mistakes for xiaohang: 5 物理 + 4 数学 + 3 语文
	// 7 unconquered (in_priority_queue: true, L0/L1, 3 with consecutive_correct: 1 ready to conquer!)
	// 5 conquered (in_priority_queue: false, L2/L3/L4, 3 with nextRevHours <= 0 so Due Today immediately has rich items!)
	xhSpecs := []mistakeSpec{
		// 1. 物理 (unconquered, L1, streak=1 -> ready to conquer on next right!)
		{
			subject:          "物理",
			keywords:         []string{"近视", "凹透镜", "眼镜", "光屏"},
			fallbackKP:       "PHY_8A_05_02",
			tagCodes:         []string{"CONCEPT_CONFUSION", "DIAGRAM_ANALYSIS"},
			whyWrong:         "拿走近视眼镜（凹透镜）后，把凹透镜的发散作用记反了，以为光线推迟会聚把光屏往远移了，其实是提前会聚应靠近凸透镜！",
			severity:         3,
			status:           "unconquered",
			memoryLevel:      1,
			practiceCount:    2,
			correctCount:     1,
			consecutive:      1,
			createdAgoHours:  96,
			lastPracAgoHours: 22,
			nextRevHours:     2,
		},
		// 2. 物理 (unconquered, L0, shares PHY_8A_05_02 + CONCEPT_CONFUSION so Priority #1 clusters 2 mistakes!)
		{
			subject:          "物理",
			keywords:         []string{"焦距", "蜡烛", "25", "16", "凸透镜"},
			fallbackKP:       "PHY_8A_05_02",
			tagCodes:         []string{"CONCEPT_CONFUSION", "MISREAD_CONDITION"},
			whyWrong:         "物距从 16cm 移到 25cm 时没先标 f=10cm、2f=20cm 的区间，把‘物远像近像变小’记成了像变大。",
			severity:         3,
			status:           "unconquered",
			memoryLevel:      0,
			practiceCount:    2,
			correctCount:     0,
			consecutive:      0,
			createdAgoHours:  72,
			lastPracAgoHours: 16,
			nextRevHours:     -2,
		},
		// 3. 物理 (unconquered, L0, 密度测量误差)
		{
			subject:          "物理",
			keywords:         []string{"密度", "盐水", "量筒", "天平", "烧杯"},
			fallbackKP:       "PHY_8A_06_02",
			tagCodes:         []string{"CONCEPT_CONFUSION", "FORMULA_MISUSE"},
			whyWrong:         "烧杯壁残留盐水导致量筒测出体积 V 偏小，分母变小应该使算出的密度 ρ=m/V 偏大，我当时直觉选了偏小。",
			severity:         3,
			status:           "unconquered",
			memoryLevel:      0,
			practiceCount:    1,
			correctCount:     0,
			consecutive:      0,
			createdAgoHours:  54,
			lastPracAgoHours: 54,
			nextRevHours:     4,
		},
		// 4. 物理 (conquered, L2, DUE NOW -> nextRevHours = -5!)
		{
			subject:          "物理",
			keywords:         []string{"白气", "冰花", "物态", "液化", "凝华"},
			fallbackKP:       "PHY_8A_03_02",
			tagCodes:         []string{"CONCEPT_CONFUSION"},
			whyWrong:         "曾误以为看到的‘白气’是水蒸气、冬天冰花结在窗外侧；现已掌握白气是液化小水珠且冰花在室内热气一侧！",
			severity:         2,
			status:           "conquered",
			memoryLevel:      2,
			practiceCount:    3,
			correctCount:     2,
			consecutive:      2,
			createdAgoHours:  180,
			lastPracAgoHours: 77,
			nextRevHours:     -5,
		},
		// 5. 物理 (conquered, L3, upcoming in +2 days)
		{
			subject:          "物理",
			keywords:         []string{"平均速度", "前半程", "s-t", "速度"},
			fallbackKP:       "PHY_8A_01_02",
			tagCodes:         []string{"FORMULA_MISUSE"},
			whyWrong:         "第一次直接算了 (4+6)/2=5m/s，后来牢记 v=总路程÷总时间=4.8m/s，连续两次变式复验全对。",
			severity:         2,
			status:           "conquered",
			memoryLevel:      3,
			practiceCount:    4,
			correctCount:     3,
			consecutive:      3,
			createdAgoHours:  240,
			lastPracAgoHours: 120,
			nextRevHours:     48,
		},
		// 6. 数学 (unconquered, L1, streak=1 -> ready to conquer!)
		{
			subject:          "数学",
			keywords:         []string{"分式", "值为 0", "值为0", "有意义"},
			fallbackKP:       "MATH_8A_15_01",
			tagCodes:         []string{"MISREAD_CONDITION", "INCOMPLETE_STEPS"},
			whyWrong:         "只解了分子 x²-4=0 得到 ±2 就直接选了 C，漏掉了分母 x-2≠0 排除 x=2 这一步！",
			severity:         3,
			status:           "unconquered",
			memoryLevel:      1,
			practiceCount:    2,
			correctCount:     1,
			consecutive:      1,
			createdAgoHours:  84,
			lastPracAgoHours: 20,
			nextRevHours:     3,
		},
		// 7. 数学 (unconquered, L0, 分式方程含参无解/增根)
		{
			subject:          "数学",
			keywords:         []string{"无解", "增根", "分式方程"},
			fallbackKP:       "MATH_8A_15_03",
			tagCodes:         []string{"INCOMPLETE_STEPS", "CONCEPT_CONFUSION"},
			whyWrong:         "没注意到 2-x 和 x-2 互为相反数需要提负号，而且把增根 x=2 代入时符号算反了。",
			severity:         3,
			status:           "unconquered",
			memoryLevel:      0,
			practiceCount:    2,
			correctCount:     0,
			consecutive:      0,
			createdAgoHours:  60,
			lastPracAgoHours: 18,
			nextRevHours:     6,
		},
		// 8. 数学 (unconquered, L1, streak=1, 完全平方式/因式分解)
		{
			subject:          "数学",
			keywords:         []string{"完全平方", "因式分解", "多项式"},
			fallbackKP:       "MATH_8A_14_02",
			tagCodes:         []string{"INCOMPLETE_STEPS", "CALCULATION_SLIP"},
			whyWrong:         "求完全平方式中间项参数时只写了正数 +8 的情况，漏掉了 -8 的负号分支解！",
			severity:         2,
			status:           "unconquered",
			memoryLevel:      1,
			practiceCount:    2,
			correctCount:     1,
			consecutive:      1,
			createdAgoHours:  90,
			lastPracAgoHours: 26,
			nextRevHours:     5,
		},
		// 9. 数学 (conquered, L2, DUE NOW -> nextRevHours = -3!)
		{
			subject:          "数学",
			keywords:         []string{"等腰三角形", "全等", "周长"},
			fallbackKP:       "MATH_8A_13_02",
			tagCodes:         []string{"INCOMPLETE_STEPS", "MISREAD_CONDITION"},
			whyWrong:         "等腰三角形边长 4 和 9 分类后忘记用 4+4<9 三边关系排除，复验时已养成必查三边关系习惯。",
			severity:         2,
			status:           "conquered",
			memoryLevel:      2,
			practiceCount:    3,
			correctCount:     2,
			consecutive:      2,
			createdAgoHours:  168,
			lastPracAgoHours: 75,
			nextRevHours:     -3,
		},
		// 10. 语文 (unconquered, L0, 字音字形/文言但字)
		{
			subject:          "语文",
			keywords:         []string{"承天寺", "但少闲人", "文言", "阙"},
			fallbackKP:       "CHN_8A_03_02",
			tagCodes:         []string{"CONCEPT_CONFUSION", "MEMORY_DECAY"},
			whyWrong:         "把‘但少闲人如吾两人者耳’里的古今异义词‘但’按现代汉语翻译成了‘但是’，其实应该是‘只是’！",
			severity:         2,
			status:           "unconquered",
			memoryLevel:      0,
			practiceCount:    1,
			correctCount:     0,
			consecutive:      0,
			createdAgoHours:  42,
			lastPracAgoHours: 42,
			nextRevHours:     8,
		},
		// 11. 语文 (conquered, L3, DUE NOW -> nextRevHours = -2!)
		{
			subject:          "语文",
			keywords:         []string{"曦月", "三峡", "使至塞上", "默写", "落日"},
			fallbackKP:       "CHN_8A_03_01",
			tagCodes:         []string{"MEMORY_DECAY"},
			whyWrong:         "默写‘不见曦月’时把‘曦’右边写错了笔画，经过三次闭卷默写检索已写得稳稳当当！",
			wrongTextHint:    "不见夕月",
			severity:         2,
			status:           "conquered",
			memoryLevel:      3,
			practiceCount:    4,
			correctCount:     3,
			consecutive:      3,
			createdAgoHours:  260,
			lastPracAgoHours: 170,
			nextRevHours:     -2,
		},
		// 12. 语文 (conquered, L4, upcoming in +4 days)
		{
			subject:          "语文",
			keywords:         []string{"读音", "字形", "悄然", "翘首", "语病"},
			fallbackKP:       "CHN_8A_01_01",
			tagCodes:         []string{"MEMORY_DECAY"},
			whyWrong:         "曾把‘悄然(qiǎo)’读成一声、‘锐不可当’多写了提手旁，现已升至 L4 深层内化期。",
			severity:         2,
			status:           "conquered",
			memoryLevel:      4,
			practiceCount:    5,
			correctCount:     4,
			consecutive:      4,
			createdAgoHours:  310,
			lastPracAgoHours: 210,
			nextRevHours:     96,
		},
	}

	usedQIDs := map[uint]bool{}
	pickQuestion := func(subj string, keywords []string) model.Question {
		// Pass 1: subject + keyword match on unused question
		for _, q := range allQuestions {
			if q.Subject != subj || usedQIDs[q.ID] {
				continue
			}
			for _, kw := range keywords {
				if strings.Contains(q.Stem, kw) || strings.Contains(q.Explanation, kw) {
					usedQIDs[q.ID] = true
					return q
				}
			}
		}
		// Pass 2: any unused question in subject
		for _, q := range allQuestions {
			if q.Subject == subj && !usedQIDs[q.ID] {
				usedQIDs[q.ID] = true
				return q
			}
		}
		// Pass 3: any question in subject (allow reuse if small bank)
		for _, q := range allQuestions {
			if q.Subject == subj {
				return q
			}
		}
		return allQuestions[0]
	}

	craftWrongAnswer := func(q model.Question, hint string) string {
		if hint != "" && !strings.EqualFold(hint, q.Answer) {
			return hint
		}
		ans := strings.TrimSpace(strings.ToUpper(q.Answer))
		switch q.QuestionType {
		case "single_choice":
			switch ans {
			case "A":
				return "C"
			case "B":
				return "A"
			case "C":
				return "A"
			case "D":
				return "C"
			default:
				return "B"
			}
		case "multi_choice":
			if ans == "BC" {
				return "ABC"
			}
			return "AB"
		case "fill_blank":
			if strings.Contains(q.Answer, "小于") {
				return "大于"
			}
			if strings.Contains(q.Answer, "曦") {
				return "不见夕月"
			}
			if strings.Contains(q.Answer, "圆") {
				return "长河落日园"
			}
			return "未填完整"
		default:
			return "只答出了修辞表面意思，漏掉了动作细节对应的深层情感分析。"
		}
	}

	createMistakeFromSpec := func(userID uint, sp mistakeSpec, q model.Question) {
		tags := make([]model.ErrorTag, 0, len(sp.tagCodes))
		for _, tc := range sp.tagCodes {
			if et, ok := tagMap[tc]; ok {
				tags = append(tags, et)
			}
		}
		if len(tags) == 0 && len(q.ProneErrorTags) > 0 {
			tags = q.ProneErrorTags[:1]
		}
		kps := q.KnowledgePoints
		if len(kps) == 0 {
			if kp, ok := kpMap[sp.fallbackKP]; ok {
				kps = []model.KnowledgePoint{kp}
			}
		}

		createdAt := now.Add(-time.Duration(sp.createdAgoHours * float64(time.Hour)))
		lastPrac := now.Add(-time.Duration(sp.lastPracAgoHours * float64(time.Hour)))
		nextRev := now.Add(time.Duration(sp.nextRevHours * float64(time.Hour)))
		var conqAt *time.Time
		inQueue := true
		if sp.status == "conquered" {
			inQueue = false
			t := lastPrac
			conqAt = &t
		}

		m := model.Mistake{
			UserID:             userID,
			QuestionID:         q.ID,
			Subject:            q.Subject,
			MyWrongAnswer:      craftWrongAnswer(q, sp.wrongTextHint),
			WhyWrong:           sp.whyWrong,
			Severity:           sp.severity,
			Status:             sp.status,
			MemoryLevel:        sp.memoryLevel,
			PracticeCount:      sp.practiceCount,
			CorrectCount:       sp.correctCount,
			ConsecutiveCorrect: sp.consecutive,
			InPriorityQueue:    inQueue,
			ConqueredAt:        conqAt,
			LastPracticedAt:    &lastPrac,
			NextReviewAt:       &nextRev,
			ErrorTags:          tags,
			KnowledgePoints:    kps,
			CreatedAt:          createdAt,
			UpdatedAt:          lastPrac,
		}
		m.PriorityScore = service.ComputeMistakePriorityScore(m, now)
		_ = db.Create(&m).Error
	}

	for _, sp := range xhSpecs {
		q := pickQuestion(sp.subject, sp.keywords)
		createMistakeFromSpec(xiaohang.ID, sp, q)
	}

	// Seed 6 mistakes for Lin Yuxuan (student) & 5 mistakes for Chen Mo (chenmo)
	usedQIDs = map[uint]bool{}
	for i := 0; i < 6 && i < len(xhSpecs); i++ {
		sp := xhSpecs[i*2%len(xhSpecs)]
		if i >= 4 {
			sp.status = "conquered"
			sp.memoryLevel = 2 + (i - 4)
			sp.consecutive = 2
		} else {
			sp.status = "unconquered"
			sp.memoryLevel = i % 2
		}
		q := pickQuestion(sp.subject, sp.keywords)
		createMistakeFromSpec(lin.ID, sp, q)
	}

	usedQIDs = map[uint]bool{}
	for i := 0; i < 5 && i < len(xhSpecs); i++ {
		sp := xhSpecs[(i*2+1)%len(xhSpecs)]
		if i >= 2 {
			sp.status = "conquered"
			sp.memoryLevel = 2 + (i - 2)
			sp.consecutive = 3
		} else {
			sp.status = "unconquered"
			sp.memoryLevel = 1
			sp.consecutive = 1
		}
		q := pickQuestion(sp.subject, sp.keywords)
		createMistakeFromSpec(chenmo.ID, sp, q)
	}

	// Seed 14 days of realistic historical PracticeAttempts with improving accuracy (62% -> 85%)!
	seedAttemptsHistory := func(userID uint, perDayCounts []int, baseOffset int) {
		modes := []string{"priority_cluster", "error_tag", "memory_review", "reverify", "mistake_similar"}
		qTotal := len(allQuestions)
		idx := baseOffset
		for dayAgo := 13; dayAgo >= 0; dayAgo-- {
			n := perDayCounts[13-dayAgo]
			// Improving target accuracy from ~60% 13 days ago to ~85% today
			progressRatio := float64(13-dayAgo) / 13.0
			targetAcc := 0.60 + progressRatio*0.26

			dayBase := now.AddDate(0, 0, -dayAgo)
			// Keep attempts earlier in the day so today's attempts are in the past, not future
			if dayAgo == 0 {
				dayBase = now.Add(-45 * time.Minute)
			} else {
				dayBase = time.Date(dayBase.Year(), dayBase.Month(), dayBase.Day(), 19, 30, 0, 0, now.Location())
			}

			sid := fmt.Sprintf("ps_seed_u%d_d%d", userID, dayAgo)
			rightTarget := int(float64(n)*targetAcc + 0.45)
			if rightTarget > n {
				rightTarget = n
			}

			for k := 0; k < n; k++ {
				q := allQuestions[idx%qTotal]
				idx++
				isRight := k < rightTarget
				ans := q.Answer
				if !isRight {
					ans = craftWrongAnswer(q, "")
				}
				xp := 5
				if isRight {
					xp = 25
				}
				conq := isRight && (dayAgo <= 6 && k == n-1 && (dayAgo%2 == 0))
				att := model.PracticeAttempt{
					SessionID:        sid,
					UserID:           userID,
					QuestionID:       q.ID,
					Subject:          q.Subject,
					Mode:             modes[(dayAgo+k)%len(modes)],
					UserAnswer:       ans,
					StandardAnswer:   q.Answer,
					IsCorrect:        isRight,
					TimeSpentSec:     24 + (idx%5)*9,
					XPDelta:          xp,
					ConqueredMistake: conq,
					CreatedAt:        dayBase.Add(time.Duration(k*2) * time.Minute),
				}
				_ = db.Create(&att).Error
			}
		}
	}

	// Xiaohang: 48 attempts across 14 days (today has 5 attempts, 4 correct = 80% today accuracy!)
	seedAttemptsHistory(xiaohang.ID, []int{3, 3, 2, 4, 3, 3, 4, 3, 4, 3, 4, 3, 4, 5}, 0)
	// Lin Yuxuan: 18 attempts across 14 days
	seedAttemptsHistory(lin.ID, []int{1, 1, 0, 2, 1, 1, 2, 1, 2, 1, 2, 1, 2, 1}, 5)
	// Chen Mo: 22 attempts across 14 days
	seedAttemptsHistory(chenmo.ID, []int{1, 2, 1, 1, 2, 2, 1, 2, 2, 1, 2, 2, 1, 2}, 11)

	log.Printf("[Seed] Demo users (xiaohang, student, chenmo, admin), 23 mistakes, and 88 historical practice attempts initialized")
	return nil
}

// WriteTestFixtureIfAllowed writes sample seed JSON files into an isolated unit-test temp directory.
func WriteTestFixtureIfAllowed(tempSeedDir string) error {
	if err := os.MkdirAll(tempSeedDir, 0o755); err != nil {
		return err
	}
	writeJSON := func(name string, val any) error {
		b, err := json.MarshalIndent(val, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tempSeedDir, name), b, 0o644)
	}
	if err := writeJSON("error_tags.json", BuiltinErrorTags()); err != nil {
		return err
	}
	if err := writeJSON("knowledge_points.json", BuiltinKnowledgePoints()); err != nil {
		return err
	}
	if err := writeJSON("exam_papers.json", BuiltinExamPapers()); err != nil {
		return err
	}
	return writeJSON("questions.json", BuiltinQuestions())
}
