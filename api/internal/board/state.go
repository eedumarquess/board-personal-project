package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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

// Activity é uma linha do card "Agentes".
type Activity struct {
	Actor string `json:"actor"`
	Text  string `json:"text"`
	At    string `json:"at"`
}

// State é tudo o que a tela precisa para desenhar o quadro.
type State struct {
	Today    string     `json:"today"`
	Locked   bool       `json:"locked"`
	XP       int        `json:"xp"`
	Level    int        `json:"level"`
	Cards    []Card     `json:"cards"`
	Tasks    []Task     `json:"tasks"`
	English  Habit      `json:"english"`
	Study    *study.Day `json:"study"`
	Activity []Activity `json:"activity"`
	Photos   []string   `json:"photos"`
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

	if st.Study, err = s.studyDay(ctx, now); err != nil {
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
	if s.studyDir == "" {
		return nil, nil
	}
	day, err := study.Find(s.studyDir, now)
	if err != nil || day == nil {
		return day, err
	}
	checks, err := s.q.ListStudyChecks(ctx, views.ListStudyChecksParams{Week: day.Week, Day: day.Date})
	if err != nil {
		return nil, err
	}
	marked := map[string]bool{}
	for _, c := range checks {
		marked[c.Item] = c.Checked == 1
	}
	for i, it := range day.Items {
		if v, ok := marked[it.Text]; ok {
			day.Items[i].Done = v // o que foi marcado no quadro vale sobre o [x] do arquivo
		}
	}
	return day, nil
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
			out = append(out, Activity{Actor: r.Actor, Text: text, At: r.OccurredAt})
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
