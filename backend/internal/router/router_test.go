package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"github.com/touwaeriol/StudyFlow/backend/internal/infra"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"github.com/touwaeriol/StudyFlow/backend/internal/router"
	"github.com/touwaeriol/StudyFlow/backend/internal/seed"
	"github.com/touwaeriol/StudyFlow/backend/internal/service"
)

type testEnv struct {
	Engine *gin.Engine
	DBCtx  *infra.DBContext
	Valkey *infra.ValkeyStore
	Casbin *infra.CasbinService
	Cfg    config.Config
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tmpDir := t.TempDir()
	cfg := config.Config{
		Port:            "0",
		GinMode:         "test",
		DBDriver:        "sqlite",
		SQLitePath:      filepath.Join(tmpDir, "studyflow_test.db"),
		ValkeyMode:      "embedded",
		JWTSecret:       "unit-test-jwt-secret-2026",
		UploadDir:       filepath.Join(tmpDir, "uploads"),
		FrontendDistDir: filepath.Join(tmpDir, "nonexistent_dist"),
		QuestionBankDir: tmpDir,
		AIBaseURL:       "https://api.openai.com/v1",
		AIModel:         "gpt-4o-mini",
	}

	dbCtx, err := infra.InitDatabase(cfg)
	if err != nil {
		t.Fatalf("InitDatabase failed: %v", err)
	}
	t.Cleanup(func() { _ = dbCtx.Close() })

	vk, err := infra.InitValkey(cfg)
	if err != nil {
		t.Fatalf("InitValkey failed: %v", err)
	}
	t.Cleanup(func() { vk.Close() })

	cb, err := infra.InitCasbin(dbCtx.DB)
	if err != nil {
		t.Fatalf("InitCasbin failed: %v", err)
	}

	if err := seed.SeedAll(dbCtx.DB, cfg); err != nil {
		t.Fatalf("SeedAll failed: %v", err)
	}

	engine := router.SetupRouter(dbCtx, vk, cb, cfg)
	return &testEnv{
		Engine: engine,
		DBCtx:  dbCtx,
		Valkey: vk,
		Casbin: cb,
		Cfg:    cfg,
	}
}

type apiResp[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

func doJSON[T any](t *testing.T, r http.Handler, method, path, token string, body any) (int, apiResp[T]) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body failed: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var parsed apiResp[T]
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w.Code, parsed
}

func loginAs(t *testing.T, r http.Handler, username, password string) dto.AuthResponse {
	t.Helper()
	status, resp := doJSON[dto.AuthResponse](t, r, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"username": username,
		"password": password,
	})
	if status != http.StatusOK || resp.Code != 0 || resp.Data.Token == "" {
		t.Fatalf("login(%s) failed: status=%d code=%d msg=%s", username, status, resp.Code, resp.Message)
	}
	return resp.Data
}

func TestAuthAndSeededDemoCohort(t *testing.T) {
	env := setupTestEnv(t)

	// 1. Wrong password returns 401
	status, _ := doJSON[any](t, env.Engine, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"username": "xiaohang",
		"password": "wrong-password",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", status)
	}

	// 2. Seeded demo accounts all authenticate cleanly
	xhAuth := loginAs(t, env.Engine, "xiaohang", "student123")
	if xhAuth.User.Nickname != "小航" || xhAuth.User.XP != 1280 || xhAuth.User.ParentNoteAuthor != "姐姐 黄丽" {
		t.Fatalf("unexpected xiaohang profile: %+v", xhAuth.User)
	}
	_ = loginAs(t, env.Engine, "student", "student123")
	_ = loginAs(t, env.Engine, "chenmo", "student123")
	adminAuth := loginAs(t, env.Engine, "admin", "admin123")
	if adminAuth.User.Role != "admin" {
		t.Fatalf("expected admin role, got %s", adminAuth.User.Role)
	}

	// 3. Register new student
	regStatus, regResp := doJSON[dto.AuthResponse](t, env.Engine, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"username": "new_learner",
		"password": "password123",
		"nickname": "新同学",
		"grade":    "初二(上)",
	})
	if regStatus != http.StatusOK || regResp.Data.User.Role != "student" {
		t.Fatalf("register failed: status=%d msg=%s", regStatus, regResp.Message)
	}

	// 4. /auth/me badges & /student/dashboard KPIs for xiaohang
	meStatus, meResp := doJSON[dto.MeResponse](t, env.Engine, http.MethodGet, "/api/v1/auth/me", xhAuth.Token, nil)
	if meStatus != http.StatusOK {
		t.Fatalf("/auth/me failed: %d", meStatus)
	}
	if meResp.Data.Badges.UnconqueredMistakeCount != 7 {
		t.Fatalf("expected 7 unconquered mistakes for xiaohang, got %d", meResp.Data.Badges.UnconqueredMistakeCount)
	}
	if meResp.Data.Badges.DueReviewCount < 3 {
		t.Fatalf("expected >=3 due reviews today for xiaohang, got %d", meResp.Data.Badges.DueReviewCount)
	}

	dashStatus, dashResp := doJSON[dto.StudentDashboardDTO](t, env.Engine, http.MethodGet, "/api/v1/student/dashboard", xhAuth.Token, nil)
	if dashStatus != http.StatusOK {
		t.Fatalf("/student/dashboard failed: %d", dashStatus)
	}
	if dashResp.Data.KPI.TotalMistakes != 12 || dashResp.Data.KPI.ConqueredMistakes != 5 {
		t.Fatalf("unexpected student KPI: %+v", dashResp.Data.KPI)
	}
	if len(dashResp.Data.SubjectMastery) != 3 || len(dashResp.Data.MemoryDistribution) != 6 {
		t.Fatalf("unexpected subject mastery (%d) or memory dist (%d)", len(dashResp.Data.SubjectMastery), len(dashResp.Data.MemoryDistribution))
	}
}

func TestMistakeCRUDAndReverifyPriorityQueueExit(t *testing.T) {
	env := setupTestEnv(t)
	xhAuth := loginAs(t, env.Engine, "xiaohang", "student123")

	// 1. Create manual custom mistake
	cStatus, cResp := doJSON[dto.MistakeDTO](t, env.Engine, http.MethodPost, "/api/v1/mistakes", xhAuth.Token, map[string]any{
		"subject":               "数学",
		"custom_stem":           "若分式 (|x|-3)/(x-3) 的值为 0，求 x 的值。",
		"custom_type":           "fill_blank",
		"custom_answer":         "-3",
		"custom_explanation":    "分子 |x|-3=0 得 x=±3，分母 x-3≠0 排除 3，故 x=-3。",
		"my_wrong_answer":       "3或-3",
		"why_wrong":             "忘记代入分母排根了",
		"error_tag_codes":       []string{"MISREAD_CONDITION"},
		"knowledge_point_codes": []string{"MATH_8A_15_01"},
		"severity":              3,
	})
	if cStatus != http.StatusOK || !cResp.Data.InPriorityQueue || cResp.Data.Status != "unconquered" {
		t.Fatalf("create mistake failed: status=%d data=%+v", cStatus, cResp.Data)
	}
	mistakeID := cResp.Data.ID

	// 2. Update mistake reflection
	uStatus, uResp := doJSON[dto.MistakeDTO](t, env.Engine, http.MethodPut, fmt.Sprintf("/api/v1/mistakes/%d", mistakeID), xhAuth.Token, map[string]any{
		"why_wrong": "分式值为零必须同时检查分子=0且分母≠0！",
		"severity":  3,
	})
	if uStatus != http.StatusOK || uResp.Data.WhyWrong != "分式值为零必须同时检查分子=0且分母≠0！" {
		t.Fatalf("update mistake failed: status=%d", uStatus)
	}

	// 3. Detail endpoint returns similar_questions
	type detailPayload struct {
		Mistake          dto.MistakeDTO     `json:"mistake"`
		SimilarQuestions []dto.QuestionDTO  `json:"similar_questions"`
	}
	dStatus, dResp := doJSON[detailPayload](t, env.Engine, http.MethodGet, fmt.Sprintf("/api/v1/mistakes/%d", mistakeID), xhAuth.Token, nil)
	if dStatus != http.StatusOK || len(dResp.Data.SimilarQuestions) == 0 {
		t.Fatalf("expected similar_questions in mistake detail, got status=%d len=%d", dStatus, len(dResp.Data.SimilarQuestions))
	}

	// 4. Verify mistake is currently present in priority_queue
	_, clBefore := doJSON[dto.ClusterAnalysisDTO](t, env.Engine, http.MethodGet, "/api/v1/clusters/analysis?subject=数学", xhAuth.Token, nil)
	foundInQueue := false
	for _, pq := range clBefore.Data.PriorityQueue {
		for _, id := range pq.UnconqueredMistakeIDs {
			if id == mistakeID {
				foundInQueue = true
			}
		}
	}
	if !foundInQueue {
		t.Fatalf("expected newly created unconquered mistake %d in priority_queue", mistakeID)
	}

	// 5. Pass re-verification -> must become conquered and EXIT priority_queue!
	type reverifyPayload struct {
		Mistake        dto.MistakeDTO       `json:"mistake"`
		Encouragement  dto.EncouragementDTO `json:"encouragement"`
		NextReviewPlan string               `json:"next_review_plan"`
	}
	rvStatus, rvResp := doJSON[reverifyPayload](t, env.Engine, http.MethodPost, fmt.Sprintf("/api/v1/mistakes/%d/reverify", mistakeID), xhAuth.Token, map[string]any{
		"passed": true,
		"note":   "已牢记双条件排根",
	})
	if rvStatus != http.StatusOK || rvResp.Data.Mistake.Status != "conquered" || rvResp.Data.Mistake.InPriorityQueue || rvResp.Data.Mistake.MemoryLevel < 2 {
		t.Fatalf("reverify conquest failed: status=%d mistake=%+v", rvStatus, rvResp.Data.Mistake)
	}

	_, clAfter := doJSON[dto.ClusterAnalysisDTO](t, env.Engine, http.MethodGet, "/api/v1/clusters/analysis?subject=数学", xhAuth.Token, nil)
	for _, pq := range clAfter.Data.PriorityQueue {
		for _, id := range pq.UnconqueredMistakeIDs {
			if id == mistakeID {
				t.Fatalf("conquered mistake %d MUST NOT remain in priority_queue!", mistakeID)
			}
		}
	}
	foundInArchive := false
	for _, arch := range clAfter.Data.ConqueredArchive {
		if arch.ID == mistakeID {
			foundInArchive = true
		}
	}
	if !foundInArchive {
		t.Fatalf("expected conquered mistake %d to appear in conquered_archive", mistakeID)
	}

	// 6. Delete mistake
	delStatus, _ := doJSON[map[string]bool](t, env.Engine, http.MethodDelete, fmt.Sprintf("/api/v1/mistakes/%d", mistakeID), xhAuth.Token, nil)
	if delStatus != http.StatusOK {
		t.Fatalf("delete mistake failed: %d", delStatus)
	}
}

func TestSmartGradingAlgorithms(t *testing.T) {
	qSingle := model.Question{QuestionType: "single_choice", Answer: "D"}
	if ok, _ := service.GradeAnswer(qSingle, " d ", nil); !ok {
		t.Fatal("single_choice lowercase 'd' should match 'D'")
	}
	if ok, _ := service.GradeAnswer(qSingle, "D. 将光屏靠近凸透镜", nil); !ok {
		t.Fatal("single_choice full option string should match 'D'")
	}

	qMulti := model.Question{QuestionType: "multi_choice", Answer: "BC"}
	if ok, _ := service.GradeAnswer(qMulti, "c, b", nil); !ok {
		t.Fatal("multi_choice 'c, b' should match 'BC'")
	}

	qFill := model.Question{QuestionType: "fill_blank", Answer: "不见曦月"}
	if ok, _ := service.GradeAnswer(qFill, " 不见曦月。 ", nil); !ok {
		t.Fatal("fill_blank should normalize trailing punctuation/spaces")
	}

	qShort := model.Question{
		QuestionType: "short_answer",
		Answer:       "运用动作描写，写出了父亲爬月台买橘子的艰难，体现了深沉的父爱。",
	}
	// Keyword overlap >= 60% auto-passes
	if ok, needs := service.GradeAnswer(qShort, "通过动作描写，体现父亲爬月台买橘子的艰难和深沉的父爱", nil); !ok || needs {
		t.Fatalf("expected short_answer high keyword overlap to pass, got ok=%v needs=%v", ok, needs)
	}
	// Explicit self_assessed_correct overrides cleanly
	tr := true
	if ok, needs := service.GradeAnswer(qShort, "简要作答", &tr); !ok || needs {
		t.Fatalf("expected self_assessed_correct=true to honor student rubric check")
	}
}

func TestTargetedPracticeBackfillL0ToL5AndRelapseGuard(t *testing.T) {
	env := setupTestEnv(t)
	// Register clean student so we can verify exact L0 -> L5 progression & relapse deterministically
	_, reg := doJSON[dto.AuthResponse](t, env.Engine, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"username": "cognitive_tester",
		"password": "password123",
		"nickname": "记忆引擎测试员",
	})
	token := reg.Data.Token

	// Fetch a real physics question from /questions
	_, qPage := doJSON[dto.PageResult[dto.QuestionDTO]](t, env.Engine, http.MethodGet, "/api/v1/questions?subject=物理&page=1&page_size=5", token, nil)
	if len(qPage.Data.Items) < 2 {
		t.Fatalf("expected >=2 physics questions in bank, got %d", len(qPage.Data.Items))
	}
	q1 := qPage.Data.Items[0]
	q2 := qPage.Data.Items[1]

	// Generate practice session -> verify Valkey session cache & match_reason
	gStatus, gResp := doJSON[dto.PracticeSessionDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/generate", token, map[string]any{
		"mode":    "priority_cluster",
		"subject": "物理",
		"count":   3,
	})
	if gStatus != http.StatusOK || len(gResp.Data.Questions) == 0 || gResp.Data.Questions[0].MatchReason == "" {
		t.Fatalf("generate practice failed or missing match_reason: status=%d data=%+v", gStatus, gResp.Data)
	}
	sessionID := gResp.Data.SessionID
	var cachedSess dto.PracticeSessionDTO
	if !env.Valkey.GetJSON(context.Background(), infra.SessionCacheKey(sessionID), &cachedSess) || cachedSess.SessionID != sessionID {
		t.Fatalf("expected practice session %s to be cached in Valkey", sessionID)
	}

	// Step 1: Submit WRONG answer on q1 -> must auto-record a new L0 mistake!
	_, subWrong := doJSON[dto.PracticeSubmitResultDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/submit-item", token, map[string]any{
		"session_id":  sessionID,
		"question_id": q1.ID,
		"user_answer": "WRONG_ANS",
	})
	if subWrong.Data.IsCorrect || subWrong.Data.AutoRecordedMistakeID == 0 || subWrong.Data.Encouragement.Tone != "warm_encourage" {
		t.Fatalf("expected wrong answer to auto-record mistake with warm_encourage, got %+v", subWrong.Data)
	}
	mistakeID := subWrong.Data.AutoRecordedMistakeID

	// Step 2: 1st CORRECT answer -> L0 -> L1 (still unconquered, in priority queue)
	_, subL1 := doJSON[dto.PracticeSubmitResultDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/submit-item", token, map[string]any{
		"question_id": q1.ID,
		"mistake_id":  mistakeID,
		"user_answer": q1.Answer,
	})
	if !subL1.Data.IsCorrect || subL1.Data.MasteryDelta.NewLevel != 1 || subL1.Data.MasteryDelta.ConqueredNow {
		t.Fatalf("expected L0 -> L1 on first right answer, got %+v", subL1.Data.MasteryDelta)
	}

	// Step 3: 2nd consecutive CORRECT answer -> L1 -> L2 (CONQUERED & exited priority queue!)
	_, subL2 := doJSON[dto.PracticeSubmitResultDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/submit-item", token, map[string]any{
		"session_id":  sessionID,
		"question_id": q1.ID,
		"mistake_id":  mistakeID,
		"user_answer": q1.Answer,
	})
	if !subL2.Data.MasteryDelta.ConqueredNow || !subL2.Data.MasteryDelta.ExitedPriorityQueue || subL2.Data.MasteryDelta.NewLevel != 2 {
		t.Fatalf("expected L1 -> L2 conquest & priority queue exit, got %+v", subL2.Data.MasteryDelta)
	}

	// Step 4: Consolidate L2 -> L3 -> L4 -> L5
	for expectedLvl := 3; expectedLvl <= 5; expectedLvl++ {
		_, subNext := doJSON[dto.PracticeSubmitResultDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/submit-item", token, map[string]any{
			"question_id": q1.ID,
			"mistake_id":  mistakeID,
			"user_answer": q1.Answer,
		})
		if subNext.Data.MasteryDelta.NewLevel != expectedLvl {
			t.Fatalf("expected progression to L%d, got L%d", expectedLvl, subNext.Data.MasteryDelta.NewLevel)
		}
	}

	// Step 5: Trigger RELAPSE GUARD (wrong answer on L5 conquered mistake -> drops to L1 & re-enters priority queue!)
	_, subRelapse := doJSON[dto.PracticeSubmitResultDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/submit-item", token, map[string]any{
		"question_id": q1.ID,
		"mistake_id":  mistakeID,
		"user_answer": "FORGOT_AGAIN",
	})
	if !subRelapse.Data.MasteryDelta.RelapsedToPriority || subRelapse.Data.MasteryDelta.OldLevel != 5 || subRelapse.Data.MasteryDelta.NewLevel != 1 {
		t.Fatalf("expected Relapse Guard L5 -> L1 with RelapsedToPriority=true, got %+v", subRelapse.Data.MasteryDelta)
	}

	// Confirm mistake is back in priority_queue!
	_, clCheck := doJSON[dto.ClusterAnalysisDTO](t, env.Engine, http.MethodGet, "/api/v1/clusters/analysis", token, nil)
	backInQueue := false
	for _, pq := range clCheck.Data.PriorityQueue {
		for _, id := range pq.UnconqueredMistakeIDs {
			if id == mistakeID {
				backInQueue = true
			}
		}
	}
	if !backInQueue {
		t.Fatalf("relapsed mistake %d must re-enter priority_queue", mistakeID)
	}

	// Submit q2 right and finish session
	_, _ = doJSON[dto.PracticeSubmitResultDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/submit-item", token, map[string]any{
		"session_id":  sessionID,
		"question_id": q2.ID,
		"user_answer": q2.Answer,
	})
	fStatus, fResp := doJSON[dto.PracticeFinishDTO](t, env.Engine, http.MethodPost, "/api/v1/practice/finish/"+sessionID, token, nil)
	if fStatus != http.StatusOK || fResp.Data.Answered < 2 || len(fResp.Data.NewlyConquered) == 0 {
		t.Fatalf("finish session unexpected response: status=%d data=%+v", fStatus, fResp.Data)
	}

	// Verify /memory/overview & /memory/ai-plan
	mStatus, mResp := doJSON[dto.MemoryOverviewDTO](t, env.Engine, http.MethodGet, "/api/v1/memory/overview", token, nil)
	if mStatus != http.StatusOK || len(mResp.Data.Levels) != 6 || len(mResp.Data.Upcoming7Days) != 7 || len(mResp.Data.ForgettingCurve) != 7 {
		t.Fatalf("memory overview malformed: status=%d", mStatus)
	}
	aiStatus, aiResp := doJSON[dto.AIScheduleAdviceDTO](t, env.Engine, http.MethodPost, "/api/v1/memory/ai-plan", token, nil)
	if aiStatus != http.StatusOK || len(aiResp.Data.StrategiesByErrorTag) == 0 {
		t.Fatalf("memory ai-plan failed: status=%d", aiStatus)
	}
}

func TestValkeyRoundTripAndCasbinRBAC(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	// 1. Direct Valkey RESP SET/GET/INCR/PING verification
	latencyMs, statusStr := env.Valkey.PingLatencyMs(ctx)
	if statusStr != "connected" || latencyMs <= 0 {
		t.Fatalf("expected connected Valkey with >0 latency, got status=%s latency=%f", statusStr, latencyMs)
	}
	if err := env.Valkey.SetJSON(ctx, "sf:test:key", map[string]string{"hello": "valkey"}, time.Minute); err != nil {
		t.Fatalf("Valkey SetJSON failed: %v", err)
	}
	var roundTrip map[string]string
	if !env.Valkey.GetJSON(ctx, "sf:test:key", &roundTrip) || roundTrip["hello"] != "valkey" {
		t.Fatalf("Valkey GetJSON round-trip mismatch: %+v", roundTrip)
	}
	n, err := env.Valkey.Incr(ctx, "sf:test:counter")
	if err != nil || n != 1 {
		t.Fatalf("Valkey Incr failed: n=%d err=%v", n, err)
	}

	// 2. Casbin RBAC enforcement: student MUST get 403 on /api/v1/admin/*
	studentAuth := loginAs(t, env.Engine, "xiaohang", "student123")
	stuAdminStatus, _ := doJSON[any](t, env.Engine, http.MethodGet, "/api/v1/admin/dashboard", studentAuth.Token, nil)
	if stuAdminStatus != http.StatusForbidden {
		t.Fatalf("Casbin RBAC breach: expected 403 Forbidden for student on /api/v1/admin/dashboard, got %d", stuAdminStatus)
	}
	stuCreateQStatus, _ := doJSON[any](t, env.Engine, http.MethodPost, "/api/v1/admin/questions", studentAuth.Token, map[string]any{"stem": "hack"})
	if stuCreateQStatus != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for student on POST /api/v1/admin/questions, got %d", stuCreateQStatus)
	}

	// 3. Admin MUST get 200 on /api/v1/admin/dashboard & all admin management APIs
	adminAuth := loginAs(t, env.Engine, "admin", "admin123")
	admStatus, admResp := doJSON[dto.AdminDashboardDTO](t, env.Engine, http.MethodGet, "/api/v1/admin/dashboard", adminAuth.Token, nil)
	if admStatus != http.StatusOK {
		t.Fatalf("expected 200 OK for admin on /api/v1/admin/dashboard, got %d (%s)", admStatus, admResp.Message)
	}
	if admResp.Data.KPI.TotalStudents < 3 || len(admResp.Data.DailyTrend14d) != 14 || admResp.Data.SystemHealth.ValkeyStatus != "connected" {
		t.Fatalf("unexpected admin dashboard payload: kpi=%+v health=%+v", admResp.Data.KPI, admResp.Data.SystemHealth)
	}

	// 4. Admin student insights, encourage note, scan-local, settings & Casbin policy CRUD
	insStatus, insResp := doJSON[dto.StudentInsightsDTO](t, env.Engine, http.MethodGet, fmt.Sprintf("/api/v1/admin/users/%d/insights", studentAuth.User.ID), adminAuth.Token, nil)
	if insStatus != http.StatusOK || insResp.Data.User.Username != "xiaohang" {
		t.Fatalf("admin user insights failed: status=%d", insStatus)
	}

	encStatus, encResp := doJSON[dto.UserDTO](t, env.Engine, http.MethodPost, fmt.Sprintf("/api/v1/admin/users/%d/encourage", studentAuth.User.ID), adminAuth.Token, map[string]string{
		"note":   "小航这周透镜攻克太棒啦，周末烤肉安排！",
		"author": "姐姐 黄丽",
	})
	if encStatus != http.StatusOK || encResp.Data.ParentNote != "小航这周透镜攻克太棒啦，周末烤肉安排！" {
		t.Fatalf("admin encourage failed: status=%d", encStatus)
	}

	scanStatus, scanResp := doJSON[map[string]any](t, env.Engine, http.MethodPost, "/api/v1/admin/import/scan-local", adminAuth.Token, map[string]string{})
	if scanStatus != http.StatusOK || scanResp.Data["questions_total"] == nil {
		t.Fatalf("admin scan-local failed: status=%d", scanStatus)
	}

	polStatus, polResp := doJSON[[]dto.CasbinPolicyDTO](t, env.Engine, http.MethodPost, "/api/v1/admin/casbin/policies", adminAuth.Token, dto.CasbinPolicyDTO{
		Role:   "student",
		Path:   "/api/v1/custom-preview/*",
		Method: "GET",
	})
	if polStatus != http.StatusOK || len(polResp.Data) < 10 {
		t.Fatalf("admin add casbin policy failed: status=%d", polStatus)
	}

	delRootStatus, _ := doJSON[any](t, env.Engine, http.MethodDelete, "/api/v1/admin/casbin/policies", adminAuth.Token, dto.CasbinPolicyDTO{
		Role:   "admin",
		Path:   "/api/v1/*",
		Method: "*",
	})
	if delRootStatus != http.StatusBadRequest {
		t.Fatalf("expected 400 protection when trying to delete root admin policy, got %d", delRootStatus)
	}
}

func TestDiskSeedJSONCompatibilityAndAutoFallback(t *testing.T) {
	tmpDir := t.TempDir()
	seedDir := filepath.Join(tmpDir, "seed_disk")
	if err := seed.WriteTestFixtureIfAllowed(seedDir); err != nil {
		t.Fatalf("write temp seed fixture failed: %v", err)
	}

	cfg := config.Config{
		Port:            "0",
		GinMode:         "test",
		DBDriver:        "auto",
		DatabaseURL:     "host=127.0.0.1 user=nobody password=none dbname=none port=54329 sslmode=disable",
		SQLitePath:      filepath.Join(tmpDir, "auto_fallback.db"),
		ValkeyMode:      "auto",
		ValkeyAddr:      "127.0.0.1:63799",
		JWTSecret:       "auto-fallback-test-secret",
		SeedDir:         seedDir,
		UploadDir:       filepath.Join(tmpDir, "uploads"),
		FrontendDistDir: filepath.Join(tmpDir, "no_dist"),
		QuestionBankDir: tmpDir,
	}

	dbCtx, err := infra.InitDatabase(cfg)
	if err != nil {
		t.Fatalf("DB_DRIVER=auto fallback failed: %v", err)
	}
	t.Cleanup(func() { _ = dbCtx.Close() })
	if dbCtx.DriverName != "sqlite" {
		t.Fatalf("expected auto fallback to sqlite, got %s", dbCtx.DriverName)
	}

	vk, err := infra.InitValkey(cfg)
	if err != nil {
		t.Fatalf("VALKEY_MODE=auto fallback failed: %v", err)
	}
	t.Cleanup(func() { vk.Close() })
	if vk.MiniServer == nil {
		t.Fatalf("expected auto fallback to embedded miniredis server")
	}

	cb, err := infra.InitCasbin(dbCtx.DB)
	if err != nil {
		t.Fatalf("InitCasbin failed: %v", err)
	}

	// Run SeedAll twice to verify idempotency of disk JSON upsert
	if err := seed.SeedAll(dbCtx.DB, cfg); err != nil {
		t.Fatalf("1st SeedAll failed: %v", err)
	}
	if err := seed.SeedAll(dbCtx.DB, cfg); err != nil {
		t.Fatalf("2nd SeedAll failed: %v", err)
	}

	engine := router.SetupRouter(dbCtx, vk, cb, cfg)
	xh := loginAs(t, engine, "xiaohang", "student123")
	adm := loginAs(t, engine, "admin", "admin123")

	// Verify Valkey cluster cache hit & invalidation on mistake edit
	_, clResp := doJSON[dto.ClusterAnalysisDTO](t, engine, http.MethodGet, "/api/v1/clusters/analysis?subject=物理", xh.Token, nil)
	if len(clResp.Data.PriorityQueue) == 0 {
		t.Fatalf("expected non-empty physics priority queue")
	}
	cacheKey := infra.ClusterCacheKey(xh.User.ID, "物理")
	var cachedCluster dto.ClusterAnalysisDTO
	if !vk.GetJSON(context.Background(), cacheKey, &cachedCluster) {
		t.Fatalf("expected cluster analysis to be cached in Valkey under %s", cacheKey)
	}

	targetMistakeID := clResp.Data.PriorityQueue[0].UnconqueredMistakeIDs[0]
	_, _ = doJSON[dto.MistakeDTO](t, engine, http.MethodPut, fmt.Sprintf("/api/v1/mistakes/%d", targetMistakeID), xh.Token, map[string]any{
		"why_wrong": "更新反思后应自动失效 Valkey 聚类缓存",
	})
	if vk.GetJSON(context.Background(), cacheKey, &cachedCluster) {
		t.Fatalf("expected Valkey cluster cache %s to be invalidated after mistake update", cacheKey)
	}

	// Verify taxonomy, papers, and admin settings endpoints
	taxStatus, _ := doJSON[map[string]any](t, engine, http.MethodGet, "/api/v1/taxonomy/knowledge-tree", xh.Token, nil)
	if taxStatus != http.StatusOK {
		t.Fatalf("/taxonomy/knowledge-tree failed: %d", taxStatus)
	}
	papersStatus, papersResp := doJSON[[]dto.ExamPaperDTO](t, engine, http.MethodGet, "/api/v1/papers", xh.Token, nil)
	if papersStatus != http.StatusOK || len(papersResp.Data) == 0 {
		t.Fatalf("/papers failed: status=%d count=%d", papersStatus, len(papersResp.Data))
	}
	stStatus, stResp := doJSON[dto.SystemSettingsDTO](t, engine, http.MethodPut, "/api/v1/admin/settings", adm.Token, map[string]any{
		"daily_review_cap":  18,
		"streak_to_conquer": 2,
		"ai_api_key":        "sk-test1234567890abcd",
	})
	if stStatus != http.StatusOK || stResp.Data.DailyReviewCap != 18 || stResp.Data.AIAPIKeyMasked == "" {
		t.Fatalf("admin update settings failed: status=%d data=%+v", stStatus, stResp.Data)
	}
}
