-- Hábitos cadastrados pelo Eduardo. Os dias marcados continuam em habit_days, com o mesmo id.

-- +goose Up
CREATE TABLE habits (
	id         TEXT    PRIMARY KEY,  -- sai do nome: "Beber água" = beber-agua
	name       TEXT    NOT NULL,
	created_at TEXT    NOT NULL,
	archived   INTEGER NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE habits;
