CREATE TABLE IF NOT EXISTS events (
	seq             INTEGER PRIMARY KEY AUTOINCREMENT, -- ordem global
	id              TEXT    NOT NULL UNIQUE,
	stream          TEXT    NOT NULL,
	version         INTEGER NOT NULL,
	type            TEXT    NOT NULL,
	payload         TEXT    NOT NULL,
	actor           TEXT    NOT NULL,
	idempotency_key TEXT,                              -- NULL quando não há chave
	occurred_at     TEXT    NOT NULL,                  -- RFC 3339, em UTC
	UNIQUE (stream, version)
);

-- A mesma chave não se repete para o mesmo ator.
CREATE UNIQUE INDEX IF NOT EXISTS events_idempotency
	ON events (actor, idempotency_key)
	WHERE idempotency_key IS NOT NULL;
