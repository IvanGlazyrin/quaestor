package laravelgo

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestSQLRepositoryUpdateMissingRowReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)

	err := repo.Update(context.Background(), intResource(), "999", map[string]any{"location": "x"})
	if !errors.Is(err, ErrRecordNotFound) {
		t.Fatalf("Update missing row = %v, want ErrRecordNotFound", err)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("ErrRecordNotFound should wrap sql.ErrNoRows, got %v", err)
	}
}

func TestSQLRepositoryUpdateExistingRow(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	res := intResource()

	if _, err := db.Exec(`INSERT INTO todos (serial, location) VALUES ('SN-1', 'a')`); err != nil {
		t.Fatal(err)
	}
	if err := repo.Update(ctx, res, "1", map[string]any{"location": "z"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	rec, err := repo.Find(ctx, res, "1")
	if err != nil {
		t.Fatal(err)
	}
	if rec["location"] != "z" {
		t.Fatalf("location = %v, want z", rec["location"])
	}
	// Re-saving unchanged values must not look like a missing row: MySQL
	// reports zero changed rows for a no-op UPDATE.
	if err := repo.Update(ctx, res, "1", map[string]any{"location": "z"}); err != nil {
		t.Fatalf("idempotent update: %v", err)
	}
}

func TestSQLRepositoryBulkDeleteIsAtomic(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()

	for _, serial := range []string{"a", "b", "c"} {
		if _, err := db.Exec(`INSERT INTO todos (serial) VALUES (?)`, serial); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`CREATE TRIGGER deny_delete BEFORE DELETE ON todos WHEN OLD.id = 2
		BEGIN SELECT RAISE(ABORT, 'deny'); END`); err != nil {
		t.Fatal(err)
	}

	if err := repo.BulkDelete(ctx, intResource(), []string{"1", "2", "3"}); err == nil {
		t.Fatal("expected bulk delete to fail on the trigger")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todos`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("bulk delete was not atomic: %d rows left, want 3", n)
	}
}

func TestSQLRepositoryBulkDeleteSuccess(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()

	for _, serial := range []string{"a", "b"} {
		if _, err := db.Exec(`INSERT INTO todos (serial) VALUES (?)`, serial); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.BulkDelete(ctx, intResource(), []string{"1", "2"}); err != nil {
		t.Fatalf("bulk delete: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todos`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d rows left, want 0", n)
	}
	if err := repo.BulkDelete(ctx, intResource(), nil); err != nil {
		t.Fatalf("empty bulk delete: %v", err)
	}
}
