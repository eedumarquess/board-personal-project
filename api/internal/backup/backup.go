// Package backup faz a cópia diária do banco SQLite.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Padrão dos arquivos diários; cópias feitas à mão, com outro nome, não são apagadas.
const pattern = "board-[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9].db"

// Daily grava a cópia do dia em dir, se ainda não existe, e deixa só as keep mais novas.
// made diz se uma cópia foi criada agora.
func Daily(ctx context.Context, db *sql.DB, dir string, today time.Time, keep int) (path string, made bool, err error) {
	path = filepath.Join(dir, "board-"+today.Format(time.DateOnly)+".db")
	if _, err := os.Stat(path); err == nil {
		return path, false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return path, false, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return path, false, err
	}
	// VACUUM INTO junta o que está no -wal; grava num temporário para não deixar cópia pela metade
	tmp := path + ".tmp"
	_ = os.Remove(tmp)
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		return path, false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return path, false, err
	}
	old, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return path, true, err
	}
	sort.Strings(old)
	for len(old) > keep {
		if err := os.Remove(old[0]); err != nil {
			return path, true, err
		}
		old = old[1:]
	}
	return path, true, nil
}
