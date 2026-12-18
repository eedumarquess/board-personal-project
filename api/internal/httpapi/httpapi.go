// Package httpapi expõe o quadro por HTTP.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// New monta as rotas da API.
func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	return mux
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		slog.Error("resposta do health", "erro", err)
	}
}
