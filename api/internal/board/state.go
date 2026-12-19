package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"time"

	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Habit é a sequência de um hábito para o card.
type Habit struct {
	Days      []string `json:"days"` // últimos 30 dias registrados, AAAA-MM-DD
	Streak    int      `json:"streak"`
	DoneToday bool     `json:"doneToday"`
}

// SyncStatus diz quantas marcações de estudo ainda não viraram commit no plano.
type SyncStatus struct {
	Enabled bool `json:"enabled"` // o plano vem do GitHub e o quadro grava nele
	Pending int  `json:"pending"`
	Errors  int  `json:"errors"` // entregável sumiu do arquivo; a marcação ficou só no quadro
}

// Activity é uma linha do card "Agentes".
type Activity struct {
	ID       string `json:"id"`
	Actor    string `json:"actor"`
	Text     string `json:"text"`
	At       string `json:"at"`
	Undoable bool   `json:"undoable"` // ação de agente que ainda dá para desfazer
}

// State é tudo o que a tela precisa para desenhar o quadro.
type State struct {
	Today        string     `json:"today"`
	Locked       bool       `json:"locked"`
	XP           int        `json:"xp"`
	Level        int        `json:"level"`
	Cards        []Card     `json:"cards"`
	Tasks        []Task     `json:"tasks"`
	English      Habit      `json:"english"`
	Studied      Habit      `json:"studied"` // dias com estudo: entregável marcado ou hábito "estudo"
	Study        *study.Day `json:"study"`
	StudySync    SyncStatus `json:"studySync"`
	StudyMinutes int        `json:"studyMinutes"` // sessões de estudo registradas hoje
	Requests     []Request  `json:"requests"`     // pedidos de agente esperando aprovação
	Activity     []Activity `json:"activity"`
	Photos       []string   `json:"photos"`
}

// State monta o estado atual a partir das projeções.
func (s *Service) State(ctx context.Context) (State, error) {
	now := s.now().In(s.loc)
	today := now.Format(time.DateOnly)
	st := State{Today: today}

	cards, err := s.q.ListCards(ctx)
	if err != nil {
		return st, err
	}
	for _, c := range cards {
		st.Cards = append(st.Cards, toCard(c))
	}

	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc).UTC().Format("2006-01-02T15:04:05Z")
	tasks, err := s.q.ListVisibleTasks(ctx, sql.NullString{String: midnight, Valid: true})
	if err != nil {
		return st, err
	}
	st.Tasks = []Task{}
	for _, t := range tasks {
		st.Tasks = append(st.Tasks, toTask(t))
	}

	if st.Locked, err = s.boolState(ctx, "locked"); err != nil {
		return st, err
	}
	xp, err := s.intState(ctx, "xp")
	if err != nil {
		return st, err
	}
	st.XP = max(0, xp)
	st.Level = st.XP/XPLevel + 1

	since := now.AddDate(0, 0, -30).Format(time.DateOnly)
	days, err := s.q.ListHabitDays(ctx, views.ListHabitDaysParams{Habit: "ingles", Day: since})
	if err != nil {
		return st, err
	}
	st.English = Habit{Days: days, Streak: Streak(days, now), DoneToday: contains(days, today)}

	if st.Studied, err = s.studied(ctx, now); err != nil {
		return st, err
	}
	if st.Study, err = s.studyDay(ctx, now); err != nil {
		return st, err
	}
	if st.StudySync, err = s.syncStatus(ctx); err != nil {
		return st, err
	}
	minutes, err := s.q.SumStudyMinutes(ctx, today)
	if err != nil {
		return st, err
	}
	st.StudyMinutes = int(minutes)
	if st.Requests, err = s.Requests(ctx); err != nil {
		return st, err
	}
	if st.Activity, err = s.activity(ctx, 12); err != nil {
		return st, err
	}
	if st.Photos, err = s.photos.List(); err != nil {
		return st, fmt.Errorf("listar fotos: %w", err)
	}
	if st.Cards == nil {
		st.Cards = []Card{}
	}
	return st, nil
}

// Streak conta os dias seguidos terminando hoje (ou ontem, se hoje ainda não foi registrado).
func Streak(days []string, now time.Time) int {
	set := make(map[string]bool, len(days))
	for _, d := range days {
		set[d] = true
	}
	day := now
	if !set[day.Format(time.DateOnly)] {
		day = day.AddDate(0, 0, -1)
	}
	n := 0
	for set[day.Format(time.DateOnly)] {
		n++
		day = day.AddDate(0, 0, -1)
	}
	return n
}

func (s *Service) studyDay(ctx context.Context, now time.Time) (*study.Day, error) {
	if s.study == nil {
		return nil, nil
	}
	files, err := s.study.Weeks(ctx)
	if err != nil {
		slog.Warn("estudo: não consegui ler o plano", "erro", err)
		return nil, nil // o resto do quadro continua funcionando
	}
	day := study.Find(files, now)
	if day == nil {
		return nil, nil
	}
	marks, err := s.studyMarks(ctx, day.Week, day.Date)
	if err != nil {
		return nil, err
	}
	for i, it := range day.Items {
		if v, ok := marks[it.Text]; ok {
			day.Items[i].Done = v
		}
	}
	return day, nil
}

// studyMarks é o que o quadro sobrepõe ao arquivo. Com o plano no GitHub, o arquivo é a fonte
// da verdade e só vale o que ainda não virou commit. Com pasta local (só leitura), vale tudo
// que foi marcado no quadro.
func (s *Service) studyMarks(ctx context.Context, week, day string) (map[string]bool, error) {
	marks := map[string]bool{}
	if _, ok := s.study.(study.Writer); ok {
		rows, err := s.q.ListStudyOverlay(ctx, views.ListStudyOverlayParams{Week: week, Day: day})
		if err != nil {
			return nil, err
		}
		for _, r := range rows { // em ordem: a última marcação vale
			marks[r.Item] = r.Checked == 1
		}
		return marks, nil
	}
	rows, err := s.q.ListStudyChecks(ctx, views.ListStudyChecksParams{Week: week, Day: day})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		marks[r.Item] = r.Checked == 1
	}
	return marks, nil
}

// studyChecked diz se o entregável está marcado do jeito que a tela mostra.
// known é false quando nem o quadro nem o arquivo conhecem o item.
func (s *Service) studyChecked(ctx context.Context, week, day, item string) (checked, known bool, err error) {
	marks, err := s.studyMarks(ctx, week, day)
	if err != nil {
		return false, false, err
	}
	if v, ok := marks[item]; ok {
		return v, true, nil
	}
	if s.study == nil {
		return false, false, nil
	}
	files, err := s.study.Weeks(ctx)
	if err != nil {
		return false, false, nil // sem o arquivo, deixa o pedido passar
	}
	for _, f := range files {
		if f.Week() == week {
			_, found, changed := study.Toggle(f.Data, day, item, true)
			return found && !changed, found, nil
		}
	}
	return false, false, nil
}

// studied junta os dias com estudo: o hábito "estudo" (registrado por hooks e agentes) e os dias
// em que algum entregável foi marcado, pela data local do evento.
func (s *Service) studied(ctx context.Context, now time.Time) (Habit, error) {
	since := now.AddDate(0, 0, -30)
	days, err := s.q.ListHabitDays(ctx, views.ListHabitDaysParams{Habit: "estudo", Day: since.Format(time.DateOnly)})
	if err != nil {
		return Habit{}, err
	}
	times, err := s.q.ListEventTimes(ctx, views.ListEventTimesParams{Type: StudyItemChecked, OccurredAt: since.UTC().Format("2006-01-02T15:04:05Z")})
	if err != nil {
		return Habit{}, err
	}
	seen := map[string]bool{}
	for _, d := range days {
		seen[d] = true
	}
	for _, ts := range times {
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			continue
		}
		if d := t.In(s.loc).Format(time.DateOnly); !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	sort.Strings(days)
	return Habit{Days: days, Streak: Streak(days, now), DoneToday: seen[now.Format(time.DateOnly)]}, nil
}

func (s *Service) syncStatus(ctx context.Context) (SyncStatus, error) {
	_, enabled := s.study.(study.Writer)
	st := SyncStatus{Enabled: enabled}
	if !enabled {
		return st, nil
	}
	rows, err := s.q.CountStudySync(ctx)
	if err != nil {
		return st, err
	}
	for _, r := range rows {
		if r.Status == "erro" {
			st.Errors = int(r.N)
		} else {
			st.Pending = int(r.N)
		}
	}
	return st, nil
}

func (s *Service) boolState(ctx context.Context, key string) (bool, error) {
	v, err := s.q.GetState(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return v == "true", err
}

func (s *Service) intState(ctx context.Context, key string) (int, error) {
	v, err := s.q.GetState(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(v)
}

// activity descreve os eventos recentes em frases curtas, mais novos primeiro.
func (s *Service) activity(ctx context.Context, limit int) ([]Activity, error) {
	rows, err := s.q.RecentEvents(ctx, int64(limit*3))
	if err != nil {
		return nil, err
	}
	out := []Activity{}
	for _, r := range rows {
		if len(out) == limit {
			break
		}
		if text := s.describe(ctx, r); text != "" {
			out = append(out, Activity{ID: r.ID, Actor: r.Actor, Text: text, At: r.OccurredAt, Undoable: s.canUndo(ctx, r)})
		}
	}
	return out, nil
}

func (s *Service) describe(ctx context.Context, r views.RecentEventsRow) string {
	id := streamID(r.Stream)
	task := func() string {
		if t, err := s.q.GetTask(ctx, id); err == nil {
			return "“" + t.Title + "”"
		}
		return "uma tarefa"
	}
	card := func() string {
		if c, err := s.q.GetCard(ctx, id); err == nil {
			return "“" + c.Title + "”"
		}
		return ""
	}
	var p struct {
		Title   string `json:"title"`
		Due     string `json:"due"`
		Day     string `json:"day"`
		Item    string `json:"item"`
		Minutes int    `json:"minutes"`
		Locked  bool   `json:"locked"`
		Kind    string `json:"kind"`
		TaskID  string `json:"taskId"`
		Repo    string `json:"repo"`
		Commits int    `json:"commits"`
	}
	_ = json.Unmarshal([]byte(r.Payload), &p)

	switch r.Type {
	case CardCreated:
		if r.Actor == "sistema" {
			return "" // quadro inicial
		}
		return "pôs o card " + card() + " no quadro"
	case CardRemoved:
		return "tirou o card " + card() + " do quadro"
	case CardRestored:
		return "trouxe de volta o card " + card()
	case BoardLocked:
		if p.Locked {
			return "travou os cards"
		}
		return "destravou os cards"
	case TaskCreated:
		if p.Due != "" {
			return "criou o prazo “" + p.Title + "” para " + shortDate(p.Due)
		}
		return "criou a missão “" + p.Title + "”"
	case TaskCompleted:
		return "concluiu " + task()
	case TaskReopened:
		return "reabriu " + task()
	case TaskDiscarded:
		return "descartou " + task()
	case TaskRestored:
		return "recuperou " + task()
	case DeadlineChanged:
		return "mudou o prazo de " + task() + " para " + shortDate(p.Due)
	case HabitLogged:
		if id == "ingles" {
			return "carimbou o inglês de " + shortDate(p.Day)
		}
		return "registrou " + id + " em " + shortDate(p.Day)
	case HabitUnlogged:
		return "desfez o registro de " + id + " em " + shortDate(p.Day)
	case StudySessionLogged:
		return fmt.Sprintf("registrou %s de estudo no %s (%d %s)", duration(p.Minutes), p.Repo, p.Commits, plural(p.Commits, "commit", "commits"))
	case RequestCreated:
		title := "uma tarefa"
		if t, err := s.q.GetTask(ctx, p.TaskID); err == nil {
			title = "“" + t.Title + "”"
		}
		if p.Kind == RequestChangeDeadline {
			return "pediu para mudar o prazo de " + title + " para " + shortDate(p.Due)
		}
		return "pediu para descartar " + title
	case RequestApproved, RequestDenied:
		verb := "aprovou"
		if r.Type == RequestDenied {
			verb = "negou"
		}
		if req, err := s.q.GetRequest(ctx, id); err == nil {
			return verb + " o pedido de " + req.Actor
		}
		return verb + " um pedido"
	case StudyItemChecked:
		return "marcou “" + p.Item + "”"
	case StudyItemUnchecked:
		return "desmarcou “" + p.Item + "”"
	case FocusCompleted:
		return fmt.Sprintf("fechou um foco de %d min", p.Minutes)
	}
	return ""
}

func shortDate(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.Format("02/01")
}

func duration(min int) string {
	if min < 60 {
		return fmt.Sprintf("%d min", min)
	}
	if min%60 == 0 {
		return fmt.Sprintf("%dh", min/60)
	}
	return fmt.Sprintf("%dh%02d", min/60, min%60)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// RecentActivity devolve as últimas linhas de atividade, de todos ou de um ator.
func (s *Service) RecentActivity(ctx context.Context, limit int, actor string) ([]Activity, error) {
	if actor == "" {
		return s.activity(ctx, limit)
	}
	all, err := s.activity(ctx, 200)
	if err != nil {
		return nil, err
	}
	out := []Activity{}
	for _, a := range all {
		if a.Actor == actor && len(out) < limit {
			out = append(out, a)
		}
	}
	return out, nil
}
