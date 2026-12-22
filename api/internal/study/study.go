// Package study lê o plano de estudo em Markdown (semanas/semana-NN.md), acha o dia de estudo
// e marca entregáveis no próprio arquivo.
//
// Formato esperado de cada semana (o mesmo do repositório estudo-plano):
//
//	> 21/12/2026 a 27/12/2026 · ...
//	## Seg 21/12: título do dia
//	- **Objetivo:** ...
//	- **Entregável:**
//	  - [ ] item
//	  - [x] item feito
//	- **Leitura:** ...
//	- **Inglês:** ...
//
// A leitura também é marcável: ao marcar, a linha vira "- [x] **Leitura:** ...".
//
// Um dia sem entregáveis e com "livre" no título é dia de folga.
package study

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// KindReading marca o item que é a leitura do dia; entregáveis têm Kind vazio.
const KindReading = "leitura"

// Item é algo marcável do dia: um entregável ou a leitura.
type Item struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
	Kind string `json:"kind,omitempty"`
	line int    // linha no arquivo, para Toggle
}

// Day é o dia de estudo que o card mostra.
type Day struct {
	Week      string `json:"week"`  // ex.: semana-01
	Title     string `json:"title"` // ex.: Seg 21/12: definir o domínio e criar o repositório
	Date      string `json:"date"`  // AAAA-MM-DD
	IsToday   bool   `json:"isToday"`
	Objective string `json:"objective"`
	Items     []Item `json:"items"`
	Reading   string `json:"reading"`
	English   string `json:"english"`
}

// File é uma semana do plano: nome (semana-01.md), conteúdo e versão (o SHA do blob no GitHub).
type File struct {
	Name string
	Data []byte
	SHA  string
}

// Week é o nome da semana sem a extensão (semana-01).
func (f File) Week() string { return strings.TrimSuffix(f.Name, ".md") }

// Source entrega as semanas do plano.
type Source interface {
	Weeks(ctx context.Context) ([]File, error)
}

// Writer é uma fonte em que dá para gravar: lê uma semana fresca e grava por commit.
type Writer interface {
	Source
	Week(ctx context.Context, name string) (File, error)
	// Commit grava data no lugar da versão sha. ErrStale se o arquivo mudou desde então.
	Commit(ctx context.Context, name string, data []byte, sha, message string) (string, error)
}

// ErrStale: o arquivo mudou desde a leitura; leia de novo e refaça a mudança.
var ErrStale = errors.New("o arquivo mudou desde a leitura")

// ErrNotFound: a semana não existe na fonte.
var ErrNotFound = errors.New("semana não encontrada")

// Dir lê as semanas de uma pasta local (só leitura).
type Dir string

// Weeks lê dir/semanas/semana-*.md. Pasta inexistente devolve nenhuma semana.
func (d Dir) Weeks(context.Context) ([]File, error) {
	paths, err := filepath.Glob(filepath.Join(string(d), "semanas", "semana-*.md"))
	if err != nil {
		return nil, err
	}
	files := make([]File, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: filepath.Base(p), Data: data})
	}
	return files, nil
}

var (
	reRange   = regexp.MustCompile(`(\d{2})/(\d{2})/(\d{4})\s+a\s+(\d{2})/(\d{2})/(\d{4})`)
	reDayDate = regexp.MustCompile(`\b(\d{2})/(\d{2})\b`)
	reItem    = regexp.MustCompile(`^\s+- \[([ xX])\]\s+(.+)$`)
	reField   = regexp.MustCompile(`^- (?:\[([ xX])\] )?\*\*([^*:]+):?\*\*:?\s*(.*)$`)
	reMarkup  = regexp.MustCompile("[`*]")
	reWeek    = regexp.MustCompile(`^semana-\d{2,3}\.md$`)
)

type section struct {
	day   Day
	dates []string
	free  bool
}

// Find devolve o dia de estudo de hoje ou, se hoje não tem, o próximo dia com entregáveis.
// nil quando o plano acabou ou não há semanas.
func Find(files []File, today time.Time) *Day {
	sorted := append([]File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	hoje := today.Format(time.DateOnly)
	var next *Day
	for _, f := range sorted {
		if !reWeek.MatchString(f.Name) {
			continue
		}
		for _, s := range parse(f.Week(), f.Data) {
			for _, d := range s.dates {
				switch {
				case d == hoje && !s.free:
					day := s.day
					day.Date, day.IsToday = d, true
					return &day
				case d > hoje && !s.free && next == nil:
					day := s.day
					day.Date = d
					next = &day
				}
			}
		}
	}
	return next
}

// Toggle marca ou desmarca o item do dia date (AAAA-MM-DD) e devolve o arquivo novo.
// found é false se o dia ou o item não existem; changed é false se já estava como pedido.
// O resto do arquivo (inclusive fins de linha) fica igual.
func Toggle(data []byte, date, item string, checked bool) (out []byte, found, changed bool) {
	for _, s := range parse("", data) {
		if !contains(s.dates, date) {
			continue
		}
		for _, it := range s.day.Items {
			if it.Text != item {
				continue
			}
			if it.Done == checked {
				return data, true, false
			}
			lines := bytes.SplitAfter(data, []byte("\n"))
			line := lines[it.line]
			i := bytes.Index(line, []byte("- ["))
			mark := byte(' ')
			if checked {
				mark = 'x'
			}
			var fixed []byte
			if i >= 0 {
				fixed = append([]byte(nil), line...)
				fixed[i+3] = mark
			} else { // leitura ainda sem caixa: "- **Leitura:**" ganha "[x] " depois do "- "
				fixed = append([]byte("- ["+string(mark)+"] "), line[2:]...)
			}
			lines[it.line] = fixed
			return bytes.Join(lines, nil), true, true
		}
	}
	return data, false, false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func parse(week string, data []byte) []section {
	var (
		secs      []section
		cur       *section
		startYear int
		startMon  int
		inItems   bool
	)
	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if m := reRange.FindStringSubmatch(line); m != nil && startYear == 0 {
			startMon, _ = strconv.Atoi(m[2])
			startYear, _ = strconv.Atoi(m[3])
			continue
		}
		if strings.HasPrefix(line, "## ") {
			if cur != nil {
				secs = append(secs, *cur)
			}
			cur = nil
			inItems = false
			title := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			dates := reDayDate.FindAllStringSubmatch(title, -1)
			if len(dates) == 0 || startYear == 0 {
				continue // "Fechamento da semana" e afins
			}
			s := section{day: Day{Week: week, Title: clean(title), Items: []Item{}}}
			for _, d := range dates {
				day, _ := strconv.Atoi(d[1])
				mon, _ := strconv.Atoi(d[2])
				year := startYear
				if mon < startMon { // semana que vira o ano
					year++
				}
				s.dates = append(s.dates, fmt.Sprintf("%04d-%02d-%02d", year, mon, day))
			}
			s.free = strings.Contains(strings.ToLower(title), "livre")
			cur = &s
			continue
		}
		if cur == nil {
			continue
		}
		if m := reItem.FindStringSubmatch(line); m != nil && inItems {
			cur.day.Items = append(cur.day.Items, Item{Text: clean(m[2]), Done: m[1] != " ", line: n})
			continue
		}
		if m := reField.FindStringSubmatch(line); m != nil {
			inItems = false
			label := strings.ToLower(strings.TrimSpace(m[2]))
			value := clean(m[3])
			switch {
			case strings.HasPrefix(label, "objetivo"):
				cur.day.Objective = value
			case strings.HasPrefix(label, "entreg"):
				inItems = true
			case strings.HasPrefix(label, "leitura"):
				cur.day.Reading = value
				if value != "" {
					done := strings.EqualFold(m[1], "x")
					cur.day.Items = append(cur.day.Items, Item{Text: "Leitura: " + value, Done: done, Kind: KindReading, line: n})
				}
			case strings.HasPrefix(label, "ingl"):
				cur.day.English = value
			}
		}
	}
	if cur != nil {
		secs = append(secs, *cur)
	}
	for i := range secs {
		for _, it := range secs[i].day.Items {
			if it.Kind != KindReading { // leitura sozinha não tira a folga
				secs[i].free = false
			}
		}
	}
	return secs
}

func clean(s string) string {
	return strings.TrimSpace(reMarkup.ReplaceAllString(s, ""))
}
