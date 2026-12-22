package agentes

import (
	"context"
	"fmt"
	"sort"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eedumarquess/board-personal-project/internal/board"
)

// Entradas das ferramentas. As descrições viram o schema que o modelo lê.

type nada struct{}

type idIn struct {
	ID string `json:"id" jsonschema:"id da tarefa (veja hoje ou listar_tarefas)"`
}

type pendenciasIn struct {
	Ate string `json:"ate,omitempty" jsonschema:"AAAA-MM-DD; padrão: daqui a 7 dias. Atrasadas sempre vêm"`
}

type tarefasIn struct {
	Filtro string `json:"filtro,omitempty" jsonschema:"abertas (padrão), feitas_hoje ou todas"`
}

type criarIn struct {
	Titulo string `json:"titulo" jsonschema:"o que fazer, em até 200 caracteres"`
	Prazo  string `json:"prazo,omitempty" jsonschema:"AAAA-MM-DD; com prazo a tarefa vira pendência"`
	Chave  string `json:"chave,omitempty" jsonschema:"opcional: mesma chave = mesma tarefa, para repetir a chamada sem duplicar"`
}

type habitoIn struct {
	Nome string `json:"nome" jsonschema:"ingles, estudo ou o nome de um dos habitos de hoje"`
	Data string `json:"data,omitempty" jsonschema:"AAAA-MM-DD; padrão: hoje"`
}

type estudoIn struct {
	Item      string `json:"item" jsonschema:"número do entregável (1, 2...), o texto ou um trecho que só apareça nele"`
	Desmarcar bool   `json:"desmarcar,omitempty"`
}

type planoIn struct {
	Nome string `json:"nome,omitempty" jsonschema:"roadmap ou semana-NN; vazio = a última semana"`
}

type salvarPlanoIn struct {
	Nome     string `json:"nome" jsonschema:"roadmap ou semana-NN"`
	Markdown string `json:"markdown" jsonschema:"o documento inteiro; substitui o que houver com esse nome"`
}

type planoOut struct {
	Documentos []string `json:"documentos"`
	Nome       string   `json:"nome"`
	Markdown   string   `json:"markdown"`
}

type sessaoIn struct {
	Minutos int    `json:"minutos" jsonschema:"duração da sessão, de 1 a 720"`
	Repo    string `json:"repo" jsonschema:"nome do repositório estudado, ex.: projeto-estudo"`
	Commits int    `json:"commits" jsonschema:"commits feitos na sessão"`
	Chave   string `json:"chave,omitempty" jsonschema:"opcional: id da sessão, para repetir a chamada sem duplicar"`
}

type prazoIn struct {
	ID     string `json:"id" jsonschema:"id da tarefa"`
	Prazo  string `json:"prazo" jsonschema:"novo prazo, AAAA-MM-DD"`
	Motivo string `json:"motivo,omitempty" jsonschema:"por que mudar; aparece para o Eduardo decidir"`
}

type descartarIn struct {
	ID     string `json:"id" jsonschema:"id da tarefa"`
	Motivo string `json:"motivo,omitempty" jsonschema:"por que descartar; aparece para o Eduardo decidir"`
}

type atividadeIn struct {
	Ator string `json:"ator,omitempty" jsonschema:"eduardo, claude, hermes ou sistema; vazio = todos"`
}

// Saídas.

type tarefasOut struct {
	Tarefas []Tarefa `json:"tarefas"`
}

type habitoOut struct {
	Nome      string `json:"nome"`
	Data      string `json:"data"`
	Sequencia int    `json:"sequencia,omitempty" jsonschema:"dias seguidos"`
}

type estudoOut struct {
	Semana string `json:"semana"`
	Data   string `json:"data"`
	Item   string `json:"item"`
	Feito  bool   `json:"feito"`
	Aviso  string `json:"aviso,omitempty"`
}

type okOut struct {
	Mensagem string `json:"mensagem"`
}

type atividadeOut struct {
	Atividade []Atividade `json:"atividade"`
}

var (
	readOnly    = &mcp.ToolAnnotations{ReadOnlyHint: true}
	idempotent  = &mcp.ToolAnnotations{IdempotentHint: true}
	notDestruct = func() *bool { f := false; return &f }()
)

func register(srv *mcp.Server, svc *board.Service) {
	mcp.AddTool(srv, &mcp.Tool{Name: "hoje", Annotations: readOnly,
		Description: "Resumo do dia: estudo de hoje (ou o próximo), prazos atrasados e da semana, tarefas abertas, sequências e pedidos esperando aprovação. Comece por aqui."},
		func(ctx context.Context, req *mcp.CallToolRequest, _ nada) (*mcp.CallToolResult, Hoje, error) {
			if _, err := meta(req, board.ScopeRead, ""); err != nil {
				return nil, Hoje{}, err
			}
			st, err := svc.State(ctx)
			if err != nil {
				return nil, Hoje{}, err
			}
			out := Hoje{Hoje: st.Today, SequenciaIngles: st.English.Streak, InglesFeitoHoje: st.English.DoneToday,
				SequenciaEstudo: st.Studied.Streak, MinutosDeEstudoHoje: st.StudyMinutes, XP: st.XP, Nivel: st.Level,
				PrazosAtrasados: []Tarefa{}, PrazosProximos: []Tarefa{}, Tarefas: []Tarefa{}, PedidosPendentes: []Pedido{}, Habitos: []Habito{}}
			for _, h := range st.Habits {
				out.Habitos = append(out.Habitos, Habito{Nome: h.ID, Titulo: h.Name, FeitoHoje: h.DoneToday, Sequencia: h.Streak})
			}
			limit := addDays(st.Today, 7)
			for _, t := range st.Tasks {
				switch {
				case t.Status != "aberta":
				case t.Due == nil:
					out.Tarefas = append(out.Tarefas, tarefa(t))
				case *t.Due < st.Today:
					out.PrazosAtrasados = append(out.PrazosAtrasados, tarefa(t))
				case *t.Due <= limit:
					out.PrazosProximos = append(out.PrazosProximos, tarefa(t))
				}
			}
			byDue(out.PrazosAtrasados)
			byDue(out.PrazosProximos)
			if d := st.Study; d != nil {
				dia := &DiaDeEstudo{Semana: d.Week, Data: d.Date, EHoje: d.IsToday, Titulo: d.Title, Objetivo: d.Objective,
					Leitura: d.Reading, Ingles: d.English, Entregaveis: []Entregavel{}}
				for i, it := range d.Items {
					dia.Entregaveis = append(dia.Entregaveis, Entregavel{Numero: i + 1, Texto: it.Text, Feito: it.Done})
				}
				out.DiaDeEstudo = dia
			}
			for _, r := range st.Requests {
				out.PedidosPendentes = append(out.PedidosPendentes, pedido(r))
			}
			return nil, out, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "listar_pendencias", Annotations: readOnly,
		Description: "Tarefas abertas com prazo até a data (atrasadas incluídas), da mais urgente para a menos."},
		func(ctx context.Context, req *mcp.CallToolRequest, in pendenciasIn) (*mcp.CallToolResult, tarefasOut, error) {
			if _, err := meta(req, board.ScopeRead, ""); err != nil {
				return nil, tarefasOut{}, err
			}
			st, err := svc.State(ctx)
			if err != nil {
				return nil, tarefasOut{}, err
			}
			until := in.Ate
			if until == "" {
				until = addDays(st.Today, 7)
			}
			out := tarefasOut{Tarefas: []Tarefa{}}
			for _, t := range st.Tasks {
				if t.Status == "aberta" && t.Due != nil && *t.Due <= until {
					out.Tarefas = append(out.Tarefas, tarefa(t))
				}
			}
			byDue(out.Tarefas)
			return nil, out, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "listar_tarefas", Annotations: readOnly,
		Description: "Lista tarefas. filtro: abertas (padrão), feitas_hoje ou todas (abertas e feitas hoje)."},
		func(ctx context.Context, req *mcp.CallToolRequest, in tarefasIn) (*mcp.CallToolResult, tarefasOut, error) {
			if _, err := meta(req, board.ScopeRead, ""); err != nil {
				return nil, tarefasOut{}, err
			}
			want := map[string]func(board.Task) bool{
				"":            func(t board.Task) bool { return t.Status == "aberta" },
				"abertas":     func(t board.Task) bool { return t.Status == "aberta" },
				"feitas_hoje": func(t board.Task) bool { return t.Status == "feita" },
				"todas":       func(board.Task) bool { return true },
			}[in.Filtro]
			if want == nil {
				return nil, tarefasOut{}, fmt.Errorf("filtro desconhecido %q: use abertas, feitas_hoje ou todas", in.Filtro)
			}
			st, err := svc.State(ctx)
			if err != nil {
				return nil, tarefasOut{}, err
			}
			out := tarefasOut{Tarefas: []Tarefa{}}
			for _, t := range st.Tasks {
				if want(t) {
					out.Tarefas = append(out.Tarefas, tarefa(t))
				}
			}
			return nil, out, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "criar_tarefa", Annotations: &mcp.ToolAnnotations{DestructiveHint: notDestruct},
		Description: "Cria uma tarefa. Com prazo, ela aparece no card Prazos; sem prazo, no card Missões."},
		func(ctx context.Context, req *mcp.CallToolRequest, in criarIn) (*mcp.CallToolResult, Tarefa, error) {
			m, err := meta(req, board.ScopeWrite, in.Chave)
			if err != nil {
				return nil, Tarefa{}, err
			}
			t, err := svc.CreateTask(ctx, m, in.Titulo, in.Prazo)
			return nil, tarefa(t), explain(err)
		})

	for _, tc := range []struct{ name, typ, desc string }{
		{"concluir", board.TaskCompleted, "Marca uma tarefa aberta como feita (+10 EXP)."},
		{"reabrir", board.TaskReopened, "Volta uma tarefa feita para aberta."},
	} {
		mcp.AddTool(srv, &mcp.Tool{Name: tc.name, Description: tc.desc, Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: notDestruct}},
			func(ctx context.Context, req *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, Tarefa, error) {
				m, err := meta(req, board.ScopeWrite, "")
				if err != nil {
					return nil, Tarefa{}, err
				}
				t, err := svc.ChangeTaskLatest(ctx, m, in.ID, tc.typ)
				return nil, tarefa(t), explain(err)
			})
	}

	mcp.AddTool(srv, &mcp.Tool{Name: "registrar_habito", Annotations: idempotent,
		Description: "Registra um hábito feito num dia (padrão hoje). Registrar de novo o mesmo dia não muda nada."},
		func(ctx context.Context, req *mcp.CallToolRequest, in habitoIn) (*mcp.CallToolResult, habitoOut, error) {
			m, err := meta(req, board.ScopeWrite, "")
			if err != nil {
				return nil, habitoOut{}, err
			}
			if err := svc.LogHabit(ctx, m, in.Nome, in.Data, true); err != nil {
				return nil, habitoOut{}, explain(err)
			}
			st, err := svc.State(ctx)
			if err != nil {
				return nil, habitoOut{}, err
			}
			out := habitoOut{Nome: in.Nome, Data: in.Data}
			if out.Data == "" {
				out.Data = st.Today
			}
			switch in.Nome {
			case "ingles":
				out.Sequencia = st.English.Streak
			case "estudo":
				out.Sequencia = st.Studied.Streak
			default:
				for _, h := range st.Habits {
					if h.ID == in.Nome {
						out.Sequencia = h.Streak
					}
				}
			}
			return nil, out, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "marcar_estudo", Annotations: idempotent,
		Description: "Marca (ou desmarca, com desmarcar=true) um entregável ou a leitura do dia de estudo mostrado em hoje. A marcação é gravada no plano de estudo."},
		func(ctx context.Context, req *mcp.CallToolRequest, in estudoIn) (*mcp.CallToolResult, estudoOut, error) {
			m, err := meta(req, board.ScopeWrite, "")
			if err != nil {
				return nil, estudoOut{}, err
			}
			day, it, err := svc.CheckStudyItem(ctx, m, in.Item, !in.Desmarcar)
			if err != nil {
				return nil, estudoOut{}, explain(err)
			}
			out := estudoOut{Semana: day.Week, Data: day.Date, Item: it.Text, Feito: it.Done}
			if !day.IsToday {
				out.Aviso = "esse entregável é de " + day.Date + ", não de hoje"
			}
			return nil, out, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "ler_plano", Annotations: readOnly,
		Description: "Lê o plano de estudo: a lista de documentos e o texto de um deles (roadmap ou semana-NN; sem nome, a última semana). Use antes de escrever a semana seguinte."},
		func(ctx context.Context, req *mcp.CallToolRequest, in planoIn) (*mcp.CallToolResult, planoOut, error) {
			if _, err := meta(req, board.ScopeRead, ""); err != nil {
				return nil, planoOut{}, err
			}
			names, err := svc.StudyDocNames(ctx)
			if err != nil {
				return nil, planoOut{}, err
			}
			out := planoOut{Documentos: names, Nome: in.Nome}
			if out.Nome == "" && len(names) > 0 {
				out.Nome = names[len(names)-1] // em ordem alfabética, as semanas vêm depois do roadmap
			}
			if out.Nome == "" {
				return nil, out, nil
			}
			out.Markdown, err = svc.StudyDoc(ctx, out.Nome)
			return nil, out, explain(err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "salvar_plano", Annotations: idempotent,
		Description: `Cria ou substitui um documento do plano de estudo; o quadro mostra na hora. Semana: linha "> dd/mm/aaaa a dd/mm/aaaa", um "## Seg dd/mm: título" por dia, e em cada dia "- **Objetivo:**", "- **Entregável:**" com itens "  - [ ] ...", "- **Leitura:**" e "- **Inglês:**". Dia de folga leva "livre" no título. Ao substituir, mantenha os [x] do que já foi feito.`},
		func(ctx context.Context, req *mcp.CallToolRequest, in salvarPlanoIn) (*mcp.CallToolResult, okOut, error) {
			m, err := meta(req, board.ScopeWrite, "")
			if err != nil {
				return nil, okOut{}, err
			}
			if err := svc.SaveStudyDoc(ctx, m, in.Nome, in.Markdown); err != nil {
				return nil, okOut{}, explain(err)
			}
			return nil, okOut{Mensagem: in.Nome + " salvo no plano"}, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "registrar_sessao_estudo",
		Description: "Registra uma sessão de estudo terminada (minutos, repositório, commits). Conta como dia de estudo na sequência."},
		func(ctx context.Context, req *mcp.CallToolRequest, in sessaoIn) (*mcp.CallToolResult, okOut, error) {
			m, err := meta(req, board.ScopeWrite, in.Chave)
			if err != nil {
				return nil, okOut{}, err
			}
			if err := svc.LogStudySession(ctx, m, in.Minutos, in.Repo, in.Commits); err != nil {
				return nil, okOut{}, explain(err)
			}
			return nil, okOut{Mensagem: fmt.Sprintf("sessão de %d min no %s registrada", in.Minutos, in.Repo)}, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "mudar_prazo",
		Description: "Pede para mudar o prazo de uma tarefa. Não muda na hora: cria um pedido que o Eduardo aprova ou nega no quadro."},
		func(ctx context.Context, req *mcp.CallToolRequest, in prazoIn) (*mcp.CallToolResult, Pedido, error) {
			m, err := meta(req, board.ScopeConfirm, "")
			if err != nil {
				return nil, Pedido{}, err
			}
			r, err := svc.RequestChange(ctx, m, board.RequestChangeDeadline, in.ID, in.Prazo, in.Motivo)
			return nil, pedido(r), explain(err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "descartar",
		Description: "Pede para descartar uma tarefa. Não descarta na hora: cria um pedido que o Eduardo aprova ou nega no quadro."},
		func(ctx context.Context, req *mcp.CallToolRequest, in descartarIn) (*mcp.CallToolResult, Pedido, error) {
			m, err := meta(req, board.ScopeConfirm, "")
			if err != nil {
				return nil, Pedido{}, err
			}
			r, err := svc.RequestChange(ctx, m, board.RequestDiscard, in.ID, "", in.Motivo)
			return nil, pedido(r), explain(err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "atividade_recente", Annotations: readOnly,
		Description: "O que aconteceu por último no quadro (até 20 linhas), de quem quer que seja ou de um ator."},
		func(ctx context.Context, req *mcp.CallToolRequest, in atividadeIn) (*mcp.CallToolResult, atividadeOut, error) {
			if _, err := meta(req, board.ScopeRead, ""); err != nil {
				return nil, atividadeOut{}, err
			}
			list, err := svc.RecentActivity(ctx, 20, in.Ator)
			if err != nil {
				return nil, atividadeOut{}, err
			}
			out := atividadeOut{Atividade: []Atividade{}}
			for _, a := range list {
				out.Atividade = append(out.Atividade, Atividade{Quando: a.At, Ator: a.Actor, Texto: a.Text})
			}
			return nil, out, nil
		})
}

func byDue(ts []Tarefa) {
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].Prazo < ts[j].Prazo })
}

// explain deixa o erro do domínio legível para o modelo.
func explain(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("não deu: %w", err)
}
