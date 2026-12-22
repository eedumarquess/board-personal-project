package agentes

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eedumarquess/board-personal-project/internal/board"
	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

type ambiente struct {
	t   *testing.T
	svc *board.Service
	url string
}

func novoAmbiente(t *testing.T) *ambiente {
	t.Helper()
	store, err := events.Open(t.Context(), filepath.Join(t.TempDir(), "b.db"), board.Project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := views.Migrate(t.Context(), store.DB()); err != nil {
		t.Fatal(err)
	}
	md := "> 14/12/2026 a 20/12/2026\n## Sex 18/12: hoje\n- **Objetivo:** testar o MCP.\n- **Entregável:**\n  - [ ] README do projeto\n  - [ ] GLOSSARY com os termos\n"
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	svc := board.New(store, board.Options{Location: loc,
		Now: func() time.Time { return time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC) }})
	if err := svc.SaveStudyDoc(t.Context(), board.Meta{Actor: events.Sistema}, "semana-01", md); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(svc, "teste"))
	t.Cleanup(srv.Close)
	return &ambiente{t: t, svc: svc, url: srv.URL}
}

func (a *ambiente) token(agent events.Actor, scopes ...string) string {
	a.t.Helper()
	plain, _, err := a.svc.CreateToken(a.t.Context(), agent, "teste", scopes)
	if err != nil {
		a.t.Fatal(err)
	}
	return plain
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (a *ambiente) cliente(token string) *mcp.ClientSession {
	a.t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil)
	s, err := c.Connect(a.t.Context(), &mcp.StreamableClientTransport{Endpoint: a.url, HTTPClient: &http.Client{Transport: bearer{token}},
		DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { s.Close() })
	return s
}

// chamar chama a ferramenta e devolve o JSON estruturado (ou o texto do erro).
func chamar(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		return nil, res.Content[0].(*mcp.TextContent).Text
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out, ""
}

func TestSemTokenOuRevogado(t *testing.T) {
	a := novoAmbiente(t)
	for _, tok := range []string{"", "brd_inventado"} {
		req, _ := http.NewRequest(http.MethodPost, a.url, strings.NewReader(`{}`))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("token %q: status %d", tok, res.StatusCode)
		}
	}

	tok := a.token(events.Claude, "ler")
	chamar(t, a.cliente(tok), "hoje", nil)
	list, _ := a.svc.ListTokens(t.Context())
	if err := a.svc.RevokeToken(t.Context(), list[0].ID); err != nil {
		t.Fatal(err)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil)
	if _, err := c.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: a.url, HTTPClient: &http.Client{Transport: bearer{tok}}, MaxRetries: -1}, nil); err == nil {
		t.Error("token revogado ainda conecta")
	}
}

func TestEscopos(t *testing.T) {
	a := novoAmbiente(t)
	leitor := a.cliente(a.token(events.Hermes, "ler"))
	if _, msg := chamar(t, leitor, "criar_tarefa", map[string]any{"titulo": "x"}); !strings.Contains(msg, `escopo "escrever"`) {
		t.Errorf("leitor criou tarefa: %q", msg)
	}
	escritor := a.cliente(a.token(events.Hermes, "ler", "escrever"))
	tk, _ := chamar(t, escritor, "criar_tarefa", map[string]any{"titulo": "Pagar boleto", "prazo": "2026-12-20"})
	if _, msg := chamar(t, escritor, "descartar", map[string]any{"id": tk["id"]}); !strings.Contains(msg, `escopo "confirmar"`) {
		t.Errorf("escritor descartou sem confirmar: %q", msg)
	}
}

func TestFerramentasDoDia(t *testing.T) {
	a := novoAmbiente(t)
	s := a.cliente(a.token(events.Claude, "ler", "escrever", "confirmar"))

	tools, err := s.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 14 {
		t.Fatalf("ferramentas: %d %v", len(tools.Tools), err)
	}

	// o plano se lê e se escreve pelo MCP
	nova := "> 21/12/2026 a 27/12/2026\n## Seg 21/12: depois\n- **Entregável:**\n  - [ ] algo\n"
	if _, msg := chamar(t, s, "salvar_plano", map[string]any{"nome": "semana-02", "markdown": nova}); msg != "" && strings.Contains(msg, "não deu") {
		t.Fatalf("salvar_plano: %s", msg)
	}
	if plano, msg := chamar(t, s, "ler_plano", map[string]any{}); plano["nome"] != "semana-02" || plano["markdown"] != nova {
		t.Fatalf("ler_plano: %v %s", plano, msg)
	}
	if _, msg := chamar(t, s, "salvar_plano", map[string]any{"nome": "semana-03", "markdown": "vazio"}); !strings.Contains(msg, "não deu") {
		t.Errorf("semana sem dias foi aceita: %q", msg)
	}

	atrasada, _ := chamar(t, s, "criar_tarefa", map[string]any{"titulo": "Renovar domínio", "prazo": "2026-12-10"})
	chamar(t, s, "criar_tarefa", map[string]any{"titulo": "Pagar IPVA", "prazo": "2026-12-22"})
	chamar(t, s, "criar_tarefa", map[string]any{"titulo": "Consulta", "prazo": "2027-02-01"})
	missao, _ := chamar(t, s, "criar_tarefa", map[string]any{"titulo": "Limpar a poeira", "chave": "k1"})
	de_novo, _ := chamar(t, s, "criar_tarefa", map[string]any{"titulo": "Limpar a poeira", "chave": "k1"})
	if missao["id"] != de_novo["id"] {
		t.Errorf("chave repetida duplicou: %v %v", missao, de_novo)
	}

	hoje, _ := chamar(t, s, "hoje", nil)
	if len(hoje["prazosAtrasados"].([]any)) != 1 || len(hoje["prazosProximos"].([]any)) != 1 || len(hoje["tarefas"].([]any)) != 1 {
		t.Fatalf("hoje: %v", hoje)
	}
	dia := hoje["diaDeEstudo"].(map[string]any)
	if dia["eHoje"] != true || len(dia["entregaveis"].([]any)) != 2 {
		t.Fatalf("dia: %v", dia)
	}

	if out, msg := chamar(t, s, "concluir", map[string]any{"id": missao["id"]}); out["status"] != "feita" {
		t.Fatalf("concluir: %v %s", out, msg)
	}
	if _, msg := chamar(t, s, "concluir", map[string]any{"id": missao["id"]}); !strings.Contains(msg, "não deu") {
		t.Errorf("concluir duas vezes: %q", msg)
	}
	if out, _ := chamar(t, s, "listar_tarefas", map[string]any{"filtro": "feitas_hoje"}); len(out["tarefas"].([]any)) != 1 {
		t.Errorf("feitas hoje: %v", out)
	}
	if out, _ := chamar(t, s, "listar_pendencias", map[string]any{"ate": "2027-12-31"}); len(out["tarefas"].([]any)) != 3 {
		t.Errorf("pendências: %v", out)
	}

	// estudo: pelo trecho do texto, pelo número; trecho ambíguo explica as opções
	if out, msg := chamar(t, s, "marcar_estudo", map[string]any{"item": "glossary"}); out["item"] != "GLOSSARY com os termos" {
		t.Errorf("marcar por trecho: %v %s", out, msg)
	}
	if _, msg := chamar(t, s, "marcar_estudo", map[string]any{"item": "o"}); !strings.Contains(msg, "1) README do projeto") {
		t.Errorf("ambíguo: %q", msg)
	}
	chamar(t, s, "registrar_habito", map[string]any{"nome": "ingles"})
	for range 2 { // a mesma chave não duplica a sessão
		chamar(t, s, "registrar_sessao_estudo", map[string]any{"minutos": 70, "repo": "projeto-estudo", "commits": 3, "chave": "sessao-1"})
	}
	hoje, _ = chamar(t, s, "hoje", nil)
	if hoje["minutosDeEstudoHoje"].(float64) != 70 || hoje["sequenciaIngles"].(float64) != 1 || hoje["sequenciaEstudo"].(float64) != 1 {
		t.Errorf("hoje depois: %v", hoje)
	}

	if _, err := a.svc.CreateHabit(t.Context(), board.Meta{Actor: events.Eduardo}, "Beber água"); err != nil {
		t.Fatal(err)
	}
	if h := hoje["habitos"].([]any); len(h) != 0 {
		t.Errorf("hábitos antes: %v", h)
	}
	hoje, _ = chamar(t, s, "hoje", nil)
	agua := hoje["habitos"].([]any)[0].(map[string]any)
	if out, msg := chamar(t, s, "registrar_habito", map[string]any{"nome": agua["nome"]}); out["sequencia"] != 1.0 {
		t.Errorf("hábito cadastrado: %v %s", out, msg)
	}
	chamar(t, s, "registrar_sessao_estudo", map[string]any{"minutos": 70, "repo": "projeto-estudo", "commits": 3})

	ativ, _ := chamar(t, s, "atividade_recente", map[string]any{"ator": "claude"})
	first := ativ["atividade"].([]any)[0].(map[string]any)
	if first["texto"] != "registrou 1h10 de estudo no projeto-estudo (3 commits)" {
		t.Errorf("atividade: %v", first)
	}

	// pedidos: nada muda até o Eduardo aprovar
	ped, msg := chamar(t, s, "mudar_prazo", map[string]any{"id": atrasada["id"], "prazo": "2026-12-28", "motivo": "o site estava fora"})
	if ped["status"] != "pendente" {
		t.Fatalf("pedido: %v %s", ped, msg)
	}
	tk, _ := a.svc.Task(t.Context(), atrasada["id"].(string))
	if *tk.Due != "2026-12-10" {
		t.Fatalf("prazo mudou sem aprovação: %s", *tk.Due)
	}
	if _, err := a.svc.DecideRequest(t.Context(), board.Meta{Actor: events.Eduardo}, ped["id"].(string), true); err != nil {
		t.Fatal(err)
	}
	tk, _ = a.svc.Task(t.Context(), atrasada["id"].(string))
	if *tk.Due != "2026-12-28" {
		t.Errorf("aprovado e não mudou: %s", *tk.Due)
	}
}

// Um hook chama a ferramenta com um POST só, sem abrir sessão.
func TestChamadaCrua(t *testing.T) {
	a := novoAmbiente(t)
	tok := a.token(events.Claude, "escrever")
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"registrar_sessao_estudo","arguments":{"minutos":45,"repo":"projeto-estudo","commits":2}}}`
	req, _ := http.NewRequest(http.MethodPost, a.url, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(out), "sessão de 45 min") {
		t.Fatalf("%d %s", res.StatusCode, out)
	}
}
