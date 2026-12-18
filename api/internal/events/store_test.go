package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// ---------- ajudantes ----------

func openStore(t *testing.T, projectors ...Projector) *Store {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "board.db"), projectors...)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return s
}

func taskCreated(stream string) NewEvent {
	return NewEvent{
		Stream:  stream,
		Type:    "TaskCreated",
		Payload: json.RawMessage(`{"title":"pagar boleto"}`),
		Actor:   Eduardo,
	}
}

func mustAppend(t *testing.T, s *Store, expectedVersion int, e NewEvent) Event {
	t.Helper()
	got, err := s.Append(t.Context(), expectedVersion, e)
	if err != nil {
		t.Fatalf("Append(versão %d): %v", expectedVersion, err)
	}
	return got
}

func mustLoad(t *testing.T, s *Store, stream string) []Event {
	t.Helper()
	got, err := s.Load(t.Context(), stream)
	if err != nil {
		t.Fatalf("Load(%q): %v", stream, err)
	}
	return got
}

func assertSame(t *testing.T, got, want Event) {
	t.Helper()
	if got.ID != want.ID || got.Version != want.Version || got.Stream != want.Stream ||
		got.Type != want.Type || got.Actor != want.Actor ||
		got.IdempotencyKey != want.IdempotencyKey ||
		string(got.Payload) != string(want.Payload) || !got.OccurredAt.Equal(want.OccurredAt) {
		t.Errorf("evento diferente:\n got  %+v\n quero %+v", got, want)
	}
}

// ---------- Passo 1: validação ----------

func TestPasso1_Validacao(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*NewEvent)
		invalid bool
	}{
		{"evento completo", func(*NewEvent) {}, false},
		{"payload vazio em JSON", func(e *NewEvent) { e.Payload = json.RawMessage(`{}`) }, false},
		{"sem stream", func(e *NewEvent) { e.Stream = "" }, true},
		{"sem tipo", func(e *NewEvent) { e.Type = "" }, true},
		{"sem ator", func(e *NewEvent) { e.Actor = "" }, true},
		{"ator desconhecido", func(e *NewEvent) { e.Actor = "intruso" }, true},
		{"sem payload", func(e *NewEvent) { e.Payload = nil }, true},
		{"payload que não é JSON", func(e *NewEvent) { e.Payload = json.RawMessage(`{oi`) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := taskCreated("task:1")
			tt.change(&e)
			err := e.validate()
			if tt.invalid && !errors.Is(err, ErrInvalid) {
				t.Errorf("erro = %v, quero ErrInvalid", err)
			}
			if !tt.invalid && err != nil {
				t.Errorf("erro = %v, quero nenhum", err)
			}
		})
	}
}

// ---------- Passo 2: gravar e ler ----------

func TestPasso2_GravaELe(t *testing.T) {
	s := openStore(t)
	before := time.Now().Add(-time.Second)

	got := mustAppend(t, s, 0, taskCreated("task:1"))

	if got.Version != 1 {
		t.Errorf("Version = %d, quero 1", got.Version)
	}
	if got.ID == "" {
		t.Error("ID vazio")
	}
	if got.OccurredAt.Before(before) || got.OccurredAt.Location() != time.UTC {
		t.Errorf("OccurredAt = %v, quero agora em UTC", got.OccurredAt)
	}
	if got.Stream != "task:1" || got.Type != "TaskCreated" || got.Actor != Eduardo {
		t.Errorf("campos não copiados: %+v", got)
	}

	loaded := mustLoad(t, s, "task:1")
	if len(loaded) != 1 {
		t.Fatalf("Load devolveu %d eventos, quero 1", len(loaded))
	}
	assertSame(t, loaded[0], got)
}

func TestPasso2_VersoesEStreamsSeparados(t *testing.T) {
	s := openStore(t)
	for version := range 3 {
		mustAppend(t, s, version, taskCreated("task:1"))
	}
	other := mustAppend(t, s, 0, taskCreated("task:2"))
	if other.Version != 1 {
		t.Errorf("cada stream conta do 1: Version = %d", other.Version)
	}

	loaded := mustLoad(t, s, "task:1")
	if len(loaded) != 3 {
		t.Fatalf("task:1 tem %d eventos, quero 3", len(loaded))
	}
	seen := map[string]bool{}
	for i, e := range loaded {
		if e.Version != i+1 {
			t.Errorf("posição %d tem versão %d", i, e.Version)
		}
		if seen[e.ID] {
			t.Errorf("ID repetido: %s", e.ID)
		}
		seen[e.ID] = true
	}
}

func TestPasso2_StreamQueNaoExiste(t *testing.T) {
	s := openStore(t)
	if got := mustLoad(t, s, "task:nada"); len(got) != 0 {
		t.Errorf("quero nenhum evento, veio %d", len(got))
	}
}

func TestPasso2_NaoGravaEventoInvalido(t *testing.T) {
	s := openStore(t)
	e := taskCreated("task:1")
	e.Type = ""
	if _, err := s.Append(t.Context(), 0, e); !errors.Is(err, ErrInvalid) {
		t.Errorf("erro = %v, quero ErrInvalid", err)
	}
	if got := mustLoad(t, s, "task:1"); len(got) != 0 {
		t.Errorf("gravou um evento inválido")
	}
}

func TestPasso2_SobreviveAoReinicio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.db")
	first, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	want := mustAppend(t, first, 0, taskCreated("task:1"))
	first.Close()

	second, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open de novo: %v", err)
	}
	defer second.Close()
	loaded := mustLoad(t, second, "task:1")
	if len(loaded) != 1 {
		t.Fatalf("depois de reabrir há %d eventos, quero 1", len(loaded))
	}
	assertSame(t, loaded[0], want)
}

// ---------- Passo 3: concorrência otimista ----------

func TestPasso3_VersaoErrada(t *testing.T) {
	s := openStore(t)
	mustAppend(t, s, 0, taskCreated("task:1"))

	for name, version := range map[string]int{"atrasada": 0, "adiantada": 5} {
		if _, err := s.Append(t.Context(), version, taskCreated("task:1")); !errors.Is(err, ErrConflict) {
			t.Errorf("versão %s: erro = %v, quero ErrConflict", name, err)
		}
	}
	if got := mustLoad(t, s, "task:1"); len(got) != 1 {
		t.Errorf("há %d eventos, quero 1", len(got))
	}
}

func TestPasso3_SoUmVenceACorrida(t *testing.T) {
	s := openStore(t)
	const writers = 20
	errs := make(chan error, writers)

	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			_, err := s.Append(context.Background(), 0, taskCreated("task:1"))
			errs <- err
		})
	}
	wg.Wait()
	close(errs)

	wins := 0
	for err := range errs {
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, ErrConflict):
			t.Errorf("erro = %v, quero ErrConflict", err)
		}
	}
	if wins != 1 {
		t.Errorf("%d gravações venceram, quero 1", wins)
	}
}

// ---------- Passo 4: idempotência ----------

func withKey(e NewEvent, key string) NewEvent {
	e.IdempotencyKey = key
	return e
}

func TestPasso4_ReenvioNaoDuplica(t *testing.T) {
	s := openStore(t)
	request := withKey(taskCreated("task:1"), "abc")

	first := mustAppend(t, s, 0, request)
	mustAppend(t, s, 1, taskCreated("task:1")) // o stream andou
	again := mustAppend(t, s, 0, request)      // reenvio com a versão antiga

	assertSame(t, again, first)
	if got := mustLoad(t, s, "task:1"); len(got) != 2 {
		t.Errorf("há %d eventos, quero 2", len(got))
	}
}

func TestPasso4_ChaveValePorAtor(t *testing.T) {
	s := openStore(t)
	mine := withKey(taskCreated("task:1"), "abc")
	theirs := withKey(taskCreated("task:2"), "abc")
	theirs.Actor = Hermes

	a := mustAppend(t, s, 0, mine)
	b := mustAppend(t, s, 0, theirs)
	if a.ID == b.ID {
		t.Error("atores diferentes com a mesma chave são eventos diferentes")
	}
}

func TestPasso4_ChaveReusadaEmOutroPedido(t *testing.T) {
	s := openStore(t)
	mustAppend(t, s, 0, withKey(taskCreated("task:1"), "abc"))

	changes := map[string]func(*NewEvent){
		"outro stream":  func(e *NewEvent) { e.Stream = "task:2" },
		"outro tipo":    func(e *NewEvent) { e.Type = "TaskCompleted" },
		"outro payload": func(e *NewEvent) { e.Payload = json.RawMessage(`{}`) },
	}
	for name, change := range changes {
		e := withKey(taskCreated("task:1"), "abc")
		change(&e)
		if _, err := s.Append(t.Context(), 0, e); !errors.Is(err, ErrKeyReused) {
			t.Errorf("%s: erro = %v, quero ErrKeyReused", name, err)
		}
	}
}

func TestPasso4_SemChaveSempreGrava(t *testing.T) {
	s := openStore(t)
	mustAppend(t, s, 0, taskCreated("task:1"))
	mustAppend(t, s, 1, taskCreated("task:1"))
	if got := mustLoad(t, s, "task:1"); len(got) != 2 {
		t.Errorf("há %d eventos, quero 2", len(got))
	}
}

func TestPasso4_ReenviosSimultaneos(t *testing.T) {
	s := openStore(t)
	const writers = 10
	ids := make(chan string, writers)

	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			e, err := s.Append(context.Background(), 0, withKey(taskCreated("task:1"), "abc"))
			if err != nil {
				t.Errorf("Append: %v", err)
			}
			ids <- e.ID
		})
	}
	wg.Wait()
	close(ids)

	unique := map[string]bool{}
	for id := range ids {
		unique[id] = true
	}
	if len(unique) != 1 {
		t.Errorf("os reenvios devolveram %d IDs diferentes, quero 1", len(unique))
	}
}

// ---------- Passo 5: projeções ----------

// titles é uma projeção de exemplo: guarda o tipo do último evento de cada stream.
func titles(ctx context.Context, tx *sql.Tx, e Event) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS last_type (stream TEXT PRIMARY KEY, type TEXT)`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO last_type (stream, type) VALUES (?, ?)`, e.Stream, e.Type)
	return err
}

func TestPasso5_ProjecaoNaMesmaTransacao(t *testing.T) {
	s := openStore(t, titles)
	mustAppend(t, s, 0, taskCreated("task:1"))

	var got string
	if err := s.db.QueryRowContext(t.Context(), `SELECT type FROM last_type WHERE stream = ?`, "task:1").Scan(&got); err != nil {
		t.Fatalf("a projeção não gravou: %v", err)
	}
	if got != "TaskCreated" {
		t.Errorf("type = %q", got)
	}
}

func TestPasso5_ErroNaProjecaoDesfazTudo(t *testing.T) {
	boom := errors.New("projeção quebrou")
	failing := func(context.Context, *sql.Tx, Event) error { return boom }
	s := openStore(t, titles, failing)

	if _, err := s.Append(t.Context(), 0, taskCreated("task:1")); !errors.Is(err, boom) {
		t.Fatalf("erro = %v, quero o erro da projeção", err)
	}
	if got := mustLoad(t, s, "task:1"); len(got) != 0 {
		t.Error("o evento ficou gravado")
	}
	var rows int
	err := s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM sqlite_master WHERE name = 'last_type'`).Scan(&rows)
	if err != nil || rows != 0 {
		t.Errorf("a primeira projeção não foi desfeita (tabelas = %d, erro = %v)", rows, err)
	}
}

func TestPasso5_ReenvioNaoProjetaDeNovo(t *testing.T) {
	var calls []Event
	spy := func(_ context.Context, _ *sql.Tx, e Event) error {
		calls = append(calls, e)
		return nil
	}
	s := openStore(t, spy)
	request := withKey(taskCreated("task:1"), "abc")

	saved := mustAppend(t, s, 0, request)
	mustAppend(t, s, 0, request)

	if len(calls) != 1 {
		t.Fatalf("a projeção rodou %d vezes, quero 1", len(calls))
	}
	assertSame(t, calls[0], saved)
}
