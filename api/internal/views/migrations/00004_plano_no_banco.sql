-- O plano de estudo e as preferências passam a morar no banco (ADR 0014).

-- +goose Up
CREATE TABLE study_docs (
	name    TEXT    PRIMARY KEY,     -- "roadmap" ou "semana-NN"
	content TEXT    NOT NULL,        -- Markdown
	version INTEGER NOT NULL
);

-- Estado de tela (câmera, gatos, cronômetro). Não vira evento: muda o tempo todo e não tem o que desfazer.
CREATE TABLE preferences (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

-- as marcações agora são gravadas direto em study_docs
DROP TABLE study_outbox;

-- +goose Down
CREATE TABLE study_outbox (
	seq        INTEGER PRIMARY KEY AUTOINCREMENT,
	event_id   TEXT    NOT NULL UNIQUE,
	week       TEXT    NOT NULL,
	day        TEXT    NOT NULL,
	item       TEXT    NOT NULL,
	checked    INTEGER NOT NULL,
	status     TEXT    NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'erro')),
	attempts   INTEGER NOT NULL DEFAULT 0,
	last_error TEXT    NOT NULL DEFAULT ''
);
DROP TABLE preferences;
DROP TABLE study_docs;
