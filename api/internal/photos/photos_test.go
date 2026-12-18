package photos

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListEPath(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"b.webp", "a.JPG", "notas.txt", ".oculta.png"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	d := Dir(dir)
	names, err := d.List()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"a.JPG", "b.webp"}) {
		t.Errorf("List = %v", names)
	}
	if _, ok := d.Path("b.webp"); !ok {
		t.Error("b.webp deveria existir")
	}
	for _, ruim := range []string{"notas.txt", "../segredo.png", "..", "", ".oculta.png", "sub.png"} {
		if _, ok := d.Path(ruim); ok {
			t.Errorf("Path(%q) deveria recusar", ruim)
		}
	}
}

func TestPastaAusente(t *testing.T) {
	for _, d := range []Dir{"", Dir(filepath.Join(t.TempDir(), "nada"))} {
		names, err := d.List()
		if err != nil || len(names) != 0 {
			t.Errorf("Dir(%q): %v %v", d, names, err)
		}
	}
}
