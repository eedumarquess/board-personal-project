// Command board serve a API do quadro pessoal.
//
// Configuração (só variáveis de ambiente):
//
//	BOARD_ADDR            endereço (padrão 127.0.0.1:8080; no compose, :8080)
//	BOARD_DB              arquivo SQLite (padrão board.db)
//	BOARD_FOTOS_DIR       pasta das fotos, fora do git (padrão ../fotos)
//	BOARD_TZ              fuso do "hoje" (padrão America/Sao_Paulo)
//	BOARD_SPOTIFY_CLIENT_ID  app do Spotify para o card Tocador (vazio = card sem música)
//	BOARD_SPOTIFY_REDIRECT   volta do login (padrão http://127.0.0.1:8080/api/spotify/volta)
//	BOARD_SPOTIFY_FILE       onde guardar o login (padrão spotify.json ao lado do banco)
//	BOARD_GITHUB_TOKEN    token com acesso de conteúdo (leitura e escrita) só a esse repositório
//
// O plano de estudo e as preferências ficam no próprio banco (ADR 0014).
//
// Uso:
//
//	board                              serve a API (/api para a tela, /mcp para os agentes)
//	board importar-todo [-n] ARQUIVO   importa os itens abertos de um TODO.md (-n só mostra)
//	board importar-plano PASTA         traz roadmap.md e semanas/ para o banco (não sobrescreve)
//	board token criar -agente claude -nome "Claude Code no PC" -escopos ler,escrever,confirmar
//	board token listar
//	board token revogar ID
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	_ "time/tzdata" // a imagem distroless não tem a base de fusos

	"github.com/eedumarquess/board-personal-project/internal/agentes"
	"github.com/eedumarquess/board-personal-project/internal/backup"
	"github.com/eedumarquess/board-personal-project/internal/board"
	"github.com/eedumarquess/board-personal-project/internal/events"
	"github.com/eedumarquess/board-personal-project/internal/httpapi"
	"github.com/eedumarquess/board-personal-project/internal/photos"
	"github.com/eedumarquess/board-personal-project/internal/spotify"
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
		case "importar-plano":
			run = func() error { return importPlan(os.Args[2:]) }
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

	fotos := photos.Dir(env("BOARD_FOTOS_DIR", "../fotos"))
	svc, db, closeDB, err := openService(ctx, board.Options{Location: loc, Photos: fotos})
	if err != nil {
		return err
	}
	defer closeDB()
	if err := svc.EnsureBoard(ctx); err != nil {
		return err
	}
	go runBackups(ctx, db, loc)

	srv := &http.Server{
		Addr:              addr,
		Handler:           routes(svc, fotos, spotifyClient()),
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

func spotifyClient() *spotify.Client {
	return spotify.New(spotify.Config{
		ClientID:    os.Getenv("BOARD_SPOTIFY_CLIENT_ID"),
		RedirectURL: env("BOARD_SPOTIFY_REDIRECT", "http://127.0.0.1:8080/api/spotify/volta"),
		File:        env("BOARD_SPOTIFY_FILE", filepath.Join(filepath.Dir(env("BOARD_DB", "board.db")), "spotify.json")),
	})
}

// routes junta a API da tela, o login do Spotify e o servidor MCP dos agentes.
func routes(svc *board.Service, fotos photos.Dir, sp *spotify.Client) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", agentes.Handler(svc, "fase-3"))
	mux.Handle("/api/spotify", httpapi.Spotify(sp))
	mux.Handle("/api/spotify/", httpapi.Spotify(sp))
	mux.Handle("/", httpapi.New(svc, fotos))
	return mux
}

// tokens cria, lista e revoga os tokens dos agentes. O segredo só aparece na criação.
func tokens(args []string) error {
	if len(args) == 0 {
		return errors.New("uso: board token criar|listar|revogar")
	}
	svc, _, closeDB, err := openService(context.Background(), board.Options{})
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

func openService(ctx context.Context, opt board.Options) (*board.Service, *sql.DB, func(), error) {
	store, err := events.Open(ctx, env("BOARD_DB", "board.db"), board.Project)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := views.Migrate(ctx, store.DB()); err != nil {
		store.Close()
		return nil, nil, nil, err
	}
	return board.New(store, opt), store.DB(), func() { store.Close() }, nil
}

// Cópias diárias guardadas.
const keepBackups = 14

// runBackups copia o banco uma vez por dia enquanto o board está no ar.
func runBackups(ctx context.Context, db *sql.DB, loc *time.Location) {
	dir := env("BOARD_BACKUP_DIR", filepath.Join(filepath.Dir(env("BOARD_DB", "board.db")), "backups"))
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		path, made, err := backup.Daily(ctx, db, dir, time.Now().In(loc), keepBackups)
		switch {
		case err != nil && ctx.Err() == nil:
			slog.Warn("backup falhou", "erro", err)
		case made:
			slog.Info("backup do dia gravado", "arquivo", path)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// importPlan traz o plano de uma pasta para o banco. O que já existe no banco não é sobrescrito.
func importPlan(args []string) error {
	if len(args) != 1 {
		return errors.New("uso: board importar-plano PASTA")
	}
	ctx := context.Background()
	svc, _, closeDB, err := openService(ctx, board.Options{})
	if err != nil {
		return err
	}
	defer closeDB()
	weeks, err := study.Dir(args[0]).Weeks(ctx)
	if err != nil {
		return err
	}
	docs := map[string][]byte{}
	if data, err := os.ReadFile(filepath.Join(args[0], "roadmap.md")); err == nil {
		docs[board.Roadmap] = data
	}
	for _, w := range weeks {
		if docs[w.Week()], err = svc.ImportMarks(ctx, w.Week(), w.Data); err != nil {
			return err
		}
	}
	if len(docs) == 0 {
		return fmt.Errorf("nada para importar em %s", args[0])
	}
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		if _, err := svc.StudyDoc(ctx, name); err == nil {
			fmt.Println(name, "já está no banco, pulei")
			continue
		} else if !errors.Is(err, board.ErrNotFound) {
			return err
		}
		if err := svc.SaveStudyDoc(ctx, board.Meta{Actor: events.Sistema}, name, string(docs[name])); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		fmt.Println(name, "importado")
	}
	return nil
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
	svc, _, closeDB, err := openService(context.Background(), board.Options{Location: loc})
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
