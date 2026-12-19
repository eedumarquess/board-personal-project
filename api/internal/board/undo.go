package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Desfazer uma ação de agente (fase 3): manda o comando que compensa o evento, como o
// desfazer da tela. Só vale enquanto o evento é o último da sua stream: se algo mudou
// depois, desfazer às cegas poderia apagar a mudança mais nova.

var undoableTypes = map[string]bool{
	TaskCreated: true, TaskCompleted: true, TaskReopened: true, TaskDiscarded: true, TaskRestored: true,
	DeadlineChanged: true, HabitLogged: true, HabitUnlogged: true, StudyItemChecked: true, StudyItemUnchecked: true,
}

func isAgent(actor string) bool {
	return actor == string(events.Claude) || actor == string(events.Hermes)
}

// canUndo diz se o evento pode ser desfeito agora.
func (s *Service) canUndo(ctx context.Context, r views.RecentEventsRow) bool {
	if !isAgent(r.Actor) || !undoableTypes[r.Type] {
		return false
	}
	v, err := s.store.Version(ctx, r.Stream)
	return err == nil && v == int(r.Version)
}

// Undo desfaz a ação de agente do evento id. O desfazer fica registrado em nome de m.
func (s *Service) Undo(ctx context.Context, m Meta, id string) error {
	row, err := s.q.GetEvent(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	r := views.RecentEventsRow(row)
	if !isAgent(r.Actor) || !undoableTypes[r.Type] {
		return fmt.Errorf("%w: só dá para desfazer daqui ações de agente em tarefas, hábitos e estudo", ErrTransition)
	}
	if !s.canUndo(ctx, r) {
		return fmt.Errorf("%w: isso já mudou depois; desfaça pelo próprio card", ErrTransition)
	}
	target, v := streamID(r.Stream), int(r.Version)
	var p struct {
		Day  string `json:"day"`
		Item string `json:"item"`
	}
	_ = json.Unmarshal([]byte(r.Payload), &p)

	switch r.Type {
	case TaskCreated, TaskCompleted, TaskReopened, TaskDiscarded, TaskRestored:
		back := map[string]string{
			TaskCreated: TaskDiscarded, TaskCompleted: TaskReopened, TaskReopened: TaskCompleted,
			TaskDiscarded: TaskRestored, TaskRestored: TaskDiscarded,
		}[r.Type]
		_, err = s.ChangeTask(ctx, m, target, v, back)
	case DeadlineChanged:
		prev, perr := s.previousDue(ctx, r.Stream, v)
		if perr != nil {
			return perr
		}
		_, err = s.ChangeDeadline(ctx, m, target, v, prev)
	case HabitLogged, HabitUnlogged:
		err = s.LogHabit(ctx, m, target, p.Day, r.Type == HabitUnlogged)
	case StudyItemChecked, StudyItemUnchecked:
		err = s.CheckStudy(ctx, m, target, p.Day, p.Item, r.Type == StudyItemUnchecked)
	}
	return err
}

// previousDue acha o prazo que a tarefa tinha antes da versão v.
func (s *Service) previousDue(ctx context.Context, stream string, v int) (string, error) {
	evs, err := s.store.Load(ctx, stream)
	if err != nil {
		return "", err
	}
	due := ""
	for _, e := range evs {
		if e.Version >= v {
			break
		}
		if e.Type == TaskCreated || e.Type == DeadlineChanged {
			var p struct {
				Due string `json:"due"`
			}
			if err := json.Unmarshal(e.Payload, &p); err != nil {
				return "", err
			}
			due = p.Due
		}
	}
	if due == "" {
		return "", fmt.Errorf("%w: a tarefa não tinha prazo antes; mude pelo card", ErrTransition)
	}
	return due, nil
}
