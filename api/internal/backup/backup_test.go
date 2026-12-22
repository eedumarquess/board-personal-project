package backup

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestDaily(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "b.db")+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE t (n); INSERT INTO t VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manual := filepath.Join(dir, "board-antes.db")
	if err := os.WriteFile(manual, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var last string
	for i := range 4 {
		path, made, err := Daily(t.Context(), db, dir, day.AddDate(0, 0, i), 2)
		if err != nil || !made {
			t.Fatalf("dia %d: made=%v err=%v", i, made, err)
		}
		last = path
	}
	if _, made, err := Daily(t.Context(), db, dir, day.AddDate(0, 0, 3), 2); made || err != nil {
		t.Fatalf("repetir no mesmo dia: made=%v err=%v", made, err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.db"))
	if len(files) != 3 { // duas diárias e a manual
		t.Fatalf("arquivos: %v", files)
	}
	copia, err := sql.Open("sqlite", last)
	if err != nil {
		t.Fatal(err)
	}
	defer copia.Close()
	var n int
	if err := copia.QueryRow("SELECT n FROM t").Scan(&n); err != nil || n != 7 {
		t.Fatalf("cópia: n=%d err=%v", n, err)
	}
}
