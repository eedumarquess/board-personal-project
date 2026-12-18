// Package events guarda a lista só de acréscimo de tudo o que acontece no board.
// Veja GUIA.md para o passo a passo da implementação.
package events

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Actor diz quem gerou um evento.
type Actor string

const (
	Eduardo Actor = "eduardo"
	Claude  Actor = "claude"
	Hermes  Actor = "hermes"
	Sistema Actor = "sistema"
)

// NewEvent é o que quem chama pede para gravar.
type NewEvent struct {
	Stream         string          // a que item pertence, ex.: "task:01J..."
	Type           string          // o que aconteceu, ex.: "TaskCreated"
	Payload        json.RawMessage // detalhes em JSON; use {} se não houver
	Actor          Actor
	IdempotencyKey string // opcional; reenvio com a mesma chave não duplica
}

// Event é um evento já gravado.
type Event struct {
	NewEvent
	ID         string
	Version    int // 1, 2, 3... dentro do stream
	OccurredAt time.Time
}

var (
	// ErrInvalid: o evento está mal formado.
	ErrInvalid = errors.New("evento inválido")
	// ErrConflict: o stream mudou desde a versão que quem chama leu.
	ErrConflict = errors.New("conflito de versão")
	// ErrKeyReused: a chave de idempotência já foi usada para outro evento.
	ErrKeyReused = errors.New("chave de idempotência reutilizada")
)

// validate devolve um erro que embrulha ErrInvalid quando o evento não pode ser gravado.
func (e NewEvent) validate() error {
	switch {
	case e.Stream == "":
		return fmt.Errorf("%w: stream vazio", ErrInvalid)
	case e.Type == "":
		return fmt.Errorf("%w: tipo vazio", ErrInvalid)
	case len(e.Payload) == 0:
		return fmt.Errorf("%w: payload vazio (use {})", ErrInvalid)
	case !json.Valid(e.Payload):
		return fmt.Errorf("%w: payload não é JSON válido", ErrInvalid)
	}
	switch e.Actor {
	case Eduardo, Claude, Hermes, Sistema:
		return nil
	case "":
		return fmt.Errorf("%w: ator vazio", ErrInvalid)
	default:
		return fmt.Errorf("%w: ator desconhecido %q", ErrInvalid, e.Actor)
	}
}
