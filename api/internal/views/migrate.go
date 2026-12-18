// Package views guarda as projeções: tabelas de leitura atualizadas na mesma transação de cada evento.
// As consultas são geradas pelo sqlc a partir de query.sql (rode `sqlc generate` em api/).
package views

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate aplica as migrações que faltam.
func Migrate(ctx context.Context, db *sql.DB) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, mustSub())
	if err != nil {
		return fmt.Errorf("preparar migrações: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("aplicar migrações: %w", err)
	}
	return nil
}

func mustSub() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // só acontece se o embed acima mudar de pasta
	}
	return sub
}
