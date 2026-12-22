package board

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Os cadernos ficam fora dos eventos (ADR 0016): o texto não aparece na atividade nem no MCP,
// e apagar uma página apaga mesmo.

const (
	maxNotebooks    = 6
	maxNotebookName = 24
	maxPage         = 20000 // cabe no corpo de um pedido mesmo só com acentos
)

// Notebook é um caderno do cabeçalho. O primeiro é o Diário.
type Notebook struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Page é o que foi escrito num dia. Version 0 é uma página que ainda não existe.
type Page struct {
	Day     string `json:"day"`
	Content string `json:"content"`
	Version int    `json:"version"`
}

// PageDay é uma linha do índice de um caderno.
type PageDay struct {
	Day     string `json:"day"`
	Preview string `json:"preview"`
}

// Notebooks lista os cadernos à vista, na ordem em que foram criados.
func (s *Service) Notebooks(ctx context.Context) ([]Notebook, error) {
	rows, err := s.q.ListNotebooks(ctx)
	out := []Notebook{}
	for _, r := range rows {
		if r.Archived == 0 {
			out = append(out, Notebook{ID: r.ID, Name: r.Name, Color: r.Color})
		}
	}
	return out, err
}

// checkNotebook confere nome, cor e espaço na estante para o caderno id (vazio = um novo).
// Se há um guardado com o mesmo nome, devolve ele.
func (s *Service) checkNotebook(ctx context.Context, id, name, color string) (stored *views.Notebook, err error) {
	if name == "" || utf8.RuneCountInString(name) > maxNotebookName {
		return nil, fmt.Errorf("%w: o caderno precisa de um nome com até %d caracteres", ErrInvalid, maxNotebookName)
	}
	if !reColor.MatchString(color) {
		return nil, fmt.Errorf("%w: cor deve ser #rrggbb", ErrInvalid)
	}
	rows, err := s.q.ListNotebooks(ctx)
	if err != nil {
		return nil, err
	}
	others := 0
	for _, r := range rows {
		if r.ID == id {
			continue
		}
		same := strings.EqualFold(r.Name, name)
		if r.Archived == 0 {
			others++
			if same {
				return nil, fmt.Errorf("%w: já existe um caderno “%s”", ErrInvalid, r.Name)
			}
		} else if same {
			stored = &r
		}
	}
	if others >= maxNotebooks {
		return nil, fmt.Errorf("%w: cabem %d cadernos; guarde um antes", ErrInvalid, maxNotebooks)
	}
	return stored, nil
}

// CreateNotebook cria um caderno. Criar com o nome de um guardado traz ele de volta, com as páginas.
func (s *Service) CreateNotebook(ctx context.Context, name, color string) (Notebook, error) {
	name = strings.TrimSpace(name)
	stored, err := s.checkNotebook(ctx, "", name, color)
	if err != nil {
		return Notebook{}, err
	}
	n := Notebook{ID: ulid.Make().String(), Name: name, Color: color}
	if stored != nil {
		n.ID = stored.ID
		return n, s.q.UpdateNotebook(ctx, views.UpdateNotebookParams{Name: name, Color: color, ID: n.ID})
	}
	return n, s.q.InsertNotebook(ctx, views.InsertNotebookParams{ID: n.ID, Name: name, Color: color})
}

func (s *Service) notebook(ctx context.Context, id string) (views.Notebook, error) {
	rows, err := s.q.ListNotebooks(ctx)
	if err != nil {
		return views.Notebook{}, err
	}
	for _, r := range rows {
		if r.ID == id {
			return r, nil
		}
	}
	return views.Notebook{}, ErrNotFound
}

// EditNotebook troca o nome e a cor.
func (s *Service) EditNotebook(ctx context.Context, id, name, color string) error {
	n, err := s.notebook(ctx, id)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if _, err := s.checkNotebook(ctx, id, name, color); err != nil {
		return err
	}
	return s.q.UpdateNotebook(ctx, views.UpdateNotebookParams{Name: name, Color: color, Archived: n.Archived, ID: id})
}

// ArchiveNotebook guarda o caderno, ou traz de volta. As páginas ficam.
func (s *Service) ArchiveNotebook(ctx context.Context, id string, archived bool) error {
	n, err := s.notebook(ctx, id)
	if err != nil {
		return err
	}
	if !archived {
		if _, err := s.checkNotebook(ctx, id, n.Name, n.Color); err != nil {
			return err
		}
	}
	return s.q.UpdateNotebook(ctx, views.UpdateNotebookParams{Name: n.Name, Color: n.Color, Archived: boolInt(archived), ID: id})
}

// DeleteNotebook apaga o caderno e todas as páginas, sem volta. name confirma qual é: precisa bater com o nome dele.
func (s *Service) DeleteNotebook(ctx context.Context, id, name string) error {
	n, err := s.notebook(ctx, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(name), n.Name) {
		return fmt.Errorf("%w: para excluir, escreva o nome do caderno", ErrInvalid)
	}
	tx, err := s.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // não faz nada se o Commit já aconteceu
	q := s.q.WithTx(tx)
	if err := q.DeletePages(ctx, id); err != nil {
		return err
	}
	if err := q.DeleteNotebook(ctx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Pages lista os dias com algo escrito, do mais novo para o mais antigo.
func (s *Service) Pages(ctx context.Context, notebook string) ([]PageDay, error) {
	if _, err := s.notebook(ctx, notebook); err != nil {
		return nil, err
	}
	rows, err := s.q.ListPages(ctx, notebook)
	out := []PageDay{}
	for _, r := range rows {
		out = append(out, PageDay{Day: r.Day, Preview: strings.Join(strings.Fields(r.Preview), " ")})
	}
	return out, err
}

// Page devolve a página de um dia; vazia se nada foi escrito.
func (s *Service) Page(ctx context.Context, notebook, day string) (Page, error) {
	if err := checkDay(day, false); err != nil {
		return Page{}, err
	}
	if _, err := s.notebook(ctx, notebook); err != nil {
		return Page{}, err
	}
	r, err := s.q.GetPage(ctx, views.GetPageParams{Notebook: notebook, Day: day})
	if errors.Is(err, sql.ErrNoRows) {
		return Page{Day: day}, nil
	}
	return Page{Day: day, Content: r.Content, Version: int(r.Version)}, err
}

// SavePage grava a página inteira. version é a que a tela leu: se outra aba escreveu antes, dá conflito.
func (s *Service) SavePage(ctx context.Context, notebook, day string, version int, content string) (Page, error) {
	if err := checkDay(day, false); err != nil {
		return Page{}, err
	}
	if day > s.today() {
		return Page{}, fmt.Errorf("%w: esse dia ainda não chegou", ErrInvalid)
	}
	if utf8.RuneCountInString(content) > maxPage {
		return Page{}, fmt.Errorf("%w: a página vai até %d caracteres", ErrInvalid, maxPage)
	}
	if _, err := s.notebook(ctx, notebook); err != nil {
		return Page{}, err
	}
	if strings.TrimSpace(content) == "" {
		content = ""
	}
	n, err := s.q.SavePage(ctx, views.SavePageParams{Notebook: notebook, Day: day, Content: content, Version: int64(version) + 1})
	if err != nil {
		return Page{}, err
	}
	if n == 0 {
		return Page{}, fmt.Errorf("%w: essa página foi escrita em outro lugar", events.ErrConflict)
	}
	return s.Page(ctx, notebook, day)
}
