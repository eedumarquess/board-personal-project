package board

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/photos"
	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

var (
	// ErrNotFound: o card ou a tarefa não existe (ou o card foi apagado).
	ErrNotFound = errors.New("não encontrado")
	// ErrInvalid: o pedido está mal formado.
	ErrInvalid = errors.New("pedido inválido")
	// ErrTransition: a mudança não vale no estado atual (ex.: concluir o que já está feito).
	ErrTransition = errors.New("mudança de estado inválida")
)

// Meta diz quem pede e, opcionalmente, a chave de idempotência do pedido.
type Meta struct {
	Actor events.Actor
	Key   string
}

// Service executa os comandos do quadro e monta o estado para a tela.
type Service struct {
	store  *events.Store
	q      *views.Queries
	loc    *time.Location
	now    func() time.Time
	study  study.Source // nil desliga o card de estudo
	photos photos.Dir

	nudge  chan struct{} // acorda o sincronizador do plano
	syncMu sync.Mutex
	reqMu  sync.Mutex // decidir pedidos, um de cada vez
}

// Options configura o serviço.
type Options struct {
	Location *time.Location // fuso do "hoje"; padrão America/Sao_Paulo
	Now      func() time.Time
	Study    study.Source // de onde vem o plano (pasta ou GitHub); nil desliga o card de estudo
	Photos   photos.Dir
}

// New cria o serviço sobre um Store aberto com o projetor Project.
func New(store *events.Store, opt Options) *Service {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Location == nil {
		opt.Location = time.UTC
	}
	return &Service{store: store, q: views.New(store.DB()), loc: opt.Location, now: opt.Now,
		study: opt.Study, photos: opt.Photos, nudge: make(chan struct{}, 1)}
}

// ---------------------------------------------------------------- cards

// CardTypes são os tipos de card do quadro, com tamanho, cor e nome padrão.
var CardTypes = map[string]struct {
	Name    string
	W, H    int
	Color   string
	Content string
}{
	"missoes": {"Missões", 330, 330, "#f4e9d0", `{}`},
	"prazos":  {"Prazos", 340, 340, "#f4e9d0", `{}`},
	"nota":    {"Post-it", 220, 190, "#fff3a3", `{"text":""}`},
	"foto":    {"Polaroid", 230, 300, "#ffffff", `{"photo":0,"caption":""}`},
	"estudo":  {"Estudo de hoje", 400, 475, "#f4e9d0", `{}`},
	"ingles":  {"Inglês", 320, 265, "#d4f4cf", `{}`},
	"foco":    {"Foco", 270, 235, "#ffd6de", `{"minutes":25}`},
	"agentes": {"Agentes", 340, 310, "#cfe8ff", `{}`},
}

const (
	minW, minH = 180, 130
	maxSide    = 4000
	maxCoord   = 200_000
	maxTitle   = 60
	maxContent = 8 << 10
)

var reColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Card é um card como a tela vê.
type Card struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	X       int             `json:"x"`
	Y       int             `json:"y"`
	W       int             `json:"w"`
	H       int             `json:"h"`
	Z       int             `json:"z"`
	R       float64         `json:"r"`
	Color   string          `json:"color"`
	Title   string          `json:"title"`
	Pinned  bool            `json:"pinned"`
	Content json.RawMessage `json:"content"`
	Version int             `json:"version"`
}

// NewCard é o pedido de criação. Campos zerados recebem o padrão do tipo.
type NewCard struct {
	Type    string          `json:"type"`
	X       int             `json:"x"`
	Y       int             `json:"y"`
	W       int             `json:"w"`
	H       int             `json:"h"`
	R       float64         `json:"r"`
	Color   string          `json:"color"`
	Title   string          `json:"title"`
	Content json.RawMessage `json:"content"`
}

func toCard(c views.Card) Card {
	return Card{ID: c.ID, Type: c.Type, X: int(c.X), Y: int(c.Y), W: int(c.W), H: int(c.H), Z: int(c.Z), R: c.R,
		Color: c.Color, Title: c.Title, Pinned: c.Pinned == 1, Content: json.RawMessage(c.Content), Version: int(c.Version)}
}

// CreateCard põe um card novo no topo do quadro.
func (s *Service) CreateCard(ctx context.Context, m Meta, in NewCard) (Card, error) {
	def, ok := CardTypes[in.Type]
	if !ok {
		return Card{}, fmt.Errorf("%w: tipo de card desconhecido %q", ErrInvalid, in.Type)
	}
	if in.W == 0 {
		in.W = def.W
	}
	if in.H == 0 {
		in.H = def.H
	}
	if in.Color == "" {
		in.Color = def.Color
	}
	if in.Title == "" {
		in.Title = def.Name
	}
	if len(in.Content) == 0 {
		in.Content = json.RawMessage(def.Content)
	}
	if err := checkGeometry(in.X, in.Y, in.W, in.H); err != nil {
		return Card{}, err
	}
	if err := checkLook(in.Color, in.Title); err != nil {
		return Card{}, err
	}
	content, err := checkContent(in.Content)
	if err != nil {
		return Card{}, err
	}
	z, err := s.q.MaxZ(ctx)
	if err != nil {
		return Card{}, err
	}
	id := newID(m)
	p := cardCreated{Type: in.Type, X: in.X, Y: in.Y, W: in.W, H: in.H, Z: int(z) + 1, R: clampTilt(in.R),
		Color: in.Color, Title: in.Title, Content: content}
	if _, err := s.append(ctx, m, cardStream(id), 0, CardCreated, p); err != nil {
		return Card{}, err
	}
	return s.Card(ctx, id)
}

// Card devolve um card que não foi apagado.
func (s *Service) Card(ctx context.Context, id string) (Card, error) {
	c, err := s.q.GetCard(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && c.Removed == 1) {
		return Card{}, ErrNotFound
	}
	if err != nil {
		return Card{}, err
	}
	return toCard(c), nil
}

func (s *Service) cardEvent(ctx context.Context, m Meta, id string, version int, typ string, payload any) (Card, error) {
	if _, err := s.Card(ctx, id); err != nil {
		return Card{}, err
	}
	if _, err := s.append(ctx, m, cardStream(id), version, typ, payload); err != nil {
		return Card{}, err
	}
	return s.Card(ctx, id)
}

// MoveCard grava a posição final de um arrasto.
func (s *Service) MoveCard(ctx context.Context, m Meta, id string, version, x, y, z int, r float64) (Card, error) {
	if err := checkGeometry(x, y, minW, minH); err != nil {
		return Card{}, err
	}
	return s.cardEvent(ctx, m, id, version, CardMoved, cardMoved{X: x, Y: y, Z: z, R: clampTilt(r)})
}

// ResizeCard grava o tamanho final.
func (s *Service) ResizeCard(ctx context.Context, m Meta, id string, version, w, h int) (Card, error) {
	if err := checkGeometry(0, 0, w, h); err != nil {
		return Card{}, err
	}
	return s.cardEvent(ctx, m, id, version, CardResized, cardResized{W: w, H: h})
}

// RaiseCard traz o card para a frente.
func (s *Service) RaiseCard(ctx context.Context, m Meta, id string, version int) (Card, error) {
	z, err := s.q.MaxZ(ctx)
	if err != nil {
		return Card{}, err
	}
	return s.cardEvent(ctx, m, id, version, CardRaised, cardRaised{Z: int(z) + 1})
}

// RenameCard troca o título.
func (s *Service) RenameCard(ctx context.Context, m Meta, id string, version int, title string) (Card, error) {
	title = strings.TrimSpace(title)
	if err := checkLook("#000000", title); err != nil {
		return Card{}, err
	}
	return s.cardEvent(ctx, m, id, version, CardRenamed, cardRenamed{Title: title})
}

// RecolorCard troca a cor.
func (s *Service) RecolorCard(ctx context.Context, m Meta, id string, version int, color string) (Card, error) {
	if err := checkLook(color, "x"); err != nil {
		return Card{}, err
	}
	return s.cardEvent(ctx, m, id, version, CardRecolored, cardRecolored{Color: strings.ToLower(color)})
}

// PinCard fixa ou solta o card no lugar.
func (s *Service) PinCard(ctx context.Context, m Meta, id string, version int, pinned bool) (Card, error) {
	return s.cardEvent(ctx, m, id, version, CardPinned, cardPinned{Pinned: pinned})
}

// SetCardContent troca o conteúdo livre (texto do post-it, foto e legenda, minutos do foco).
func (s *Service) SetCardContent(ctx context.Context, m Meta, id string, version int, content json.RawMessage) (Card, error) {
	c, err := checkContent(content)
	if err != nil {
		return Card{}, err
	}
	return s.cardEvent(ctx, m, id, version, CardContentChanged, cardContentChanged{Content: c})
}

// RemoveCard tira o card do quadro (o histórico fica; RestoreCard desfaz).
func (s *Service) RemoveCard(ctx context.Context, m Meta, id string, version int) error {
	if _, err := s.Card(ctx, id); err != nil {
		return err
	}
	_, err := s.append(ctx, m, cardStream(id), version, CardRemoved, empty{})
	return err
}

// RestoreCard traz de volta um card apagado.
func (s *Service) RestoreCard(ctx context.Context, m Meta, id string, version int) (Card, error) {
	c, err := s.q.GetCard(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Card{}, ErrNotFound
	}
	if err != nil {
		return Card{}, err
	}
	if c.Removed == 0 {
		return Card{}, fmt.Errorf("%w: o card não está apagado", ErrTransition)
	}
	if _, err := s.append(ctx, m, cardStream(id), version, CardRestored, empty{}); err != nil {
		return Card{}, err
	}
	return s.Card(ctx, id)
}

// SetLocked trava ou destrava todos os cards.
func (s *Service) SetLocked(ctx context.Context, m Meta, locked bool) error {
	return s.appendLatest(ctx, m, boardStream, func() (string, any, bool, error) {
		return BoardLocked, boardLocked{Locked: locked}, true, nil
	})
}

// ---------------------------------------------------------------- tarefas

// Task é uma tarefa (sem prazo: missão; com prazo: pendência).
type Task struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Due     *string `json:"due"`
	Status  string  `json:"status"`
	DoneAt  *string `json:"doneAt"`
	Version int     `json:"version"`
}

func toTask(t views.Task) Task {
	out := Task{ID: t.ID, Title: t.Title, Status: t.Status, Version: int(t.Version)}
	if t.Due.Valid {
		out.Due = &t.Due.String
	}
	if t.DoneAt.Valid {
		out.DoneAt = &t.DoneAt.String
	}
	return out
}

// CreateTask cria uma missão (due vazio) ou uma pendência (due AAAA-MM-DD).
func (s *Service) CreateTask(ctx context.Context, m Meta, title, due string) (Task, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return Task{}, fmt.Errorf("%w: título da tarefa vazio ou com mais de 200 caracteres", ErrInvalid)
	}
	if err := checkDay(due, true); err != nil {
		return Task{}, err
	}
	id := newID(m)
	if _, err := s.append(ctx, m, taskStream(id), 0, TaskCreated, taskCreated{Title: title, Due: due}); err != nil {
		return Task{}, err
	}
	return s.Task(ctx, id)
}

// Task devolve uma tarefa.
func (s *Service) Task(ctx context.Context, id string) (Task, error) {
	t, err := s.q.GetTask(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, err
	}
	return toTask(t), nil
}

// Transições permitidas: de que status cada evento pode sair.
var taskFrom = map[string][]string{
	TaskCompleted:   {"aberta"},
	TaskReopened:    {"feita"},
	TaskDiscarded:   {"aberta", "feita"},
	TaskRestored:    {"descartada"},
	DeadlineChanged: {"aberta"},
}

// ChangeTask aplica concluir, reabrir, descartar ou restaurar.
func (s *Service) ChangeTask(ctx context.Context, m Meta, id string, version int, typ string) (Task, error) {
	return s.taskEvent(ctx, m, id, version, typ, empty{})
}

// ChangeDeadline muda o prazo de uma pendência aberta.
func (s *Service) ChangeDeadline(ctx context.Context, m Meta, id string, version int, due string) (Task, error) {
	if err := checkDay(due, false); err != nil {
		return Task{}, err
	}
	return s.taskEvent(ctx, m, id, version, DeadlineChanged, deadlineChanged{Due: due})
}

func (s *Service) taskEvent(ctx context.Context, m Meta, id string, version int, typ string, payload any) (Task, error) {
	from, ok := taskFrom[typ]
	if !ok {
		return Task{}, fmt.Errorf("%w: ação desconhecida", ErrInvalid)
	}
	t, err := s.Task(ctx, id)
	if err != nil {
		return Task{}, err
	}
	if !contains(from, t.Status) {
		return Task{}, fmt.Errorf("%w: a tarefa está %s", ErrTransition, t.Status)
	}
	if _, err := s.append(ctx, m, taskStream(id), version, typ, payload); err != nil {
		return Task{}, err
	}
	return s.Task(ctx, id)
}

// ---------------------------------------------------------------- hábitos, estudo, foco

var reHabit = regexp.MustCompile(`^[a-z0-9-]{1,30}$`)

// LogHabit registra o hábito num dia (vazio = hoje). Registrar de novo o mesmo dia não faz nada.
func (s *Service) LogHabit(ctx context.Context, m Meta, habit, day string, logged bool) error {
	if !reHabit.MatchString(habit) {
		return fmt.Errorf("%w: nome de hábito inválido", ErrInvalid)
	}
	if day == "" {
		day = s.today()
	}
	if err := checkDay(day, false); err != nil {
		return err
	}
	return s.appendLatest(ctx, m, habitStream(habit), func() (string, any, bool, error) {
		n, err := s.q.HasHabitDay(ctx, views.HasHabitDayParams{Habit: habit, Day: day})
		if err != nil {
			return "", nil, false, err
		}
		if (n > 0) == logged {
			return "", nil, false, nil // já está como pedido
		}
		typ := HabitLogged
		if !logged {
			typ = HabitUnlogged
		}
		return typ, habitDay{Day: day}, true, nil
	})
}

// CheckStudy marca ou desmarca um entregável do dia de estudo.
func (s *Service) CheckStudy(ctx context.Context, m Meta, week, day, item string, checked bool) error {
	item = strings.TrimSpace(item)
	if !regexp.MustCompile(`^semana-\d{2,3}$`).MatchString(week) || item == "" || len(item) > 500 {
		return fmt.Errorf("%w: semana ou item inválido", ErrInvalid)
	}
	if err := checkDay(day, false); err != nil {
		return err
	}
	err := s.appendLatest(ctx, m, studyStream(week), func() (string, any, bool, error) {
		cur, known, err := s.studyChecked(ctx, week, day, item)
		if err != nil {
			return "", nil, false, err
		}
		if known && cur == checked {
			return "", nil, false, nil // já está como pedido
		}
		typ := StudyItemChecked
		if !checked {
			typ = StudyItemUnchecked
		}
		return typ, studyItem{Day: day, Item: item}, true, nil
	})
	if err == nil {
		s.Nudge()
	}
	return err
}

// FocusDone registra um bloco de foco terminado.
func (s *Service) FocusDone(ctx context.Context, m Meta, minutes int) error {
	if minutes < 5 || minutes > 180 {
		return fmt.Errorf("%w: minutos entre 5 e 180", ErrInvalid)
	}
	return s.appendLatest(ctx, m, focusStream, func() (string, any, bool, error) {
		return FocusCompleted, focusCompleted{Minutes: minutes}, true, nil
	})
}

// ---------------------------------------------------------------- quadro inicial

// defaultLayout é a disposição do mockup aprovado, sem dados pessoais.
var defaultLayout = []struct {
	Type string
	X, Y int
	R    float64
}{
	{"estudo", 40, 40, -0.6}, {"missoes", 470, 50, 0.8}, {"prazos", 830, 40, -0.8}, {"foto", 1205, 50, 3},
	{"ingles", 475, 420, -1}, {"foco", 830, 385, 1.2}, {"agentes", 1130, 400, -0.5}, {"nota", 50, 545, -2.5},
}

// EnsureBoard monta o quadro padrão na primeira vez (ator: sistema). Seguro para rodar a cada início.
func (s *Service) EnsureBoard(ctx context.Context) error {
	n, err := s.q.CountCards(ctx)
	if err != nil || n > 0 {
		return err
	}
	for _, l := range defaultLayout {
		m := Meta{Actor: events.Sistema, Key: "quadro-inicial-" + l.Type}
		if _, err := s.CreateCard(ctx, m, NewCard{Type: l.Type, X: l.X, Y: l.Y, R: l.R}); err != nil {
			return fmt.Errorf("quadro inicial (%s): %w", l.Type, err)
		}
	}
	return nil
}

// ---------------------------------------------------------------- gravação

func (s *Service) append(ctx context.Context, m Meta, stream string, version int, typ string, payload any) (events.Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return events.Event{}, err
	}
	actor := m.Actor
	if actor == "" {
		actor = events.Eduardo
	}
	return s.store.Append(ctx, version, events.NewEvent{
		Stream: stream, Type: typ, Payload: raw, Actor: actor, IdempotencyKey: m.Key,
	})
}

// appendLatest grava no fim de um stream que ninguém edita "por versão" (hábito, estudo, foco).
// decide lê o estado e diz o que gravar (ou write=false para não gravar nada); em conflito, tenta de novo.
func (s *Service) appendLatest(ctx context.Context, m Meta, stream string, decide func() (typ string, payload any, write bool, err error)) error {
	for range 5 {
		version, err := s.store.Version(ctx, stream)
		if err != nil {
			return err
		}
		typ, payload, write, err := decide()
		if err != nil || !write {
			return err
		}
		_, err = s.append(ctx, m, stream, version, typ, payload)
		if !errors.Is(err, events.ErrConflict) {
			return err
		}
	}
	return fmt.Errorf("%s: %w depois de 5 tentativas", stream, events.ErrConflict)
}

// newID gera o ID de um card ou tarefa novos. Com chave de idempotência, o ID sai da chave:
// assim o reenvio cai no mesmo stream e o store devolve o evento já gravado.
func newID(m Meta) string {
	if m.Key == "" {
		return ulid.Make().String()
	}
	sum := sha256.Sum256([]byte(string(m.Actor) + "\x00" + m.Key))
	return "k" + hex.EncodeToString(sum[:])[:25]
}

// ---------------------------------------------------------------- validação

func checkGeometry(x, y, w, h int) error {
	if x < -maxCoord || x > maxCoord || y < -maxCoord || y > maxCoord {
		return fmt.Errorf("%w: posição fora do quadro", ErrInvalid)
	}
	if w < minW || h < minH || w > maxSide || h > maxSide {
		return fmt.Errorf("%w: tamanho entre %dx%d e %dx%d", ErrInvalid, minW, minH, maxSide, maxSide)
	}
	return nil
}

func checkLook(color, title string) error {
	if !reColor.MatchString(color) {
		return fmt.Errorf("%w: cor deve ser #rrggbb", ErrInvalid)
	}
	if title == "" || utf8.RuneCountInString(title) > maxTitle {
		return fmt.Errorf("%w: título vazio ou com mais de %d caracteres", ErrInvalid, maxTitle)
	}
	return nil
}

func checkContent(c json.RawMessage) (json.RawMessage, error) {
	if len(c) > maxContent {
		return nil, fmt.Errorf("%w: conteúdo maior que 8 KB", ErrInvalid)
	}
	var obj map[string]any
	if err := json.Unmarshal(c, &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%w: conteúdo deve ser um objeto JSON", ErrInvalid)
	}
	out, err := json.Marshal(obj) // normaliza espaços e ordem das chaves
	return out, err
}

func checkDay(day string, optional bool) error {
	if day == "" && optional {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return fmt.Errorf("%w: data deve ser AAAA-MM-DD", ErrInvalid)
	}
	return nil
}

func clampTilt(r float64) float64 {
	return max(-6, min(6, r))
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) today() string {
	return s.now().In(s.loc).Format(time.DateOnly)
}
