// Command board serve a API do quadro pessoal.
//
// Configuração (só variáveis de ambiente):
//
//	BOARD_ADDR            endereço (padrão 127.0.0.1:8080; no compose, :8080)
//	BOARD_DB              arquivo SQLite (padrão board.db)
//	BOARD_FOTOS_DIR       pasta das fotos, fora do git (padrão ../fotos)
//	BOARD_TZ              fuso do "hoje" (padrão America/Sao_Paulo)
//	BOARD_ESTUDO_REPO     repositório do plano no GitHub (dono/nome); marcar no quadro vira commit
//	BOARD_ESTUDO_BRANCH   branch do plano (padrão main)
//	BOARD_GITHUB_TOKEN    token com acesso de conteúdo (leitura e escrita) só a esse repositório
//	BOARD_ESTUDO_CACHE    de quanto em quanto tempo relê o plano (padrão 5m)
//	BOARD_ESTUDO_DIR      sem repositório: pasta local com semanas/semana-NN.md, só leitura
//
// Sem BOARD_ESTUDO_REPO nem BOARD_ESTUDO_DIR, o card de estudo fica vazio.
//
// Uso:
//
//	board                              serve a API
//	board importar-todo [-n] ARQUIVO   importa os itens abertos de um TODO.md (-n só mostra)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
	"github.com/eedumarquess/board-personal-project/internal/study"
	"github.com/eedumarquess/board-personal-project/internal/todo"
	"github.com/eedumarquess/board-personal-project/internal/views"
)

func main() {
	run := serve
	if len(os.Args) > 1 && os.Args[1] == "importar-todo" {
		run = func() error { return importTodo(os.Args[2:]) }
	}
	if err := run(); err != nil {
		slog.Error("board parou", "erro", err)
		os.Exit(1)
	}
}

func serve() error {
	// Em desenvolvimento escuta só na própria máquina; o compose define ":8080".
	addr := env("BOARD_ADDR", "127.0.0.1:8080")
	loc, err := time.LoadLocation(env("BOARD_TZ", "America/Sao_Paulo"))
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	src, err := studySource()
	if err != nil {
		return err
	}
	fotos := photos.Dir(env("BOARD_FOTOS_DIR", "../fotos"))
	svc, closeDB, err := openService(ctx, board.Options{Location: loc, Study: src, Photos: fotos})
	if err != nil {
		return err
	}
	defer closeDB()
	if err := svc.EnsureBoard(ctx); err != nil {
		return err
	}
	go svc.RunStudySync(ctx, time.Minute)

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

func openService(ctx context.Context, opt board.Options) (*board.Service, func(), error) {
	store, err := events.Open(ctx, env("BOARD_DB", "board.db"), board.Project)
	if err != nil {
		return nil, nil, err
	}
	if err := views.Migrate(ctx, store.DB()); err != nil {
		store.Close()
		return nil, nil, err
	}
	return board.New(store, opt), func() { store.Close() }, nil
}

// studySource escolhe de onde vem o plano: GitHub (lê e grava) ou pasta local (só lê).
func studySource() (study.Source, error) {
	if repo := os.Getenv("BOARD_ESTUDO_REPO"); repo != "" {
		token := os.Getenv("BOARD_GITHUB_TOKEN")
		if token == "" {
			return nil, errors.New("BOARD_ESTUDO_REPO precisa de BOARD_GITHUB_TOKEN")
		}
		ttl, err := time.ParseDuration(env("BOARD_ESTUDO_CACHE", "5m"))
		if err != nil {
			return nil, fmt.Errorf("BOARD_ESTUDO_CACHE: %w", err)
		}
		slog.Info("plano de estudo no GitHub", "repo", repo)
		return &study.GitHub{Repo: repo, Branch: os.Getenv("BOARD_ESTUDO_BRANCH"), Token: token, TTL: ttl}, nil
	}
	if dir := os.Getenv("BOARD_ESTUDO_DIR"); dir != "" {
		return study.Dir(dir), nil
	}
	return nil, nil
}

// importTodo importa os itens abertos de um TODO.md como tarefas (ator sistema).
func importTodo(args []string) error {
	fs := flag.NewFlagSet("importar-todo", flag.ContinueOnError)
	dry := fs.Bool("n", false, "só mostra o que seria importado")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("uso: board importar-todo [-n] ARQUIVO")
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	items := todo.Parse(data)
	open := 0
	for _, it := range items {
		if !it.Done {
			open++
			if *dry {
				fmt.Println("[ ]", it.Title)
			}
		}
	}
	if *dry {
		fmt.Printf("%d itens abertos seriam importados (%d já feitos ficam de fora).\n", open, len(items)-open)
		return nil
	}
	loc, err := time.LoadLocation(env("BOARD_TZ", "America/Sao_Paulo"))
	if err != nil {
		return err
	}
	svc, closeDB, err := openService(context.Background(), board.Options{Location: loc})
	if err != nil {
		return err
	}
	defer closeDB()
	created, existing, err := svc.ImportTasks(context.Background(), items)
	fmt.Printf("%d tarefas criadas, %d já existiam.\n", created, existing)
	return err
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
