package board

import (
	"errors"
	"strings"
	"testing"

	"github.com/eedumarquess/board-personal-project/internal/events"
)

var claude = Meta{Actor: events.Claude}

func atividade(t *testing.T, s *Service) []Activity {
	t.Helper()
	return estado(t, s).Activity
}

func TestDesfazerAcaoDeAgente(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	tk := must(s.CreateTask(ctx, claude, "Comprar areia", "2026-12-20"))
	tk = must(s.ChangeTaskLatest(ctx, claude, tk.ID, TaskCompleted))

	a := atividade(t, s)
	if a[0].Text != "concluiu “Comprar areia”" || !a[0].Undoable || a[1].Undoable {
		t.Fatalf("só a última ação da tarefa pode ser desfeita: %+v", a[:2])
	}
	if err := s.Undo(ctx, eu, a[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Task(ctx, tk.ID)); got.Status != "aberta" {
		t.Fatalf("status = %s", got.Status)
	}
	if st := estado(t, s); st.XP != 0 || st.Activity[0].Actor != "eduardo" {
		t.Errorf("xp=%d ator=%s", st.XP, st.Activity[0].Actor)
	}
	// o evento desfeito não é mais o último: desfazer de novo é recusado
	if err := s.Undo(ctx, eu, a[0].ID); !errors.Is(err, ErrTransition) {
		t.Errorf("desfazer duas vezes: %v", err)
	}
	// ação do Eduardo não aparece para desfazer daqui
	for _, x := range atividade(t, s) {
		if x.Actor == "eduardo" && x.Undoable {
			t.Errorf("ação do Eduardo marcada como desfazível: %+v", x)
		}
	}
}

func TestDesfazerPrazoEHabito(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	tk := must(s.CreateTask(ctx, eu, "Vacina", "2026-12-20"))
	req := must(s.RequestChange(ctx, claude, RequestChangeDeadline, tk.ID, "2026-12-27", ""))
	must(s.DecideRequest(ctx, eu, req.ID, true))
	if got := must(s.Task(ctx, tk.ID)); *got.Due != "2026-12-27" {
		t.Fatalf("prazo = %s", *got.Due)
	}
	var changed Activity
	for _, a := range atividade(t, s) {
		if strings.HasPrefix(a.Text, "mudou o prazo") {
			changed = a
		}
	}
	if changed.Actor != "claude" || !changed.Undoable {
		t.Fatalf("mudança aprovada vale em nome do agente: %+v", changed)
	}
	must(0, s.Undo(ctx, eu, changed.ID))
	if got := must(s.Task(ctx, tk.ID)); *got.Due != "2026-12-20" {
		t.Errorf("desfazer devia voltar o prazo antigo: %s", *got.Due)
	}

	must(0, s.LogHabit(ctx, claude, "ingles", "", true))
	must(0, s.Undo(ctx, eu, atividade(t, s)[0].ID))
	if st := estado(t, s); st.English.DoneToday {
		t.Error("hábito continuou registrado")
	}
}

func TestPedidos(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	tk := must(s.CreateTask(ctx, eu, "Consertar a porta", ""))

	a := must(s.RequestChange(ctx, claude, RequestDiscard, tk.ID, "", "já resolvido"))
	b := must(s.RequestChange(ctx, claude, RequestDiscard, tk.ID, "", "já resolvido"))
	if a.ID != b.ID || len(estado(t, s).Requests) != 1 {
		t.Fatalf("pedido repetido duplicou: %s %s", a.ID, b.ID)
	}
	if a.TaskTitle != "Consertar a porta" || a.Reason != "já resolvido" {
		t.Errorf("pedido: %+v", a)
	}

	r := must(s.DecideRequest(ctx, eu, a.ID, false))
	if r.Status != "negado" || must(s.Task(ctx, tk.ID)).Status != "aberta" || len(estado(t, s).Requests) != 0 {
		t.Fatalf("negar: %+v", r)
	}
	if _, err := s.DecideRequest(ctx, eu, a.ID, true); !errors.Is(err, ErrTransition) {
		t.Errorf("decidir de novo: %v", err)
	}

	// a tarefa foi concluída antes da aprovação: mudar prazo não vale mais, o pedido segue pendente
	c := must(s.RequestChange(ctx, claude, RequestChangeDeadline, tk.ID, "2026-12-30", ""))
	must(s.ChangeTaskLatest(ctx, eu, tk.ID, TaskCompleted))
	if _, err := s.DecideRequest(ctx, eu, c.ID, true); !errors.Is(err, ErrTransition) {
		t.Errorf("aprovar o que não vale: %v", err)
	}
	if got := must(s.Request(ctx, c.ID)); got.Status != "pendente" {
		t.Errorf("status = %s", got.Status)
	}

	if _, err := s.RequestChange(ctx, claude, "apagar_tudo", tk.ID, "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("tipo inválido: %v", err)
	}
	if _, err := s.RequestChange(ctx, claude, RequestDiscard, "nao-existe", "", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("tarefa inexistente: %v", err)
	}
}

func TestTokens(t *testing.T) {
	s := novoServico(t)
	ctx := t.Context()
	for _, tc := range []struct {
		agent  events.Actor
		name   string
		scopes []string
	}{
		{events.Eduardo, "x", []string{"ler"}},
		{events.Sistema, "x", []string{"ler"}},
		{events.Claude, "", []string{"ler"}},
		{events.Claude, "x", []string{"admin"}},
		{events.Claude, "x", nil},
	} {
		if _, _, err := s.CreateToken(ctx, tc.agent, tc.name, tc.scopes); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	plain, tk, err := s.CreateToken(ctx, events.Hermes, "Hermes na VPS", []string{"confirmar", "ler", "ler"})
	if err != nil || strings.Join(tk.Scopes, ",") != "ler,confirmar" || !strings.HasPrefix(plain, "brd_") {
		t.Fatalf("%v %+v %q", err, tk, plain)
	}
	got := must(s.VerifyToken(ctx, plain))
	if got.Agent != "hermes" || got.LastUsedAt == "" || got.Has("escrever") || !got.Has("confirmar") {
		t.Errorf("verificar: %+v", got)
	}
	if _, err := s.VerifyToken(ctx, plain+"x"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("token errado: %v", err)
	}
	must(0, s.RevokeToken(ctx, tk.ID))
	if _, err := s.VerifyToken(ctx, plain); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("revogado: %v", err)
	}
	if err := s.RevokeToken(ctx, tk.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("revogar duas vezes: %v", err)
	}
}
