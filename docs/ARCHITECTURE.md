# StudyFlow (智学流 · 初中错题攻克与真题推练工作台) — Unified Architecture & API Contract

## 1. Product Positioning & Target User
- **Target Learner**: 初二（八年级上册）学生（如北京理工附分/海淀/东城/西城/朝阳初二学生），核心学科：**物理、数学、语文**。
- **Core Closed Loop**:
  1. **错题整理 (Mistake Notebook)**: 记录错题（支持从真题库选入、练习答错自动回填、手动录入），记录**我的错解**、**为什么错（反思）**、**多维错因标签**、**关联知识点**。
  2. **自动聚类与优先练习清单 (Auto-Clustering & Priority Queue)**: 按 `(错因标签)` 与 `(学科 × 知识点 × 错因标签)` 自动聚类识别高频错因，按综合优先级公式生成**优先练习清单**。
  3. **真题库定向推练与正向鼓励回填 (Targeted Practice & Encouragement Backfill)**: 基于本地 21 份北京初二真题试卷解析出的结构化真题库，按错因+知识点智能推题；练完即时判分/自评回填对错，更新错题连对次数与掌握度，展示**温暖正向鼓励反馈 + 30秒知识点巩固微卡**。
  4. **复验攻克与人类记忆等级巩固引擎 (Re-verification & 6-Level Human Memory Consolidation)**:
     - 复验达标后标记**已攻克 (`conquered`)**，自动**退出优先练习清单**，转入**记忆巩固计划**。
     - 基于艾宾浩斯遗忘曲线 + Leitner/FSRS 检索强度模型构建 **L0–L5 六级人类记忆等级**：
       - `L0` 易错警示期（未攻克，在优先清单，建议立即/当天重练）
       - `L1` 初步唤醒期（首次答对，在优先清单，+1天复验挑战）
       - `L2` 复验达标期（**复验通过·退出优先清单**，+3天首次记忆巩固）
       - `L3` 中期稳固期（巩固通过，+7天中期巩固）
       - `L4` 深层内化期（巩固通过，+15天深层巩固）
       - `L5` 殿堂大师期（考场条件反射级，+30天考前巡检）
     - **遗忘回退保护**: 已攻克知识点在巩固抽查中答错时，自动降回 `L1` 并**重新回到优先练习清单**。
     - **AI 记忆规划顾问**: 结合不同错因（如`记忆遗忘`需高频短间隔、`概念混淆`需变式对比间隔、`计算粗心`需限时微练）及学生个人留存率给出个性化频次建议（支持 OpenAI 兼容大模型接口 + 内置认知科学启发式引擎双驱动）。
  5. **教研与家长管理后台 (Admin Console)**: 全量用户指标看板、14天练习趋势、高频错因分布、记忆等级漏斗、学情360°透视抽屉、给弟弟发送伴学鼓励寄语、真题库与试卷 CRUD + 一键扫描本地题库目录、知识图谱与错因配置、AI与记忆曲线参数配置、Casbin RBAC 权限策略管理。

## 2. Tech Stack
- **Backend**: Go 1.26+ (`module github.com/touwaeriol/StudyFlow/backend`)
  - Web Framework: `github.com/gin-gonic/gin` (`:8080`)
  - ORM & Database: `gorm.io/gorm` + Primary `gorm.io/driver/postgres` (`DB_DRIVER=postgres|auto`). When `DB_DRIVER=auto` (default for local dev), probe `DATABASE_URL` PostgreSQL first; if unreachable, seamlessly fallback to pure-Go `github.com/glebarez/sqlite` at `backend/data/runtime/studyflow.db`.
  - Cache & Session/Metrics Store: `github.com/valkey-io/valkey-go` (`VALKEY_MODE=valkey|auto`). When `VALKEY_MODE=auto` and `VALKEY_ADDR` (`127.0.0.1:6379`) is unreachable, boot embedded `github.com/alicebob/miniredis/v2` in-process TCP RESP server and connect the real `valkey-go` client (with `DisableCache: true`) to it!
  - Authorization: `github.com/casbin/casbin/v2` + `github.com/casbin/gorm-adapter/v3` enforcing RBAC roles `student` and `admin`.
- **Frontend**: Vue 3 + TypeScript + Vite + Pinia + Vue Router + Element Plus + ECharts + KaTeX (`:5173` dev proxy -> `:8080`).
- **Deployment**: `docker-compose.yml` (`postgres:17-alpine`, `valkey/valkey:8-alpine`, `backend`, `frontend`) + `migrations/001_init_postgres.sql` + Windows one-click scripts.

## 3. Unified HTTP API Envelope & Authentication
- Base URL: `/api/v1`
- Static Media URL: `/uploads/...` (maps to `backend/uploads/...` for extracted `.docx` exam figures)
- Auth Header: `Authorization: Bearer <jwt_token>`
- Standard JSON Response:
  ```json
  {
    "code": 0,
    "message": "ok",
    "data": {}
  }
  ```
  On error: HTTP 4xx/5xx or `code != 0` with `{ "code": 4001, "message": "可读中文错误提示" }`.
- Default Seeded Accounts:
  - Student (弟弟主账号): `username: "xiaohang"`, `password: "student123"`, `nickname: "小航"`, `role: "student"`, `grade: "初二(上)"` (also support alias login `student` / `student123` or seed both `xiaohang` and `student`!) -> **Seed BOTH**:
    - `xiaohang` / `student123` (小航 · 理工附分初二, pre-loaded with rich realistic mistakes, practice logs, priority queue, memory levels L0-L4, and sister's warm note!)
    - `student` / `student123` (体验学生账号, also pre-loaded with sample data)
    - `admin` / `admin123` (管理员 / 姐姐伴学后台, `role: "admin"`)

## 4. Complete Endpoint Specifications

### 4.1 Auth (`/api/v1/auth`)
- `POST /api/v1/auth/login`: `{ "username": "...", "password": "..." }` -> `{ "token": "...", "user": UserDTO }`
- `POST /api/v1/auth/register`: `{ "username": "...", "password": "...", "nickname": "...", "grade": "初二(上)" }` -> `{ "token": "...", "user": UserDTO }`
- `GET /api/v1/auth/me`: -> `{ "user": UserDTO, "badges": { "due_review_count": 4, "priority_queue_count": 5, "unconquered_mistake_count": 7 } }`
- `UserDTO`: `{ "id": 1, "username": "xiaohang", "nickname": "小航", "role": "student", "grade": "初二(上)", "avatar": "", "streak_days": 6, "xp": 1280, "level_title": "进阶破壁者 Lv.4", "daily_goal": 10, "parent_note": "小航加油！期末物理透镜和数学分式咱们一点点啃下来，攻克完周末请你吃大餐！", "parent_note_author": "姐姐 黄丽", "status": "active", "created_at": "..." }`

### 4.2 Taxonomy (`/api/v1/taxonomy`)
- `GET /api/v1/taxonomy/knowledge-tree?subject=`:
  Returns `{ "tree": SubjectTreeNode[], "flat": KnowledgePointDTO[] }`
  - `KnowledgePointDTO`: `{ "id": 1, "code": "PHY_8A_05_02", "subject": "物理", "chapter": "第五章 透镜及其应用", "name": "凸透镜成像规律及动态变化", "description": "...", "formula_tip": "一倍焦距分虚实，二倍焦距分大小；物近像远像变大（实像）", "pitfall_tip": "注意区分焦距 f 与物距 u；拿走近视镜（凹透镜）相当于光线提前会聚，像距变小！", "difficulty": 4, "importance": 5 }`
- `GET /api/v1/taxonomy/error-tags`:
  Returns `ErrorTagDTO[]`
  - `ErrorTagDTO`: `{ "id": 1, "code": "CONCEPT_CONFUSION", "name": "概念混淆", "category": "认知理解", "color": "#EF4444", "icon": "Warning", "severity_weight": 1.35, "memory_interval_factor": 0.85, "recommended_intervals": "1天 → 3天 → 7天 → 14天 → 30天", "coach_advice": "通过正反例对比与边界辨析题打破模糊记忆，切忌死记硬背。" }`

### 4.3 Student Dashboard (`/api/v1/student/dashboard`)
- `GET /api/v1/student/dashboard` ->
  ```json
  {
    "user_summary": { /* UserDTO + today_practiced, today_correct, today_accuracy */ },
    "kpi": {
      "total_mistakes": 12,
      "unconquered_mistakes": 7,
      "consolidating_count": 3,
      "conquered_mistakes": 5,
      "conquest_rate": 41.7,
      "due_reviews_today": 4,
      "priority_items_count": 6
    },
    "top_error_clusters": [ /* ErrorTagClusterDTO */ ],
    "priority_queue": [ /* PriorityQueueItemDTO */ ],
    "due_reviews": [ /* MemoryItemDTO */ ],
    "subject_mastery": [
      { "subject": "物理", "total_kp": 28, "mastered_kp": 16, "mistake_count": 5, "accuracy": 78.5, "mastery_score": 74 },
      { "subject": "数学", "total_kp": 24, "mastered_kp": 13, "mistake_count": 4, "accuracy": 75.0, "mastery_score": 70 },
      { "subject": "语文", "total_kp": 22, "mastered_kp": 15, "mistake_count": 3, "accuracy": 82.0, "mastery_score": 80 }
    ],
    "memory_distribution": [
      { "level": 0, "name": "L0 易错警示期", "count": 4, "color": "#EF4444" },
      { "level": 1, "name": "L1 初步唤醒期", "count": 3, "color": "#F97316" },
      { "level": 2, "name": "L2 复验达标期", "count": 2, "color": "#EAB308" },
      { "level": 3, "name": "L3 中期稳固期", "count": 2, "color": "#3B82F6" },
      { "level": 4, "name": "L4 深层内化期", "count": 1, "color": "#10B981" },
      { "level": 5, "name": "L5 殿堂大师期", "count": 0, "color": "#8B5CF6" }
    ],
    "ai_daily_advice": {
      "headline": "今日建议先用 8 分钟完成 4 个到期记忆巩固点，再集中突破【物理·凸透镜动态成像 × 概念混淆】！",
      "highlights": [
        "【概念混淆】占你近期错因的 38%，建议做题时先写出物距 u 与 f、2f 的不等式再选答案。",
        "【分式有意义与增根检验】已进入 L2 巩固期，今天完成 1 道变式复验即可升入 L3（7天长效记忆）。"
      ]
    }
  }
  ```

### 4.4 Mistake Notebook (`/api/v1/mistakes`)
- `GET /api/v1/mistakes?subject=&status=&error_tag_code=&knowledge_point_code=&keyword=&page=1&page_size=20`
  - `status`: `""` (all) | `"unconquered"` (待攻克, in priority queue) | `"conquered"` (已攻克·记忆巩固中, exited priority queue)
  - Returns `{ "items": MistakeDTO[], "total": 12, "page": 1, "page_size": 20 }`
- `MistakeDTO`:
  ```json
  {
    "id": 1,
    "user_id": 1,
    "question_id": 15,
    "subject": "物理",
    "question_stem": "...",
    "question_type": "single_choice",
    "question_options": ["A. ...", "B. ...", "C. ...", "D. ..."],
    "question_images": [],
    "standard_answer": "D",
    "explanation": "...",
    "source_paper_title": "1. 透镜及其应用练习",
    "my_wrong_answer": "C",
    "why_wrong": "拿走近视眼镜（凹透镜）后，以为需要远离凸透镜，把凹透镜的发散作用记反了。",
    "error_tags": [ /* ErrorTagDTO[] */ ],
    "knowledge_points": [ /* KnowledgePointDTO[] */ ],
    "severity": 3,
    "status": "unconquered",
    "memory_level": 1,
    "practice_count": 2,
    "correct_count": 1,
    "consecutive_correct": 1,
    "priority_score": 88.5,
    "in_priority_queue": true,
    "conquered_at": null,
    "last_practiced_at": "...",
    "next_review_at": "...",
    "created_at": "..."
  }
  ```
- `POST /api/v1/mistakes`:
  ```json
  {
    "question_id": 15,
    "subject": "物理",
    "custom_stem": "",
    "custom_type": "single_choice",
    "custom_options": [],
    "custom_answer": "",
    "custom_explanation": "",
    "my_wrong_answer": "C",
    "why_wrong": "...",
    "error_tag_codes": ["CONCEPT_CONFUSION", "FORMULA_MISUSE"],
    "knowledge_point_codes": ["PHY_8A_05_02"],
    "severity": 2
  }
  ```
- `GET /api/v1/mistakes/:id`: returns `{ "mistake": MistakeDTO, "attempts": PracticeAttemptDTO[], "similar_questions": QuestionDTO[] }`
- `PUT /api/v1/mistakes/:id`: update `my_wrong_answer`, `why_wrong`, `error_tag_codes`, `knowledge_point_codes`, `severity`
- `DELETE /api/v1/mistakes/:id`
- `POST /api/v1/mistakes/:id/reverify`:
  `{ "passed": true, "note": "已能独立画出凹透镜撤去前后的光路对比图" }`
  -> If `passed == true`: marks `status = "conquered"`, `in_priority_queue = false`, `memory_level = max(2, memory_level)`, `conquered_at = now`, schedules `next_review_at = now + 3 days` (adjusted by tag memory factor), returns `{ "mistake": MistakeDTO, "encouragement": EncouragementDTO, "next_review_plan": "..." }`.
  -> If `passed == false`: marks `status = "unconquered"`, `in_priority_queue = true`, `memory_level = 0`, `consecutive_correct = 0`, `next_review_at = now + 12h`.

### 4.5 Clustering & Priority Queue (`/api/v1/clusters`)
- `GET /api/v1/clusters/analysis?subject=` ->
  ```json
  {
    "error_tag_clusters": [
      {
        "tag_code": "CONCEPT_CONFUSION",
        "tag_name": "概念混淆",
        "color": "#EF4444",
        "mistake_count": 5,
        "unconquered_count": 4,
        "share_percent": 38.5,
        "recent_error_rate": 42.0,
        "priority_score": 92.4,
        "top_knowledge_points": ["凸透镜成像规律及动态变化", "物态变化六种过程及吸放热"],
        "coach_diagnosis": "物理光现象与物态变化中易混淆正反过程，建议先标状态变化箭头再答题。",
        "matched_question_count": 26
      }
    ],
    "priority_queue": [
      {
        "rank": 1,
        "cluster_key": "物理::PHY_8A_05_02::CONCEPT_CONFUSION",
        "subject": "物理",
        "knowledge_point_code": "PHY_8A_05_02",
        "knowledge_point_name": "凸透镜成像规律及动态变化",
        "chapter": "第五章 透镜及其应用",
        "error_tag_code": "CONCEPT_CONFUSION",
        "error_tag_name": "概念混淆",
        "error_tag_color": "#EF4444",
        "unconquered_mistake_ids": [1, 4],
        "mistake_count": 2,
        "consecutive_correct": 1,
        "target_streak_to_conquer": 2,
        "memory_level": 1,
        "priority_score": 94.0,
        "priority_reason": "近7天错2次 · 权重高危错因【概念混淆】 · 再连对1次即可复验攻克",
        "matched_true_questions": 8
      }
    ],
    "conquered_archive": [ /* items that exited priority queue and are in L2-L5 consolidation */ ]
  }
  ```

### 4.6 True Question Bank & Papers (`/api/v1/papers`, `/api/v1/questions`)
- `GET /api/v1/papers?subject=` -> `ExamPaperDTO[]`
  - `ExamPaperDTO`: `{ "id": 1, "code": "PAPER_PHY_LGF_MID_26", "title": "理工附分26-27学年八年级第一学期期中物理练习", "subject": "物理", "year": "2026", "district": "海淀区", "school": "理工附中分校", "paper_type": "期中真题", "file_name": "初二物理期中练习26-10-17 (2).pdf", "has_official_answer": true, "question_count": 15, "summary": "..." }`
- `GET /api/v1/papers/:id` -> `{ "paper": ExamPaperDTO, "questions": QuestionDTO[] }`
- `GET /api/v1/questions?subject=&question_type=&knowledge_point_code=&error_tag_code=&paper_id=&difficulty=&keyword=&page=1&page_size=20`
  -> `{ "items": QuestionDTO[], "total": 135, "page": 1, "page_size": 20 }`
- `GET /api/v1/questions/:id` -> `QuestionDTO`
  - `QuestionDTO`:
    ```json
    {
      "id": 15,
      "code": "Q_PHY_LENS_003",
      "subject": "物理",
      "question_type": "single_choice",
      "stem": "在模拟近视眼的实验中，将蜡烛放在离凸透镜较远的位置……",
      "options": ["A. 将蜡烛远离凸透镜", "B. 将光屏、蜡烛同时远离凸透镜", "C. 将光屏远离凸透镜", "D. 将光屏或蜡烛靠近凸透镜"],
      "images": ["/uploads/exam_media/lens_q3.png"],
      "answer": "D",
      "explanation": "近视眼镜是凹透镜，对光线有发散作用；拿走近视镜后光线提前会聚，像成在光屏前方，故应将光屏或蜡烛靠近凸透镜。",
      "consolidation_tip": "口诀：凹透镜发散推迟会聚，撤走凹透镜→像距变短→光屏靠近透镜！",
      "difficulty": 3,
      "score": 2,
      "paper_id": 1,
      "source_paper_title": "1. 透镜及其应用练习",
      "knowledge_points": [ /* KnowledgePointDTO[] */ ],
      "prone_error_tags": [ /* ErrorTagDTO[] */ ]
    }
    ```

### 4.7 Targeted Practice & Result Backfill (`/api/v1/practice`)
- `POST /api/v1/practice/generate`:
  `{ "mode": "priority_cluster" | "error_tag" | "mistake_similar" | "reverify" | "memory_review" | "paper_drill", "subject": "物理", "error_tag_code": "CONCEPT_CONFUSION", "knowledge_point_code": "PHY_8A_05_02", "mistake_id": 0, "paper_id": 0, "count": 5 }`
  -> Returns:
  ```json
  {
    "session_id": "ps_01J...",
    "mode": "priority_cluster",
    "title": "定向攻克：凸透镜成像规律 × 概念混淆",
    "reason_banner": "系统已从北京初二真题库为你精准匹配 5 道针对【概念混淆】陷阱的同类真题，连对 2 题即可触发攻克复验！",
    "questions": [ /* QuestionDTO[] (with match_reason field explaining why recommended!) */ ]
  }
  ```
- `POST /api/v1/practice/submit-item`:
  `{ "session_id": "ps_01J...", "question_id": 15, "user_answer": "D", "self_assessed_correct": null, "time_spent_sec": 38, "mistake_id": 1, "backfill_error_tag_codes": [], "why_wrong": "" }`
  -> Grades automatically for `single_choice` / `multi_choice` / exact `fill_blank`, or honors `self_assessed_correct` when provided for multi-part/short-answer questions!
  -> Backfills mistake & knowledge mastery & memory level!
  -> Returns:
  ```json
  {
    "attempt_id": 102,
    "is_correct": true,
    "needs_self_assess": false,
    "user_answer": "D",
    "standard_answer": "D",
    "explanation": "...",
    "encouragement": {
      "tone": "celebrate",
      "badge": "🔥 连胜破壁 +25 XP",
      "headline": "太漂亮了！精准避开【概念混淆】陷阱！",
      "message": "你已经完全吃透了‘撤去凹透镜光线提前会聚’的本质！该知识点连续答对 2 次，已正式通过复验攻克，移出优先清单并转入 +3天 记忆巩固计划！"
    },
    "consolidation_card": {
      "knowledge_name": "凸透镜成像规律及动态变化",
      "formula_tip": "一倍焦距分虚实，二倍焦距分大小；物近像远像变大",
      "pitfall_tip": "口诀：凹透镜发散推迟会聚，撤走凹透镜→像距变短→光屏靠近透镜！"
    },
    "mastery_delta": {
      "knowledge_point_code": "PHY_8A_05_02",
      "old_level": 1,
      "new_level": 2,
      "conquered_now": true,
      "exited_priority_queue": true,
      "relapsed_to_priority": false,
      "next_review_at": "2027-01-02T15:00:00+08:00",
      "next_interval_label": "3天后首次巩固"
    },
    "auto_recorded_mistake_id": 0
  }
  ```
- `POST /api/v1/practice/finish/:session_id` ->
  `{ "session_id": "...", "total": 5, "answered": 5, "correct": 4, "accuracy": 80.0, "xp_earned": 110, "newly_conquered": ["凸透镜成像规律及动态变化"], "new_mistakes_recorded": 1, "coach_summary": "...", "next_action": "查看更新后的记忆巩固时间表" }`

### 4.8 Memory Consolidation & AI Memory Science Engine (`/api/v1/memory`)
- `GET /api/v1/memory/overview` ->
  - `levels`: 6-stage `L0..L5` descriptors + live counts + items in each level
  - `due_today`: `MemoryItemDTO[]` due now/today (`id, knowledge_point, subject, memory_level, last_reviewed_at, next_review_at, overdue_hours, linked_mistake_id, consecutive_correct, retention_estimate`)
  - `upcoming_7days`: `{ "date": "12-30", "label": "今天", "count": 4 }[]`
  - `forgetting_curve`: `{ "day": 0|1|2|3|7|15|30, "raw_ebbinghaus": 100|33.7|27.8|25.4|21.1|17.5|14.2, "studyflow_consolidated": 100|92|88|95|94|96|97 }[]`
  - `ai_schedule_advice`:
    ```json
    {
      "engine_mode": "AI认知记忆规划引擎 (Ebbinghaus × FSRS)",
      "estimated_retention": 91.4,
      "daily_recommended_minutes": 12,
      "scientific_rationale": "人类工作记忆在24小时内遗忘约66%（艾宾浩斯陡降区），但经过第1、3、7、15、30天的五轮检索式提取练习（Testing Effect），海马体短期痕迹将完成向大脑新皮层的长效突触固结。",
      "strategies_by_error_tag": [
        {
          "tag_code": "MEMORY_DECAY",
          "tag_name": "记忆遗忘（古诗默写/字音字形/物理常数）",
          "intervals": "12小时 → 2天 → 5天 → 12天 → 25天",
          "method": "高频短耗时闭卷默写检索，前3天加密复现防止初期断崖遗忘。"
        },
        {
          "tag_code": "CONCEPT_CONFUSION",
          "tag_name": "概念混淆（物理过程辨析/数学性质边界）",
          "intervals": "1天 → 3天 → 7天 → 14天 → 30天",
          "method": "必须用‘变式真题对比练’替代原题重做，避免记住答案ABCD而非理解概念。"
        },
        {
          "tag_code": "CALCULATION_SLIP",
          "tag_name": "计算粗心/步骤漏解（分式检验/移项变号）",
          "intervals": "2天 → 6天 → 15天 → 30天",
          "method": "间隔可适当拉长，但每次复验必须限时草稿纸规范书写并强制验算一步。"
        }
      ],
      "personal_recommendations": [
        "你当前有 4 个知识点处于记忆临界点，建议今天优先完成 10 分钟【记忆保鲜抽查】。",
        "已攻克的【古诗文情景默写】处于 L3（第7天节点），今晚睡前花 2 分钟完成一次闭卷提取，记忆留存率可从 76% 跃升至 96%！"
      ]
    }
    ```
- `POST /api/v1/memory/ai-plan`: generates fresh personalized analysis (uses configured OpenAI-compatible LLM if `AI_API_KEY` is configured, seamlessly falling back to the built-in cognitive science analyzer with student's real stats!).

### 4.9 Admin Console (`/api/v1/admin/*` — requires `admin` role via Casbin)
- `GET /api/v1/admin/dashboard` ->
  - `kpi`: `{ total_students, active_students_7d, total_mistakes, total_conquered, overall_conquest_rate, total_practice_attempts, overall_accuracy, due_reviews_completion_rate, total_questions, total_papers }`
  - `daily_trend_14d`: `{ date, practice_count, new_mistakes, conquered_count, accuracy }[]`
  - `error_cause_breakdown`: `{ tag_name, tag_code, color, count, share_percent }[]`
  - `subject_stats`: `{ subject, question_count, mistake_count, practice_count, avg_accuracy, conquest_rate }[]`
  - `memory_funnel`: `{ level, name, count, color }[]`
  - `student_leaderboard`: `{ id, nickname, username, grade, streak_days, xp, practice_count, accuracy, conquered_count, last_active_at }[]`
  - `system_health`: `{ db_driver, db_status, valkey_mode, valkey_status, valkey_latency_ms, casbin_policy_count, ai_configured, question_bank_dir }`
- `GET /api/v1/admin/users?keyword=&role=&page=1&page_size=20`
- `POST /api/v1/admin/users` / `PUT /api/v1/admin/users/:id`
- `GET /api/v1/admin/users/:id/insights` -> 360° student learning report (`user`, `subject_mastery`, `priority_queue`, `recent_mistakes`, `recent_attempts`, `memory_distribution`)
- `POST /api/v1/admin/users/:id/encourage` -> `{ "note": "...", "author": "姐姐 黄丽" }`
- `POST /api/v1/admin/questions` / `PUT /api/v1/admin/questions/:id` / `DELETE /api/v1/admin/questions/:id`
- `POST /api/v1/admin/import/scan-local` -> `{ "dir_path": "C:\\Users\\16790\\Downloads\\Downloads" }` -> triggers live scan/sync of seed & local `.docx`/`.pdf` metadata, returns `{ "scanned_files": 21, "papers_synced": 21, "questions_total": ... }`
- `POST /api/v1/admin/taxonomy/knowledge-points` / `PUT /api/v1/admin/taxonomy/knowledge-points/:id` / `DELETE /api/v1/admin/taxonomy/knowledge-points/:id`
- `POST /api/v1/admin/taxonomy/error-tags` / `PUT /api/v1/admin/taxonomy/error-tags/:id`
- `GET /api/v1/admin/settings` / `PUT /api/v1/admin/settings`
- `GET /api/v1/admin/casbin/policies` / `POST /api/v1/admin/casbin/policies` / `DELETE /api/v1/admin/casbin/policies`
