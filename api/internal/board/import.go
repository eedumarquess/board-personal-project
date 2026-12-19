package board

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/todo"
)

// ImportTasks cria uma tarefa para cada item aberto da lista (ator sistema, ADR 0006).
// A chave de idempotência sai do título: rodar de novo não duplica nada.
func (s *Service) ImportTasks(ctx context.Context, items []todo.Item) (created, existing int, err error) {
	for _, it := range items {
		if it.Done {
			continue
		}
		sum := sha256.Sum256([]byte(it.Title))
		m := Meta{Actor: events.Sistema, Key: "todo:" + hex.EncodeToString(sum[:16])}
		if _, err := s.Task(ctx, newID(m)); err == nil {
			existing++
			continue
		} else if !errors.Is(err, ErrNotFound) {
			return created, existing, err
		}
		if _, err := s.CreateTask(ctx, m, it.Title, ""); err != nil {
			return created, existing, err
		}
		created++
	}
	return created, existing, nil
}
