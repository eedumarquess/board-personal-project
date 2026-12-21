package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/photos"
	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// 18/12/2026 às 22h30 em São Paulo (já é dia 19 em UTC: o "hoje" precisa seguir o fuso).
var agora = time.Date(2026, 12, 19, 1, 30, 0, 0, time.UTC)

func novoServico(t *testing.T, opts ...func(*Options)) *Service {
	t.Helper()
	store, err := events.Open(t.Context(), filepath.Join(t.TempDir(), "board.db"), Project)
	if err != nil {
		t.Fatal(err)
	}
	store.SetClock(func() time.Time { return agora })
	t.Cleanup(func() { store.Close() })
	if err := views.Migrate(t.Context(), store.DB()); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	o := Options{Location: loc, Now: func() time.Time { return agora }}
	for _, f := range opts {
		f(&o)
	}
	return New(store, o)
}

var eu = Meta{Actor: events.Eduardo}

// must para no primeiro erro (panic falha o teste e mostra a linha).
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func estado(t *testing.T, s *Service) State {
	t.Helper()
	return must(s.State(t.Context()))
}

func TestQuadroInicial(t *testing.T) {
	s := novoServico(t)
	for range 2 { // rodar de novo não duplica
		if err := s.EnsureBoard(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	st := estado(t, s)
	if len(st.Cards) != len(defaultLayout) {
		t.Fatalf("%d cards, quero %d", len(st.Cards), len(defaultLayout))
	}
	tipos := map[string]bool{}
	for _, c := range st.Cards {
		tipos[c.Type] = true
	}
	if len(tipos) != len(CardTypes) {
		t.Errorf("o quadro inicial deveria ter um card de cada tipo: %v", tipos)
	}
	if len(st.Activity) != 0 {
		t.Errorf("o quadro inicial (sistema) não aparece na atividade: %+v", st.Activity)
	}
	if st.Today != "2026-12-18" {
		t.Errorf("hoje = %s, quero 2026-12-18 (fuso de São Paulo)", st.Today)
	}
}

func TestCardGestos(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	c := must(s.CreateCard(ctx, eu, NewCard{Type: "nota", X: 10, Y: 20}))
	if c.W != 220 || c.Color != "#fff3a3" || c.Title != "Post-it" || c.Version != 1 || string(c.Content) != `{"text":""}` {
		t.Fatalf("padrões do tipo não aplicados: %+v", c)
	}
	c = must(s.MoveCard(ctx, eu, c.ID, c.Version, 300, 400, 5, 9))
	if c.X != 300 || c.Y != 400 || c.R != 6 || c.Version != 2 {
		t.Errorf("mover: %+v (inclinação limitada a 6)", c)
	}
	c = must(s.ResizeCard(ctx, eu, c.ID, c.Version, 250, 260))
	c = must(s.RenameCard(ctx, eu, c.ID, c.Version, "  Lembrete  "))
	c = must(s.RecolorCard(ctx, eu, c.ID, c.Version, "#CFE8FF"))
	c = must(s.PinCard(ctx, eu, c.ID, c.Version, true))
	c = must(s.SetCardContent(ctx, eu, c.ID, c.Version, json.RawMessage(`{ "text": "comprar areia" }`)))
	if c.W != 250 || c.Title != "Lembrete" || c.Color != "#cfe8ff" || !c.Pinned || string(c.Content) != `{"text":"comprar areia"}` || c.Version != 7 {
		t.Errorf("gestos: %+v", c)
	}

	// versão velha: conflito, nada muda
	if _, err := s.MoveCard(ctx, eu, c.ID, 3, 0, 0, 1, 0); !errors.Is(err, events.ErrConflict) {
		t.Errorf("erro = %v, quero ErrConflict", err)
	}

	if err := s.RemoveCard(ctx, eu, c.ID, c.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Card(ctx, c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("card apagado ainda aparece: %v", err)
	}
	if _, err := s.MoveCard(ctx, eu, c.ID, 8, 0, 0, 1, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("mexer em card apagado: %v", err)
	}
	c = must(s.RestoreCard(ctx, eu, c.ID, 8))
	if c.Title != "Lembrete" || c.Version != 9 {
		t.Errorf("restaurar: %+v", c)
	}
	if _, err := s.RestoreCard(ctx, eu, c.ID, 9); !errors.Is(err, ErrTransition) {
		t.Errorf("restaurar card que não está apagado: %v", err)
	}
}

func TestCardValidacao(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	casos := map[string]NewCard{
		"tipo desconhecido": {Type: "planilha"},
		"pequeno demais":    {Type: "nota", W: 50, H: 50},
		"cor inválida":      {Type: "nota", Color: "red"},
		"título longo":      {Type: "nota", Title: string(make([]byte, 61))},
		"conteúdo não-obj":  {Type: "nota", Content: json.RawMessage(`[1,2]`)},
		"longe demais":      {Type: "nota", X: 10_000_000},
	}
	for nome, in := range casos {
		if _, err := s.CreateCard(ctx, eu, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: erro = %v, quero ErrInvalid", nome, err)
		}
	}
}

func TestCriarComChaveNaoDuplica(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	m := Meta{Actor: events.Claude, Key: "abc"}
	a := must(s.CreateTask(ctx, m, "pagar boleto", "2026-12-20"))
	b := must(s.CreateTask(ctx, m, "pagar boleto", "2026-12-20"))
	if a.ID != b.ID || len(estado(t, s).Tasks) != 1 {
		t.Errorf("reenvio duplicou: %s %s", a.ID, b.ID)
	}
	if _, err := s.CreateTask(ctx, m, "outra coisa", ""); !errors.Is(err, events.ErrKeyReused) {
		t.Errorf("mesma chave, outro pedido: %v", err)
	}
}

func TestTarefasEXP(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	missao := must(s.CreateTask(ctx, eu, "Reiniciar o PC", ""))
	prazo := must(s.CreateTask(ctx, eu, "Pagar boleto", "2026-12-20"))
	if missao.Due != nil || *prazo.Due != "2026-12-20" || missao.Status != "aberta" {
		t.Fatalf("criar: %+v %+v", missao, prazo)
	}

	missao = must(s.ChangeTask(ctx, eu, missao.ID, missao.Version, TaskCompleted))
	if missao.Status != "feita" || missao.DoneAt == nil {
		t.Errorf("concluir: %+v", missao)
	}
	if _, err := s.ChangeTask(ctx, eu, missao.ID, missao.Version, TaskCompleted); !errors.Is(err, ErrTransition) {
		t.Errorf("concluir duas vezes: %v", err)
	}
	if st := estado(t, s); st.XP != XPTask || len(st.Tasks) != 2 {
		t.Errorf("XP = %d, tarefas = %d (a feita hoje continua visível)", st.XP, len(st.Tasks))
	}
	missao = must(s.ChangeTask(ctx, eu, missao.ID, missao.Version, TaskReopened))
	if st := estado(t, s); st.XP != 0 {
		t.Errorf("reabrir devolve o XP: %d", st.XP)
	}

	prazo = must(s.ChangeDeadline(ctx, eu, prazo.ID, prazo.Version, "2026-12-27"))
	if *prazo.Due != "2026-12-27" {
		t.Errorf("prazo: %+v", prazo)
	}
	prazo = must(s.ChangeTask(ctx, eu, prazo.ID, prazo.Version, TaskDiscarded))
	if len(estado(t, s).Tasks) != 1 {
		t.Error("descartada não aparece")
	}
	if _, err := s.ChangeDeadline(ctx, eu, prazo.ID, prazo.Version, "2026-12-30"); !errors.Is(err, ErrTransition) {
		t.Errorf("mudar prazo de descartada: %v", err)
	}
	must(s.ChangeTask(ctx, eu, prazo.ID, prazo.Version, TaskRestored))

	for _, ruim := range []struct{ titulo, prazo string }{{"", ""}, {"x", "20/12/2026"}} {
		if _, err := s.CreateTask(ctx, eu, ruim.titulo, ruim.prazo); !errors.Is(err, ErrInvalid) {
			t.Errorf("CreateTask(%q, %q): %v", ruim.titulo, ruim.prazo, err)
		}
	}

	at := estado(t, s).Activity
	if len(at) == 0 || at[0].Text != "recuperou “Pagar boleto”" || at[0].Actor != "eduardo" {
		t.Errorf("atividade: %+v", at)
	}
}

func TestHabitoESequencia(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	for _, d := range []string{"2026-12-15", "2026-12-16", "2026-12-17"} {
		if err := s.LogHabit(ctx, eu, "ingles", d, true); err != nil {
			t.Fatal(err)
		}
	}
	st := estado(t, s)
	if st.English.Streak != 3 || st.English.DoneToday {
		t.Errorf("sem hoje, a sequência vem até ontem: %+v", st.English)
	}
	for range 2 { // carimbar duas vezes não dá XP em dobro
		if err := s.LogHabit(ctx, eu, "ingles", "", true); err != nil {
			t.Fatal(err)
		}
	}
	st = estado(t, s)
	if st.English.Streak != 4 || !st.English.DoneToday || st.XP != 4*XPHabit {
		t.Errorf("hoje: %+v xp=%d", st.English, st.XP)
	}
	if err := s.LogHabit(ctx, eu, "ingles", "2026-12-16", false); err != nil {
		t.Fatal(err)
	}
	if st = estado(t, s); st.English.Streak != 2 {
		t.Errorf("desfazer um dia quebra a sequência: %+v", st.English)
	}
	if err := s.LogHabit(ctx, eu, "Inglês!", "", true); !errors.Is(err, ErrInvalid) {
		t.Errorf("nome inválido: %v", err)
	}
}

func TestStreak(t *testing.T) {
	hoje := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	casos := []struct {
		dias []string
		want int
	}{
		{nil, 0},
		{[]string{"2026-12-18"}, 1},
		{[]string{"2026-12-16", "2026-12-17"}, 2},
		{[]string{"2026-12-15", "2026-12-17", "2026-12-18"}, 2},
		{[]string{"2026-12-10"}, 0},
	}
	for _, c := range casos {
		if got := Streak(c.dias, hoje); got != c.want {
			t.Errorf("Streak(%v) = %d, quero %d", c.dias, got, c.want)
		}
	}
}

func TestEstudo(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "semanas"), 0o700); err != nil {
		t.Fatal(err)
	}
	md := "# Semana 01\n\n> 14/12/2026 a 20/12/2026\n\n## Sex 18/12: hoje\n\n- **Objetivo:** testar.\n- **Entregável:**\n  - [ ] Primeiro\n  - [x] Segundo\n"
	if err := os.WriteFile(filepath.Join(dir, "semanas", "semana-01.md"), []byte(md), 0o600); err != nil {
		t.Fatal(err)
	}
	s := novoServico(t, func(o *Options) { o.Study = study.Dir(dir) })
	ctx := t.Context()
	st := estado(t, s)
	if st.Study == nil || !st.Study.IsToday || len(st.Study.Items) != 2 || st.Study.Items[1].Done != true {
		t.Fatalf("dia de estudo: %+v", st.Study)
	}
	if err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Segundo", false); err != nil {
		t.Fatal(err)
	}
	st = estado(t, s)
	if !st.Study.Items[0].Done || st.Study.Items[1].Done {
		t.Errorf("o quadro manda sobre o [x] do arquivo: %+v", st.Study.Items)
	}
	if st.XP != 0 { // +25 do primeiro, -25 do segundo
		t.Errorf("XP = %d", st.XP)
	}
	if err := s.CheckStudy(ctx, eu, "../etc", "2026-12-18", "x", true); !errors.Is(err, ErrInvalid) {
		t.Errorf("semana inválida: %v", err)
	}
}

func TestFocoTravaEFotos(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gato.webp"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := novoServico(t, func(o *Options) { o.Photos = photos.Dir(dir) })
	ctx := t.Context()
	if err := s.FocusDone(ctx, eu, 25); err != nil {
		t.Fatal(err)
	}
	if err := s.FocusDone(ctx, eu, 1); !errors.Is(err, ErrInvalid) {
		t.Errorf("foco de 1 min: %v", err)
	}
	if err := s.SetLocked(ctx, eu, true); err != nil {
		t.Fatal(err)
	}
	st := estado(t, s)
	if st.XP != XPFocus || !st.Locked || len(st.Photos) != 1 || st.Photos[0] != "gato.webp" {
		t.Errorf("estado: xp=%d travado=%v fotos=%v", st.XP, st.Locked, st.Photos)
	}
	if st.Activity[0].Text != "travou os cards" || st.Activity[1].Text != "fechou um foco de 25 min" {
		t.Errorf("atividade: %+v", st.Activity)
	}
}
