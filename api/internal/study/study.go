// Package study lê o plano de estudo em Markdown (semanas/semana-NN.md) e acha o dia de estudo.
//
// Formato esperado de cada semana (o mesmo de 04-estudo/plano):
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
// Um dia sem entregáveis e com "livre" no título é dia de folga.
package study

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Item é um entregável do dia.
type Item struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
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

var (
	reRange   = regexp.MustCompile(`(\d{2})/(\d{2})/(\d{4})\s+a\s+(\d{2})/(\d{2})/(\d{4})`)
	reDayDate = regexp.MustCompile(`\b(\d{2})/(\d{2})\b`)
	reItem    = regexp.MustCompile(`^\s+- \[([ xX])\]\s+(.+)$`)
	reField   = regexp.MustCompile(`^- \*\*([^*:]+):?\*\*:?\s*(.*)$`)
	reMarkup  = regexp.MustCompile("[`*]")
)

type section struct {
	day   Day
	dates []string
	free  bool
}

// Find devolve o dia de estudo de hoje ou, se hoje não tem, o próximo dia com entregáveis.
// nil quando o plano acabou ou a pasta não existe.
func Find(dir string, today time.Time) (*Day, error) {
	files, err := filepath.Glob(filepath.Join(dir, "semanas", "semana-*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	hoje := today.Format(time.DateOnly)
	var next *Day
	for _, f := range files {
		secs, err := parseFile(f)
		if err != nil {
			return nil, err
		}
		for _, s := range secs {
			for _, d := range s.dates {
				switch {
				case d == hoje && !s.free:
					day := s.day
					day.Date, day.IsToday = d, true
					return &day, nil
				case d > hoje && !s.free && next == nil:
					day := s.day
					day.Date = d
					next = &day
				}
			}
		}
	}
	return next, nil
}

func parseFile(path string) ([]section, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	week := strings.TrimSuffix(filepath.Base(path), ".md")
	var (
		secs      []section
		cur       *section
		startYear int
		startMon  int
		inItems   bool
	)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t")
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
			cur.day.Items = append(cur.day.Items, Item{Text: clean(m[2]), Done: m[1] != " "})
			continue
		}
		if m := reField.FindStringSubmatch(line); m != nil {
			inItems = false
			label := strings.ToLower(strings.TrimSpace(m[1]))
			value := clean(m[2])
			switch {
			case strings.HasPrefix(label, "objetivo"):
				cur.day.Objective = value
			case strings.HasPrefix(label, "entreg"):
				inItems = true
			case strings.HasPrefix(label, "leitura"):
				cur.day.Reading = value
			case strings.HasPrefix(label, "ingl"):
				cur.day.English = value
			}
		}
	}
	if cur != nil {
		secs = append(secs, *cur)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("ler %s: %w", path, err)
	}
	for i := range secs {
		if len(secs[i].day.Items) > 0 {
			secs[i].free = false
		}
	}
	return secs, nil
}

func clean(s string) string {
	return strings.TrimSpace(reMarkup.ReplaceAllString(s, ""))
}
