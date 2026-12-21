package board

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Sincronização do plano de estudo (ADR 0012): cada marcação feita no quadro entra numa fila
// (study_outbox) junto com o evento; aqui ela vira commit no arquivo da semana.

const syncBatch = 20

var errItemGone = errors.New("o entregável não está mais no arquivo")

// Nudge acorda o sincronizador sem esperar o próximo ciclo.
func (s *Service) Nudge() {
	select {
	case s.nudge <- struct{}{}:
	default:
	}
}

// RunStudySync grava a fila no plano a cada intervalo ou quando alguém marca um entregável.
// Não faz nada se o plano não vem de uma fonte gravável. Para quando ctx acaba.
func (s *Service) RunStudySync(ctx context.Context, every time.Duration) {
	if _, ok := s.study.(study.Writer); !ok {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if n, err := s.SyncStudy(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("estudo: sincronização parou; tento de novo depois", "erro", err)
		} else if n > 0 {
			slog.Info("estudo: marcações gravadas no plano", "commits", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.nudge:
		}
	}
}

// SyncStudy grava no plano as marcações pendentes, na ordem em que aconteceram.
// Devolve quantos commits fez. Para no primeiro erro de rede ou do GitHub (fica para depois).
func (s *Service) SyncStudy(ctx context.Context) (int, error) {
	w, ok := s.study.(study.Writer)
	if !ok {
		return 0, nil
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	rows, err := s.q.ListStudySync(ctx, syncBatch)
	if err != nil {
		return 0, err
	}
	commits := 0
	for _, r := range rows {
		wrote, err := s.syncOne(ctx, w, r)
		switch {
		case err == nil:
			if wrote {
				commits++
			}
			if err := s.q.DeleteStudySync(ctx, r.Seq); err != nil {
				return commits, err
			}
		case errors.Is(err, errItemGone):
			// o arquivo foi editado à mão e o item mudou de nome ou sumiu: o arquivo vence
			slog.Warn("estudo: marcação descartada", "semana", r.Week, "dia", r.Day, "item", r.Item)
			if err := s.q.FailStudySync(ctx, views.FailStudySyncParams{Status: "erro", LastError: err.Error(), Seq: r.Seq}); err != nil {
				return commits, err
			}
		default:
			if ferr := s.q.FailStudySync(ctx, views.FailStudySyncParams{Status: "pendente", LastError: err.Error(), Seq: r.Seq}); ferr != nil {
				return commits, ferr
			}
			return commits, err
		}
	}
	return commits, nil
}

// syncOne aplica uma marcação: lê a versão atual, troca o [ ]/[x] e grava em cima dela.
// Se alguém gravou no meio, lê de novo e tenta outra vez.
func (s *Service) syncOne(ctx context.Context, w study.Writer, r views.StudyOutbox) (bool, error) {
	name := r.Week + ".md"
	checked := r.Checked == 1
	for range 3 {
		f, err := w.Week(ctx, name)
		if errors.Is(err, study.ErrNotFound) {
			return false, errItemGone
		}
		if err != nil {
			return false, err
		}
		out, found, changed := study.Toggle(f.Data, r.Day, r.Item, checked)
		if !found {
			return false, errItemGone
		}
		if !changed {
			return false, nil // o arquivo já está assim (marcado à mão, ou desfeito antes de gravar)
		}
		_, err = w.Commit(ctx, name, out, f.SHA, commitMessage(r.Item, r.Day, checked))
		if errors.Is(err, study.ErrStale) {
			continue
		}
		return err == nil, err
	}
	return false, fmt.Errorf("%s mudou três vezes seguidas durante a gravação", name)
}

func commitMessage(item, day string, checked bool) string {
	verb := "marca"
	if !checked {
		verb = "desmarca"
	}
	if utf8.RuneCountInString(item) > 60 {
		item = string([]rune(item)[:59]) + "…"
	}
	when := day
	if t, err := time.Parse(time.DateOnly, day); err == nil {
		when = t.Format("02/01")
	}
	return fmt.Sprintf("board: %s “%s” (%s)", verb, strings.TrimSpace(item), when)
}
