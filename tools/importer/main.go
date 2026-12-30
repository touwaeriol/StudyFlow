package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	srcDir := flag.String("src", `C:\Users\16790\Downloads\Downloads`, "Source exam paper directory (.docx/.pdf)")
	outDir := flag.String("out", `d:\projects\golang\StudyFlow\backend\data\seed`, "Output JSON seed directory")
	mediaDir := flag.String("media", `d:\projects\golang\StudyFlow\backend\uploads\exam_media`, "Output extracted exam media directory")
	dumpDir := flag.String("dump", "", "Optional directory to dump raw parsed .docx text + LaTeX + media inventory")
	validateOnly := flag.Bool("validate-only", false, "Only read and validate existing JSON seed files in -out")
	flag.Parse()

	if *dumpDir != "" {
		if err := dumpAllDocx(*srcDir, *dumpDir); err != nil {
			fmt.Fprintf(os.Stderr, "dump error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *validateOnly {
		if err := validateExistingJSON(*srcDir, *outDir, *mediaDir); err != nil {
			fmt.Fprintf(os.Stderr, "JSON validation failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := runImportAndGenerate(*srcDir, *outDir, *mediaDir); err != nil {
		fmt.Fprintf(os.Stderr, "importer failed: %v\n", err)
		os.Exit(1)
	}
}

func runImportAndGenerate(srcDir, outDir, mediaDir string) error {
	fmt.Printf("==> [1/5] Scanning source question bank directory: %s\n", srcDir)
	scannedDocx, scannedPDF, totalFormulas, err := scanSourceDirectory(srcDir)
	if err != nil {
		fmt.Printf("    [WARN] Source directory live scan skipped (%v); proceeding with curated dataset.\n", err)
	} else {
		fmt.Printf("    Scanned %d files (%d .docx parsed via OOXML/oMath/MTEF -> %d LaTeX spans, %d .pdf cataloged)\n",
			scannedDocx+scannedPDF, scannedDocx, totalFormulas, scannedPDF)
	}

	fmt.Printf("==> [2/5] Extracting verified PNG exam figures into: %s\n", mediaDir)
	rules := BuildMediaExtractRules()
	extractedCount := 0
	for _, rule := range rules {
		docxPath := filepath.Join(srcDir, rule.DocxFileName)
		destPath := filepath.Join(mediaDir, rule.OutputName)
		if _, statErr := os.Stat(docxPath); statErr == nil {
			if err := ExtractDocxMedia(docxPath, rule.InternalPath, destPath); err != nil {
				return fmt.Errorf("extract %s -> %s: %w", rule.InternalPath, rule.OutputName, err)
			}
			extractedCount++
		}
	}
	fmt.Printf("    Extracted & magic-byte verified %d clean PNG figures\n", extractedCount)

	fmt.Println("==> [3/5] Assembling taxonomy, 21 exam papers, and verified Grade 8 true question bank...")
	tags := BuildErrorTags()
	kps := BuildKnowledgePoints()
	papers := BuildExamPapers()

	var rawQuestions []QuestionSeed
	rawQuestions = append(rawQuestions, BuildPhysicsQuestions()...)
	rawQuestions = append(rawQuestions, BuildMathQuestions()...)
	rawQuestions = append(rawQuestions, BuildChineseQuestions()...)

	questions := selectCuratedQuestions(rawQuestions)

	// Sync exact question counts per paper
	paperCounts := make(map[string]int)
	for _, q := range questions {
		paperCounts[q.PaperCode]++
	}
	for i := range papers {
		papers[i].QuestionCount = paperCounts[papers[i].Code]
	}

	fmt.Println("==> [4/5] Running schema, LaTeX balance, media, and referential integrity validation...")
	rep, err := ValidateDataset(srcDir, mediaDir, tags, kps, papers, questions)
	if err != nil {
		return err
	}

	fmt.Printf("==> [5/5] Writing 4 JSON seed files to: %s\n", outDir)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := writePrettyJSON(filepath.Join(outDir, "error_tags.json"), tags); err != nil {
		return err
	}
	if err := writePrettyJSON(filepath.Join(outDir, "knowledge_points.json"), kps); err != nil {
		return err
	}
	if err := writePrettyJSON(filepath.Join(outDir, "exam_papers.json"), papers); err != nil {
		return err
	}
	if err := writePrettyJSON(filepath.Join(outDir, "questions.json"), questions); err != nil {
		return err
	}

	// Re-read from disk to verify JSON round-trip integrity
	if err := validateExistingJSON(srcDir, outDir, mediaDir); err != nil {
		return fmt.Errorf("post-write round-trip validation failed: %w", err)
	}

	printReport(rep)
	return nil
}

func scanSourceDirectory(srcDir string) (docxCount, pdfCount, formulaSpans int, err error) {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		switch ext {
		case ".docx":
			docxCount++
			full := filepath.Join(srcDir, e.Name())
			doc, parseErr := ParseDocxFile(full)
			if parseErr != nil {
				return docxCount, pdfCount, formulaSpans, fmt.Errorf("parse %s: %w", e.Name(), parseErr)
			}
			for _, p := range doc.Paragraphs {
				formulaSpans += strings.Count(p.Text, "$") / 2
			}
		case ".pdf":
			pdfCount++
		}
	}
	return docxCount, pdfCount, formulaSpans, nil
}

func writePrettyJSON(path string, v any) error {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(buf.String()), 0o644)
}

func readJSONFile[T any](path string) (T, error) {
	var out T
	b, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("unmarshal %s: %w", path, err)
	}
	return out, nil
}

func validateExistingJSON(srcDir, outDir, mediaDir string) error {
	tags, err := readJSONFile[[]ErrorTagSeed](filepath.Join(outDir, "error_tags.json"))
	if err != nil {
		return err
	}
	kps, err := readJSONFile[[]KnowledgePointSeed](filepath.Join(outDir, "knowledge_points.json"))
	if err != nil {
		return err
	}
	papers, err := readJSONFile[[]ExamPaperSeed](filepath.Join(outDir, "exam_papers.json"))
	if err != nil {
		return err
	}
	questions, err := readJSONFile[[]QuestionSeed](filepath.Join(outDir, "questions.json"))
	if err != nil {
		return err
	}
	rep, err := ValidateDataset(srcDir, mediaDir, tags, kps, papers, questions)
	if err != nil {
		return err
	}
	fmt.Printf("    [OK] Disk JSON round-trip verified: %d error_tags, %d knowledge_points, %d exam_papers, %d questions!\n",
		rep.ErrorTagCount, rep.KnowledgePointCount, rep.ExamPaperCount, rep.QuestionCount)
	return nil
}

func printReport(rep *ValidationReport) {
	fmt.Println("\n==================== StudyFlow Seed Dataset Summary ====================")
	fmt.Printf("  error_tags.json       : %d tags\n", rep.ErrorTagCount)
	fmt.Printf("  knowledge_points.json : %d points (物理=%d, 数学=%d, 语文=%d)\n",
		rep.KnowledgePointCount, rep.SubjectKPCounts["物理"], rep.SubjectKPCounts["数学"], rep.SubjectKPCounts["语文"])
	fmt.Printf("  exam_papers.json      : %d papers (物理=%d, 数学=%d, 语文=%d)\n",
		rep.ExamPaperCount, rep.SubjectPaperCounts["物理"], rep.SubjectPaperCounts["数学"], rep.SubjectPaperCounts["语文"])
	fmt.Printf("  questions.json        : %d questions (物理=%d, 数学=%d, 语文=%d; with_media=%d)\n",
		rep.QuestionCount, rep.SubjectQCounts["物理"], rep.SubjectQCounts["数学"], rep.SubjectQCounts["语文"], rep.MediaQuestionCount)
	fmt.Printf("  Question Types        : single_choice=%d, multi_choice=%d, fill_blank=%d, short_answer=%d\n",
		rep.TypeQCounts["single_choice"], rep.TypeQCounts["multi_choice"], rep.TypeQCounts["fill_blank"], rep.TypeQCounts["short_answer"])
	fmt.Println("  Error Tag Coverage    :")
	for _, code := range requiredErrorTagCodes {
		fmt.Printf("    - %-20s : %d questions\n", code, rep.TagQCounts[code])
	}
	if len(rep.UncoveredKPs) > 0 {
		fmt.Printf("  [NOTE] Uncovered KPs (%d): %s\n", len(rep.UncoveredKPs), strings.Join(rep.UncoveredKPs, ", "))
	} else {
		fmt.Println("  Knowledge Point Coverage: 100% (every KP has >= 1 linked true question!)")
	}
	fmt.Println("========================================================================")
}

// selectCuratedQuestions deterministically selects a balanced 144-question bank
// (物理 52, 数学 48, 语文 44 — within [110, 150]) while guaranteeing 100% preservation
// of all extracted figures, all 21 papers, all 64 knowledge points, and all 8 error tags per subject.
func selectCuratedQuestions(all []QuestionSeed) []QuestionSeed {
	targets := map[string]int{
		"物理": 52,
		"数学": 48,
		"语文": 44,
	}
	priorityCodes := map[string]bool{
		"Q_PHY_LENS_003":  true,
		"Q_PHY_LENS_009":  true,
		"Q_PHY_DEN_003":   true,
		"Q_PHY_U1_003":    true,
		"Q_PHY_U2_005":    true,
		"Q_MATH_1202_002": true,
		"Q_MATH_1215_012": true,
		"Q_MATH_1215_009": true,
		"Q_MATH_1216_007": true,
		"Q_CHN_CY_008":    true,
		"Q_CHN_CY_009":    true,
		"Q_CHN_CY_001":    true,
	}

	selected := make([]bool, len(all))
	subjCounts := map[string]int{}
	seenKP := map[string]bool{}
	seenPaper := map[string]bool{}
	seenSubjTag := map[string]bool{}

	mark := func(i int) {
		if selected[i] {
			return
		}
		q := all[i]
		selected[i] = true
		subjCounts[q.Subject]++
		seenPaper[q.PaperCode] = true
		for _, kp := range q.KnowledgePointCodes {
			seenKP[kp] = true
		}
		for _, tag := range q.ProneErrorTagCodes {
			seenSubjTag[q.Subject+"::"+tag] = true
		}
	}

	// Pass 1: priority anchor questions & all questions with extracted figures
	for i, q := range all {
		if priorityCodes[q.Code] || len(q.Images) > 0 {
			mark(i)
		}
	}

	// Pass 2: ensure 100% coverage of every paper, every KP, and every (subject x error_tag)
	for i, q := range all {
		if selected[i] {
			continue
		}
		needs := !seenPaper[q.PaperCode]
		for _, kp := range q.KnowledgePointCodes {
			if !seenKP[kp] {
				needs = true
			}
		}
		for _, tag := range q.ProneErrorTagCodes {
			if !seenSubjTag[q.Subject+"::"+tag] {
				needs = true
			}
		}
		if needs {
			mark(i)
		}
	}

	// Pass 3: fill remaining slots in source order up to each subject's exact target
	for i, q := range all {
		if selected[i] {
			continue
		}
		if subjCounts[q.Subject] < targets[q.Subject] {
			mark(i)
		}
	}

	var out []QuestionSeed
	for i, q := range all {
		if selected[i] {
			out = append(out, q)
		}
	}
	return out
}

func dumpAllDocx(srcDir, dumpDir string) error {
	if err := os.MkdirAll(dumpDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".docx") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for i, name := range names {
		full := filepath.Join(srcDir, name)
		doc, err := ParseDocxFile(full)
		if err != nil {
			fmt.Printf("[ERR] %s: %v\n", name, err)
			continue
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("=== FILE: %s (paragraphs=%d, media=%d) ===\n", name, len(doc.Paragraphs), len(doc.MediaSizes)))
		for _, p := range doc.Paragraphs {
			if len(p.MediaFiles) > 0 {
				sb.WriteString(fmt.Sprintf("[P%03d] %s  <<MEDIA: %s>>\n", p.Index, p.Text, strings.Join(p.MediaFiles, ", ")))
			} else {
				sb.WriteString(fmt.Sprintf("[P%03d] %s\n", p.Index, p.Text))
			}
		}
		outFile := filepath.Join(dumpDir, fmt.Sprintf("%02d_%s.txt", i+1, strings.TrimSuffix(name, filepath.Ext(name))))
		if err := os.WriteFile(outFile, []byte(sb.String()), 0o644); err != nil {
			return err
		}
		fmt.Printf("[OK] %02d %-50s -> %4d paragraphs, %3d media files\n", i+1, name, len(doc.Paragraphs), len(doc.MediaSizes))
	}
	return nil
}
