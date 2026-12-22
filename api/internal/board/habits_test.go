package board

import (
	"errors"
	"testing"

	"github.com/eedumarquess/board-personal-project/internal/events"
)

func TestHabitID(t *testing.T) {
	for name, want := range map[string]string{
		"Inglês": "ingles", "Beber água": "beber-agua", "  Não  comer açúcar! ": "nao-comer-acucar", "🏋️": "",
		"Ler um capítulo de livro toda noite": "ler-um-capitulo-de-livro-toda",
	} {
		if got := HabitID(name); got != want {
			t.Errorf("HabitID(%q) = %q, quero %q", name, got, want)
		}
	}
}

func TestHabitoCadastrado(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	id := must(s.CreateHabit(ctx, eu, "Beber água"))
	if h := estado(t, s).Habits[0]; h.Since != "2026-12-18" { // no fuso de São Paulo; em UTC já é dia 19
		t.Errorf("desde %s", h.Since)
	}
	if _, err := s.CreateHabit(ctx, eu, "beber agua"); !errors.Is(err, ErrInvalid) {
		t.Errorf("repetido: %v", err)
	}
	if _, err := s.CreateHabit(ctx, eu, "!!!"); !errors.Is(err, ErrInvalid) {
		t.Errorf("sem letras: %v", err)
	}
	for _, d := range []string{"2026-12-16", "2026-12-17", ""} {
		if err := s.LogHabit(ctx, eu, id, d, true); err != nil {
			t.Fatal(err)
		}
	}
	st := estado(t, s)
	if len(st.Habits) != 1 || st.Habits[0].Name != "Beber água" || st.Habits[0].Streak != 3 || !st.Habits[0].DoneToday {
		t.Fatalf("hábitos: %+v", st.Habits)
	}
	if st.Activity[0].Text != "registrou “Beber água” em 18/12" || st.Activity[3].Text != "começou o hábito “Beber água”" {
		t.Errorf("atividade: %+v", st.Activity)
	}

	// arquivar tira da lista; cadastrar de novo traz o histórico
	if err := s.ArchiveHabit(ctx, eu, id, true); err != nil {
		t.Fatal(err)
	}
	if st = estado(t, s); len(st.Habits) != 0 || st.XP != 3*XPHabit {
		t.Errorf("arquivado: %+v xp=%d", st.Habits, st.XP)
	}
	must(s.CreateHabit(ctx, eu, "Beber água"))
	if st = estado(t, s); len(st.Habits) != 1 || st.Habits[0].Streak != 3 {
		t.Errorf("de volta: %+v", st.Habits)
	}
	if err := s.ArchiveHabit(ctx, eu, "nada", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("arquivar o que não existe: %v", err)
	}
}

// Cadastrar "Inglês" aproveita os carimbos que já existiam.
func TestHabitoCadastradoUsaDiasAntigos(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	if err := s.LogHabit(ctx, Meta{Actor: events.Claude}, "ingles", "", true); err != nil {
		t.Fatal(err)
	}
	must(s.CreateHabit(ctx, eu, "Inglês"))
	must(s.CreateHabit(ctx, eu, "Academia")) // no mesmo segundo: vale a ordem do cadastro
	if st := estado(t, s); st.Habits[0].Streak != 1 || !st.English.DoneToday {
		t.Errorf("hábitos: %+v inglês: %+v", st.Habits, st.English)
	}
}

// A sequência conta tudo, mesmo o que já não vai para a tela.
func TestHabitoSequenciaLonga(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	id := must(s.CreateHabit(ctx, eu, "Academia"))
	hoje := agora.In(s.loc)
	for i := range 200 {
		if err := s.LogHabit(ctx, eu, id, hoje.AddDate(0, 0, -i).Format("2006-01-02"), true); err != nil {
			t.Fatal(err)
		}
	}
	if h := estado(t, s).Habits[0]; h.Streak != 200 || len(h.Days) != historyDays+1 || h.Since != "2026-06-02" {
		t.Errorf("sequência %d, %d dias na tela, desde %s", h.Streak, len(h.Days), h.Since)
	}
}
