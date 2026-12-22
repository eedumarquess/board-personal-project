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

-- name: InsertHabit :exec
INSERT INTO habits (id, name, created_at) VALUES (?, ?, ?);

-- name: SetHabitArchived :exec
UPDATE habits SET archived = ? WHERE id = ?;

-- name: GetHabit :one
SELECT * FROM habits WHERE id = ?;

-- name: ListHabits :many
SELECT * FROM habits WHERE archived = 0 ORDER BY rowid;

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

-- name: SetState :exec
INSERT INTO board_state (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: GetState :one
SELECT value FROM board_state WHERE key = ?;

-- name: RecentEvents :many
SELECT id, stream, version, type, payload, actor, occurred_at FROM events
WHERE type NOT IN ('CardMoved', 'CardResized', 'CardRaised', 'CardContentChanged', 'CardRecolored', 'CardRenamed', 'CardPinned')
ORDER BY seq DESC LIMIT ?;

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

-- name: ListAllStudyChecks :many
SELECT week, day, item, checked FROM study_checks ORDER BY week, day, item;

-- name: ListStudyDocs :many
SELECT name, content FROM study_docs ORDER BY name;

-- name: GetStudyDoc :one
SELECT content FROM study_docs WHERE name = ?;

-- name: SaveStudyDoc :exec
INSERT INTO study_docs (name, content, version) VALUES (?, ?, ?)
ON CONFLICT (name) DO UPDATE SET content = excluded.content, version = excluded.version;

-- name: ListPreferences :many
SELECT key, value FROM preferences;

-- name: SetPreference :exec
INSERT INTO preferences (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: ListNotebooks :many
SELECT * FROM notebooks ORDER BY rowid;

-- name: InsertNotebook :exec
INSERT INTO notebooks (id, name, color) VALUES (?, ?, ?);

-- name: UpdateNotebook :exec
UPDATE notebooks SET name = ?, color = ?, archived = ? WHERE id = ?;

-- name: DeleteNotebook :exec
DELETE FROM notebooks WHERE id = ?;

-- name: DeletePages :exec
DELETE FROM notebook_pages WHERE notebook = ?;

-- name: ListPages :many
SELECT day, CAST(substr(content, 1, 120) AS TEXT) AS preview FROM notebook_pages
WHERE notebook = ? AND content <> '' ORDER BY day DESC;

-- name: GetPage :one
SELECT * FROM notebook_pages WHERE notebook = ? AND day = ?;

-- name: SavePage :execrows
INSERT INTO notebook_pages (notebook, day, content, version) VALUES (?, ?, ?, ?)
ON CONFLICT (notebook, day) DO UPDATE SET content = excluded.content, version = excluded.version
WHERE notebook_pages.version = excluded.version - 1;
