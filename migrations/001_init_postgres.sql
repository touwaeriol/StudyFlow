-- StudyFlow (智学流 · 初中错题攻克与真题推练工作台)
-- PostgreSQL 17 Production Schema Initialization (Harmonized with GORM AutoMigrate)

BEGIN;

CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    nickname VARCHAR(100) NOT NULL,
    role VARCHAR(32) NOT NULL DEFAULT 'student',
    grade VARCHAR(64) NOT NULL DEFAULT '初二(上)',
    avatar VARCHAR(512) NOT NULL DEFAULT '',
    streak_days BIGINT NOT NULL DEFAULT 1,
    xp BIGINT NOT NULL DEFAULT 0,
    daily_goal BIGINT NOT NULL DEFAULT 10,
    parent_note TEXT NOT NULL DEFAULT '',
    parent_note_author VARCHAR(100) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    last_active_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username ON users(username);

CREATE TABLE IF NOT EXISTS knowledge_points (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(64) NOT NULL,
    subject VARCHAR(32) NOT NULL,
    chapter VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    formula_tip TEXT NOT NULL DEFAULT '',
    pitfall_tip TEXT NOT NULL DEFAULT '',
    difficulty BIGINT NOT NULL DEFAULT 3,
    importance BIGINT NOT NULL DEFAULT 4,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_knowledge_points_code ON knowledge_points(code);
CREATE INDEX IF NOT EXISTS idx_knowledge_points_subject ON knowledge_points(subject);

CREATE TABLE IF NOT EXISTS error_tags (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(64) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '认知理解',
    color VARCHAR(32) NOT NULL DEFAULT '#EF4444',
    icon VARCHAR(64) NOT NULL DEFAULT 'Warning',
    severity_weight DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    memory_interval_factor DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    recommended_intervals VARCHAR(255) NOT NULL DEFAULT '1天 → 3天 → 7天 → 15天 → 30天',
    coach_advice TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_error_tags_code ON error_tags(code);

CREATE TABLE IF NOT EXISTS exam_papers (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(100) NOT NULL,
    title VARCHAR(255) NOT NULL,
    subject VARCHAR(32) NOT NULL,
    year VARCHAR(16) NOT NULL DEFAULT '2026',
    district VARCHAR(64) NOT NULL DEFAULT '海淀区',
    school VARCHAR(128) NOT NULL DEFAULT '',
    paper_type VARCHAR(64) NOT NULL DEFAULT '期中真题',
    file_name VARCHAR(255) NOT NULL DEFAULT '',
    has_official_answer BOOLEAN NOT NULL DEFAULT FALSE,
    question_count BIGINT NOT NULL DEFAULT 0,
    summary TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_exam_papers_code ON exam_papers(code);
CREATE INDEX IF NOT EXISTS idx_exam_papers_subject ON exam_papers(subject);

CREATE TABLE IF NOT EXISTS questions (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(100) NOT NULL,
    subject VARCHAR(32) NOT NULL,
    question_type VARCHAR(32) NOT NULL DEFAULT 'single_choice',
    stem TEXT NOT NULL,
    options_json TEXT NOT NULL DEFAULT '[]',
    images_json TEXT NOT NULL DEFAULT '[]',
    answer TEXT NOT NULL DEFAULT '',
    explanation TEXT NOT NULL DEFAULT '',
    consolidation_tip TEXT NOT NULL DEFAULT '',
    difficulty BIGINT NOT NULL DEFAULT 3,
    score DOUBLE PRECISION NOT NULL DEFAULT 2,
    paper_id BIGINT NOT NULL DEFAULT 0,
    source_paper_title VARCHAR(255) NOT NULL DEFAULT '',
    is_custom BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_questions_code ON questions(code);
CREATE INDEX IF NOT EXISTS idx_questions_subject_type ON questions(subject, question_type);
CREATE INDEX IF NOT EXISTS idx_questions_paper_id ON questions(paper_id);

CREATE TABLE IF NOT EXISTS question_knowledge_points (
    question_id BIGINT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    knowledge_point_id BIGINT NOT NULL REFERENCES knowledge_points(id) ON DELETE CASCADE,
    PRIMARY KEY (question_id, knowledge_point_id)
);

CREATE TABLE IF NOT EXISTS question_error_tags (
    question_id BIGINT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    error_tag_id BIGINT NOT NULL REFERENCES error_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (question_id, error_tag_id)
);

CREATE TABLE IF NOT EXISTS mistakes (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    question_id BIGINT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    subject VARCHAR(32) NOT NULL,
    my_wrong_answer TEXT NOT NULL DEFAULT '',
    why_wrong TEXT NOT NULL DEFAULT '',
    reverify_note TEXT NOT NULL DEFAULT '',
    severity BIGINT NOT NULL DEFAULT 2,
    status VARCHAR(32) NOT NULL DEFAULT 'unconquered',
    memory_level BIGINT NOT NULL DEFAULT 0,
    practice_count BIGINT NOT NULL DEFAULT 0,
    correct_count BIGINT NOT NULL DEFAULT 0,
    consecutive_correct BIGINT NOT NULL DEFAULT 0,
    priority_score DOUBLE PRECISION NOT NULL DEFAULT 60.0,
    in_priority_queue BOOLEAN NOT NULL DEFAULT TRUE,
    conquered_at TIMESTAMPTZ,
    last_practiced_at TIMESTAMPTZ,
    next_review_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_mistakes_user_status ON mistakes(user_id, status);
CREATE INDEX IF NOT EXISTS idx_mistakes_user_subject ON mistakes(user_id, subject);
CREATE INDEX IF NOT EXISTS idx_mistakes_next_review ON mistakes(user_id, next_review_at);

CREATE TABLE IF NOT EXISTS mistake_knowledge_points (
    mistake_id BIGINT NOT NULL REFERENCES mistakes(id) ON DELETE CASCADE,
    knowledge_point_id BIGINT NOT NULL REFERENCES knowledge_points(id) ON DELETE CASCADE,
    PRIMARY KEY (mistake_id, knowledge_point_id)
);

CREATE TABLE IF NOT EXISTS mistake_error_tags (
    mistake_id BIGINT NOT NULL REFERENCES mistakes(id) ON DELETE CASCADE,
    error_tag_id BIGINT NOT NULL REFERENCES error_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (mistake_id, error_tag_id)
);

CREATE TABLE IF NOT EXISTS practice_sessions (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mode VARCHAR(32) NOT NULL,
    subject VARCHAR(32) NOT NULL DEFAULT '',
    title VARCHAR(255) NOT NULL DEFAULT '',
    reason_banner TEXT NOT NULL DEFAULT '',
    question_ids_json TEXT NOT NULL DEFAULT '[]',
    questions_snapshot_json TEXT NOT NULL DEFAULT '[]',
    total_questions BIGINT NOT NULL DEFAULT 0,
    xp_earned BIGINT NOT NULL DEFAULT 0,
    newly_conquered_json TEXT NOT NULL DEFAULT '[]',
    new_mistakes_recorded BIGINT NOT NULL DEFAULT 0,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_practice_sessions_session_id ON practice_sessions(session_id);
CREATE INDEX IF NOT EXISTS idx_practice_sessions_user ON practice_sessions(user_id);

CREATE TABLE IF NOT EXISTS practice_attempts (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    question_id BIGINT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    mistake_id BIGINT NOT NULL DEFAULT 0,
    subject VARCHAR(32) NOT NULL DEFAULT '',
    mode VARCHAR(32) NOT NULL DEFAULT 'priority_cluster',
    user_answer TEXT NOT NULL DEFAULT '',
    standard_answer TEXT NOT NULL DEFAULT '',
    is_correct BOOLEAN NOT NULL DEFAULT FALSE,
    time_spent_sec BIGINT NOT NULL DEFAULT 30,
    xp_delta BIGINT NOT NULL DEFAULT 0,
    conquered_mistake BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_practice_attempts_user_created ON practice_attempts(user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_practice_attempts_session ON practice_attempts(session_id);

CREATE TABLE IF NOT EXISTS system_settings (
    id BIGSERIAL PRIMARY KEY,
    ai_provider VARCHAR(32) NOT NULL DEFAULT 'openai',
    ai_base_url VARCHAR(255) NOT NULL DEFAULT 'https://api.openai.com/v1',
    ai_model VARCHAR(128) NOT NULL DEFAULT 'gpt-4o-mini',
    ai_api_key VARCHAR(512) NOT NULL DEFAULT '',
    ai_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ai_anthropic_version VARCHAR(32) NOT NULL DEFAULT '2023-06-01',
    ai_auth_mode VARCHAR(32) NOT NULL DEFAULT 'auto',
    ai_max_tool_steps BIGINT NOT NULL DEFAULT 6,
    ai_temperature DOUBLE PRECISION NOT NULL DEFAULT 0.3,
    memory_intervals_json VARCHAR(255) NOT NULL DEFAULT '[0,1,3,7,15,30]',
    daily_review_cap BIGINT NOT NULL DEFAULT 15,
    streak_to_conquer BIGINT NOT NULL DEFAULT 2,
    question_bank_dir VARCHAR(512) NOT NULL DEFAULT 'C:\Users\16790\Downloads\Downloads',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agent_conversations (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_user_id BIGINT NOT NULL DEFAULT 0,
    mistake_id BIGINT NOT NULL DEFAULT 0,
    scene VARCHAR(64) NOT NULL DEFAULT 'coach_chat',
    title VARCHAR(255) NOT NULL DEFAULT '',
    provider_used VARCHAR(32) NOT NULL DEFAULT 'builtin',
    model_used VARCHAR(128) NOT NULL DEFAULT '',
    message_count BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agent_conversations_user ON agent_conversations(user_id, updated_at);

CREATE TABLE IF NOT EXISTS agent_messages (
    id BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES agent_conversations(id) ON DELETE CASCADE,
    role VARCHAR(32) NOT NULL DEFAULT 'user',
    content TEXT NOT NULL DEFAULT '',
    attachments_json TEXT NOT NULL DEFAULT '[]',
    tool_calls_json TEXT NOT NULL DEFAULT '[]',
    action_cards_json TEXT NOT NULL DEFAULT '[]',
    provider VARCHAR(32) NOT NULL DEFAULT '',
    model VARCHAR(128) NOT NULL DEFAULT '',
    latency_ms BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agent_messages_conv ON agent_messages(conversation_id, id);

CREATE TABLE IF NOT EXISTS casbin_rule (
    id BIGSERIAL PRIMARY KEY,
    ptype VARCHAR(100),
    v0 VARCHAR(100),
    v1 VARCHAR(100),
    v2 VARCHAR(100),
    v3 VARCHAR(100),
    v4 VARCHAR(100),
    v5 VARCHAR(100)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_casbin_rule ON casbin_rule(ptype, v0, v1, v2, v3, v4, v5);

COMMIT;
