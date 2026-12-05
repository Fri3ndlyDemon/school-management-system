CREATE TABLE IF NOT EXISTS online_exams (
    id SERIAL PRIMARY KEY,
    course_id INT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    teacher_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    total_marks NUMERIC(8,2) NOT NULL CHECK (total_marks > 0),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    notified_30m BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS exam_questions (
    id SERIAL PRIMARY KEY,
    exam_id INT NOT NULL REFERENCES online_exams(id) ON DELETE CASCADE,
    position INT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('mcq', 'descriptive')),
    prompt TEXT NOT NULL,
    marks NUMERIC(8,2) NOT NULL CHECK (marks > 0)
);

CREATE TABLE IF NOT EXISTS exam_mcq_options (
    id SERIAL PRIMARY KEY,
    question_id INT NOT NULL REFERENCES exam_questions(id) ON DELETE CASCADE,
    option_text TEXT NOT NULL,
    is_correct BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS exam_attempts (
    id SERIAL PRIMARY KEY,
    exam_id INT NOT NULL REFERENCES online_exams(id) ON DELETE CASCADE,
    student_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    question_order JSONB NOT NULL,
    option_orders JSONB NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    submitted_at TIMESTAMPTZ,
    auto_submitted BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'submitted', 'graded')),
    score NUMERIC(8,2),
    feedback TEXT NOT NULL DEFAULT '',
    UNIQUE (exam_id, student_id)
);

CREATE TABLE IF NOT EXISTS exam_answers (
    id SERIAL PRIMARY KEY,
    attempt_id INT NOT NULL REFERENCES exam_attempts(id) ON DELETE CASCADE,
    question_id INT NOT NULL REFERENCES exam_questions(id) ON DELETE CASCADE,
    selected_option_id INT REFERENCES exam_mcq_options(id),
    text_answer TEXT NOT NULL DEFAULT '',
    work_stored_name TEXT NOT NULL DEFAULT '',
    work_original_name TEXT NOT NULL DEFAULT '',
    awarded_marks NUMERIC(8,2),
    UNIQUE (attempt_id, question_id)
);

CREATE INDEX IF NOT EXISTS idx_online_exams_starts_at ON online_exams (starts_at) WHERE NOT notified_30m;
CREATE INDEX IF NOT EXISTS idx_online_exams_ends_at ON online_exams (ends_at);
CREATE INDEX IF NOT EXISTS idx_exam_attempts_student ON exam_attempts (student_id, exam_id);