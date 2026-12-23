package board

import (
	"testing"
	"testing/fstest"
)

func TestTiposDeCardEmbutidos(t *testing.T) {
	if len(cardTypeList) != 11 || len(CardTypes) != 11 {
		t.Fatalf("%d tipos, quero 11", len(cardTypeList))
	}
	if first, last := cardTypeList[0].Type, cardTypeList[10].Type; first != "missoes" || last != "tocador" {
		t.Errorf("ordem do menu: começa em %s e termina em %s", first, last)
	}
	nota := CardTypes["nota"]
	if nota.Name != "Post-it" || nota.W != 220 || nota.H != 190 || nota.Color != "#fff3a3" || string(nota.Content) != `{"text":""}` {
		t.Errorf("post-it: %+v (conteúdo %s)", nota, nota.Content)
	}
}

func TestTipoDeCardEstragado(t *testing.T) {
	const bom = `{"order":1,"name":"X","w":200,"h":200,"color":"#ffffff","content":{}}`
	arquivo := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	if _, err := loadCardTypes(fstest.MapFS{"cards/x.json": arquivo(bom)}); err != nil {
		t.Fatalf("o arquivo bom não passou: %v", err)
	}
	casos := map[string]fstest.MapFS{
		"campo desconhecido": {"cards/x.json": arquivo(`{"order":1,"name":"X","w":200,"h":200,"color":"#ffffff","content":{},"cor":1}`)},
		"sem nome":           {"cards/x.json": arquivo(`{"order":1,"w":200,"h":200,"color":"#ffffff","content":{}}`)},
		"pequeno demais":     {"cards/x.json": arquivo(`{"order":1,"name":"X","w":10,"h":200,"color":"#ffffff","content":{}}`)},
		"cor inválida":       {"cards/x.json": arquivo(`{"order":1,"name":"X","w":200,"h":200,"color":"red","content":{}}`)},
		"conteúdo não-obj":   {"cards/x.json": arquivo(`{"order":1,"name":"X","w":200,"h":200,"color":"#ffffff","content":[1]}`)},
		"sem conteúdo":       {"cards/x.json": arquivo(`{"order":1,"name":"X","w":200,"h":200,"color":"#ffffff"}`)},
		"ordem repetida":     {"cards/x.json": arquivo(bom), "cards/y.json": arquivo(bom)},
	}
	for nome, fsys := range casos {
		if _, err := loadCardTypes(fsys); err == nil {
			t.Errorf("%s: passou", nome)
		}
	}
}
