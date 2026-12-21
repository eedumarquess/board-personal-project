-- +goose Up
-- Tokens dos agentes (ADR 0008). Não é projeção: é configuração de acesso, fora dos eventos.
-- Só o hash do token fica guardado.
CREATE TABLE agent_tokens (
	id           TEXT PRIMARY KEY,
	agent        TEXT NOT NULL,
	name         TEXT NOT NULL,
	hash         TEXT NOT NULL UNIQUE,
	scopes       TEXT NOT NULL,
	created_at   TEXT NOT NULL,
	last_used_at TEXT,
	revoked_at   TEXT
);

-- Pedidos de confirmação: ação destrutiva de agente que só vale depois de aprovada.
CREATE TABLE requests (
	id         TEXT PRIMARY KEY,
	actor      TEXT NOT NULL,
	kind       TEXT NOT NULL CHECK (kind IN ('mudar_prazo', 'descartar')),
	task_id    TEXT NOT NULL,
	due        TEXT,
	reason     TEXT NOT NULL DEFAULT '',
	status     TEXT NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'aprovado', 'negado')),
	created_at TEXT NOT NULL,
	decided_at TEXT,
	version    INTEGER NOT NULL
);

-- Sessões de estudo registradas por hooks e agentes.
CREATE TABLE study_sessions (
	id      TEXT PRIMARY KEY,
	actor   TEXT NOT NULL,
	day     TEXT NOT NULL,
	minutes INTEGER NOT NULL,
	repo    TEXT NOT NULL,
	commits INTEGER NOT NULL
);

-- +goose Down
DROP TABLE study_sessions;
DROP TABLE requests;
DROP TABLE agent_tokens;
