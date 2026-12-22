package board

import (
	"errors"
	"strings"
	"testing"

	"github.com/eedumarquess/board-personal-project/internal/events"
)

func TestDiario(t *testing.T) {
	s := novoServico(t) // hoje é 18/12
	ctx := t.Context()
	if p := must(s.DiaryPage(ctx, "2026-12-18")); p.Version != 0 || p.Content != "" {
		t.Errorf("página nova: %+v", p)
	}
	p := must(s.SaveDiaryPage(ctx, "2026-12-18", 0, "Dia bom.\n\nChoveu à tarde."))
	p = must(s.SaveDiaryPage(ctx, "2026-12-18", p.Version, p.Content+" Li um pouco."))
	must(s.SaveDiaryPage(ctx, "2026-12-10", 0, "Outro dia"))
	if p.Version != 2 {
		t.Errorf("versão %d", p.Version)
	}
	days := must(s.DiaryDays(ctx))
	if len(days) != 2 || days[0].Day != "2026-12-18" || days[0].Preview != "Dia bom. Choveu à tarde. Li um pouco." {
		t.Errorf("índice: %+v", days)
	}

	// quem leu uma versão velha não passa por cima
	for _, v := range []int{0, 1} {
		if _, err := s.SaveDiaryPage(ctx, "2026-12-18", v, "perdeu"); !errors.Is(err, events.ErrConflict) {
			t.Errorf("versão %d: %v", v, err)
		}
	}
	if got := must(s.DiaryPage(ctx, "2026-12-18")); got != p {
		t.Errorf("mudou: %+v", got)
	}

	// apagar o texto tira o dia do índice
	must(s.SaveDiaryPage(ctx, "2026-12-10", 1, " \n"))
	if days = must(s.DiaryDays(ctx)); len(days) != 1 {
		t.Errorf("depois de apagar: %+v", days)
	}

	for day, content := range map[string]string{"2026-12-19": "amanhã", "ontem": "x", "2026-12-17": strings.Repeat("á", maxDiaryPage+1)} {
		if _, err := s.SaveDiaryPage(ctx, day, 0, content); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", day, err)
		}
	}

	// o que se escreve no diário não aparece na atividade, que os agentes leem
	if st := estado(t, s); len(st.Activity) != 0 {
		t.Errorf("atividade: %+v", st.Activity)
	}
}
