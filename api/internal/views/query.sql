-- Consultas das projecoes (sqlc). Sem acentos aqui: o sqlc conta posicoes em bytes.
-- name: InsertCard :exec
INSERT INTO cards (id, type, x, y, w, h, z, r, color, title, pinned, content, version)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: MoveCard :exec
UPDATE cards SET x = ?, y = ?, z = ?, r = ?, version = ? WHERE id = ?;

-- name: ResizeCard :exec
UPDATE cards SET w = ?, h = ?, version = ? WHERE id = ?;

-- name: RaiseCard :exec
UPDATE cards SET z = ?, version = ? WHERE id = ?;

-- name: RenameCard :exec
UPDATE cards SET title = ?, version = ? WHERE id = ?;

-- name: RecolorCard :exec
UPDATE cards SET color = ?, version = ? WHERE id = ?;

-- name: PinCard :exec
UPDATE cards SET pinned = ?, version = ? WHERE id = ?;

-- name: SetCardContent :exec
UPDATE cards SET content = ?, version = ? WHERE id = ?;

-- name: SetCardRemoved :exec
UPDATE cards SET removed = ?, version = ? WHERE id = ?;

-- name: GetCard :one
SELECT * FROM cards WHERE id = ?;

-- name: ListCards :many
SELECT * FROM cards WHERE removed = 0 ORDER BY z;

-- name: CountCards :one
SELECT count(*) FROM cards;

-- name: MaxZ :one
SELECT CAST(COALESCE(MAX(z), 0) AS INTEGER) FROM cards WHERE removed = 0;

-- name: InsertTask :exec
INSERT INTO tasks (id, title, due, status, created_at, version) VALUES (?, ?, ?, 'aberta', ?, ?);

-- name: SetTaskStatus :exec
UPDATE tasks SET status = ?, done_at = ?, version = ? WHERE id = ?;

-- name: SetTaskDue :exec
UPDATE tasks SET due = ?, version = ? WHERE id = ?;

-- name: GetTask :one
SELECT * FROM tasks WHERE id = ?;

-- name: ListVisibleTasks :many
SELECT * FROM tasks
WHERE status = 'aberta' OR (status = 'feita' AND done_at >= ?)
ORDER BY COALESCE(due, '9999-12-31'), created_at;

-- name: AddHabitDay :exec
INSERT INTO habit_days (habit, day) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: RemoveHabitDay :exec
DELETE FROM habit_days WHERE habit = ? AND day = ?;

-- name: ListHabitDays :many
SELECT day FROM habit_days WHERE habit = ? AND day >= ? ORDER BY day;

-- name: HasHabitDay :one
SELECT count(*) FROM habit_days WHERE habit = ? AND day = ?;

-- name: SetStudyCheck :exec
INSERT INTO study_checks (week, day, item, checked) VALUES (?, ?, ?, ?)
ON CONFLICT (week, day, item) DO UPDATE SET checked = excluded.checked;

-- name: ListStudyChecks :many
SELECT item, checked FROM study_checks WHERE week = ? AND day = ?;

-- name: GetStudyCheck :one
SELECT checked FROM study_checks WHERE week = ? AND day = ? AND item = ?;

-- name: SetState :exec
INSERT INTO board_state (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: GetState :one
SELECT value FROM board_state WHERE key = ?;

-- name: RecentEvents :many
SELECT id, stream, version, type, payload, actor, occurred_at FROM events
WHERE type NOT IN ('CardMoved', 'CardResized', 'CardRaised', 'CardContentChanged', 'CardRecolored', 'CardRenamed', 'CardPinned')
ORDER BY seq DESC LIMIT ?;

-- name: EnqueueStudySync :exec
INSERT INTO study_outbox (event_id, week, day, item, checked) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (event_id) DO NOTHING;

-- name: ListStudySync :many
SELECT * FROM study_outbox WHERE status = 'pendente' ORDER BY seq LIMIT ?;

-- name: DeleteStudySync :exec
DELETE FROM study_outbox WHERE seq = ?;

-- name: FailStudySync :exec
UPDATE study_outbox SET status = ?, attempts = attempts + 1, last_error = ? WHERE seq = ?;

-- name: CountStudySync :many
SELECT status, COUNT(*) AS n FROM study_outbox GROUP BY status;

-- name: ListStudyOverlay :many
SELECT item, checked FROM study_outbox WHERE status = 'pendente' AND week = ? AND day = ? ORDER BY seq;

-- name: ListEventTimes :many
SELECT occurred_at FROM events WHERE type = ? AND occurred_at >= ? ORDER BY seq;

-- name: InsertToken :exec
INSERT INTO agent_tokens (id, agent, name, hash, scopes, created_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: GetTokenByHash :one
SELECT * FROM agent_tokens WHERE hash = ? AND revoked_at IS NULL;

-- name: TouchToken :exec
UPDATE agent_tokens SET last_used_at = ? WHERE id = ?;

-- name: ListTokens :many
SELECT * FROM agent_tokens ORDER BY created_at;

-- name: RevokeToken :execrows
UPDATE agent_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL;

-- name: InsertRequest :exec
INSERT INTO requests (id, actor, kind, task_id, due, reason, created_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: DecideRequest :exec
UPDATE requests SET status = ?, decided_at = ?, version = ? WHERE id = ?;

-- name: GetRequest :one
SELECT * FROM requests WHERE id = ?;

-- name: ListPendingRequests :many
SELECT * FROM requests WHERE status = 'pendente' ORDER BY created_at;

-- name: InsertStudySession :exec
INSERT INTO study_sessions (id, actor, day, minutes, repo, commits) VALUES (?, ?, ?, ?, ?, ?);

-- name: SumStudyMinutes :one
SELECT CAST(COALESCE(SUM(minutes), 0) AS INTEGER) AS minutes FROM study_sessions WHERE day = ?;

-- name: GetEvent :one
SELECT id, stream, version, type, payload, actor, occurred_at FROM events WHERE id = ?;
