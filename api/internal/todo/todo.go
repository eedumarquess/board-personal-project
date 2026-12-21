// Package todo lê uma lista de tarefas em Markdown (checkboxes "- [ ]") para importar no quadro.
package todo

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Item é uma linha "- [ ]" ou "- [x]" da lista.
type Item struct {
	Title string
	Done  bool
}

// MaxTitle é o tamanho máximo do título de uma tarefa no quadro.
const MaxTitle = 200

var (
	reCheck = regexp.MustCompile(`^(\s*)[-*] \[([ xX])\]\s+(.+)$`)
	reBold  = regexp.MustCompile(`^\*\*(.+?)\*\*`)
	reLink  = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	reSpace = regexp.MustCompile(`\s+`)
)

// Parse devolve os itens na ordem do arquivo. Um subitem leva o título do pai na frente
// ("Atualizar a BIOS › Pen drive pronto"). Blocos de código são ignorados.
func Parse(data []byte) []Item {
	type parent struct {
		indent int
		title  string
	}
	var (
		items  []Item
		stack  []parent
		inCode bool
	)
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		m := reCheck.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		indent := len(strings.ReplaceAll(m[1], "\t", "    "))
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		title := Title(m[3])
		if title == "" {
			continue
		}
		full := title
		if len(stack) > 0 {
			full = stack[len(stack)-1].title + " › " + title
		}
		stack = append(stack, parent{indent, title})
		items = append(items, Item{Title: cut(full), Done: m[2] != " "})
	}
	return items
}

// Title tira o Markdown de um item. Se o item começa em negrito, o negrito é o título
// ("**Reiniciar o PC.** Os serviços..." vira "Reiniciar o PC").
func Title(s string) string {
	s = strings.TrimSpace(s)
	if m := reBold.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	s = reLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "`", "", "__", "").Replace(s)
	s = reSpace.ReplaceAllString(strings.TrimSpace(s), " ")
	return strings.TrimRight(s, ".:;, ")
}

func cut(s string) string {
	if utf8.RuneCountInString(s) <= MaxTitle {
		return s
	}
	r := []rune(s)[:MaxTitle-1]
	if i := strings.LastIndex(string(r), " "); i > MaxTitle/2 {
		return string(r)[:i] + "…"
	}
	return string(r) + "…"
}
