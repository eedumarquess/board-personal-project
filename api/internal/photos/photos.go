// Package photos lista e serve as fotos de uma pasta montada como volume (nunca do git).
package photos

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var extensions = []string{".avif", ".gif", ".jpeg", ".jpg", ".png", ".webp"}

// Dir é a pasta de fotos. Vazia ou inexistente: o quadro mostra a polaroid sem foto.
type Dir string

// List devolve os nomes dos arquivos de imagem, em ordem.
func (d Dir) List() ([]string, error) {
	if d == "" {
		return []string{}, nil
	}
	entries, err := os.ReadDir(string(d))
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if slices.Contains(extensions, strings.ToLower(filepath.Ext(name))) {
			names = append(names, name)
		}
	}
	return names, nil
}

// Path devolve o caminho de uma foto da lista. ok = false para qualquer nome fora dela
// (o que já barra "../" e afins).
func (d Dir) Path(name string) (string, bool) {
	names, err := d.List()
	if err != nil || !slices.Contains(names, name) {
		return "", false
	}
	return filepath.Join(string(d), name), true
}
