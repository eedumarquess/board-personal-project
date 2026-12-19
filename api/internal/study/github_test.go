package study

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGitHub imita a API de conteúdo do GitHub para uma pasta semanas/.
type fakeGitHub struct {
	mu      sync.Mutex
	files   map[string]string // nome -> conteúdo
	calls   map[string]int    // "GET lista", "GET semana-01.md", "PUT semana-01.md"
	commits []map[string]any
	down    bool
}

func blobSHA(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		http.Error(w, `{"message":"fora do ar"}`, http.StatusBadGateway)
		return
	}
	if r.Header.Get("Authorization") != "Bearer tk" {
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		return
	}
	const prefix = "/repos/eu/plano/contents/semanas"
	name := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, prefix), "/")
	switch {
	case r.Method == http.MethodGet && name == "":
		f.calls["GET lista"]++
		var list []map[string]string
		etag := ""
		for n, c := range f.files {
			list = append(list, map[string]string{"name": n, "type": "file", "sha": blobSHA(c)})
			etag += blobSHA(c)
		}
		etag = `"` + blobSHA(etag) + `"`
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		_ = json.NewEncoder(w).Encode(list)
	case r.Method == http.MethodGet:
		f.calls["GET "+name]++
		c, ok := f.files[name]
		if !ok {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		enc := base64.StdEncoding.EncodeToString([]byte(c))
		_ = json.NewEncoder(w).Encode(map[string]string{"name": name, "type": "file", "sha": blobSHA(c), "encoding": "base64", "content": enc[:4] + "\n" + enc[4:]})
	case r.Method == http.MethodPut:
		f.calls["PUT "+name]++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["sha"] != blobSHA(f.files[name]) {
			http.Error(w, `{"message":"is at x but expected y"}`, http.StatusConflict)
			return
		}
		data, _ := base64.StdEncoding.DecodeString(body["content"].(string))
		f.files[name] = string(data)
		f.commits = append(f.commits, body)
		_ = json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"sha": blobSHA(string(data))}})
	default:
		http.Error(w, "", http.StatusMethodNotAllowed)
	}
}

func novoGitHub(t *testing.T) (*GitHub, *fakeGitHub, *time.Time) {
	t.Helper()
	fake := &fakeGitHub{files: map[string]string{"semana-01.md": "> 28/12/2026 a 03/01/2027\n## Seg 28/12: um\n- **Entregável:**\n  - [ ] Item\n", "notas.md": "x"}, calls: map[string]int{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	g := &GitHub{Repo: "eu/plano", Token: "tk", API: srv.URL, TTL: 5 * time.Minute, Now: func() time.Time { return now }}
	return g, fake, &now
}

func TestGitHubLeComCache(t *testing.T) {
	g, fake, now := novoGitHub(t)
	ctx := context.Background()

	files, err := g.Weeks(ctx)
	if err != nil || len(files) != 1 || files[0].Name != "semana-01.md" || !strings.Contains(string(files[0].Data), "[ ] Item") {
		t.Fatalf("semanas: %+v %v", files, err)
	}
	if d := Find(files, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)); d == nil || d.Items[0].Text != "Item" {
		t.Fatalf("dia: %+v", d)
	}

	// dentro do TTL: nenhuma chamada nova
	_, _ = g.Weeks(ctx)
	if fake.calls["GET lista"] != 1 {
		t.Errorf("lista chamada %d vezes", fake.calls["GET lista"])
	}

	// depois do TTL sem mudança: 304, sem baixar o arquivo de novo
	*now = now.Add(6 * time.Minute)
	_, _ = g.Weeks(ctx)
	if fake.calls["GET lista"] != 2 || fake.calls["GET semana-01.md"] != 1 {
		t.Errorf("chamadas: %v", fake.calls)
	}

	// arquivo mudou no GitHub: baixa só ele
	fake.mu.Lock()
	fake.files["semana-01.md"] += "  - [ ] Outro\n"
	fake.mu.Unlock()
	*now = now.Add(6 * time.Minute)
	files, _ = g.Weeks(ctx)
	if fake.calls["GET semana-01.md"] != 2 || !strings.Contains(string(files[0].Data), "Outro") {
		t.Errorf("não pegou a mudança: %v", fake.calls)
	}

	// GitHub fora do ar: segue com o cache
	fake.mu.Lock()
	fake.down = true
	fake.mu.Unlock()
	*now = now.Add(6 * time.Minute)
	if files, err = g.Weeks(ctx); err != nil || len(files) != 1 {
		t.Errorf("sem cache na queda: %v", err)
	}
}

func TestGitHubCommit(t *testing.T) {
	g, fake, _ := novoGitHub(t)
	ctx := context.Background()
	f, err := g.Week(ctx, "semana-01.md")
	if err != nil {
		t.Fatal(err)
	}
	out, _, _ := Toggle(f.Data, "2026-12-28", "Item", true)
	sha, err := g.Commit(ctx, f.Name, out, f.SHA, "board: marca Item")
	if err != nil || sha != blobSHA(string(out)) {
		t.Fatalf("commit: %q %v", sha, err)
	}
	c := fake.commits[0]
	if c["message"] != "board: marca Item" || c["branch"] != "main" || c["author"].(map[string]any)["name"] != "board" {
		t.Errorf("commit: %v", c)
	}

	// gravar em cima da versão velha: ErrStale
	if _, err := g.Commit(ctx, f.Name, out, f.SHA, "de novo"); !errors.Is(err, ErrStale) {
		t.Errorf("quero ErrStale, veio %v", err)
	}
	// o cache já tem a versão gravada
	files, _ := g.Weeks(ctx)
	if !strings.Contains(string(files[0].Data), "[x] Item") {
		t.Errorf("cache: %s", files[0].Data)
	}
}

func TestGitHubErros(t *testing.T) {
	g, _, _ := novoGitHub(t)
	g.Token = "errado"
	if _, err := g.Weeks(context.Background()); err == nil || !strings.Contains(err.Error(), "Bad credentials") {
		t.Errorf("token errado: %v", err)
	}
	g.Token = "tk"
	if _, err := g.Week(context.Background(), "../segredo.md"); err == nil {
		t.Error("nome fora do padrão foi aceito")
	}
}
