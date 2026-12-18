package study

import (
	"testing"
	"time"
)

func data(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFind(t *testing.T) {
	tests := []struct {
		name      string
		hoje      string
		wantDate  string
		wantToday bool
		wantNil   bool
	}{
		{"dia com entregáveis", "2026-12-28", "2026-12-28", true, false},
		{"antes da semana: próximo dia", "2026-12-20", "2026-12-28", false, false},
		{"dia livre pula para o próximo", "2026-12-29", "2027-01-01", false, false},
		{"semana que vira o ano", "2027-01-01", "2027-01-01", true, false},
		{"depois do plano", "2027-02-01", "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Find("testdata", data(tt.hoje))
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantNil {
				if got != nil {
					t.Fatalf("quero nil, veio %+v", got)
				}
				return
			}
			if got == nil || got.Date != tt.wantDate || got.IsToday != tt.wantToday {
				t.Fatalf("got %+v, quero data %s hoje=%v", got, tt.wantDate, tt.wantToday)
			}
		})
	}
}

func TestCampos(t *testing.T) {
	d, err := Find("testdata", data("2026-12-28"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Week != "semana-01" || d.Title != "Seg 28/12: primeiro dia" {
		t.Errorf("cabeçalho: %+v", d)
	}
	if d.Objective != "entender o problema." || d.Reading != "Um livro, capítulo 1." || d.English != "What is a domain model?" {
		t.Errorf("campos: %+v", d)
	}
	want := []Item{{"Repositório exemplo criado", true}, {"README de uma página", false}}
	if len(d.Items) != 2 || d.Items[0] != want[0] || d.Items[1] != want[1] {
		t.Errorf("itens = %+v, quero %+v", d.Items, want)
	}
}

func TestPastaQueNaoExiste(t *testing.T) {
	d, err := Find("nao-existe", data("2026-12-28"))
	if err != nil || d != nil {
		t.Fatalf("quero nil sem erro, veio %+v %v", d, err)
	}
}
