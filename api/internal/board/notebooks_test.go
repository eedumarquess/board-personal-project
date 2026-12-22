package board

import (
	"errors"
	"strings"
	"testing"

	"github.com/eedumarquess/board-personal-project/internal/events"
)

func TestPaginas(t *testing.T) {
	s := novoServico(t) // hoje é 18/12
	ctx := t.Context()
	if p := must(s.Page(ctx, "diario", "2026-12-18")); p.Version != 0 || p.Content != "" {
		t.Errorf("página nova: %+v", p)
	}
	p := must(s.SavePage(ctx, "diario", "2026-12-18", 0, "Dia bom.\n\nChoveu à tarde."))
	p = must(s.SavePage(ctx, "diario", "2026-12-18", p.Version, p.Content+" Li um pouco."))
	must(s.SavePage(ctx, "diario", "2026-12-10", 0, "Outro dia"))
	if p.Version != 2 {
		t.Errorf("versão %d", p.Version)
	}
	days := must(s.Pages(ctx, "diario"))
	if len(days) != 2 || days[0].Day != "2026-12-18" || days[0].Preview != "Dia bom. Choveu à tarde. Li um pouco." {
		t.Errorf("índice: %+v", days)
	}

	// quem leu uma versão velha não passa por cima
	for _, v := range []int{0, 1} {
		if _, err := s.SavePage(ctx, "diario", "2026-12-18", v, "perdeu"); !errors.Is(err, events.ErrConflict) {
			t.Errorf("versão %d: %v", v, err)
		}
	}
	if got := must(s.Page(ctx, "diario", "2026-12-18")); got != p {
		t.Errorf("mudou: %+v", got)
	}

	// apagar o texto tira o dia do índice
	must(s.SavePage(ctx, "diario", "2026-12-10", 1, " \n"))
	if days = must(s.Pages(ctx, "diario")); len(days) != 1 {
		t.Errorf("depois de apagar: %+v", days)
	}

	for day, content := range map[string]string{"2026-12-19": "amanhã", "ontem": "x", "2026-12-17": strings.Repeat("á", maxPage+1)} {
		if _, err := s.SavePage(ctx, "diario", day, 0, content); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", day, err)
		}
	}

	// o que se escreve no diário não aparece na atividade, que os agentes leem
	if st := estado(t, s); len(st.Activity) != 0 {
		t.Errorf("atividade: %+v", st.Activity)
	}
}

func TestCadernos(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	if l := estado(t, s).Notebooks; len(l) != 1 || l[0].ID != "diario" || l[0].Name != "Diário" {
		t.Fatalf("começa com o diário: %+v", l)
	}
	ideias := must(s.CreateNotebook(ctx, " Ideias ", "#8a3346"))
	must(s.SavePage(ctx, ideias.ID, "2026-12-18", 0, "uma ideia"))
	if p := must(s.Page(ctx, "diario", "2026-12-18")); p.Version != 0 {
		t.Errorf("a página vazou para o diário: %+v", p)
	}
	for name, color := range map[string]string{"ideias": "#8a3346", "": "#8a3346", "Sonhos": "azul"} {
		if _, err := s.CreateNotebook(ctx, name, color); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q %q: %v", name, color, err)
		}
	}

	// guardar tira da estante; criar com o mesmo nome traz as páginas de volta
	if err := s.ArchiveNotebook(ctx, ideias.ID, true); err != nil {
		t.Fatal(err)
	}
	if l := must(s.Notebooks(ctx)); len(l) != 1 {
		t.Errorf("guardado: %+v", l)
	}
	if n := must(s.CreateNotebook(ctx, "ideias", "#3f7d52")); n.ID != ideias.ID || must(s.Page(ctx, n.ID, "2026-12-18")).Content != "uma ideia" {
		t.Errorf("de volta: %+v", n)
	}

	if err := s.EditNotebook(ctx, ideias.ID, "diário", "#3f7d52"); !errors.Is(err, ErrInvalid) {
		t.Errorf("nome repetido: %v", err)
	}
	if err := s.EditNotebook(ctx, ideias.ID, "Planos", "#3f7d52"); err != nil || must(s.Notebooks(ctx))[1].Name != "Planos" {
		t.Errorf("renomear: %v", err)
	}
	for _, n := range []string{"3", "4", "5", "6"} {
		must(s.CreateNotebook(ctx, n, "#3f7d52"))
	}
	if _, err := s.CreateNotebook(ctx, "7", "#3f7d52"); !errors.Is(err, ErrInvalid) {
		t.Errorf("estante cheia: %v", err)
	}
	if _, err := s.Page(ctx, "nada", "2026-12-18"); !errors.Is(err, ErrNotFound) {
		t.Errorf("caderno que não existe: %v", err)
	}
}

func TestExcluirCaderno(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	n := must(s.CreateNotebook(ctx, "Ideias", "#8a3346"))
	must(s.SavePage(ctx, n.ID, "2026-12-18", 0, "uma ideia"))
	must(s.SavePage(ctx, "diario", "2026-12-18", 0, "meu dia"))

	if err := s.DeleteNotebook(ctx, n.ID, "Diário"); !errors.Is(err, ErrInvalid) {
		t.Errorf("nome errado: %v", err)
	}
	if must(s.Page(ctx, n.ID, "2026-12-18")).Content != "uma ideia" {
		t.Error("apagou sem confirmar")
	}
	if err := s.DeleteNotebook(ctx, n.ID, " ideias "); err != nil {
		t.Fatal(err)
	}
	if l := must(s.Notebooks(ctx)); len(l) != 1 || must(s.Page(ctx, "diario", "2026-12-18")).Content != "meu dia" {
		t.Errorf("mexeu no diário: %+v", l)
	}
	if err := s.DeleteNotebook(ctx, n.ID, "Ideias"); !errors.Is(err, ErrNotFound) {
		t.Errorf("de novo: %v", err)
	}
	var left int
	if err := s.store.DB().QueryRowContext(ctx, "SELECT count(*) FROM notebook_pages WHERE notebook = ?", n.ID).Scan(&left); err != nil || left != 0 {
		t.Errorf("sobraram %d páginas (%v)", left, err)
	}
	// ao contrário do guardado, o nome volta vazio
	if again := must(s.CreateNotebook(ctx, "Ideias", "#8a3346")); again.ID == n.ID {
		t.Error("trouxe o excluído de volta")
	}
}
