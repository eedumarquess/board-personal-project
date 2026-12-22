// Package agentes é o servidor MCP do quadro (/mcp): as ferramentas que o Claude Code e o
// Hermes usam, cada um com o próprio token e escopos (ADR 0008).
//
// O servidor é stateless: cada POST é independente, então um hook consegue chamar uma
// ferramenta com um único pedido HTTP, sem abrir sessão.
package agentes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eedumarquess/board-personal-project/internal/board"
	"github.com/eedumarquess/board-personal-project/internal/events"
)

const instructions = `Quadro pessoal do Eduardo: tarefas (missões), prazos, hábitos (inglês, estudo) e o plano de estudo da semana.
Comece por "hoje" para ver o dia. Datas são AAAA-MM-DD no fuso de São Paulo.
Mudar prazo e descartar não acontecem na hora: viram um pedido que o Eduardo aprova no quadro.
Tudo o que você faz aparece no quadro com o seu nome e pode ser desfeito por ele.`

// Handler devolve o endpoint MCP, já exigindo um token de agente.
func Handler(svc *board.Service, version string) http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: "board", Title: "Quadro pessoal", Version: version},
		&mcp.ServerOptions{Instructions: instructions})
	register(srv, svc)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	verify := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		t, err := svc.VerifyToken(ctx, token)
		if errors.Is(err, board.ErrUnauthorized) {
			return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err)
		}
		if err != nil {
			return nil, err
		}
		return &auth.TokenInfo{Scopes: t.Scopes, UserID: t.Agent, Extra: map[string]any{"token": t.ID}}, nil
	}
	return auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(h)
}

// ---------------------------------------------------------------- formas de saída (em português, para o modelo)

// Tarefa é uma tarefa (missão) ou pendência (com prazo).
type Tarefa struct {
	ID          string `json:"id"`
	Titulo      string `json:"titulo"`
	Prazo       string `json:"prazo,omitempty" jsonschema:"AAAA-MM-DD; vazio quando a tarefa não tem prazo"`
	Status      string `json:"status" jsonschema:"aberta, feita ou descartada"`
	ConcluidaEm string `json:"concluidaEm,omitempty"`
}

// Entregavel é um item do dia de estudo.
type Entregavel struct {
	Numero int    `json:"numero"`
	Texto  string `json:"texto"`
	Feito  bool   `json:"feito"`
}

// DiaDeEstudo é o que o plano pede para o dia.
type DiaDeEstudo struct {
	Semana      string       `json:"semana"`
	Data        string       `json:"data"`
	EHoje       bool         `json:"eHoje" jsonschema:"false quando hoje não tem estudo e este é o próximo dia"`
	Titulo      string       `json:"titulo"`
	Objetivo    string       `json:"objetivo,omitempty"`
	Entregaveis []Entregavel `json:"entregaveis"`
	Leitura     string       `json:"leitura,omitempty"`
	Ingles      string       `json:"ingles,omitempty"`
}

// Pedido é uma mudança que espera a aprovação do Eduardo.
type Pedido struct {
	ID       string `json:"id"`
	Agente   string `json:"agente"`
	Tipo     string `json:"tipo" jsonschema:"mudar_prazo ou descartar"`
	Tarefa   string `json:"tarefa"`
	TarefaID string `json:"tarefaId"`
	Prazo    string `json:"prazo,omitempty"`
	Motivo   string `json:"motivo,omitempty"`
	Status   string `json:"status" jsonschema:"pendente, aprovado ou negado"`
}

// Atividade é uma linha do histórico do quadro.
type Atividade struct {
	Quando string `json:"quando"`
	Ator   string `json:"ator"`
	Texto  string `json:"texto"`
}

// Habito é um hábito cadastrado no quadro.
type Habito struct {
	Nome      string `json:"nome" jsonschema:"use este nome em registrar_habito"`
	Titulo    string `json:"titulo"`
	FeitoHoje bool   `json:"feitoHoje"`
	Sequencia int    `json:"sequencia" jsonschema:"dias seguidos"`
}

// Hoje é o resumo do dia.
type Hoje struct {
	Hoje                string       `json:"hoje"`
	DiaDeEstudo         *DiaDeEstudo `json:"diaDeEstudo,omitempty"`
	SequenciaIngles     int          `json:"sequenciaIngles"`
	InglesFeitoHoje     bool         `json:"inglesFeitoHoje"`
	SequenciaEstudo     int          `json:"sequenciaEstudo"`
	MinutosDeEstudoHoje int          `json:"minutosDeEstudoHoje"`
	Habitos             []Habito     `json:"habitos" jsonschema:"hábitos cadastrados pelo Eduardo"`
	PrazosAtrasados     []Tarefa     `json:"prazosAtrasados"`
	PrazosProximos      []Tarefa     `json:"prazosProximos" jsonschema:"vencem nos próximos 7 dias"`
	Tarefas             []Tarefa     `json:"tarefas" jsonschema:"tarefas abertas sem prazo"`
	PedidosPendentes    []Pedido     `json:"pedidosPendentes"`
	XP                  int          `json:"xp"`
	Nivel               int          `json:"nivel"`
}

func tarefa(t board.Task) Tarefa {
	out := Tarefa{ID: t.ID, Titulo: t.Title, Status: t.Status}
	if t.Due != nil {
		out.Prazo = *t.Due
	}
	if t.DoneAt != nil {
		out.ConcluidaEm = *t.DoneAt
	}
	return out
}

func pedido(r board.Request) Pedido {
	out := Pedido{ID: r.ID, Agente: r.Actor, Tipo: r.Kind, Tarefa: r.TaskTitle, TarefaID: r.TaskID, Motivo: r.Reason, Status: r.Status}
	if r.Due != nil {
		out.Prazo = *r.Due
	}
	return out
}

// ---------------------------------------------------------------- quem chama

// meta lê o agente do token e confere o escopo.
func meta(req *mcp.CallToolRequest, scope string, key string) (board.Meta, error) {
	ti := req.Extra.TokenInfo
	if ti == nil {
		return board.Meta{}, errors.New("pedido sem token de agente")
	}
	for _, s := range ti.Scopes {
		if s == scope {
			return board.Meta{Actor: events.Actor(ti.UserID), Key: key}, nil
		}
	}
	return board.Meta{}, fmt.Errorf("este token não tem o escopo %q; peça ao Eduardo um token com ele", scope)
}

func addDays(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
