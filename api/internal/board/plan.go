package board

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// O plano de estudo mora no banco (ADR 0014): um documento Markdown por semana, mais o roadmap.

// Roadmap é o nome do documento com o plano geral.
const Roadmap = "roadmap"

const maxDoc = 64 << 10

var reDocName = regexp.MustCompile(`^(roadmap|semana-\d{2,3})$`)

// SaveStudyDoc cria ou substitui o roadmap ou uma semana. Uma semana precisa ter dias com entregáveis.
func (s *Service) SaveStudyDoc(ctx context.Context, m Meta, name, content string) error {
	if !reDocName.MatchString(name) {
		return fmt.Errorf(`%w: o nome é "roadmap" ou "semana-NN"`, ErrInvalid)
	}
	if content == "" || len(content) > maxDoc {
		return fmt.Errorf("%w: texto vazio ou grande demais", ErrInvalid)
	}
	if name != Roadmap {
		if err := study.Validate([]byte(content)); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	return s.appendLatest(ctx, m, studyStream(name), func() (string, any, bool, error) {
		cur, err := s.q.GetStudyDoc(ctx, name)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", nil, false, err
		}
		if cur == content {
			return "", nil, false, nil
		}
		return StudyDocSaved, studyDoc{Content: content}, true, nil
	})
}

// StudyDoc devolve o texto de um documento do plano.
func (s *Service) StudyDoc(ctx context.Context, name string) (string, error) {
	content, err := s.q.GetStudyDoc(ctx, name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: não há %q no plano", ErrNotFound, name)
	}
	return content, err
}

// StudyDocNames lista os documentos do plano.
func (s *Service) StudyDocNames(ctx context.Context) ([]string, error) {
	rows, err := s.q.ListStudyDocs(ctx)
	names := []string{}
	for _, r := range rows {
		names = append(names, r.Name)
	}
	return names, err
}

func (s *Service) studyWeeks(ctx context.Context) ([]study.File, error) {
	rows, err := s.q.ListStudyDocs(ctx)
	if err != nil {
		return nil, err
	}
	var files []study.File
	for _, r := range rows {
		if r.Name != Roadmap {
			files = append(files, study.File{Name: r.Name + ".md", Data: []byte(r.Content)})
		}
	}
	return files, nil
}

// studyChecked diz se o item está marcado no texto da semana; erro se ele não está no plano.
func (s *Service) studyChecked(ctx context.Context, week, day, item string) (bool, error) {
	content, err := s.StudyDoc(ctx, week)
	if err != nil {
		return false, err
	}
	_, found, changed := study.Toggle([]byte(content), day, item, true)
	if !found {
		return false, fmt.Errorf("%w: esse item não está no plano de %s", ErrNotFound, day)
	}
	return !changed, nil
}

// ImportMarks aplica no texto de uma semana o que já tinha sido marcado no quadro antes de ela vir para o banco.
func (s *Service) ImportMarks(ctx context.Context, week string, content []byte) ([]byte, error) {
	rows, err := s.q.ListAllStudyChecks(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Week == week {
			content, _, _ = study.Toggle(content, r.Day, r.Item, r.Checked == 1)
		}
	}
	return content, nil
}

// ---------------------------------------------------------------- preferências de tela

var rePrefKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,60}$`)

// SetPreference guarda um estado de tela (câmera, gatos, cronômetro).
func (s *Service) SetPreference(ctx context.Context, key, value string) error {
	if !rePrefKey.MatchString(key) || len(value) > 2000 {
		return fmt.Errorf("%w: preferência inválida", ErrInvalid)
	}
	return s.q.SetPreference(ctx, views.SetPreferenceParams{Key: key, Value: value})
}

func (s *Service) preferences(ctx context.Context) (map[string]string, error) {
	rows, err := s.q.ListPreferences(ctx)
	prefs := map[string]string{}
	for _, r := range rows {
		prefs[r.Key] = r.Value
	}
	return prefs, err
}
