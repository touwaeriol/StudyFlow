package main

// ErrorTagSeed matches backend/data/seed/error_tags.json schema.
type ErrorTagSeed struct {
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

// KnowledgePointSeed matches backend/data/seed/knowledge_points.json schema.
type KnowledgePointSeed struct {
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

// ExamPaperSeed matches backend/data/seed/exam_papers.json schema.
type ExamPaperSeed struct {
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

// QuestionSeed matches backend/data/seed/questions.json schema.
type QuestionSeed struct {
	Code                string   `json:"code"`
	Subject             string   `json:"subject"`
	QuestionType        string   `json:"question_type"`
	Stem                string   `json:"stem"`
	Options             []string `json:"options"`
	Images              []string `json:"images"`
	Answer              string   `json:"answer"`
	Explanation         string   `json:"explanation"`
	ConsolidationTip    string   `json:"consolidation_tip"`
	Difficulty          int      `json:"difficulty"`
	Score               int      `json:"score"`
	PaperCode           string   `json:"paper_code"`
	KnowledgePointCodes []string `json:"knowledge_point_codes"`
	ProneErrorTagCodes  []string `json:"prone_error_tag_codes"`
}

// MediaExtractRule defines a verified figure to extract from a .docx archive into backend/uploads/exam_media/.
type MediaExtractRule struct {
	DocxFileName string
	InternalPath string
	OutputName   string
}
