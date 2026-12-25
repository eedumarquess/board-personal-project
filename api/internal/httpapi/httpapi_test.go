package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eedumarquess/board-personal-project/internal/board"
	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/photos"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

func servidor(t *testing.T) (http.Handler, string) {
	t.Helper()
	store, err := events.Open(t.Context(), filepath.Join(t.TempDir(), "b.db"), board.Project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := views.Migrate(t.Context(), store.DB()); err != nil {
		t.Fatal(err)
	}
	fotos := t.TempDir()
	if err := os.WriteFile(filepath.Join(fotos, "gato.webp"), []byte("RIFFwebp"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := board.New(store, board.Options{Now: func() time.Time { return time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC) }})
	plano := "> 14/12/2026 a 20/12/2026\n## Sex 18/12: hoje\n- **Entregável:**\n  - [ ] README\n"
	if err := svc.SaveStudyDoc(t.Context(), board.Meta{Actor: events.Sistema}, "semana-01", plano); err != nil {
		t.Fatal(err)
	}
	return New(svc, photos.Dir(fotos)), fotos
}

type resposta struct {
	*httptest.ResponseRecorder
}

func (r resposta) json(t *testing.T, into any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), into); err != nil {
		t.Fatalf("corpo %q: %v", r.Body.String(), err)
	}
}

func pedir(h http.Handler, method, path, body string, headers ...string) resposta {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return resposta{rec}
}

func TestRotasBasicas(t *testing.T) {
	h, _ := servidor(t)
	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"health", http.MethodGet, "/api/health", "", http.StatusOK},
		{"health só GET", http.MethodPost, "/api/health", "", http.StatusMethodNotAllowed},
		{"rota desconhecida", http.MethodGet, "/api/nada", "", http.StatusNotFound},
		{"estado", http.MethodGet, "/api/estado", "", http.StatusOK},
		{"ação de card desconhecida", http.MethodPost, "/api/cards/x/voar", "{}", http.StatusNotFound},
		{"card que não existe", http.MethodPost, "/api/cards/x/mover", `{"version":1,"x":1,"y":1}`, http.StatusNotFound},
		{"JSON quebrado", http.MethodPost, "/api/tarefas", `{"title":`, http.StatusBadRequest},
		{"campo desconhecido", http.MethodPost, "/api/tarefas", `{"titulo":"x"}`, http.StatusBadRequest},
		{"tarefa sem título", http.MethodPost, "/api/tarefas", `{"title":""}`, http.StatusBadRequest},
		{"foto que não existe", http.MethodGet, "/api/fotos/nada.webp", "", http.StatusNotFound},
		{"ação de pedido desconhecida", http.MethodPost, "/api/pedidos/x/apagar", "{}", http.StatusNotFound},
		{"pedido que não existe", http.MethodPost, "/api/pedidos/x/aprovar", "{}", http.StatusNotFound},
		{"desfazer evento que não existe", http.MethodPost, "/api/atividade/x/desfazer", "{}", http.StatusNotFound},
		{"hábito sem nome", http.MethodPost, "/api/habitos", `{"name":" "}`, http.StatusBadRequest},
		{"hábito que não existe", http.MethodPost, "/api/habitos/nada/arquivar", "{}", http.StatusNotFound},
		{"ação de hábito desconhecida", http.MethodPost, "/api/habitos/ingles/voar", "{}", http.StatusNotFound},
		{"foto fora da pasta", http.MethodGet, "/api/fotos/..%2Fb.db", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pedir(h, tt.method, tt.path, tt.body).Code; got != tt.want {
				t.Errorf("status = %d, quero %d", got, tt.want)
			}
		})
	}
}

func TestSoAceitaJSON(t *testing.T) {
	h, _ := servidor(t)
	// formulário de outro site (CSRF) chega como text/plain ou form: recusado
	r := pedir(h, http.MethodPost, "/api/tarefas", `{"title":"x"}`, "Content-Type", "text/plain")
	if r.Code != http.StatusUnsupportedMediaType {
		t.Errorf("status = %d, quero 415", r.Code)
	}
}

func TestFluxoDoCard(t *testing.T) {
	h, _ := servidor(t)
	r := pedir(h, http.MethodPost, "/api/cards", `{"type":"nota","x":10,"y":20}`)
	if r.Code != http.StatusCreated {
		t.Fatalf("criar: %d %s", r.Code, r.Body)
	}
	var c board.Card
	r.json(t, &c)

	r = pedir(h, http.MethodPost, "/api/cards/"+c.ID+"/mover", `{"version":1,"x":50,"y":60,"z":2}`)
	if r.Code != http.StatusOK {
		t.Fatalf("mover: %d %s", r.Code, r.Body)
	}

	// outra aba ainda com a versão 1: conflito, com o card atual para a tela se acertar
	r = pedir(h, http.MethodPost, "/api/cards/"+c.ID+"/redimensionar", `{"version":1,"w":300,"h":300}`)
	if r.Code != http.StatusConflict {
		t.Fatalf("conflito: %d %s", r.Code, r.Body)
	}
	var conflito struct {
		Erro  string     `json:"erro"`
		Atual board.Card `json:"atual"`
	}
	r.json(t, &conflito)
	if conflito.Atual.Version != 2 || conflito.Atual.X != 50 {
		t.Errorf("atual: %+v", conflito.Atual)
	}

	r = pedir(h, http.MethodPost, "/api/cards/"+c.ID+"/redimensionar", `{"version":2,"x":20,"y":40,"w":300,"h":300}`)
	r.json(t, &c)
	if c.X != 20 || c.Y != 40 || c.W != 300 || c.Version != 3 {
		t.Fatalf("redimensionar pelo canto: %d %s", r.Code, r.Body)
	}

	if r = pedir(h, http.MethodPost, "/api/cards/"+c.ID+"/apagar", `{"version":3}`); r.Code != http.StatusNoContent {
		t.Fatalf("apagar: %d %s", r.Code, r.Body)
	}
	if r = pedir(h, http.MethodPost, "/api/cards/"+c.ID+"/restaurar", `{"version":4}`); r.Code != http.StatusOK {
		t.Fatalf("restaurar: %d %s", r.Code, r.Body)
	}
}

func TestTarefaComIdempotencia(t *testing.T) {
	h, _ := servidor(t)
	var a, b board.Task
	pedir(h, http.MethodPost, "/api/tarefas", `{"title":"Pagar boleto","due":"2026-12-20"}`, "Idempotency-Key", "k1").json(t, &a)
	pedir(h, http.MethodPost, "/api/tarefas", `{"title":"Pagar boleto","due":"2026-12-20"}`, "Idempotency-Key", "k1").json(t, &b)
	if a.ID == "" || a.ID != b.ID {
		t.Fatalf("reenvio duplicou: %q %q", a.ID, b.ID)
	}
	if r := pedir(h, http.MethodPost, "/api/tarefas", `{"title":"Outra"}`, "Idempotency-Key", "k1"); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("chave reusada: %d", r.Code)
	}
	if r := pedir(h, http.MethodPost, "/api/tarefas/"+a.ID+"/concluir", `{"version":1}`); r.Code != http.StatusOK {
		t.Fatalf("concluir: %d %s", r.Code, r.Body)
	}
	if r := pedir(h, http.MethodPost, "/api/tarefas/"+a.ID+"/concluir", `{"version":2}`); r.Code != http.StatusConflict {
		t.Errorf("concluir de novo: %d", r.Code)
	}

	var st board.State
	pedir(h, http.MethodGet, "/api/estado", "").json(t, &st)
	if st.XP != board.XPTask || len(st.Tasks) != 1 || st.Tasks[0].Status != "feita" {
		t.Errorf("estado: xp=%d tarefas=%+v", st.XP, st.Tasks)
	}
}

func TestHabitoFocoEstudoTrava(t *testing.T) {
	h, _ := servidor(t)
	for path, body := range map[string]string{
		"/api/habitos/ingles": `{"logged":true}`,
		"/api/foco":           `{"minutes":25}`,
		"/api/quadro/travar":  `{"locked":true}`,
		"/api/estudo":         `{"week":"semana-01","day":"2026-12-18","item":"README","checked":true}`,
	} {
		if r := pedir(h, http.MethodPost, path, body); r.Code != http.StatusNoContent {
			t.Errorf("%s: %d %s", path, r.Code, r.Body)
		}
	}
	if r := pedir(h, http.MethodPost, "/api/preferencias/gatos", `{"value":"0"}`); r.Code != http.StatusNoContent {
		t.Errorf("preferência: %d %s", r.Code, r.Body)
	}
	var st board.State
	pedir(h, http.MethodGet, "/api/estado", "").json(t, &st)
	if st.Prefs["gatos"] != "0" || !st.Study.Items[0].Done {
		t.Errorf("preferência ou estudo: %v %+v", st.Prefs, st.Study)
	}
	if !st.English.DoneToday || !st.Locked || st.XP != board.XPHabit+25+board.XPStudy {
		t.Errorf("estado: %+v", st)
	}
	if r := pedir(h, http.MethodPost, "/api/foco", `{"minutes":0}`); r.Code != http.StatusBadRequest {
		t.Errorf("foco inválido: %d", r.Code)
	}
}

func TestHabitoCadastrado(t *testing.T) {
	h, _ := servidor(t)
	r := pedir(h, http.MethodPost, "/api/habitos", `{"name":"Beber água"}`)
	var criado struct{ ID string }
	r.json(t, &criado)
	if r.Code != http.StatusCreated || criado.ID != "beber-agua" {
		t.Fatalf("criar: %d %s", r.Code, r.Body)
	}
	pedir(h, http.MethodPost, "/api/habitos/beber-agua", `{"day":"2026-12-17","logged":true}`)
	var st board.State
	pedir(h, http.MethodGet, "/api/estado", "").json(t, &st)
	if len(st.Habits) != 1 || st.Habits[0].Streak != 1 || st.Habits[0].DoneToday {
		t.Errorf("hábitos: %+v", st.Habits)
	}
	if r = pedir(h, http.MethodPost, "/api/habitos/beber-agua/arquivar", `{}`); r.Code != http.StatusNoContent {
		t.Errorf("arquivar: %d %s", r.Code, r.Body)
	}
}

func TestFoto(t *testing.T) {
	h, _ := servidor(t)
	r := pedir(h, http.MethodGet, "/api/fotos/gato.webp", "")
	if r.Code != http.StatusOK || r.Body.String() != "RIFFwebp" || !strings.Contains(r.Header().Get("Cache-Control"), "private") {
		t.Errorf("foto: %d %q %v", r.Code, r.Body, r.Header())
	}
}

func TestCadernos(t *testing.T) {
	h, _ := servidor(t)
	var page board.Page
	pedir(h, "GET", "/api/cadernos/diario/paginas/2026-12-18", "").json(t, &page)
	if page.Version != 0 {
		t.Errorf("página nova: %+v", page)
	}
	if r := pedir(h, "POST", "/api/cadernos/diario/paginas/2026-12-18", `{"version":0,"content":"Dia bom"}`); r.Code != http.StatusOK {
		t.Fatalf("salvar: %d %s", r.Code, r.Body)
	}
	var conflito struct{ Atual board.Page }
	r := pedir(h, "POST", "/api/cadernos/diario/paginas/2026-12-18", `{"version":0,"content":"outra aba"}`)
	r.json(t, &conflito)
	if r.Code != http.StatusConflict || conflito.Atual.Content != "Dia bom" || conflito.Atual.Version != 1 {
		t.Errorf("conflito: %d %+v", r.Code, conflito)
	}
	var days []board.PageDay
	pedir(h, "GET", "/api/cadernos/diario/paginas", "").json(t, &days)
	if len(days) != 1 || days[0].Preview != "Dia bom" {
		t.Errorf("índice: %+v", days)
	}
	var novo board.Notebook
	pedir(h, "POST", "/api/cadernos", `{"name":"Ideias","color":"#8a3346"}`).json(t, &novo)
	if r := pedir(h, "POST", "/api/cadernos/"+novo.ID+"/guardar", `{}`); r.Code != http.StatusNoContent {
		t.Errorf("guardar: %d", r.Code)
	}
	if r := pedir(h, "GET", "/api/cadernos/nada/paginas", ""); r.Code != http.StatusNotFound {
		t.Errorf("caderno que não existe: %d", r.Code)
	}
	if r := pedir(h, "POST", "/api/cadernos/diario/paginas/2026-12-19", `{"version":0,"content":"amanhã"}`); r.Code != http.StatusBadRequest {
		t.Errorf("dia que não chegou: %d", r.Code)
	}
}
