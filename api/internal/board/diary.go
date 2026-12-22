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

// O diário fica fora dos eventos (ADR 0016): o texto não aparece na atividade nem no MCP,
// e apagar uma página apaga mesmo.

const maxDiaryPage = 20000 // cabe no corpo de um pedido mesmo só com acentos

// DiaryPage é o que foi escrito num dia. Version 0 é uma página que ainda não existe.
type DiaryPage struct {
	Day     string `json:"day"`
	Content string `json:"content"`
	Version int    `json:"version"`
}

// DiaryDay é uma linha do índice do diário.
type DiaryDay struct {
	Day     string `json:"day"`
	Preview string `json:"preview"`
}

// DiaryDays lista os dias com algo escrito, do mais novo para o mais antigo.
func (s *Service) DiaryDays(ctx context.Context) ([]DiaryDay, error) {
	rows, err := s.q.ListDiaryDays(ctx)
	out := []DiaryDay{}
	for _, r := range rows {
		out = append(out, DiaryDay{Day: r.Day, Preview: strings.Join(strings.Fields(r.Preview), " ")})
	}
	return out, err
}

// DiaryPage devolve a página de um dia; vazia se nada foi escrito.
func (s *Service) DiaryPage(ctx context.Context, day string) (DiaryPage, error) {
	if err := checkDay(day, false); err != nil {
		return DiaryPage{}, err
	}
	r, err := s.q.GetDiaryPage(ctx, day)
	if errors.Is(err, sql.ErrNoRows) {
		return DiaryPage{Day: day}, nil
	}
	return DiaryPage{Day: day, Content: r.Content, Version: int(r.Version)}, err
}

// SaveDiaryPage grava a página inteira. version é a que a tela leu: se outra aba escreveu antes, dá conflito.
func (s *Service) SaveDiaryPage(ctx context.Context, day string, version int, content string) (DiaryPage, error) {
	if err := checkDay(day, false); err != nil {
		return DiaryPage{}, err
	}
	if day > s.today() {
		return DiaryPage{}, fmt.Errorf("%w: esse dia ainda não chegou", ErrInvalid)
	}
	if utf8.RuneCountInString(content) > maxDiaryPage {
		return DiaryPage{}, fmt.Errorf("%w: a página vai até %d caracteres", ErrInvalid, maxDiaryPage)
	}
	if strings.TrimSpace(content) == "" {
		content = ""
	}
	n, err := s.q.SaveDiaryPage(ctx, views.SaveDiaryPageParams{Day: day, Content: content, Version: int64(version) + 1})
	if err != nil {
		return DiaryPage{}, err
	}
	if n == 0 {
		return DiaryPage{}, fmt.Errorf("%w: essa página foi escrita em outro lugar", events.ErrConflict)
	}
	return s.DiaryPage(ctx, day)
}
