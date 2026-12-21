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
//	board                              serve a API (/api para a tela, /mcp para os agentes)
//	board importar-todo [-n] ARQUIVO   importa os itens abertos de um TODO.md (-n só mostra)
//	board token criar -agente claude -nome "Claude Code no PC" -escopos ler,escrever,confirmar
//	board token listar
//	board token revogar ID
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
	"strings"
	"syscall"
	"time"

	_ "time/tzdata" // a imagem distroless não tem a base de fusos

	"github.com/eedumarquess/board-personal-project/internal/agentes"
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
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "importar-todo":
			run = func() error { return importTodo(os.Args[2:]) }
		case "token":
			run = func() error { return tokens(os.Args[2:]) }
		}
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
		Handler:           routes(svc, fotos),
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

// routes junta a API da tela e o servidor MCP dos agentes.
func routes(svc *board.Service, fotos photos.Dir) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", agentes.Handler(svc, "fase-3"))
	mux.Handle("/", httpapi.New(svc, fotos))
	return mux
}

// tokens cria, lista e revoga os tokens dos agentes. O segredo só aparece na criação.
func tokens(args []string) error {
	if len(args) == 0 {
		return errors.New("uso: board token criar|listar|revogar")
	}
	svc, closeDB, err := openService(context.Background(), board.Options{})
	if err != nil {
		return err
	}
	defer closeDB()
	ctx := context.Background()
	switch args[0] {
	case "criar":
		fs := flag.NewFlagSet("token criar", flag.ContinueOnError)
		agent := fs.String("agente", "", "claude ou hermes")
		name := fs.String("nome", "", "para que serve, ex.: Claude Code no PC")
		scopes := fs.String("escopos", "ler", "ler, escrever e/ou confirmar, separados por vírgula")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		plain, t, err := svc.CreateToken(ctx, events.Actor(*agent), *name, strings.Split(*scopes, ","))
		if err != nil {
			return err
		}
		fmt.Printf("Token %s (%s, %s) criado. Guarde agora, ele não aparece de novo:\n\n%s\n", t.ID, t.Agent, strings.Join(t.Scopes, ","), plain)
	case "listar":
		list, err := svc.ListTokens(ctx)
		if err != nil {
			return err
		}
		for _, t := range list {
			state := "ativo"
			if t.RevokedAt != "" {
				state = "revogado em " + t.RevokedAt
			}
			used := t.LastUsedAt
			if used == "" {
				used = "nunca"
			}
			fmt.Printf("%s  %-7s  %-30s  %-24s  usado: %-20s  %s\n", t.ID, t.Agent, t.Name, strings.Join(t.Scopes, ","), used, state)
		}
	case "revogar":
		if len(args) != 2 {
			return errors.New("uso: board token revogar ID")
		}
		if err := svc.RevokeToken(ctx, args[1]); err != nil {
			return err
		}
		fmt.Println("Token revogado.")
	default:
		return fmt.Errorf("subcomando desconhecido %q: use criar, listar ou revogar", args[0])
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
