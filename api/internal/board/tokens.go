package board

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Escopos dos tokens de agente (ADR 0008).
const (
	ScopeRead    = "ler"       // consultar o quadro
	ScopeWrite   = "escrever"  // criar e concluir tarefas, registrar hábito e estudo
	ScopeConfirm = "confirmar" // pedir mudança de prazo e descarte, que só valem depois de aprovados
)

// Scopes são todos os escopos, na ordem de quem pode menos para quem pode mais.
var Scopes = []string{ScopeRead, ScopeWrite, ScopeConfirm}

// ErrUnauthorized: token desconhecido ou revogado.
var ErrUnauthorized = errors.New("token inválido ou revogado")

// Token é um token de agente, sem o segredo (só o hash fica no banco).
type Token struct {
	ID         string   `json:"id"`
	Agent      string   `json:"agent"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	CreatedAt  string   `json:"createdAt"`
	LastUsedAt string   `json:"lastUsedAt,omitempty"`
	RevokedAt  string   `json:"revokedAt,omitempty"`
}

// Has diz se o token tem o escopo.
func (t Token) Has(scope string) bool { return slices.Contains(t.Scopes, scope) }

// CreateToken cria um token para um agente e devolve o segredo, que só aparece aqui.
func (s *Service) CreateToken(ctx context.Context, agent events.Actor, name string, scopes []string) (string, Token, error) {
	if agent != events.Claude && agent != events.Hermes {
		return "", Token{}, fmt.Errorf("%w: agente deve ser claude ou hermes", ErrInvalid)
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return "", Token{}, fmt.Errorf("%w: nome do token vazio ou com mais de 60 caracteres", ErrInvalid)
	}
	var clean []string
	for _, sc := range Scopes { // na ordem canônica, sem repetição
		if slices.Contains(scopes, sc) {
			clean = append(clean, sc)
		}
	}
	for _, sc := range scopes {
		if !slices.Contains(Scopes, sc) {
			return "", Token{}, fmt.Errorf("%w: escopo desconhecido %q (use %s)", ErrInvalid, sc, strings.Join(Scopes, ", "))
		}
	}
	if len(clean) == 0 {
		return "", Token{}, fmt.Errorf("%w: o token precisa de pelo menos um escopo", ErrInvalid)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", Token{}, err
	}
	plain := "brd_" + base64.RawURLEncoding.EncodeToString(secret)
	t := Token{ID: ulid.Make().String(), Agent: string(agent), Name: name, Scopes: clean, CreatedAt: s.stampNow()}
	err := s.q.InsertToken(ctx, views.InsertTokenParams{
		ID: t.ID, Agent: t.Agent, Name: t.Name, Hash: hashToken(plain), Scopes: strings.Join(clean, ","), CreatedAt: t.CreatedAt,
	})
	return plain, t, err
}

// VerifyToken acha o token ativo e anota o uso.
func (s *Service) VerifyToken(ctx context.Context, plain string) (Token, error) {
	if !strings.HasPrefix(plain, "brd_") {
		return Token{}, ErrUnauthorized
	}
	row, err := s.q.GetTokenByHash(ctx, hashToken(plain))
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, ErrUnauthorized
	}
	if err != nil {
		return Token{}, err
	}
	now := s.stampNow()
	if err := s.q.TouchToken(ctx, views.TouchTokenParams{LastUsedAt: nullString(now), ID: row.ID}); err != nil {
		return Token{}, err
	}
	t := toToken(row)
	t.LastUsedAt = now
	return t, nil
}

// ListTokens lista todos os tokens, inclusive os revogados.
func (s *Service) ListTokens(ctx context.Context) ([]Token, error) {
	rows, err := s.q.ListTokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Token, 0, len(rows))
	for _, r := range rows {
		out = append(out, toToken(r))
	}
	return out, nil
}

// RevokeToken desliga um token. O agente perde o acesso na hora.
func (s *Service) RevokeToken(ctx context.Context, id string) error {
	n, err := s.q.RevokeToken(ctx, views.RevokeTokenParams{RevokedAt: nullString(s.stampNow()), ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func toToken(r views.AgentToken) Token {
	return Token{ID: r.ID, Agent: r.Agent, Name: r.Name, Scopes: strings.Split(r.Scopes, ","), CreatedAt: r.CreatedAt,
		LastUsedAt: r.LastUsedAt.String, RevokedAt: r.RevokedAt.String}
}

// O token tem 256 bits aleatórios: SHA-256 basta (não é senha escolhida por gente).
func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func (s *Service) stampNow() string {
	return s.now().UTC().Format(time.RFC3339)
}
