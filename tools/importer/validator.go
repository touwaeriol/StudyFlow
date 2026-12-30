package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var requiredErrorTagCodes = []string{
	"CONCEPT_CONFUSION",
	"MISREAD_CONDITION",
	"FORMULA_MISUSE",
	"CALCULATION_SLIP",
	"STRATEGY_BLOCK",
	"INCOMPLETE_STEPS",
	"MEMORY_DECAY",
	"EXPRESSION_GAP",
}

// ValidationReport summarizes dataset counts and referential integrity statistics.
type ValidationReport struct {
	ErrorTagCount       int
	KnowledgePointCount int
	ExamPaperCount      int
	QuestionCount       int
	SubjectKPCounts     map[string]int
	SubjectPaperCounts  map[string]int
	SubjectQCounts      map[string]int
	TypeQCounts         map[string]int
	TagQCounts          map[string]int
	MediaQuestionCount  int
	UncoveredKPs        []string
}

// ValidateDataset enforces strict schema, LaTeX delimiter balance, media existence,
// and full referential integrity across error_tags, knowledge_points, exam_papers, and questions.
func ValidateDataset(
	srcDir string,
	mediaDir string,
	tags []ErrorTagSeed,
	kps []KnowledgePointSeed,
	papers []ExamPaperSeed,
	questions []QuestionSeed,
) (*ValidationReport, error) {
	rep := &ValidationReport{
		ErrorTagCount:       len(tags),
		KnowledgePointCount: len(kps),
		ExamPaperCount:      len(papers),
		QuestionCount:       len(questions),
		SubjectKPCounts:     make(map[string]int),
		SubjectPaperCounts:  make(map[string]int),
		SubjectQCounts:      make(map[string]int),
		TypeQCounts:         make(map[string]int),
		TagQCounts:          make(map[string]int),
	}

	// 1. Validate Error Tags
	tagMap := make(map[string]ErrorTagSeed)
	for _, t := range tags {
		if t.Code == "" || t.Name == "" || t.Category == "" || !strings.HasPrefix(t.Color, "#") || t.Icon == "" {
			return nil, fmt.Errorf("invalid error_tag metadata: %+v", t)
		}
		if t.SeverityWeight <= 0 || t.MemoryIntervalFactor <= 0 || t.RecommendedIntervals == "" || t.CoachAdvice == "" {
			return nil, fmt.Errorf("incomplete error_tag intervals/weights for %s", t.Code)
		}
		if _, dup := tagMap[t.Code]; dup {
			return nil, fmt.Errorf("duplicate error_tag code %s", t.Code)
		}
		tagMap[t.Code] = t
	}
	for _, req := range requiredErrorTagCodes {
		if _, ok := tagMap[req]; !ok {
			return nil, fmt.Errorf("missing required error_tag code %s", req)
		}
	}

	// 2. Validate Knowledge Points
	if len(kps) < 45 || len(kps) > 65 {
		return nil, fmt.Errorf("knowledge_points count %d outside [45, 65]", len(kps))
	}
	kpMap := make(map[string]KnowledgePointSeed)
	kpRefCount := make(map[string]int)
	for _, kp := range kps {
		if kp.Code == "" || !isValidSubject(kp.Subject) || kp.Chapter == "" || kp.Name == "" {
			return nil, fmt.Errorf("invalid knowledge_point basic fields: %+v", kp)
		}
		if kp.Description == "" || kp.FormulaTip == "" || kp.PitfallTip == "" {
			return nil, fmt.Errorf("empty description/tips on knowledge_point %s", kp.Code)
		}
		if kp.Difficulty < 1 || kp.Difficulty > 5 || kp.Importance < 1 || kp.Importance > 5 {
			return nil, fmt.Errorf("invalid difficulty/importance on knowledge_point %s", kp.Code)
		}
		if !hasBalancedDollar(kp.FormulaTip) || !hasBalancedDollar(kp.PitfallTip) {
			return nil, fmt.Errorf("unbalanced LaTeX '$' delimiter in knowledge_point %s", kp.Code)
		}
		if _, dup := kpMap[kp.Code]; dup {
			return nil, fmt.Errorf("duplicate knowledge_point code %s", kp.Code)
		}
		kpMap[kp.Code] = kp
		kpRefCount[kp.Code] = 0
		rep.SubjectKPCounts[kp.Subject]++
	}

	// 3. Validate Exam Papers
	if len(papers) != 21 {
		return nil, fmt.Errorf("expected 21 exam_papers, got %d", len(papers))
	}
	paperMap := make(map[string]ExamPaperSeed)
	fileMap := make(map[string]bool)
	srcExists := false
	if st, err := os.Stat(srcDir); err == nil && st.IsDir() {
		srcExists = true
	}
	for _, p := range papers {
		if p.Code == "" || p.Title == "" || !isValidSubject(p.Subject) || p.FileName == "" || p.Summary == "" {
			return nil, fmt.Errorf("invalid exam_paper metadata: %+v", p)
		}
		if _, dup := paperMap[p.Code]; dup {
			return nil, fmt.Errorf("duplicate exam_paper code %s", p.Code)
		}
		if fileMap[p.FileName] {
			return nil, fmt.Errorf("duplicate exam_paper file_name %s", p.FileName)
		}
		if srcExists {
			full := filepath.Join(srcDir, p.FileName)
			if _, err := os.Stat(full); err != nil {
				return nil, fmt.Errorf("source file missing in %s: %s", srcDir, p.FileName)
			}
		}
		paperMap[p.Code] = p
		fileMap[p.FileName] = true
		rep.SubjectPaperCounts[p.Subject]++
	}

	// 4. Validate Questions
	if len(questions) < 110 || len(questions) > 150 {
		return nil, fmt.Errorf("questions count %d outside required [110, 150] range", len(questions))
	}
	qCodeMap := make(map[string]bool)
	paperQCounts := make(map[string]int)
	subjectTagMatrix := make(map[string]map[string]int)
	for _, s := range []string{"物理", "数学", "语文"} {
		subjectTagMatrix[s] = make(map[string]int)
	}

	for _, q := range questions {
		if q.Code == "" || qCodeMap[q.Code] {
			return nil, fmt.Errorf("empty or duplicate question code %q", q.Code)
		}
		qCodeMap[q.Code] = true

		if !isValidSubject(q.Subject) {
			return nil, fmt.Errorf("question %s has invalid subject %q", q.Code, q.Subject)
		}
		if strings.TrimSpace(q.Stem) == "" || strings.TrimSpace(q.Answer) == "" ||
			strings.TrimSpace(q.Explanation) == "" || strings.TrimSpace(q.ConsolidationTip) == "" {
			return nil, fmt.Errorf("question %s has empty stem/answer/explanation/consolidation_tip", q.Code)
		}
		if !hasBalancedDollar(q.Stem) || !hasBalancedDollar(q.Explanation) || !hasBalancedDollar(q.ConsolidationTip) {
			return nil, fmt.Errorf("question %s has unbalanced LaTeX '$' delimiter", q.Code)
		}
		if q.Options == nil || q.Images == nil {
			return nil, fmt.Errorf("question %s has nil options/images slice (must serialize as [])", q.Code)
		}
		if q.Difficulty < 1 || q.Difficulty > 5 || q.Score <= 0 {
			return nil, fmt.Errorf("question %s has invalid difficulty=%d or score=%d", q.Code, q.Difficulty, q.Score)
		}

		switch q.QuestionType {
		case "single_choice":
			if err := validateChoiceOptions(q.Code, q.Options); err != nil {
				return nil, err
			}
			if q.Answer != "A" && q.Answer != "B" && q.Answer != "C" && q.Answer != "D" {
				return nil, fmt.Errorf("single_choice %s has invalid answer %q", q.Code, q.Answer)
			}
		case "multi_choice":
			if err := validateChoiceOptions(q.Code, q.Options); err != nil {
				return nil, err
			}
			if err := validateMultiAnswer(q.Code, q.Answer); err != nil {
				return nil, err
			}
		case "fill_blank", "short_answer":
			if len(q.Options) != 0 {
				return nil, fmt.Errorf("%s %s must have empty options []", q.QuestionType, q.Code)
			}
		default:
			return nil, fmt.Errorf("question %s has unsupported question_type %q", q.Code, q.QuestionType)
		}

		// Validate media files exist and are valid PNG/JPG/GIF
		if len(q.Images) > 0 {
			rep.MediaQuestionCount++
			for _, imgURL := range q.Images {
				if !strings.HasPrefix(imgURL, "/uploads/exam_media/") {
					return nil, fmt.Errorf("question %s image URL %q must start with /uploads/exam_media/", q.Code, imgURL)
				}
				base := strings.TrimPrefix(imgURL, "/uploads/exam_media/")
				diskPath := filepath.Join(mediaDir, filepath.FromSlash(base))
				b, err := os.ReadFile(diskPath)
				if err != nil {
					return nil, fmt.Errorf("question %s references missing media file %s: %v", q.Code, diskPath, err)
				}
				if !isValidWebImage(b) {
					return nil, fmt.Errorf("question %s media file %s is corrupt or non-web image", q.Code, diskPath)
				}
			}
		}

		// Referential integrity: paper_code
		paper, ok := paperMap[q.PaperCode]
		if !ok {
			return nil, fmt.Errorf("question %s references unknown paper_code %q", q.Code, q.PaperCode)
		}
		if paper.Subject != q.Subject {
			return nil, fmt.Errorf("question %s subject %s mismatches paper %s subject %s", q.Code, q.Subject, q.PaperCode, paper.Subject)
		}
		paperQCounts[q.PaperCode]++

		// Referential integrity: knowledge_point_codes (1..2 valid codes)
		if len(q.KnowledgePointCodes) < 1 || len(q.KnowledgePointCodes) > 2 {
			return nil, fmt.Errorf("question %s must have 1..2 knowledge_point_codes, got %d", q.Code, len(q.KnowledgePointCodes))
		}
		for _, kpCode := range q.KnowledgePointCodes {
			kp, exists := kpMap[kpCode]
			if !exists {
				return nil, fmt.Errorf("question %s references unknown knowledge_point_code %q", q.Code, kpCode)
			}
			if kp.Subject != q.Subject {
				return nil, fmt.Errorf("question %s subject %s mismatches knowledge_point %s subject %s", q.Code, q.Subject, kpCode, kp.Subject)
			}
			kpRefCount[kpCode]++
		}

		// Referential integrity: prone_error_tag_codes
		if len(q.ProneErrorTagCodes) < 1 || len(q.ProneErrorTagCodes) > 3 {
			return nil, fmt.Errorf("question %s must have 1..3 prone_error_tag_codes, got %d", q.Code, len(q.ProneErrorTagCodes))
		}
		for _, tagCode := range q.ProneErrorTagCodes {
			if _, exists := tagMap[tagCode]; !exists {
				return nil, fmt.Errorf("question %s references unknown error_tag_code %q", q.Code, tagCode)
			}
			rep.TagQCounts[tagCode]++
			subjectTagMatrix[q.Subject][tagCode]++
		}

		rep.SubjectQCounts[q.Subject]++
		rep.TypeQCounts[q.QuestionType]++
	}

	// Subject distribution minimums
	if rep.SubjectQCounts["物理"] < 45 {
		return nil, fmt.Errorf("expected >= 45 Physics questions, got %d", rep.SubjectQCounts["物理"])
	}
	if rep.SubjectQCounts["数学"] < 40 {
		return nil, fmt.Errorf("expected >= 40 Mathematics questions, got %d", rep.SubjectQCounts["数学"])
	}
	if rep.SubjectQCounts["语文"] < 35 {
		return nil, fmt.Errorf("expected >= 35 Chinese questions, got %d", rep.SubjectQCounts["语文"])
	}

	// Verify paper.QuestionCount matches actual count
	for _, p := range papers {
		if p.QuestionCount != paperQCounts[p.Code] {
			return nil, fmt.Errorf("paper %s QuestionCount=%d mismatches linked questions=%d", p.Code, p.QuestionCount, paperQCounts[p.Code])
		}
	}

	// Verify all 8 error tags have coverage across all 3 subjects
	for _, s := range []string{"物理", "数学", "语文"} {
		for _, reqTag := range requiredErrorTagCodes {
			if subjectTagMatrix[s][reqTag] == 0 {
				return nil, fmt.Errorf("subject %s has 0 questions tagged with error_tag %s", s, reqTag)
			}
		}
	}

	// Track uncovered KPs (require 100% coverage)
	for code, cnt := range kpRefCount {
		if cnt == 0 {
			rep.UncoveredKPs = append(rep.UncoveredKPs, code)
		}
	}
	sort.Strings(rep.UncoveredKPs)
	if len(rep.UncoveredKPs) > 0 {
		return nil, fmt.Errorf("uncovered knowledge points (%d): %s", len(rep.UncoveredKPs), strings.Join(rep.UncoveredKPs, ", "))
	}

	return rep, nil
}

func isValidSubject(s string) bool {
	return s == "物理" || s == "数学" || s == "语文"
}

func validateChoiceOptions(qCode string, opts []string) error {
	if len(opts) != 4 {
		return fmt.Errorf("choice question %s must have 4 options, got %d", qCode, len(opts))
	}
	prefixes := []string{"A.", "B.", "C.", "D."}
	for i, opt := range opts {
		trimmed := strings.TrimSpace(opt)
		if !strings.HasPrefix(trimmed, prefixes[i]) {
			return fmt.Errorf("choice question %s option %d must start with %s, got %q", qCode, i, prefixes[i], opt)
		}
		body := strings.TrimSpace(strings.TrimPrefix(trimmed, prefixes[i]))
		if body == "" {
			return fmt.Errorf("choice question %s option %s has empty body", qCode, prefixes[i])
		}
		if !hasBalancedDollar(opt) {
			return fmt.Errorf("choice question %s option %s has unbalanced LaTeX '$'", qCode, prefixes[i])
		}
	}
	return nil
}

func validateMultiAnswer(qCode, ans string) error {
	if len(ans) < 2 || len(ans) > 4 {
		return fmt.Errorf("multi_choice %s answer %q must have 2..4 letters", qCode, ans)
	}
	prev := rune(0)
	for _, ch := range ans {
		if ch < 'A' || ch > 'D' {
			return fmt.Errorf("multi_choice %s answer %q contains invalid letter", qCode, ans)
		}
		if ch <= prev {
			return fmt.Errorf("multi_choice %s answer %q must be strictly sorted distinct uppercase letters", qCode, ans)
		}
		prev = ch
	}
	return nil
}

func hasBalancedDollar(s string) bool {
	cnt := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && (i == 0 || s[i-1] != '\\') {
			cnt++
		}
	}
	return cnt%2 == 0
}
