package board

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

//go:embed cards/*.json
var cardFiles embed.FS

// CardType é um tipo de card: o que a API usa ao criar e a tela usa no menu.
// Cada um é um arquivo em cards/, e o nome do arquivo é o tipo.
type CardType struct {
	Type    string          `json:"type"`
	Order   int             `json:"order"` // posição no menu "Adicionar card"
	Name    string          `json:"name"`
	W       int             `json:"w"`
	H       int             `json:"h"`
	Color   string          `json:"color"`
	Content json.RawMessage `json:"content"`
}

// cardTypeList está na ordem do menu; CardTypes, pelo tipo.
var cardTypeList = mustLoadCardTypes(cardFiles)

// CardTypes são os tipos de card do quadro.
var CardTypes = byType(cardTypeList)

func byType(list []CardType) map[string]CardType {
	m := make(map[string]CardType, len(list))
	for _, t := range list {
		m[t.Type] = t
	}
	return m
}

func mustLoadCardTypes(fsys fs.FS) []CardType {
	list, err := loadCardTypes(fsys)
	if err != nil {
		panic(err) // os arquivos vão dentro do binário: erro aqui é erro de código
	}
	return list
}

// loadCardTypes lê e confere os JSONs de cards/.
func loadCardTypes(fsys fs.FS) ([]CardType, error) {
	files, err := fs.Glob(fsys, "cards/*.json")
	if err != nil {
		return nil, err
	}
	list := make([]CardType, 0, len(files))
	orders := map[int]string{}
	for _, file := range files {
		t, err := loadCardType(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if other, ok := orders[t.Order]; ok {
			return nil, fmt.Errorf("%s: mesma ordem de %s", file, other)
		}
		orders[t.Order] = file
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b CardType) int { return cmp.Compare(a.Order, b.Order) })
	return list, nil
}

func loadCardType(fsys fs.FS, file string) (CardType, error) {
	var t CardType
	raw, err := fs.ReadFile(fsys, file)
	if err != nil {
		return t, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // nome de campo errado não passa calado
	if err := dec.Decode(&t); err != nil {
		return t, err
	}
	t.Type = strings.TrimSuffix(path.Base(file), ".json")
	if t.Name == "" {
		return t, fmt.Errorf("%w: sem nome", ErrInvalid)
	}
	if err := checkGeometry(0, 0, t.W, t.H); err != nil {
		return t, err
	}
	if err := checkLook(t.Color, t.Name); err != nil {
		return t, err
	}
	t.Content, err = checkContent(t.Content) // objeto, e sem as quebras de linha do arquivo
	return t, err
}
