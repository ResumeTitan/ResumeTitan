-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at)
VALUES (?, ?, ?);

-- name: GetSessionByTokenHash :one
SELECT * FROM sessions
WHERE token_hash = ? AND expires_at > unixepoch();

-- name: GetUserBySessionToken :one
SELECT users.* FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = ? AND sessions.expires_at > unixepoch();

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteSessionsForUser :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: DeleteExpiredSessions :exec
-- owner-scope: global (maintenance: removes dead rows for every user)
DELETE FROM sessions WHERE expires_at <= unixepoch();
