-- O diário do Eduardo: uma página por dia (ADR 0016). Não passa pelos eventos, de propósito.

-- +goose Up
CREATE TABLE diary (
	day     TEXT    PRIMARY KEY,     -- AAAA-MM-DD
	content TEXT    NOT NULL,        -- vazio = página apagada
	version INTEGER NOT NULL
);

-- +goose Down
DROP TABLE diary;
