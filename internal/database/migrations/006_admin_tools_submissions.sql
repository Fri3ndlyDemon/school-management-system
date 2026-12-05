-- account controls
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;

-- assignments can be marked
ALTER TABLE assignments ADD COLUMN IF NOT EXISTS max_marks NUMERIC(6,2) NOT NULL DEFAULT 100;

CREATE TABLE IF NOT EXISTS submissions (
    id            SERIAL PRIMARY KEY,
    assignment_id INT NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
    student_id    INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    answer_text   TEXT,
    stored_name   TEXT,
    original_name TEXT,
    size_bytes    BIGINT,
    submitted_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    marks         NUMERIC(6,2),
    feedback      TEXT,
    graded_at     TIMESTAMPTZ,
    CONSTRAINT unique_submission UNIQUE (assignment_id, student_id),
    CONSTRAINT submission_has_content CHECK (answer_text IS NOT NULL OR stored_name IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS idx_submissions_assignment ON submissions (assignment_id);
CREATE INDEX IF NOT EXISTS idx_submissions_student ON submissions (student_id);
