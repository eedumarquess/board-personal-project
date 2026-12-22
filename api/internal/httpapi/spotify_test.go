package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eedumarquess/board-personal-project/internal/spotify"
)

func TestSpotify(t *testing.T) {
	contas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"acesso","refresh_token":"renova","expires_in":3600}`))
	}))
	defer contas.Close()
	h := Spotify(spotify.New(spotify.Config{ClientID: "id", RedirectURL: "http://127.0.0.1:8080/api/spotify/volta",
		File: filepath.Join(t.TempDir(), "spotify.json"), AccountsURL: contas.URL}))

	if r := pedir(h, "GET", "/api/spotify", ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"ligado":false`) {
		t.Fatalf("status: %d %s", r.Code, r.Body)
	}
	if r := pedir(h, "POST", "/api/spotify/token", `{}`); r.Code != http.StatusUnauthorized {
		t.Errorf("token sem login: %d", r.Code)
	}
	// formulário de outro site não pega o token
	if r := pedir(h, "POST", "/api/spotify/token", ""); r.Code != http.StatusUnsupportedMediaType {
		t.Errorf("token sem JSON: %d", r.Code)
	}

	r := pedir(h, "POST", "/api/spotify/entrar", `{"volta":"http://localhost:5173/"}`)
	var login struct{ URL string }
	r.json(t, &login)
	u, err := url.Parse(login.URL)
	if err != nil || r.Code != 200 {
		t.Fatalf("entrar: %d %v", r.Code, err)
	}
	if r := pedir(h, "GET", "/api/spotify/volta?code=c&state=inventado", ""); r.Code != http.StatusBadRequest {
		t.Errorf("state inventado: %d", r.Code)
	}
	r = pedir(h, "GET", "/api/spotify/volta?code=c&state="+u.Query().Get("state"), "")
	if r.Code != http.StatusSeeOther || r.Header().Get("Location") != "http://localhost:5173/" {
		t.Fatalf("volta: %d %q", r.Code, r.Header().Get("Location"))
	}
	r = pedir(h, "POST", "/api/spotify/token", `{}`)
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"token":"acesso"`) || strings.Contains(r.Body.String(), "renova") {
		t.Errorf("token: %d %s", r.Code, r.Body)
	}
	if r := pedir(h, "POST", "/api/spotify/sair", `{}`); r.Code != http.StatusNoContent {
		t.Errorf("sair: %d", r.Code)
	}
	if r := pedir(h, "GET", "/api/spotify", ""); !strings.Contains(r.Body.String(), `"ligado":false`) {
		t.Errorf("depois de sair: %s", r.Body)
	}
}
