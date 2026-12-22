package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/eedumarquess/board-personal-project/internal/spotify"
)

// Spotify monta as rotas do card Tocador: ligar a conta e entregar o token de acesso à tela.
func Spotify(c *spotify.Client) http.Handler {
	s := &spotifyAPI{c}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/spotify", s.status)
	mux.HandleFunc("POST /api/spotify/entrar", s.login)
	mux.HandleFunc("GET /api/spotify/volta", s.callback)
	mux.HandleFunc("POST /api/spotify/token", s.token)
	mux.HandleFunc("POST /api/spotify/sair", s.logout)
	return mux
}

type spotifyAPI struct{ c *spotify.Client }

func (s *spotifyAPI) status(w http.ResponseWriter, _ *http.Request) {
	configured, connected, err := s.c.Status()
	if err != nil {
		spotifyFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"configurado": configured, "ligado": connected, "so_local": s.c.LocalOnly()})
}

func (s *spotifyAPI) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReturnTo string `json:"volta"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := s.c.Login(in.ReturnTo)
	if err != nil {
		spotifyFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": u})
}

// callback é para onde o Spotify manda o navegador depois do login.
func (s *spotifyAPI) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	returnTo, err := s.c.Finish(r.Context(), q.Get("state"), q.Get("code"))
	if err != nil {
		slog.Warn("login do Spotify", "erro", err)
	}
	if returnTo == "" {
		http.Error(w, "Este login do Spotify venceu. Volte ao quadro e tente de novo.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, returnTo, http.StatusSeeOther)
}

func (s *spotifyAPI) token(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	token, expires, err := s.c.Token(r.Context())
	if err != nil {
		spotifyFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "vence": expires.UTC().Format(time.RFC3339)})
}

func (s *spotifyAPI) logout(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	if err := s.c.Logout(); err != nil {
		spotifyFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func spotifyFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, spotify.ErrNotConnected):
		writeJSON(w, http.StatusUnauthorized, errBody{Erro: spotify.ErrNotConnected.Error()})
	case errors.Is(err, spotify.ErrNotConfigured), errors.Is(err, spotify.ErrLogin):
		writeJSON(w, http.StatusBadRequest, errBody{Erro: err.Error()})
	default:
		slog.Error("spotify", "erro", err)
		writeJSON(w, http.StatusBadGateway, errBody{Erro: "O Spotify não respondeu. Tente de novo daqui a pouco."})
	}
}
