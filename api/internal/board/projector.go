package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Project atualiza as projeções com um evento. Roda dentro da transação do Append:
// se devolver erro, o evento também não é gravado.
func Project(ctx context.Context, tx *sql.Tx, e events.Event) error {
	q := views.New(tx)
	v := int64(e.Version)
	id := streamID(e.Stream)

	switch e.Type {
	case CardCreated:
		var p cardCreated
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.InsertCard(ctx, views.InsertCardParams{
			ID: id, Type: p.Type, X: int64(p.X), Y: int64(p.Y), W: int64(p.W), H: int64(p.H), Z: int64(p.Z),
			R: p.R, Color: p.Color, Title: p.Title, Content: string(p.Content), Version: v,
		})
	case CardMoved:
		var p cardMoved
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.MoveCard(ctx, views.MoveCardParams{X: int64(p.X), Y: int64(p.Y), Z: int64(p.Z), R: p.R, Version: v, ID: id})
	case CardResized:
		var p cardResized
		if err := decode(e, &p); err != nil {
			return err
		}
		if p.X != nil && p.Y != nil {
			c, err := q.GetCard(ctx, id)
			if err != nil {
				return err
			}
			if err := q.MoveCard(ctx, views.MoveCardParams{X: int64(*p.X), Y: int64(*p.Y), Z: c.Z, R: c.R, Version: v, ID: id}); err != nil {
				return err
			}
		}
		return q.ResizeCard(ctx, views.ResizeCardParams{W: int64(p.W), H: int64(p.H), Version: v, ID: id})
	case CardRaised:
		var p cardRaised
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.RaiseCard(ctx, views.RaiseCardParams{Z: int64(p.Z), Version: v, ID: id})
	case CardRenamed:
		var p cardRenamed
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.RenameCard(ctx, views.RenameCardParams{Title: p.Title, Version: v, ID: id})
	case CardRecolored:
		var p cardRecolored
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.RecolorCard(ctx, views.RecolorCardParams{Color: p.Color, Version: v, ID: id})
	case CardPinned:
		var p cardPinned
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.PinCard(ctx, views.PinCardParams{Pinned: boolInt(p.Pinned), Version: v, ID: id})
	case CardContentChanged:
		var p cardContentChanged
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.SetCardContent(ctx, views.SetCardContentParams{Content: string(p.Content), Version: v, ID: id})
	case CardRemoved:
		return q.SetCardRemoved(ctx, views.SetCardRemovedParams{Removed: 1, Version: v, ID: id})
	case CardRestored:
		return q.SetCardRemoved(ctx, views.SetCardRemovedParams{Removed: 0, Version: v, ID: id})

	case BoardLocked:
		var p boardLocked
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.SetState(ctx, views.SetStateParams{Key: "locked", Value: strconv.FormatBool(p.Locked)})

	case TaskCreated:
		var p taskCreated
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.InsertTask(ctx, views.InsertTaskParams{
			ID: id, Title: p.Title, Due: nullString(p.Due), CreatedAt: stamp(e), Version: v,
		})
	case TaskCompleted:
		if err := q.SetTaskStatus(ctx, views.SetTaskStatusParams{Status: "feita", DoneAt: nullString(stamp(e)), Version: v, ID: id}); err != nil {
			return err
		}
		return addXP(ctx, q, XPTask)
	case TaskReopened:
		if err := q.SetTaskStatus(ctx, views.SetTaskStatusParams{Status: "aberta", Version: v, ID: id}); err != nil {
			return err
		}
		return addXP(ctx, q, -XPTask)
	case TaskDiscarded:
		return q.SetTaskStatus(ctx, views.SetTaskStatusParams{Status: "descartada", Version: v, ID: id})
	case TaskRestored:
		return q.SetTaskStatus(ctx, views.SetTaskStatusParams{Status: "aberta", Version: v, ID: id})
	case DeadlineChanged:
		var p deadlineChanged
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.SetTaskDue(ctx, views.SetTaskDueParams{Due: nullString(p.Due), Version: v, ID: id})

	case HabitLogged, HabitUnlogged:
		var p habitDay
		if err := decode(e, &p); err != nil {
			return err
		}
		if e.Type == HabitLogged {
			if err := q.AddHabitDay(ctx, views.AddHabitDayParams{Habit: id, Day: p.Day}); err != nil {
				return err
			}
			return addXP(ctx, q, XPHabit)
		}
		if err := q.RemoveHabitDay(ctx, views.RemoveHabitDayParams{Habit: id, Day: p.Day}); err != nil {
			return err
		}
		return addXP(ctx, q, -XPHabit)

	case HabitCreated:
		var p habitCreated
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.InsertHabit(ctx, views.InsertHabitParams{ID: id, Name: p.Name, CreatedAt: stamp(e)})
	case HabitArchived, HabitRestored:
		return q.SetHabitArchived(ctx, views.SetHabitArchivedParams{Archived: boolInt(e.Type == HabitArchived), ID: id})

	case StudyItemChecked, StudyItemUnchecked:
		var p studyItem
		if err := decode(e, &p); err != nil {
			return err
		}
		checked := e.Type == StudyItemChecked
		if err := q.SetStudyCheck(ctx, views.SetStudyCheckParams{Week: id, Day: p.Day, Item: p.Item, Checked: boolInt(checked)}); err != nil {
			return err
		}
		if err := toggleStudyDoc(ctx, q, id, p, checked, v); err != nil {
			return err
		}
		if checked {
			return addXP(ctx, q, XPStudy)
		}
		return addXP(ctx, q, -XPStudy)

	case StudyDocSaved:
		var p studyDoc
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.SaveStudyDoc(ctx, views.SaveStudyDocParams{Name: id, Content: p.Content, Version: v})

	case FocusCompleted: // 1 XP por minuto focado
		var p focusCompleted
		if err := decode(e, &p); err != nil {
			return err
		}
		return addXP(ctx, q, p.Minutes)

	case StudySessionLogged:
		var p studySession
		if err := decode(e, &p); err != nil {
			return err
		}
		if err := q.InsertStudySession(ctx, views.InsertStudySessionParams{
			ID: id, Actor: string(e.Actor), Day: p.Day, Minutes: int64(p.Minutes), Repo: p.Repo, Commits: int64(p.Commits),
		}); err != nil {
			return err
		}
		// a sessão também conta como dia de estudo
		return q.AddHabitDay(ctx, views.AddHabitDayParams{Habit: "estudo", Day: p.Day})

	case RequestCreated:
		var p requestCreated
		if err := decode(e, &p); err != nil {
			return err
		}
		return q.InsertRequest(ctx, views.InsertRequestParams{
			ID: id, Actor: string(e.Actor), Kind: p.Kind, TaskID: p.TaskID, Due: nullString(p.Due), Reason: p.Reason,
			CreatedAt: stamp(e), Version: v,
		})
	case RequestApproved, RequestDenied:
		status := "aprovado"
		if e.Type == RequestDenied {
			status = "negado"
		}
		return q.DecideRequest(ctx, views.DecideRequestParams{Status: status, DecidedAt: nullString(stamp(e)), Version: v, ID: id})
	}
	return fmt.Errorf("projeção: tipo de evento desconhecido %q", e.Type)
}

// toggleStudyDoc troca a caixa do item no texto da semana. Semana ou item que não existem: nada a fazer.
func toggleStudyDoc(ctx context.Context, q *views.Queries, week string, p studyItem, checked bool, version int64) error {
	content, err := q.GetStudyDoc(ctx, week)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	out, _, changed := study.Toggle([]byte(content), p.Day, p.Item, checked)
	if !changed {
		return nil
	}
	return q.SaveStudyDoc(ctx, views.SaveStudyDocParams{Name: week, Content: string(out), Version: version})
}

// streamID tira o prefixo: "card:01J..." -> "01J...".
func streamID(stream string) string {
	if _, after, ok := strings.Cut(stream, ":"); ok {
		return after
	}
	return stream
}

func decode(e events.Event, into any) error {
	if err := json.Unmarshal(e.Payload, into); err != nil {
		return fmt.Errorf("payload de %s: %w", e.Type, err)
	}
	return nil
}

func addXP(ctx context.Context, q *views.Queries, delta int) error {
	cur := 0
	if v, err := q.GetState(ctx, "xp"); err == nil {
		cur, _ = strconv.Atoi(v)
	} else if err != sql.ErrNoRows {
		return err
	}
	return q.SetState(ctx, views.SetStateParams{Key: "xp", Value: strconv.Itoa(cur + delta)})
}

func stamp(e events.Event) string {
	return e.OccurredAt.UTC().Format("2006-01-02T15:04:05Z")
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
