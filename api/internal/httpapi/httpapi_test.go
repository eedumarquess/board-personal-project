package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"health responde ok", http.MethodGet, "/api/health", http.StatusOK, `{"status":"ok"}`},
		{"health só aceita GET", http.MethodPost, "/api/health", http.StatusMethodNotAllowed, ""},
		{"rota desconhecida", http.MethodGet, "/api/nada", http.StatusNotFound, ""},
	}

	handler := New()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, quero %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && strings.TrimSpace(rec.Body.String()) != tt.wantBody {
				t.Errorf("corpo = %q, quero %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}
