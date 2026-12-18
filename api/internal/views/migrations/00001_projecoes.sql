-- Projeções: tabelas de leitura calculadas a partir dos eventos.
-- A tabela `events` é criada pelo pacote events; estas são atualizadas na mesma transação de cada evento.

-- +goose Up
CREATE TABLE cards (
	id         TEXT    PRIMARY KEY,
	type       TEXT    NOT NULL,
	x          INTEGER NOT NULL,
	y          INTEGER NOT NULL,
	w          INTEGER NOT NULL,
	h          INTEGER NOT NULL,
	z          INTEGER NOT NULL,
	r          REAL    NOT NULL DEFAULT 0,
	color      TEXT    NOT NULL,
	title      TEXT    NOT NULL,
	pinned     INTEGER NOT NULL DEFAULT 0,
	content    TEXT    NOT NULL DEFAULT '{}',
	removed    INTEGER NOT NULL DEFAULT 0,
	version    INTEGER NOT NULL
);

CREATE TABLE tasks (
	id         TEXT    PRIMARY KEY,
	title      TEXT    NOT NULL,
	due        TEXT,                -- AAAA-MM-DD; NULL = tarefa sem prazo (missão)
	status     TEXT    NOT NULL CHECK (status IN ('aberta', 'feita', 'descartada')),
	created_at TEXT    NOT NULL,
	done_at    TEXT,
	version    INTEGER NOT NULL
);

CREATE TABLE habit_days (
	habit TEXT NOT NULL,
	day   TEXT NOT NULL,             -- AAAA-MM-DD
	PRIMARY KEY (habit, day)
);

CREATE TABLE study_checks (
	week    TEXT    NOT NULL,        -- ex.: semana-01
	day     TEXT    NOT NULL,        -- AAAA-MM-DD
	item    TEXT    NOT NULL,        -- texto do entregável
	checked INTEGER NOT NULL,
	PRIMARY KEY (week, day, item)
);

CREATE TABLE board_state (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

-- +goose Down
DROP TABLE board_state;
DROP TABLE study_checks;
DROP TABLE habit_days;
DROP TABLE tasks;
DROP TABLE cards;
