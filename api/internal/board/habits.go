package board

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eedumarquess/board-personal-project/internal/views"
)

// Hábitos cadastrados: o Eduardo cria pelo card e marca um dia por vez. O id sai do nome, então
// cadastrar "Inglês" usa os mesmos dias do carimbo do card Inglês.

const (
	maxHabits    = 30
	maxHabitName = 40
	historyDays  = 182 // 26 semanas, o que o card Evolução mostra
)

// TrackedHabit é um hábito cadastrado, como o card Hábitos mostra.
type TrackedHabit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Since é o primeiro dia que conta: o do cadastro, ou o primeiro marcado se for antes.
	Since string `json:"since"`
	Habit
}

var (
	reHabit = regexp.MustCompile(`^[a-z0-9-]{1,30}$`)
	reSlug  = regexp.MustCompile(`[^a-z0-9]+`)
	plain   = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "ê", "e", "è", "e",
		"í", "i", "ì", "i", "ó", "o", "ô", "o", "õ", "o", "ò", "o", "ö", "o", "ú", "u", "ù", "u", "ü", "u", "ç", "c", "ñ", "n")
)

// HabitID transforma o nome no id do hábito: "Beber água" = "beber-agua". Vazio se não sobrar nada.
func HabitID(name string) string {
	id := strings.Trim(reSlug.ReplaceAllString(plain.Replace(strings.ToLower(name)), "-"), "-")
	if len(id) > 30 {
		id = strings.Trim(id[:30], "-")
	}
	return id
}

// CreateHabit cadastra um hábito e devolve o id. Cadastrar de novo um arquivado traz de volta com o histórico.
func (s *Service) CreateHabit(ctx context.Context, m Meta, name string) (string, error) {
	name = strings.TrimSpace(name)
	id := HabitID(name)
	if id == "" || utf8.RuneCountInString(name) > maxHabitName {
		return "", fmt.Errorf("%w: o hábito precisa de um nome com até %d caracteres", ErrInvalid, maxHabitName)
	}
	err := s.appendLatest(ctx, m, habitStream(id), func() (string, any, bool, error) {
		h, err := s.q.GetHabit(ctx, id)
		if err == nil && h.Archived == 0 {
			return "", nil, false, fmt.Errorf("%w: o hábito “%s” já está na lista", ErrInvalid, h.Name)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", nil, false, err
		}
		active, cerr := s.q.ListHabits(ctx)
		if cerr != nil {
			return "", nil, false, cerr
		}
		if len(active) >= maxHabits {
			return "", nil, false, fmt.Errorf("%w: no máximo %d hábitos; tire um da lista antes", ErrInvalid, maxHabits)
		}
		if err == nil {
			return HabitRestored, empty{}, true, nil
		}
		return HabitCreated, habitCreated{Name: name}, true, nil
	})
	return id, err
}

// ArchiveHabit tira o hábito da lista, ou traz de volta. Os dias marcados ficam guardados.
func (s *Service) ArchiveHabit(ctx context.Context, m Meta, id string, archived bool) error {
	return s.appendLatest(ctx, m, habitStream(id), func() (string, any, bool, error) {
		h, err := s.q.GetHabit(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, false, ErrNotFound
		}
		if err != nil || (h.Archived == 1) == archived {
			return "", nil, false, err
		}
		if archived {
			return HabitArchived, empty{}, true, nil
		}
		return HabitRestored, empty{}, true, nil
	})
}

// LogHabit registra o hábito num dia (vazio = hoje). Registrar de novo o mesmo dia não faz nada.
func (s *Service) LogHabit(ctx context.Context, m Meta, habit, day string, logged bool) error {
	if !reHabit.MatchString(habit) {
		return fmt.Errorf("%w: nome de hábito inválido", ErrInvalid)
	}
	if day == "" {
		day = s.today()
	}
	if err := checkDay(day, false); err != nil {
		return err
	}
	return s.appendLatest(ctx, m, habitStream(habit), func() (string, any, bool, error) {
		n, err := s.q.HasHabitDay(ctx, views.HasHabitDayParams{Habit: habit, Day: day})
		if err != nil {
			return "", nil, false, err
		}
		if (n > 0) == logged {
			return "", nil, false, nil // já está como pedido
		}
		typ := HabitLogged
		if !logged {
			typ = HabitUnlogged
		}
		return typ, habitDay{Day: day}, true, nil
	})
}

// habits monta a lista do card. A sequência conta o histórico inteiro; em Days vão só os últimos historyDays.
func (s *Service) habits(ctx context.Context, now time.Time) ([]TrackedHabit, error) {
	rows, err := s.q.ListHabits(ctx)
	if err != nil {
		return nil, err
	}
	today, from := now.Format(time.DateOnly), now.AddDate(0, 0, -historyDays).Format(time.DateOnly)
	out := []TrackedHabit{}
	for _, r := range rows {
		all, err := s.q.ListHabitDays(ctx, views.ListHabitDaysParams{Habit: r.ID})
		if err != nil {
			return nil, err
		}
		since := today
		if t, err := time.Parse(time.RFC3339, r.CreatedAt); err == nil {
			since = t.In(s.loc).Format(time.DateOnly)
		}
		if len(all) > 0 && all[0] < since {
			since = all[0]
		}
		recent := []string{}
		for _, d := range all {
			if d >= from {
				recent = append(recent, d)
			}
		}
		out = append(out, TrackedHabit{ID: r.ID, Name: r.Name, Since: since,
			Habit: Habit{Days: recent, Streak: Streak(all, now), DoneToday: contains(all, today)}})
	}
	return out, nil
}
