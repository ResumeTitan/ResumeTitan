-- 0001_initial.sql
-- Foundation tables (users, sessions, email tokens, AI usage counters) and
-- resumes. Cover letters and interviews are added by the epics that use them.

CREATE TABLE users (
	id                INTEGER PRIMARY KEY,
	email             TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash     TEXT,                 -- NULL until set (imported users)
	name              TEXT,
	email_verified_at INTEGER,
	legacy_clerk_id   TEXT UNIQUE,          -- for the Mongo/Clerk import
	created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE sessions (
	token_hash BLOB PRIMARY KEY,            -- sha256 of the cookie value
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX sessions_by_user ON sessions(user_id);

CREATE TABLE email_tokens (               -- password reset + email verification
	token_hash BLOB PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	purpose    TEXT NOT NULL CHECK (purpose IN ('reset','verify')),
	expires_at INTEGER NOT NULL
);

CREATE INDEX email_tokens_by_user ON email_tokens(user_id);

CREATE TABLE usage (                      -- per-user AI call counters
	id         INTEGER PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	kind       TEXT NOT NULL,
	day        TEXT NOT NULL,               -- UTC date, 'YYYY-MM-DD'
	count      INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
	UNIQUE (user_id, kind, day)
);

CREATE TABLE resumes (
	id         INTEGER PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name       TEXT NOT NULL DEFAULT 'Resume',
	theme      TEXT NOT NULL DEFAULT 'professional',
	font       TEXT NOT NULL DEFAULT 'times-new-roman',
	data       TEXT NOT NULL CHECK (json_valid(data)),
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX resumes_by_user ON resumes(user_id, updated_at DESC);
