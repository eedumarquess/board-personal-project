// Package spotify cuida da conta do Spotify usada pelo card Tocador (ADR 0017).
//
// Aqui ficam só o login (Authorization Code com PKCE, sem client secret) e a renovação do token.
// Tocar, pausar e listar é a tela que faz, direto com o Spotify, usando o token de acesso daqui.
// O token de renovação nunca sai do servidor: fica num arquivo ao lado do banco, fora das cópias
// diárias.
package spotify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const accountsURL = "https://accounts.spotify.com"

// Permissões: tocar no navegador, controlar outros aparelhos e ler as playlists.
const scopes = "streaming user-read-email user-read-private user-read-playback-state user-modify-playback-state playlist-read-private playlist-read-collaborative"

const (
	loginTTL   = 10 * time.Minute // tempo para terminar o login na página do Spotify
	maxPending = 20
	minLife    = 5 * time.Minute // token com menos vida que isso é renovado antes de ser entregue
)

var (
	// ErrNotConfigured: falta o BOARD_SPOTIFY_CLIENT_ID.
	ErrNotConfigured = errors.New("spotify não configurado: defina BOARD_SPOTIFY_CLIENT_ID")
	// ErrNotConnected: ninguém fez login, ou o Spotify encerrou a autorização.
	ErrNotConnected = errors.New("a conta do Spotify não está ligada")
	// ErrLogin: a volta do login não corresponde a um pedido feito aqui, ou foi recusada.
	ErrLogin = errors.New("não deu para concluir o login do Spotify")
)

// Config vem das variáveis de ambiente.
type Config struct {
	ClientID    string
	RedirectURL string // cadastrada igual no painel do Spotify
	File        string // onde fica o token
	AccountsURL string // padrão accounts.spotify.com; os testes trocam
	HTTP        *http.Client
	Now         func() time.Time
}

// Client guarda a conta ligada. Seguro para uso concorrente.
type Client struct {
	cfg Config

	mu      sync.Mutex // também garante uma renovação por vez: o Spotify pode trocar o token de renovação
	pending map[string]pending
}

type pending struct {
	verifier string
	returnTo string
	expires  time.Time
}

type saved struct {
	Refresh string    `json:"refresh_token"`
	Access  string    `json:"access_token"`
	Expires time.Time `json:"expires"`
}

// New cria o cliente. Sem ClientID ele responde, mas todo login dá ErrNotConfigured.
func New(cfg Config) *Client {
	if cfg.AccountsURL == "" {
		cfg.AccountsURL = accountsURL
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 15 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Client{cfg: cfg, pending: map[string]pending{}}
}

// Status diz se há client ID e se há uma conta ligada.
func (c *Client) Status() (configured, connected bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.ClientID == "" {
		return false, false, nil
	}
	_, err = c.load()
	if errors.Is(err, ErrNotConnected) {
		return true, false, nil
	}
	return true, err == nil, err
}

// LocalOnly diz se a volta do login só funciona na máquina onde o quadro roda.
func (c *Client) LocalOnly() bool {
	u, err := url.Parse(c.cfg.RedirectURL)
	return err == nil && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

// Login começa um login e devolve a página do Spotify para onde mandar o navegador.
// returnTo é a página do quadro que recebe o Eduardo de volta.
func (c *Client) Login(returnTo string) (string, error) {
	if c.cfg.ClientID == "" {
		return "", ErrNotConfigured
	}
	u, err := url.Parse(returnTo)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%w: endereço de volta inválido", ErrLogin)
	}
	state, verifier := random(), random()
	sum := sha256.Sum256([]byte(verifier))

	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.cfg.Now()
	for k, p := range c.pending {
		if now.After(p.expires) || len(c.pending) >= maxPending {
			delete(c.pending, k)
		}
	}
	c.pending[state] = pending{verifier: verifier, returnTo: returnTo, expires: now.Add(loginTTL)}

	q := url.Values{
		"client_id":             {c.cfg.ClientID},
		"response_type":         {"code"},
		"redirect_uri":          {c.cfg.RedirectURL},
		"scope":                 {scopes},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	return c.cfg.AccountsURL + "/authorize?" + q.Encode(), nil
}

// Finish troca o código da volta pelo token. returnTo vem preenchido sempre que o state é
// conhecido, mesmo com erro, para a tela explicar o que houve.
func (c *Client) Finish(ctx context.Context, state, code string) (returnTo string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.pending[state]
	delete(c.pending, state) // cada state vale uma vez
	if !ok || c.cfg.Now().After(p.expires) {
		return "", fmt.Errorf("%w: pedido desconhecido ou vencido", ErrLogin)
	}
	if code == "" {
		return p.returnTo, fmt.Errorf("%w: acesso recusado", ErrLogin)
	}
	_, err = c.exchange(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.cfg.RedirectURL},
		"client_id":     {c.cfg.ClientID},
		"code_verifier": {p.verifier},
	}, "")
	return p.returnTo, err
}

// Token devolve um token de acesso com pelo menos alguns minutos de vida.
func (c *Client) Token(ctx context.Context) (string, time.Time, error) {
	if c.cfg.ClientID == "" {
		return "", time.Time{}, ErrNotConfigured
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.load()
	if err != nil {
		return "", time.Time{}, err
	}
	if s.Access != "" && s.Expires.Sub(c.cfg.Now()) > minLife {
		return s.Access, s.Expires, nil
	}
	s, err = c.exchange(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {s.Refresh},
		"client_id":     {c.cfg.ClientID},
	}, s.Refresh)
	return s.Access, s.Expires, err
}

// Logout esquece a conta.
func (c *Client) Logout() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.forget()
}

func (c *Client) forget() error {
	if err := os.Remove(c.cfg.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// exchange pede um token e grava o resultado. keep é o token de renovação atual, mantido quando
// a resposta não traz outro.
func (c *Client) exchange(ctx context.Context, form url.Values, keep string) (saved, error) {
	// se a aba fechar no meio, o token novo ainda precisa ser gravado: o antigo pode já não valer
	req, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost, c.cfg.AccountsURL+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return saved{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return saved{}, fmt.Errorf("falar com o Spotify: %w", err)
	}
	defer res.Body.Close()
	var body struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Seconds int    `json:"expires_in"`
		Error   string `json:"error"`
	}
	derr := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body)
	if res.StatusCode != http.StatusOK {
		if body.Error == "invalid_grant" && keep != "" {
			// venceu (180 dias) ou foi revogado: só um login novo resolve
			return saved{}, errors.Join(ErrNotConnected, c.forget())
		}
		if body.Error == "invalid_grant" {
			return saved{}, fmt.Errorf("%w: código recusado", ErrLogin)
		}
		// client ID errado, limite de pedidos ou Spotify fora do ar: o login guardado continua valendo
		return saved{}, fmt.Errorf("spotify respondeu %d (%s)", res.StatusCode, body.Error)
	}
	if derr != nil || body.Access == "" {
		return saved{}, errors.New("resposta de token do Spotify inválida")
	}
	if body.Refresh == "" {
		body.Refresh = keep
	}
	s := saved{Refresh: body.Refresh, Access: body.Access, Expires: c.cfg.Now().Add(time.Duration(body.Seconds) * time.Second)}
	return s, c.store(s)
}

func (c *Client) load() (saved, error) {
	raw, err := os.ReadFile(c.cfg.File)
	if errors.Is(err, fs.ErrNotExist) {
		return saved{}, ErrNotConnected
	}
	if err != nil {
		return saved{}, err
	}
	var s saved
	if err := json.Unmarshal(raw, &s); err != nil || s.Refresh == "" {
		return saved{}, ErrNotConnected // arquivo estragado: um login novo o substitui
	}
	return s, nil
}

func (c *Client) store(s saved) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := c.cfg.File + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.cfg.File)
}

// random devolve 43 caracteres imprevisíveis, o mínimo que o PKCE aceita.
func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // desde o Go 1.24, nunca falha
	return base64.RawURLEncoding.EncodeToString(b)
}
