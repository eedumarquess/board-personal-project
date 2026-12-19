package todo

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	md := "# TODO\n\n" +
		"- [ ] **Reiniciar o PC.** Os serviços só valem depois (`manutencao-pc/02.md`).\n" +
		"- [x] Fazer o push\n" +
		"  ```powershell\n  - [ ] isto é código\n  ```\n" +
		"- [ ] **Atualizar a BIOS** da placa\n" +
		"  - [ ] Pen drive FAT32 pronto\n" +
		"  - [x] Anotar configs\n" +
		"    - [ ] XMP\n" +
		"- [ ] Ler o [guia](https://exemplo.com/guia) com calma\r\n" +
		"  - Detalhe sem checkbox\n" +
		"* [X] Estrela também vale\n"
	want := []Item{
		{"Reiniciar o PC", false},
		{"Fazer o push", true},
		{"Atualizar a BIOS", false},
		{"Atualizar a BIOS › Pen drive FAT32 pronto", false},
		{"Atualizar a BIOS › Anotar configs", true},
		{"Anotar configs › XMP", false},
		{"Ler o guia com calma", false},
		{"Estrela também vale", true},
	}
	got := Parse([]byte(md))
	if len(got) != len(want) {
		t.Fatalf("got %d itens: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d = %+v, quero %+v", i, got[i], want[i])
		}
	}
}

func TestTituloLongoCorta(t *testing.T) {
	long := strings.Repeat("palavra ", 60)
	got := Parse([]byte("- [ ] " + long))
	if len(got) != 1 || len([]rune(got[0].Title)) > MaxTitle || !strings.HasSuffix(got[0].Title, "…") {
		t.Fatalf("%+v", got)
	}
}
