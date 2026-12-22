package study

import (
	"context"
	"strings"
	"testing"
	"time"
)

func semanas(t *testing.T, dir string) []File {
	t.Helper()
	files, err := Dir(dir).Weeks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return files
}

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
			got := Find(semanas(t, "testdata"), data(tt.hoje))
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
	d := Find(semanas(t, "testdata"), data("2026-12-28"))
	if d.Week != "semana-01" || d.Title != "Seg 28/12: primeiro dia" {
		t.Errorf("cabeçalho: %+v", d)
	}
	if d.Objective != "entender o problema." || d.Reading != "Um livro, capítulo 1." || d.English != "What is a domain model?" {
		t.Errorf("campos: %+v", d)
	}
	want := []Item{{Text: "Repositório exemplo criado", Done: true}, {Text: "README de uma página", Done: false}, {Text: "Leitura: Um livro, capítulo 1."}}
	if len(d.Items) != 3 || d.Items[0].Text != want[0].Text || d.Items[0].Done != want[0].Done || d.Items[1].Text != want[1].Text || d.Items[1].Done || d.Items[2].Text != want[2].Text {
		t.Errorf("itens = %+v, quero %+v", d.Items, want)
	}
}

func TestPastaQueNaoExiste(t *testing.T) {
	files := semanas(t, "nao-existe")
	if d := Find(files, data("2026-12-28")); d != nil || len(files) != 0 {
		t.Fatalf("quero nil, veio %+v", d)
	}
}

func TestToggle(t *testing.T) {
	orig := []byte("> 28/12/2026 a 03/01/2027\n\n## Seg 28/12: um\n\n- **Entregável:**\n  - [ ] `README` de uma página\n  - [x] Repo criado\n\n## Ter 29/12: dois\n\n- **Entregável:**\n  - [ ] README de uma página\n")
	tests := []struct {
		name           string
		date, item     string
		checked        bool
		found, changed bool
		want           string // linha esperada no arquivo novo
	}{
		{"marca", "2026-12-28", "README de uma página", true, true, true, "  - [x] `README` de uma página\n"},
		{"desmarca", "2026-12-28", "Repo criado", false, true, true, "  - [ ] Repo criado\n"},
		{"já marcado", "2026-12-28", "Repo criado", true, true, false, ""},
		{"mesmo texto em outro dia", "2026-12-29", "README de uma página", true, true, true, "## Ter 29/12: dois\n\n- **Entregável:**\n  - [x] README"},
		{"item que não existe", "2026-12-28", "Outro", true, false, false, ""},
		{"dia que não existe", "2026-12-30", "Repo criado", true, false, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, found, changed := Toggle(orig, tt.date, tt.item, tt.checked)
			if found != tt.found || changed != tt.changed {
				t.Fatalf("found=%v changed=%v", found, changed)
			}
			if !changed {
				if string(out) != string(orig) {
					t.Fatal("arquivo mudou sem precisar")
				}
				return
			}
			if !strings.Contains(string(out), tt.want) || len(out) != len(orig) {
				t.Fatalf("arquivo novo:\n%s", out)
			}
		})
	}
}

func TestToggleMantemCRLF(t *testing.T) {
	orig := []byte("> 28/12/2026 a 03/01/2027\r\n## Seg 28/12: um\r\n- **Entregável:**\r\n  - [ ] Item\r\n")
	out, _, changed := Toggle(orig, "2026-12-28", "Item", true)
	if !changed || string(out) != strings.Replace(string(orig), "[ ]", "[x]", 1) {
		t.Fatalf("%q", out)
	}
}

func TestLeituraEMarcavel(t *testing.T) {
	data := []byte("> 21/12/2026 a 27/12/2026\r\n## Seg 21/12: x\r\n- **Entregável:**\r\n  - [ ] a\r\n- **Leitura:** cap. 1\r\n\r\n## Qui 24/12: livre\r\n- **Leitura:** opcional\r\n")
	day := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

	got := Find([]File{{Name: "semana-01.md", Data: data}}, day)
	if len(got.Items) != 2 || got.Items[1].Text != "Leitura: cap. 1" || got.Items[1].Kind != KindReading || got.Items[1].Done {
		t.Fatalf("itens: %+v", got.Items)
	}

	marked, found, changed := Toggle(data, "2026-12-21", "Leitura: cap. 1", true)
	if !found || !changed || string(marked) != strings.Replace(string(data), "- **Leitura:** cap. 1", "- [x] **Leitura:** cap. 1", 1) {
		t.Fatalf("marcar: found=%v changed=%v\n%q", found, changed, marked)
	}
	if got := Find([]File{{Name: "semana-01.md", Data: marked}}, day); !got.Items[1].Done || got.Reading != "cap. 1" {
		t.Fatalf("relido: %+v", got)
	}
	unmarked, _, changed := Toggle(marked, "2026-12-21", "Leitura: cap. 1", false)
	if !changed || !strings.Contains(string(unmarked), "- [ ] **Leitura:** cap. 1\r\n") {
		t.Fatalf("desmarcar: %q", unmarked)
	}
	// leitura num dia livre não tira a folga
	if next := Find([]File{{Name: "semana-01.md", Data: data}}, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)); next != nil {
		t.Fatalf("dia livre virou dia de estudo: %+v", next)
	}
}
