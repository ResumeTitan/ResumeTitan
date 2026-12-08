-- name: ListResumesByUser :many
SELECT * FROM resumes
WHERE user_id = ?
ORDER BY updated_at DESC;

-- name: GetResume :one
SELECT * FROM resumes WHERE id = ? AND user_id = ?;

-- name: CreateResume :one
INSERT INTO resumes (user_id, name, theme, font, data)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateResume :exec
UPDATE resumes
SET name = ?, theme = ?, font = ?, data = ?, updated_at = unixepoch()
WHERE id = ? AND user_id = ?;

-- name: DeleteResume :exec
DELETE FROM resumes WHERE id = ? AND user_id = ?;
