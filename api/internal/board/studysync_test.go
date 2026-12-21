package board

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/todo"
)

// planoFalso é um study.Writer em memória que imita o GitHub (SHA por conteúdo).
type planoFalso struct {
	mu       sync.Mutex
	files    map[string]string
	commits  []string
	stale    int    // quantos commits seguidos respondem ErrStale
	falha    error  // erro de rede em qualquer chamada
	duringCo func() // roda antes de gravar (para simular edição no meio)
}

func sha(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:8]) }

func (p *planoFalso) Weeks(context.Context) ([]study.File, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.falha != nil {
		return nil, p.falha
	}
	var out []study.File
	for n, c := range p.files {
		out = append(out, study.File{Name: n, Data: []byte(c), SHA: sha(c)})
	}
	return out, nil
}

func (p *planoFalso) Week(_ context.Context, name string) (study.File, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.falha != nil {
		return study.File{}, p.falha
	}
	c, ok := p.files[name]
	if !ok {
		return study.File{}, study.ErrNotFound
	}
	return study.File{Name: name, Data: []byte(c), SHA: sha(c)}, nil
}

func (p *planoFalso) Commit(_ context.Context, name string, data []byte, s, msg string) (string, error) {
	if p.duringCo != nil {
		f := p.duringCo
		p.duringCo = nil
		f()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.falha != nil {
		return "", p.falha
	}
	if p.stale > 0 || sha(p.files[name]) != s {
		p.stale--
		return "", study.ErrStale
	}
	p.files[name] = string(data)
	p.commits = append(p.commits, msg)
	return sha(string(data)), nil
}

func (p *planoFalso) set(name, content string) {
	p.mu.Lock()
	p.files[name] = content
	p.mu.Unlock()
}

const semana = "# Semana 01\n\n> 14/12/2026 a 20/12/2026\n\n## Sex 18/12: hoje\n\n- **Entregável:**\n  - [ ] Primeiro\n  - [ ] Segundo\n"

func novoPlano(t *testing.T) (*Service, *planoFalso) {
	t.Helper()
	p := &planoFalso{files: map[string]string{"semana-01.md": semana}}
	return novoServico(t, func(o *Options) { o.Study = p }), p
}

func itens(t *testing.T, s *Service) []bool {
	t.Helper()
	st := estado(t, s)
	if st.Study == nil {
		t.Fatal("sem dia de estudo")
	}
	var out []bool
	for _, it := range st.Study.Items {
		out = append(out, it.Done)
	}
	return out
}

func TestMarcarViraCommit(t *testing.T) {
	s, p := novoPlano(t)
	ctx := t.Context()
	if err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true); err != nil {
		t.Fatal(err)
	}
	// antes de gravar: a tela já mostra marcado e a fila tem um pendente
	if got := itens(t, s); !got[0] || got[1] {
		t.Fatalf("antes do commit: %v", got)
	}
	if st := estado(t, s); !st.StudySync.Enabled || st.StudySync.Pending != 1 {
		t.Fatalf("fila: %+v", st.StudySync)
	}

	if n, err := s.SyncStudy(ctx); n != 1 || err != nil {
		t.Fatalf("sync: %d %v", n, err)
	}
	if !strings.Contains(p.files["semana-01.md"], "  - [x] Primeiro\n  - [ ] Segundo") || p.commits[0] != "board: marca “Primeiro” (18/12)" {
		t.Fatalf("arquivo: %q commits: %v", p.files["semana-01.md"], p.commits)
	}
	if st := estado(t, s); st.StudySync.Pending != 0 || !st.Study.Items[0].Done {
		t.Fatalf("depois: %+v", st.StudySync)
	}

	// desmarcado à mão no arquivo: o arquivo vence, e dá para marcar de novo pelo quadro
	p.set("semana-01.md", semana)
	if got := itens(t, s); got[0] {
		t.Fatalf("o arquivo devia vencer: %v", got)
	}
	if err := s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.SyncStudy(ctx); n != 1 {
		t.Fatalf("segunda marcação não gravou: %d", n)
	}
	if st := estado(t, s); st.XP != 2*XPStudy {
		t.Errorf("XP = %d", st.XP)
	}
}

func TestMarcarEDesfazerAntesDeGravar(t *testing.T) {
	s, p := novoPlano(t)
	ctx := t.Context()
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Segundo", true))
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Segundo", false))
	if got := itens(t, s); got[1] {
		t.Fatalf("tela: %v", got)
	}
	// dois commits (marca e desmarca): o histórico do plano mostra o que aconteceu
	if n, err := s.SyncStudy(ctx); n != 2 || err != nil || p.files["semana-01.md"] != semana {
		t.Fatalf("sync: %d %v %q", n, err, p.files["semana-01.md"])
	}
}

func TestSyncConflitoERede(t *testing.T) {
	s, p := novoPlano(t)
	ctx := t.Context()
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true))

	// GitHub fora: fica na fila para depois
	p.falha = errors.New("rede caiu")
	if _, err := s.SyncStudy(ctx); err == nil {
		t.Fatal("quero erro de rede")
	}
	p.falha = nil
	if st := estado(t, s); st.StudySync.Pending != 1 {
		t.Fatalf("fila: %+v", st.StudySync)
	}

	// alguém grava no meio (outro item): lê de novo e grava em cima, sem perder a edição
	p.duringCo = func() { p.set("semana-01.md", strings.Replace(semana, "[ ] Segundo", "[x] Segundo", 1)) }
	if n, err := s.SyncStudy(ctx); n != 1 || err != nil {
		t.Fatalf("sync: %d %v", n, err)
	}
	if !strings.Contains(p.files["semana-01.md"], "[x] Primeiro\n  - [x] Segundo") {
		t.Fatalf("perdeu a edição de fora: %q", p.files["semana-01.md"])
	}
}

func TestSyncItemSumiu(t *testing.T) {
	s, p := novoPlano(t)
	ctx := t.Context()
	must(0, s.CheckStudy(ctx, eu, "semana-01", "2026-12-18", "Primeiro", true))
	p.set("semana-01.md", strings.Replace(semana, "Primeiro", "Primeiro (renomeado)", 1))
	if n, err := s.SyncStudy(ctx); n != 0 || err != nil {
		t.Fatalf("sync: %d %v", n, err)
	}
	st := estado(t, s)
	if st.StudySync.Errors != 1 || st.StudySync.Pending != 0 || len(p.commits) != 0 {
		t.Fatalf("status: %+v commits %v", st.StudySync, p.commits)
	}
}

func TestPlanoForaDoArNaoDerrubaOQuadro(t *testing.T) {
	s, p := novoPlano(t)
	p.falha = errors.New("rede caiu")
	st := estado(t, s)
	if st.Study != nil {
		t.Fatalf("estado: %+v", st.Study)
	}
}

func TestSequenciaDeEstudo(t *testing.T) {
	s, _ := novoPlano(t)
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
