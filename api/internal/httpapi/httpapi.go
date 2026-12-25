// Package httpapi expõe o quadro por HTTP (JSON) para o front.
//
// Cada POST corresponde a um comando do domínio, que vira um evento. Quem altera um card ou
// uma tarefa manda a `version` que leu: se mudou no meio, a resposta é 409 com o estado atual.
// O cabeçalho Idempotency-Key, se vier, evita gravar duas vezes o mesmo pedido.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/eedumarquess/board-personal-project/internal/board"
	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/photos"
)

const maxBody = 64 << 10

type api struct {
	svc    *board.Service
	photos photos.Dir
}

// New monta as rotas da API.
func New(svc *board.Service, ph photos.Dir) http.Handler {
	a := &api{svc: svc, photos: ph}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/estado", a.state)
	mux.HandleFunc("POST /api/cards", a.createCard)
	mux.HandleFunc("POST /api/cards/{id}/{acao}", a.cardAction)
	mux.HandleFunc("POST /api/quadro/travar", a.lock)
	mux.HandleFunc("POST /api/tarefas", a.createTask)
	mux.HandleFunc("POST /api/tarefas/{id}/{acao}", a.taskAction)
	mux.HandleFunc("POST /api/habitos", a.createHabit)
	mux.HandleFunc("POST /api/habitos/{nome}", a.habit)
	mux.HandleFunc("POST /api/habitos/{nome}/{acao}", a.habitAction)
	mux.HandleFunc("POST /api/estudo", a.study)
	mux.HandleFunc("POST /api/preferencias/{chave}", a.preference)
	mux.HandleFunc("POST /api/foco", a.focus)
	mux.HandleFunc("POST /api/cadernos", a.createNotebook)
	mux.HandleFunc("POST /api/cadernos/{id}/{acao}", a.notebookAction)
	mux.HandleFunc("GET /api/cadernos/{id}/paginas", a.pages)
	mux.HandleFunc("GET /api/cadernos/{id}/paginas/{dia}", a.page)
	mux.HandleFunc("POST /api/cadernos/{id}/paginas/{dia}", a.savePage)
	mux.HandleFunc("GET /api/fotos/{nome}", a.photo)
	mux.HandleFunc("POST /api/pedidos/{id}/{acao}", a.decide)
	mux.HandleFunc("POST /api/atividade/{id}/desfazer", a.undo)
	return mux
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *api) state(w http.ResponseWriter, r *http.Request) {
	st, err := a.svc.State(r.Context())
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// ---------------------------------------------------------------- cards

type cardReq struct {
	Version int             `json:"version"`
	X       *int            `json:"x"`
	Y       *int            `json:"y"`
	Z       int             `json:"z"`
	W       int             `json:"w"`
	H       int             `json:"h"`
	R       float64         `json:"r"`
	Title   string          `json:"title"`
	Color   string          `json:"color"`
	Pinned  bool            `json:"pinned"`
	Content json.RawMessage `json:"content"`
}

func valueOf(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func (a *api) createCard(w http.ResponseWriter, r *http.Request) {
	var in board.NewCard
	if !decode(w, r, &in) {
		return
	}
	c, err := a.svc.CreateCard(r.Context(), meta(r), in)
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (a *api) cardAction(w http.ResponseWriter, r *http.Request) {
	var in cardReq
	if !decode(w, r, &in) {
		return
	}
	ctx, m, id := r.Context(), meta(r), r.PathValue("id")
	var (
		c   board.Card
		err error
	)
	switch r.PathValue("acao") {
	case "mover":
		c, err = a.svc.MoveCard(ctx, m, id, in.Version, valueOf(in.X), valueOf(in.Y), in.Z, in.R)
	case "redimensionar":
		c, err = a.svc.ResizeCard(ctx, m, id, in.Version, in.W, in.H, in.X, in.Y)
	case "elevar":
		c, err = a.svc.RaiseCard(ctx, m, id, in.Version)
	case "renomear":
		c, err = a.svc.RenameCard(ctx, m, id, in.Version, in.Title)
	case "cor":
		c, err = a.svc.RecolorCard(ctx, m, id, in.Version, in.Color)
	case "fixar":
		c, err = a.svc.PinCard(ctx, m, id, in.Version, in.Pinned)
	case "conteudo":
		c, err = a.svc.SetCardContent(ctx, m, id, in.Version, in.Content)
	case "restaurar":
		c, err = a.svc.RestoreCard(ctx, m, id, in.Version)
	case "apagar":
		if err = a.svc.RemoveCard(ctx, m, id, in.Version); err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.fail(w, r, err, func() (any, error) { return a.svc.Card(ctx, id) })
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *api) lock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Locked bool `json:"locked"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := a.svc.SetLocked(r.Context(), meta(r), in.Locked); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- tarefas

var taskActions = map[string]string{
	"concluir":  board.TaskCompleted,
	"reabrir":   board.TaskReopened,
	"descartar": board.TaskDiscarded,
	"restaurar": board.TaskRestored,
}

func (a *api) createTask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Due   string `json:"due"`
	}
	if !decode(w, r, &in) {
		return
	}
	t, err := a.svc.CreateTask(r.Context(), meta(r), in.Title, in.Due)
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (a *api) taskAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int    `json:"version"`
		Due     string `json:"due"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx, m, id, acao := r.Context(), meta(r), r.PathValue("id"), r.PathValue("acao")
	var (
		t   board.Task
		err error
	)
	if acao == "prazo" {
		t, err = a.svc.ChangeDeadline(ctx, m, id, in.Version, in.Due)
	} else if typ, ok := taskActions[acao]; ok {
		t, err = a.svc.ChangeTask(ctx, m, id, in.Version, typ)
	} else {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.fail(w, r, err, func() (any, error) { return a.svc.Task(ctx, id) })
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// ---------------------------------------------------------------- hábitos, estudo, foco, fotos

func (a *api) habit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Day    string `json:"day"`
		Logged bool   `json:"logged"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := a.svc.LogHabit(r.Context(), meta(r), r.PathValue("nome"), in.Day, in.Logged); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) study(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Week    string `json:"week"`
		Day     string `json:"day"`
		Item    string `json:"item"`
		Checked bool   `json:"checked"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := a.svc.CheckStudy(r.Context(), meta(r), in.Week, in.Day, in.Item, in.Checked); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) createHabit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, err := a.svc.CreateHabit(r.Context(), meta(r), in.Name)
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (a *api) habitAction(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	archived := map[string]*bool{"arquivar": ptr(true), "restaurar": ptr(false)}[r.PathValue("acao")]
	if archived == nil {
		http.NotFound(w, r)
		return
	}
	if err := a.svc.ArchiveHabit(r.Context(), meta(r), r.PathValue("nome"), *archived); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) preference(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value string `json:"value"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := a.svc.SetPreference(r.Context(), r.PathValue("chave"), in.Value); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) focus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Minutes int `json:"minutes"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := a.svc.FocusDone(r.Context(), meta(r), in.Minutes); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- cadernos

type notebookReq struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func (a *api) createNotebook(w http.ResponseWriter, r *http.Request) {
	var in notebookReq
	if !decode(w, r, &in) {
		return
	}
	n, err := a.svc.CreateNotebook(r.Context(), in.Name, in.Color)
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (a *api) notebookAction(w http.ResponseWriter, r *http.Request) {
	var in notebookReq
	if !decode(w, r, &in) {
		return
	}
	var err error
	switch id := r.PathValue("id"); r.PathValue("acao") {
	case "editar":
		err = a.svc.EditNotebook(r.Context(), id, in.Name, in.Color)
	case "guardar":
		err = a.svc.ArchiveNotebook(r.Context(), id, true)
	case "restaurar":
		err = a.svc.ArchiveNotebook(r.Context(), id, false)
	case "excluir":
		err = a.svc.DeleteNotebook(r.Context(), id, in.Name)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) pages(w http.ResponseWriter, r *http.Request) {
	days, err := a.svc.Pages(r.Context(), r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, days)
}

func (a *api) page(w http.ResponseWriter, r *http.Request) {
	page, err := a.svc.Page(r.Context(), r.PathValue("id"), r.PathValue("dia"))
	if err != nil {
		a.fail(w, r, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *api) savePage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int    `json:"version"`
		Content string `json:"content"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx, id, day := r.Context(), r.PathValue("id"), r.PathValue("dia")
	page, err := a.svc.SavePage(ctx, id, day, in.Version, in.Content)
	if err != nil {
		a.fail(w, r, err, func() (any, error) { return a.svc.Page(ctx, id, day) })
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// ---------------------------------------------------------------- pedidos e desfazer (fase 3)

func (a *api) decide(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	approve := map[string]*bool{"aprovar": ptr(true), "negar": ptr(false)}[r.PathValue("acao")]
	if approve == nil {
		http.NotFound(w, r)
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	req, err := a.svc.DecideRequest(ctx, meta(r), id, *approve)
	if err != nil {
		a.fail(w, r, err, func() (any, error) { return a.svc.Request(ctx, id) })
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (a *api) undo(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	if err := a.svc.Undo(r.Context(), meta(r), r.PathValue("id")); err != nil {
		a.fail(w, r, err, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func ptr[T any](v T) *T { return &v }

func (a *api) photo(w http.ResponseWriter, r *http.Request) {
	path, ok := a.photos.Path(r.PathValue("nome"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, path)
}

// ---------------------------------------------------------------- utilidades

// meta: na fase 1 todo pedido é do Eduardo; os tokens por agente chegam na fase 3 (ADR 0008).
func meta(r *http.Request) board.Meta {
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 100 {
		key = key[:100]
	}
	return board.Meta{Actor: events.Eduardo, Key: key}
}

// decode lê o corpo JSON. Exigir application/json também barra formulários de outro site (CSRF):
// o navegador não manda esse tipo para outra origem sem uma pré-checagem que a API não aceita.
func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, errBody{Erro: "envie Content-Type: application/json"})
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errBody{Erro: "JSON inválido: " + err.Error()})
		return false
	}
	return true
}

type errBody struct {
	Erro  string `json:"erro"`
	Atual any    `json:"atual,omitempty"`
}

// fail traduz o erro do domínio em status HTTP. Em conflito, current devolve o estado atual
// para a tela se acertar sem recarregar tudo.
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error, current func() (any, error)) {
	switch {
	case errors.Is(err, board.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody{Erro: err.Error()})
	case errors.Is(err, board.ErrInvalid), errors.Is(err, events.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, errBody{Erro: err.Error()})
	case errors.Is(err, events.ErrConflict), errors.Is(err, board.ErrTransition):
		body := errBody{Erro: err.Error()}
		if current != nil {
			if cur, cerr := current(); cerr == nil {
				body.Atual = cur
			}
		}
		writeJSON(w, http.StatusConflict, body)
	case errors.Is(err, events.ErrKeyReused):
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Erro: err.Error()})
	default:
		slog.Error("pedido falhou", "metodo", r.Method, "caminho", r.URL.Path, "erro", err)
		writeJSON(w, http.StatusInternalServerError, errBody{Erro: "erro interno"})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("escrever resposta", "erro", err)
	}
}
