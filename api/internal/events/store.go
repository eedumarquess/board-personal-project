package events

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"
	_ "modernc.org/sqlite" // registra o driver "sqlite"
)

//go:embed schema.sql
var schema string

// Projector atualiza uma tabela de leitura na mesma transação do evento.
// Se devolver erro, o evento também não é gravado.
type Projector func(ctx context.Context, tx *sql.Tx, e Event) error

// Store é a lista de eventos em um arquivo SQLite.
type Store struct {
	db         *sql.DB
	projectors []Projector
	now        func() time.Time
}

// Open abre (ou cria) o banco em path.
func Open(ctx context.Context, path string, projectors ...Projector) (*Store, error) {
	// busy_timeout: espera em vez de falhar se outro está gravando.
	// _txlock=immediate: a transação já começa com a trava de escrita.
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir %s: %w", path, err)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("criar tabelas: %w", err)
	}
	return &Store{db: db, projectors: projectors, now: time.Now}, nil
}

// SetClock troca o relógio usado para carimbar os eventos em Append (só para testes).
func (s *Store) SetClock(now func() time.Time) {
	s.now = now
}

// Close fecha o banco.
func (s *Store) Close() error {
	return s.db.Close()
}

// DB expõe o banco para as consultas das projeções (só leitura; gravar é sempre via Append).
func (s *Store) DB() *sql.DB {
	return s.db
}

// Version devolve a versão atual de um stream (0 se ele ainda não existe).
func (s *Store) Version(ctx context.Context, stream string) (int, error) {
	var v int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM events WHERE stream = ?`, stream).Scan(&v); err != nil {
		return 0, fmt.Errorf("ler versão de %s: %w", stream, err)
	}
	return v, nil
}

// Append grava um evento no fim do stream. expectedVersion é a versão que quem
// chama leu por último (0 para um stream novo).
//
// Com IdempotencyKey, um reenvio idêntico (mesmo ator, chave, stream, tipo e
// payload) devolve o evento já gravado, sem conferir a versão nem projetar de novo.
func (s *Store) Append(ctx context.Context, expectedVersion int, e NewEvent) (Event, error) {
	if err := e.validate(); err != nil {
		return Event{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Event{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback() // não faz nada se o Commit já aconteceu

	// Idempotência vem antes da versão: no reenvio, a versão lida já está velha.
	if e.IdempotencyKey != "" {
		prev, err := scanEvent(tx.QueryRowContext(ctx,
			`SELECT `+eventColumns+` FROM events WHERE actor = ? AND idempotency_key = ?`,
			string(e.Actor), e.IdempotencyKey))
		switch {
		case err == nil:
			if prev.Stream != e.Stream || prev.Type != e.Type || !samePayload(prev.Payload, e.Payload) {
				return Event{}, fmt.Errorf("%w: %q já gravou %s em %s", ErrKeyReused, e.IdempotencyKey, prev.Type, prev.Stream)
			}
			return prev, nil
		case !errors.Is(err, sql.ErrNoRows):
			return Event{}, fmt.Errorf("procurar chave de idempotência: %w", err)
		}
	}

	var current int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM events WHERE stream = ?`, e.Stream).Scan(&current); err != nil {
		return Event{}, fmt.Errorf("ler versão de %s: %w", e.Stream, err)
	}
	if current != expectedVersion {
		return Event{}, fmt.Errorf("%w: %s está na versão %d, você leu %d", ErrConflict, e.Stream, current, expectedVersion)
	}

	saved := Event{
		NewEvent:   e,
		ID:         newID(),
		Version:    current + 1,
		OccurredAt: s.now().UTC(),
	}
	key := sql.NullString{String: e.IdempotencyKey, Valid: e.IdempotencyKey != ""}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO events (id, stream, version, type, payload, actor, idempotency_key, occurred_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		saved.ID, saved.Stream, saved.Version, saved.Type, string(saved.Payload),
		string(saved.Actor), key, saved.OccurredAt.Format(time.RFC3339Nano)); err != nil {
		return Event{}, fmt.Errorf("gravar evento: %w", err)
	}

	for _, project := range s.projectors {
		if err := project(ctx, tx, saved); err != nil {
			return Event{}, fmt.Errorf("projeção de %s: %w", saved.Type, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return Event{}, fmt.Errorf("confirmar transação: %w", err)
	}
	return saved, nil
}

// Load devolve os eventos de um stream, da versão 1 em diante.
func (s *Store) Load(ctx context.Context, stream string) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+eventColumns+` FROM events WHERE stream = ? ORDER BY version`, stream)
	if err != nil {
		return nil, fmt.Errorf("ler %s: %w", stream, err)
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("ler %s: %w", stream, err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ler %s: %w", stream, err)
	}
	return out, nil
}

const eventColumns = `id, stream, version, type, payload, actor, idempotency_key, occurred_at`

// scanner é o que *sql.Row e *sql.Rows têm em comum.
type scanner interface {
	Scan(dest ...any) error
}

// scanEvent lê uma linha com as colunas de eventColumns, na mesma ordem.
func scanEvent(row scanner) (Event, error) {
	var (
		e        Event
		payload  string
		actor    string
		key      sql.NullString
		occurred string
	)
	if err := row.Scan(&e.ID, &e.Stream, &e.Version, &e.Type, &payload, &actor, &key, &occurred); err != nil {
		return Event{}, err
	}
	at, err := time.Parse(time.RFC3339Nano, occurred)
	if err != nil {
		return Event{}, fmt.Errorf("hora do evento %s: %w", e.ID, err)
	}
	e.Payload = json.RawMessage(payload)
	e.Actor = Actor(actor)
	e.IdempotencyKey = key.String
	e.OccurredAt = at
	return e, nil
}

// samePayload compara dois JSON pelo conteúdo, ignorando espaços.
func samePayload(a, b json.RawMessage) bool {
	var ca, cb bytes.Buffer
	if json.Compact(&ca, a) != nil || json.Compact(&cb, b) != nil {
		return string(a) == string(b)
	}
	return bytes.Equal(ca.Bytes(), cb.Bytes())
}

// newID gera um ULID: único e ordenável pela hora de criação.
func newID() string {
	return ulid.Make().String()
}
