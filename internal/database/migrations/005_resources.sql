CREATE TABLE IF NOT EXISTS resources (
    id            SERIAL PRIMARY KEY,
    course_id     INT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    uploader_id   INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title         VARCHAR(200) NOT NULL,
    description   TEXT,
    kind          VARCHAR(10) NOT NULL CHECK (kind IN ('file', 'link')),
    link_url      TEXT,
    stored_name   TEXT,
    original_name TEXT,
    size_bytes    BIGINT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((kind = 'link' AND link_url IS NOT NULL) OR (kind = 'file' AND stored_name IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_resources_course ON resources (course_id, created_at DESC);
