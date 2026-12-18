// Command board serve a API do quadro pessoal.
//
// Configuração (só variáveis de ambiente):
//
//	BOARD_ADDR        endereço (padrão 127.0.0.1:8080; no compose, :8080)
//	BOARD_DB          arquivo SQLite (padrão board.db)
//	BOARD_FOTOS_DIR   pasta das fotos, fora do git (padrão ../fotos)
//	BOARD_ESTUDO_DIR  pasta com semanas/semana-NN.md (vazio desliga o card de estudo)
//	BOARD_TZ          fuso do "hoje" (padrão America/Sao_Paulo)
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "time/tzdata" // a imagem distroless não tem a base de fusos

	"github.com/eedumarquess/board-personal-project/internal/board"
	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/httpapi"
	"github.com/eedumarquess/board-personal-project/internal/photos"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

func main() {
	if err := run(); err != nil {
		slog.Error("board parou", "erro", err)
		os.Exit(1)
	}
}

func run() error {
	// Em desenvolvimento escuta só na própria máquina; o compose define ":8080".
	addr := env("BOARD_ADDR", "127.0.0.1:8080")
	loc, err := time.LoadLocation(env("BOARD_TZ", "America/Sao_Paulo"))
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := events.Open(ctx, env("BOARD_DB", "board.db"), board.Project)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := views.Migrate(ctx, store.DB()); err != nil {
		return err
	}

	fotos := photos.Dir(env("BOARD_FOTOS_DIR", "../fotos"))
	svc := board.New(store, board.Options{Location: loc, StudyDir: os.Getenv("BOARD_ESTUDO_DIR"), Photos: fotos})
	if err := svc.EnsureBoard(ctx); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(svc, fotos),
		ReadHeaderTimeout: 5 * time.Second,
	}

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("board ouvindo", "addr", addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
