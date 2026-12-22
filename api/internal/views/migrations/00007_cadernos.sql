-- Mais de um caderno: o diário vira o primeiro, e as páginas passam a ser de um caderno.

-- +goose Up
CREATE TABLE notebooks (
	id       TEXT    PRIMARY KEY,
	name     TEXT    NOT NULL,
	color    TEXT    NOT NULL,       -- cor da capa, #rrggbb
	archived INTEGER NOT NULL DEFAULT 0
);
INSERT INTO notebooks (id, name, color) VALUES ('diario', 'Diário', '#33658a');

CREATE TABLE notebook_pages (
	notebook TEXT    NOT NULL,
	day      TEXT    NOT NULL,       -- AAAA-MM-DD
	content  TEXT    NOT NULL,       -- vazio = página apagada
	version  INTEGER NOT NULL,
	PRIMARY KEY (notebook, day)
);
INSERT INTO notebook_pages (notebook, day, content, version) SELECT 'diario', day, content, version FROM diary;
DROP TABLE diary;

-- +goose Down
CREATE TABLE diary (
	day     TEXT    PRIMARY KEY,
	content TEXT    NOT NULL,
	version INTEGER NOT NULL
);
INSERT INTO diary (day, content, version) SELECT day, content, version FROM notebook_pages WHERE notebook = 'diario';
DROP TABLE notebook_pages;
DROP TABLE notebooks;
