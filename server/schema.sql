-- Tutor SQLite schema — clean single-file definition. Build a fresh DB with: sqlite3 db.sqlite < server/schema.sql

CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'learner' CHECK (role IN ('admin','learner')),
    disabled INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    approved INTEGER NOT NULL DEFAULT 1 CHECK (approved IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE sessions (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE projects (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    asset_revision INTEGER NOT NULL DEFAULT 0,
    goals TEXT NOT NULL DEFAULT '' CHECK(length(goals) <= 2000),
    archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1))
);

CREATE TABLE project_files (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    content TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY(project_id, path)
);

CREATE TABLE lesson_sessions (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    lesson_id TEXT NOT NULL,
    lesson_version INTEGER NOT NULL,
    project_id INTEGER NOT NULL UNIQUE REFERENCES projects(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK(status IN ('in_progress', 'completed')),
    progress_summary TEXT NOT NULL DEFAULT '',
    current_step TEXT NOT NULL DEFAULT '',
    started_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    completed_at INTEGER,
    UNIQUE(user_id, lesson_id)
);

CREATE TABLE lesson_messages (
    id INTEGER PRIMARY KEY,
    session_id INTEGER NOT NULL REFERENCES lesson_sessions(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    role TEXT NOT NULL CHECK(role IN ('learner', 'tutor')),
    content TEXT NOT NULL,
    code_snapshot TEXT NOT NULL,
    output_snapshot TEXT,
    created_at INTEGER NOT NULL,
    UNIQUE(session_id, sequence)
);

CREATE TABLE ai_usage (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL,
    operation TEXT NOT NULL CHECK(operation = 'chat'),
    model TEXT NOT NULL,
    input_tokens INTEGER,
    output_tokens INTEGER,
    total_tokens INTEGER NOT NULL CHECK(total_tokens >= 0),
    local_date TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('completed','failed','cancelled')),
    estimated INTEGER NOT NULL CHECK(estimated IN (0,1)),
    created_at INTEGER NOT NULL,
    UNIQUE(user_id, request_id)
);

CREATE TABLE assets (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope TEXT NOT NULL CHECK(scope IN ('user', 'project')),
    project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
    logical_path TEXT NOT NULL CHECK(length(logical_path) > 0),
    media_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL CHECK(size_bytes >= 0),
    sha256 TEXT NOT NULL CHECK(length(sha256) = 43 AND sha256 NOT GLOB '*[^A-Za-z0-9_-]*'),
    storage_key TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK((scope = 'user' AND project_id IS NULL) OR (scope = 'project' AND project_id IS NOT NULL))
);

CREATE TABLE user_profiles (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    language TEXT NOT NULL,
    age INTEGER NOT NULL,
    sex TEXT NOT NULL CHECK (sex IN ('male', 'female')),
    avatar TEXT CHECK (avatar IS NULL OR avatar IN ('boy01', 'boy02', 'boy03', 'boy04', 'boy05', 'girl01', 'girl02', 'girl03', 'girl04', 'girl05')),
    tts_voice TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE user_sound_preferences (user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE, sound_on INTEGER NOT NULL DEFAULT 1 CHECK(sound_on IN (0, 1)));

CREATE TABLE chat_tts_audio (project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE, message_id TEXT NOT NULL, storage_key TEXT NOT NULL, PRIMARY KEY(project_id, message_id));

CREATE TABLE project_contexts (
    project_id INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    context_json TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE user_layout_preferences (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    main_split_ratio REAL NOT NULL CHECK (main_split_ratio BETWEEN 0.25 AND 0.75),
    right_split_ratio REAL NOT NULL CHECK (right_split_ratio BETWEEN 0.25 AND 0.75),
    asset_split_ratio REAL NOT NULL CHECK (asset_split_ratio BETWEEN 0.10 AND 0.50)
);

CREATE TABLE user_achievements (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    achievements TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions(user_id);
CREATE INDEX sessions_expires_at_idx ON sessions(expires_at);
CREATE INDEX projects_user_id_idx ON projects(user_id);
CREATE INDEX lesson_sessions_user_id_idx ON lesson_sessions(user_id);
CREATE INDEX lesson_messages_session_id_idx ON lesson_messages(session_id);
CREATE INDEX ai_usage_user_date_idx ON ai_usage(user_id, local_date);
CREATE INDEX assets_user_id_idx ON assets(user_id);
CREATE INDEX assets_project_id_idx ON assets(project_id);
CREATE UNIQUE INDEX assets_user_logical_path_idx
    ON assets(user_id, logical_path) WHERE scope = 'user';
CREATE UNIQUE INDEX assets_project_logical_path_idx
    ON assets(project_id, logical_path) WHERE scope = 'project';
