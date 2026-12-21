package study

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// GitHub lê e grava as semanas num repositório pela API de conteúdo do GitHub.
//
// A lista de semanas fica em cache por TTL e é revalidada com ETag (resposta 304 não gasta a
// cota da API). Só os arquivos cujo SHA mudou são baixados de novo. Se o GitHub falhar, o
// cache antigo continua valendo.
type GitHub struct {
	Repo   string // dono/nome
	Branch string // padrão main
	Token  string // token com permissão de conteúdo só nesse repositório
	API    string // padrão https://api.github.com
	TTL    time.Duration
	HTTP   *http.Client
	Now    func() time.Time

	mu      sync.Mutex
	files   map[string]File
	etag    string
	fetched time.Time
}

const commitEmail = "board@users.noreply.github.com"

func (g *GitHub) api() string {
	if g.API != "" {
		return strings.TrimRight(g.API, "/")
	}
	return "https://api.github.com"
}

func (g *GitHub) branch() string {
	if g.Branch != "" {
		return g.Branch
	}
	return "main"
}

func (g *GitHub) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

func (g *GitHub) client() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Weeks devolve as semanas, do cache quando ele ainda vale.
func (g *GitHub) Weeks(ctx context.Context) ([]File, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.files != nil && g.now().Sub(g.fetched) < g.TTL {
		return g.list(), nil
	}
	if err := g.refresh(ctx); err != nil {
		if g.files != nil {
			slog.Warn("estudo: GitHub falhou, usando o cache", "erro", err)
			return g.list(), nil
		}
		return nil, err
	}
	return g.list(), nil
}

func (g *GitHub) list() []File {
	out := make([]File, 0, len(g.files))
	for _, f := range g.files {
		out = append(out, f)
	}
	return out
}

type entry struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	SHA      string `json:"sha"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

func (g *GitHub) refresh(ctx context.Context) error {
	headers := map[string]string{}
	if g.etag != "" && g.files != nil {
		headers["If-None-Match"] = g.etag
	}
	res, body, err := g.do(ctx, http.MethodGet, g.contents("")+"?ref="+url.QueryEscape(g.branch()), nil, headers)
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotModified {
		g.fetched = g.now()
		return nil
	}
	if res.StatusCode == http.StatusNotFound {
		g.files, g.etag, g.fetched = map[string]File{}, "", g.now() // repositório sem a pasta semanas
		return nil
	}
	if res.StatusCode != http.StatusOK {
		return apiError("listar semanas", res, body)
	}
	var entries []entry
	if err := json.Unmarshal(body, &entries); err != nil {
		return fmt.Errorf("listar semanas: %w", err)
	}
	files := map[string]File{}
	for _, e := range entries {
		if e.Type != "file" || !reWeek.MatchString(e.Name) {
			continue
		}
		if old, ok := g.files[e.Name]; ok && old.SHA == e.SHA {
			files[e.Name] = old
			continue
		}
		f, err := g.fetch(ctx, e.Name)
		if err != nil {
			return err
		}
		files[e.Name] = f
	}
	g.files, g.etag, g.fetched = files, res.Header.Get("ETag"), g.now()
	return nil
}

// Week lê uma semana direto do GitHub, sem cache (para gravar em cima da versão atual).
func (g *GitHub) Week(ctx context.Context, name string) (File, error) {
	if !reWeek.MatchString(name) {
		return File{}, fmt.Errorf("semana inválida: %q", name)
	}
	f, err := g.fetch(ctx, name)
	if err != nil {
		return File{}, err
	}
	g.mu.Lock()
	if g.files != nil {
		g.files[name] = f
	}
	g.mu.Unlock()
	return f, nil
}

func (g *GitHub) fetch(ctx context.Context, name string) (File, error) {
	res, body, err := g.do(ctx, http.MethodGet, g.contents(name)+"?ref="+url.QueryEscape(g.branch()), nil, nil)
	if err != nil {
		return File{}, err
	}
	if res.StatusCode == http.StatusNotFound {
		return File{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	if res.StatusCode != http.StatusOK {
		return File{}, apiError("ler "+name, res, body)
	}
	var e entry
	if err := json.Unmarshal(body, &e); err != nil {
		return File{}, fmt.Errorf("ler %s: %w", name, err)
	}
	if e.Encoding != "base64" {
		return File{}, fmt.Errorf("ler %s: codificação inesperada %q", name, e.Encoding)
	}
	data, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(e.Content, "\n", ""))
	if err != nil {
		return File{}, fmt.Errorf("ler %s: %w", name, err)
	}
	return File{Name: name, Data: data, SHA: e.SHA}, nil
}

// Commit grava a semana por cima da versão sha, com autor e committer "board".
func (g *GitHub) Commit(ctx context.Context, name string, data []byte, sha, message string) (string, error) {
	if !reWeek.MatchString(name) {
		return "", fmt.Errorf("semana inválida: %q", name)
	}
	who := map[string]string{"name": "board", "email": commitEmail}
	payload, err := json.Marshal(map[string]any{
		"message":   message,
		"content":   base64.StdEncoding.EncodeToString(data),
		"sha":       sha,
		"branch":    g.branch(),
		"committer": who,
		"author":    who,
	})
	if err != nil {
		return "", err
	}
	res, body, err := g.do(ctx, http.MethodPut, g.contents(name), payload, nil)
	if err != nil {
		return "", err
	}
	switch res.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusConflict, http.StatusUnprocessableEntity:
		// 409: o SHA não é mais o da ponta do branch; 422: o SHA não bate com o arquivo
		return "", fmt.Errorf("%w (%s)", ErrStale, res.Status)
	default:
		return "", apiError("gravar "+name, res, body)
	}
	var out struct {
		Content struct {
			SHA string `json:"sha"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("gravar %s: %w", name, err)
	}
	g.mu.Lock()
	if g.files != nil {
		g.files[name] = File{Name: name, Data: data, SHA: out.Content.SHA}
	}
	g.mu.Unlock()
	return out.Content.SHA, nil
}

func (g *GitHub) contents(name string) string {
	p := "semanas"
	if name != "" {
		p += "/" + url.PathEscape(name)
	}
	return fmt.Sprintf("%s/repos/%s/contents/%s", g.api(), g.Repo, p)
}

func (g *GitHub) do(ctx context.Context, method, u string, payload []byte, headers map[string]string) (*http.Response, []byte, error) {
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "board")
	if g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := g.client().Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("GitHub: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("GitHub: %w", err)
	}
	return res, body, nil
}

func apiError(what string, res *http.Response, body []byte) error {
	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &e)
	if e.Message == "" {
		e.Message = res.Status
	}
	return fmt.Errorf("%s no GitHub: %s (%d)", what, e.Message, res.StatusCode)
}
