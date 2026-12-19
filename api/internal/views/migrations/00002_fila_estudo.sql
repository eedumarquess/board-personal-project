-- +goose Up
-- Marcações de entregável que ainda não viraram commit no plano (ADR 0012).
-- O projetor enfileira na mesma transação do evento; o sincronizador apaga ao gravar no GitHub.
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

-- +goose Down
DROP TABLE study_outbox;
