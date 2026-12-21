package board

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/study"
)

// Operações pensadas para agentes: não pedem versão (usam a atual e tentam de novo num
// conflito) e aceitam o entregável pelo texto, como um modelo naturalmente se refere a ele.

// ChangeTaskLatest aplica a transição na versão atual da tarefa.
func (s *Service) ChangeTaskLatest(ctx context.Context, m Meta, id, typ string) (Task, error) {
	for range 3 {
		t, err := s.Task(ctx, id)
		if err != nil {
			return Task{}, err
		}
		t, err = s.ChangeTask(ctx, m, id, t.Version, typ)
		if !errors.Is(err, events.ErrConflict) {
			return t, err
		}
	}
	return Task{}, fmt.Errorf("%w: a tarefa mudou várias vezes seguidas; tente de novo", events.ErrConflict)
}

// StudyDay devolve o dia de estudo que o quadro mostra (hoje ou o próximo), já com as marcações.
func (s *Service) StudyDay(ctx context.Context) (*study.Day, error) {
	return s.studyDay(ctx, s.now().In(s.loc))
}

// FindStudyItem acha um entregável do dia de estudo pelo número (1, 2...), pelo texto exato ou
// por um trecho que só aparece em um deles (sem diferenciar maiúsculas).
func (s *Service) FindStudyItem(ctx context.Context, query string) (*study.Day, study.Item, error) {
	day, err := s.StudyDay(ctx)
	if err != nil {
		return nil, study.Item{}, err
	}
	if day == nil || len(day.Items) == 0 {
		return nil, study.Item{}, fmt.Errorf("%w: não há dia de estudo com entregáveis pela frente", ErrNotFound)
	}
	q := strings.TrimSpace(query)
	if n, err := strconv.Atoi(q); err == nil {
		if n < 1 || n > len(day.Items) {
			return nil, study.Item{}, fmt.Errorf("%w: o dia tem %d entregáveis", ErrInvalid, len(day.Items))
		}
		return day, day.Items[n-1], nil
	}
	low := strings.ToLower(q)
	var hits []study.Item
	for _, it := range day.Items {
		if strings.ToLower(it.Text) == low {
			return day, it, nil
		}
		if low != "" && strings.Contains(strings.ToLower(it.Text), low) {
			hits = append(hits, it)
		}
	}
	if len(hits) == 1 {
		return day, hits[0], nil
	}
	var list []string
	for i, it := range day.Items {
		list = append(list, fmt.Sprintf("%d) %s", i+1, it.Text))
	}
	why := "nenhum entregável bate com"
	if len(hits) > 1 {
		why = "mais de um entregável bate com"
	}
	return nil, study.Item{}, fmt.Errorf("%w: %s %q. Entregáveis de %s: %s", ErrInvalid, why, q, day.Date, strings.Join(list, "; "))
}

// CheckStudyItem marca (ou desmarca) um entregável achado por FindStudyItem.
func (s *Service) CheckStudyItem(ctx context.Context, m Meta, query string, checked bool) (*study.Day, study.Item, error) {
	day, it, err := s.FindStudyItem(ctx, query)
	if err != nil {
		return nil, it, err
	}
	if err := s.CheckStudy(ctx, m, day.Week, day.Date, it.Text, checked); err != nil {
		return nil, it, err
	}
	it.Done = checked
	return day, it, nil
}

var reRepo = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// LogStudySession registra uma sessão de estudo (minutos, repositório e commits) no dia de hoje.
// Com chave de idempotência, mandar de novo não duplica.
func (s *Service) LogStudySession(ctx context.Context, m Meta, minutes int, repo string, commits int) error {
	if minutes < 1 || minutes > 720 {
		return fmt.Errorf("%w: minutos entre 1 e 720", ErrInvalid)
	}
	if !reRepo.MatchString(repo) {
		return fmt.Errorf("%w: repositório deve ser só o nome (letras, números, . _ -)", ErrInvalid)
	}
	if commits < 0 || commits > 1000 {
		return fmt.Errorf("%w: commits entre 0 e 1000", ErrInvalid)
	}
	_, err := s.append(ctx, m, sessionStream(newID(m)), 0, StudySessionLogged,
		studySession{Day: s.today(), Minutes: minutes, Repo: repo, Commits: commits})
	return err
}
