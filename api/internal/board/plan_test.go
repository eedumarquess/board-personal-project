package board

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eedumarquess/board-personal-project/internal/todo"
)

const semana = "# Semana 01\n\n> 14/12/2026 a 20/12/2026\n\n## Sex 18/12: hoje\n\n- **Entregável:**\n  - [ ] Primeiro\n  - [ ] Segundo\n- **Leitura:** cap. 1\n"

func novoPlano(t *testing.T) *Service {
	t.Helper()
	s := novoServico(t)
	if err := s.SaveStudyDoc(t.Context(), eu, "semana-01", semana); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMarcarGravaNoTexto(t *testing.T) {
	s := novoPlano(t)
	ctx := t.Context()
	for _, item := range []string{"Primeiro", "Leitura: cap. 1"} {
		if err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", item, true); err != nil {
			t.Fatal(err)
		}
		// repetir não grava outro evento nem dá EXP de novo
		if err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", item, true); err != nil {
			t.Fatal(err)
		}
	}
	doc := must(s.StudyDoc(ctx, "semana-01"))
	if !strings.Contains(doc, "- [x] Primeiro\n") || !strings.Contains(doc, "- [x] **Leitura:** cap. 1") {
		t.Fatalf("texto: %q", doc)
	}
	st := estado(t, s)
	if !st.Study.Items[0].Done || st.Study.Items[1].Done || !st.Study.Items[2].Done || st.XP != 2*XPStudy {
		t.Fatalf("estado: %+v xp=%d", st.Study.Items, st.XP)
	}
	err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Não existe", true)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("item de fora: %v", err)
	}
}

func TestSalvarPlano(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	for name, content := range map[string]string{"../x": semana, "semana-02": "sem período nem dias", "semana-03": "> 14/12/2026 a 20/12/2026\n## Sex 18/12: hoje\n"} {
		if err := s.SaveStudyDoc(ctx, eu, name, content); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.SaveStudyDoc(ctx, eu, Roadmap, "# Plano de 12 semanas"); err != nil {
		t.Fatal(err)
	}
	if st := estado(t, s); st.Study != nil {
		t.Fatalf("o roadmap não é semana: %+v", st.Study)
	}
	if err := s.SaveStudyDoc(ctx, eu, "semana-01", semana); err != nil {
		t.Fatal(err)
	}
	if names := must(s.StudyDocNames(ctx)); strings.Join(names, " ") != "roadmap semana-01" {
		t.Errorf("nomes: %v", names)
	}
	if st := estado(t, s); st.Study == nil || st.Activity[0].Text != "escreveu o semana-01 do plano de estudo" {
		t.Errorf("estado: %+v %+v", st.Study, st.Activity)
	}
}

func TestImportarMarcas(t *testing.T) {
	s := novoPlano(t)
	ctx := t.Context()
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Segundo", true))
	out := string(must(s.ImportMarks(ctx, "semana-01", []byte(semana))))
	if !strings.Contains(out, "- [x] Segundo") || strings.Contains(out, "- [x] Primeiro") {
		t.Fatalf("marcas: %q", out)
	}
}

func TestPreferencias(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	must(0, s.SetPreference(ctx, "gatos", "0"))
	must(0, s.SetPreference(ctx, "gatos", "1"))
	if st := estado(t, s); st.Prefs["gatos"] != "1" || len(st.Activity) != 0 {
		t.Fatalf("prefs: %v atividade: %v", st.Prefs, st.Activity)
	}
	if err := s.SetPreference(ctx, "a b", "x"); !errors.Is(err, ErrInvalid) {
		t.Errorf("chave ruim: %v", err)
	}
}

func TestSequenciaDeEstudo(t *testing.T) {
	s := novoPlano(t)
	ctx := t.Context()
	must(0, s.LogHabit(ctx, eu, "estudo", "2026-12-17", true))
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true))
	// desmarcar não apaga o dia estudado
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", false))
	st := estado(t, s)
	if st.Studied.Streak != 2 || !st.Studied.DoneToday {
		t.Fatalf("sequência: %+v", st.Studied)
	}
}

// A sequência passa dos 30 dias, com sessões registradas e entregáveis marcados no meio do caminho.
func TestSequenciaLongaDeEstudo(t *testing.T) {
	s := novoPlano(t)
	ctx := t.Context()
	hoje := agora.In(s.loc)
	for i := range 45 {
		if i == 40 {
			continue // esse dia só tem o entregável
		}
		must(0, s.LogHabit(ctx, eu, "estudo", hoje.AddDate(0, 0, -i).Format(time.DateOnly), true))
	}
	s.store.SetClock(func() time.Time { return agora.AddDate(0, 0, -40) })
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true))
	if e := estado(t, s).Studied; e.Streak != 45 || len(e.Days) != 31 {
		t.Errorf("sequência %d, %d dias na tela", e.Streak, len(e.Days))
	}
}

func TestImportarTodo(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	items := todo.Parse([]byte("- [ ] **Reiniciar o PC.** depois\n- [x] Feito\n- [ ] Limpar a poeira\n  - [ ] Filtros\n"))
	created, existing, err := s.ImportTasks(ctx, items)
	if created != 3 || existing != 0 || err != nil {
		t.Fatalf("primeira: %d %d %v", created, existing, err)
	}
	created, existing, err = s.ImportTasks(ctx, items)
	if created != 0 || existing != 3 || err != nil {
		t.Fatalf("de novo: %d %d %v", created, existing, err)
	}
	st := estado(t, s)
	var titles []string
	for _, tk := range st.Tasks {
		titles = append(titles, tk.Title)
	}
	if strings.Join(titles, "|") != "Reiniciar o PC|Limpar a poeira|Limpar a poeira › Filtros" {
		t.Errorf("tarefas: %v", titles)
	}
	if st.Activity[0].Actor != "sistema" {
		t.Errorf("ator: %+v", st.Activity[0])
	}
}
