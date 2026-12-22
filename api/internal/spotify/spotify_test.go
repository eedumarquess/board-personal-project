package spotify

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// falso imita o accounts.spotify.com e guarda o último formulário recebido.
type falso struct {
	*httptest.Server
	form   url.Values
	status int
	corpo  string
	vezes  int
}

func novoFalso(t *testing.T) *falso {
	f := &falso{status: 200, corpo: `{"access_token":"a1","refresh_token":"r1","expires_in":3600}`}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.form = r.PostForm
		f.vezes++
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.corpo))
	}))
	t.Cleanup(f.Close)
	return f
}

func novo(t *testing.T, f *falso, agora *time.Time) *Client {
	return New(Config{ClientID: "id", RedirectURL: "http://127.0.0.1:8080/api/spotify/volta", AccountsURL: f.URL,
		File: filepath.Join(t.TempDir(), "spotify.json"), Now: func() time.Time { return *agora }})
}

func entrar(t *testing.T, c *Client) url.Values {
	t.Helper()
	raw, err := c.Login("http://localhost:5173/")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func TestLoginComPKCE(t *testing.T) {
	f, agora := novoFalso(t), time.Now()
	c := novo(t, f, &agora)
	q := entrar(t, c)
	if q.Get("redirect_uri") != "http://127.0.0.1:8080/api/spotify/volta" || q.Get("code_challenge_method") != "S256" {
		t.Errorf("pedido de login: %v", q)
	}
	volta, err := c.Finish(t.Context(), q.Get("state"), "codigo")
	if err != nil || volta != "http://localhost:5173/" {
		t.Fatalf("volta %q, erro %v", volta, err)
	}
	sum := sha256.Sum256([]byte(f.form.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != q.Get("code_challenge") {
		t.Error("o verificador não corresponde ao desafio enviado")
	}
	if _, ligado, _ := c.Status(); !ligado {
		t.Error("deveria estar ligado")
	}
	// o state vale uma vez só
	if _, err := c.Finish(t.Context(), q.Get("state"), "codigo"); !errors.Is(err, ErrLogin) {
		t.Errorf("state repetido: %v", err)
	}
}

func TestLoginRecusadoOuVencido(t *testing.T) {
	f, agora := novoFalso(t), time.Now()
	c := novo(t, f, &agora)
	if volta, err := c.Finish(t.Context(), entrar(t, c).Get("state"), ""); !errors.Is(err, ErrLogin) || volta == "" {
		t.Errorf("recusado: volta %q, erro %v", volta, err)
	}
	state := entrar(t, c).Get("state")
	agora = agora.Add(loginTTL + time.Second)
	if _, err := c.Finish(t.Context(), state, "codigo"); !errors.Is(err, ErrLogin) {
		t.Errorf("vencido: %v", err)
	}
	if _, err := c.Login("javascript:alert(1)"); !errors.Is(err, ErrLogin) {
		t.Errorf("volta inválida: %v", err)
	}
	if f.vezes != 0 {
		t.Errorf("não deveria ter pedido token (%d vezes)", f.vezes)
	}
}

func TestRenovacao(t *testing.T) {
	f, agora := novoFalso(t), time.Now()
	c := novo(t, f, &agora)
	if _, _, err := c.Token(t.Context()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("sem login: %v", err)
	}
	if _, err := c.Finish(t.Context(), entrar(t, c).Get("state"), "codigo"); err != nil {
		t.Fatal(err)
	}
	if tok, _, err := c.Token(t.Context()); err != nil || tok != "a1" || f.vezes != 1 {
		t.Fatalf("token novo não precisa de renovação: %q %v (%d pedidos)", tok, err, f.vezes)
	}

	// resposta sem refresh_token: vale o antigo
	agora = agora.Add(58 * time.Minute)
	f.corpo = `{"access_token":"a2","expires_in":3600}`
	if tok, _, err := c.Token(t.Context()); err != nil || tok != "a2" || f.form.Get("refresh_token") != "r1" {
		t.Fatalf("renovação: %q %v %v", tok, err, f.form)
	}
	// resposta com refresh_token: troca
	agora = agora.Add(time.Hour)
	f.corpo = `{"access_token":"a3","refresh_token":"r2","expires_in":3600}`
	if _, _, err := c.Token(t.Context()); err != nil || f.form.Get("refresh_token") != "r1" {
		t.Fatal(err, f.form)
	}
	raw, _ := os.ReadFile(c.cfg.File)
	var s saved
	if err := json.Unmarshal(raw, &s); err != nil || s.Refresh != "r2" {
		t.Errorf("guardou %q, %v", s.Refresh, err)
	}

	// Spotify fora do ar: o login continua valendo
	agora = agora.Add(time.Hour)
	f.status, f.corpo = 503, ``
	if _, _, err := c.Token(t.Context()); err == nil || errors.Is(err, ErrNotConnected) {
		t.Errorf("503: %v", err)
	}
	if _, ligado, _ := c.Status(); !ligado {
		t.Error("503 não pode desligar a conta")
	}
	// autorização encerrada: esquece
	f.status, f.corpo = 400, `{"error":"invalid_grant"}`
	if _, _, err := c.Token(t.Context()); !errors.Is(err, ErrNotConnected) {
		t.Errorf("invalid_grant: %v", err)
	}
	if _, ligado, _ := c.Status(); ligado {
		t.Error("deveria ter desligado")
	}
}

func TestSemConfiguracaoESair(t *testing.T) {
	c := New(Config{})
	if conf, ligado, err := c.Status(); conf || ligado || err != nil {
		t.Errorf("status: %v %v %v", conf, ligado, err)
	}
	if _, err := c.Login("http://localhost/"); !errors.Is(err, ErrNotConfigured) {
		t.Error(err)
	}
	f, agora := novoFalso(t), time.Now()
	c = novo(t, f, &agora)
	if err := c.Logout(); err != nil {
		t.Errorf("sair sem estar ligado: %v", err)
	}
	if _, err := c.Finish(t.Context(), entrar(t, c).Get("state"), "codigo"); err != nil {
		t.Fatal(err)
	}
	if err := c.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, ligado, _ := c.Status(); ligado {
		t.Error("continuou ligado")
	}
}
