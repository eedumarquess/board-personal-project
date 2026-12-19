package board

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Tipos de pedido de confirmação (ADR 0008): o agente pede, o Eduardo aprova ou nega.
const (
	RequestChangeDeadline = "mudar_prazo"
	RequestDiscard        = "descartar"
)

// Request é um pedido de confirmação de um agente.
type Request struct {
	ID        string  `json:"id"`
	Actor     string  `json:"actor"`
	Kind      string  `json:"kind"`
	TaskID    string  `json:"taskId"`
	TaskTitle string  `json:"taskTitle"`
	Due       *string `json:"due"`
	Reason    string  `json:"reason"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"createdAt"`
	Version   int     `json:"version"`
}

// RequestChange cria um pedido para mudar o prazo ou descartar uma tarefa. Nada muda até ser
// aprovado. Se já existe um pedido igual esperando, devolve ele em vez de duplicar.
func (s *Service) RequestChange(ctx context.Context, m Meta, kind, taskID, due, reason string) (Request, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 300 {
		return Request{}, fmt.Errorf("%w: motivo com mais de 300 caracteres", ErrInvalid)
	}
	t, err := s.Task(ctx, taskID)
	if err != nil {
		return Request{}, err
	}
	switch kind {
	case RequestChangeDeadline:
		if err := checkDay(due, false); err != nil {
			return Request{}, err
		}
		if t.Status != "aberta" {
			return Request{}, fmt.Errorf("%w: só dá para mudar o prazo de tarefa aberta (esta está %s)", ErrTransition, t.Status)
		}
	case RequestDiscard:
		due = ""
		if t.Status == "descartada" {
			return Request{}, fmt.Errorf("%w: a tarefa já está descartada", ErrTransition)
		}
	default:
		return Request{}, fmt.Errorf("%w: tipo de pedido desconhecido %q", ErrInvalid, kind)
	}

	pending, err := s.Requests(ctx)
	if err != nil {
		return Request{}, err
	}
	for _, r := range pending {
		if r.Actor == string(m.Actor) && r.Kind == kind && r.TaskID == taskID && (r.Due == nil && due == "" || r.Due != nil && *r.Due == due) {
			return r, nil
		}
	}

	id := newID(m)
	if _, err := s.append(ctx, m, requestStream(id), 0, RequestCreated, requestCreated{Kind: kind, TaskID: taskID, Due: due, Reason: reason}); err != nil {
		return Request{}, err
	}
	return s.Request(ctx, id)
}

// Request lê um pedido.
func (s *Service) Request(ctx context.Context, id string) (Request, error) {
	r, err := s.q.GetRequest(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, err
	}
	return s.toRequest(ctx, r), nil
}

// Requests lista os pedidos esperando decisão, do mais antigo para o mais novo.
func (s *Service) Requests(ctx context.Context) ([]Request, error) {
	rows, err := s.q.ListPendingRequests(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Request, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toRequest(ctx, r))
	}
	return out, nil
}

// DecideRequest aprova ou nega um pedido. Aprovar executa a mudança em nome do agente que pediu;
// se a tarefa mudou e a mudança não vale mais, o pedido continua esperando e o erro volta.
func (s *Service) DecideRequest(ctx context.Context, m Meta, id string, approve bool) (Request, error) {
	s.reqMu.Lock()
	defer s.reqMu.Unlock()
	r, err := s.Request(ctx, id)
	if err != nil {
		return Request{}, err
	}
	if r.Status != "pendente" {
		return r, fmt.Errorf("%w: o pedido já foi %s", ErrTransition, r.Status)
	}
	typ := RequestDenied
	if approve {
		typ = RequestApproved
		agent := Meta{Actor: events.Actor(r.Actor)}
		t, err := s.Task(ctx, r.TaskID)
		if err != nil {
			return r, err
		}
		if r.Kind == RequestChangeDeadline {
			_, err = s.ChangeDeadline(ctx, agent, r.TaskID, t.Version, *r.Due)
		} else {
			_, err = s.ChangeTask(ctx, agent, r.TaskID, t.Version, TaskDiscarded)
		}
		if err != nil {
			return r, err
		}
	}
	if _, err := s.append(ctx, m, requestStream(id), r.Version, typ, empty{}); err != nil {
		return r, err
	}
	return s.Request(ctx, id)
}

func (s *Service) toRequest(ctx context.Context, r views.Request) Request {
	out := Request{ID: r.ID, Actor: r.Actor, Kind: r.Kind, TaskID: r.TaskID, Reason: r.Reason, Status: r.Status,
		CreatedAt: r.CreatedAt, Version: int(r.Version), TaskTitle: "(tarefa apagada)"}
	if r.Due.Valid {
		out.Due = &r.Due.String
	}
	if t, err := s.q.GetTask(ctx, r.TaskID); err == nil {
		out.TaskTitle = t.Title
	}
	return out
}
