package quaestor

import (
	"database/sql"
	"fmt"
	"net/http"
	"sync"

	"go.laravel.com/db"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

// dbHandler mounts one Quaestor handler per database pool. Register runs
// before any request, so the pool (and its dialect) is only known when the
// first request arrives; the handler is built once per pool and reused.
type dbHandler struct {
	build  func(pool *sql.DB, dialect laravelgo.Dialect) http.Handler
	mu     sync.Mutex
	byPool map[*sql.DB]http.Handler
}

func (h *dbHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	pool, dialect, err := requestDatabase(r)
	if err != nil {
		http.Error(w, "quaestor: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.mu.Lock()
	inner := h.byPool[pool]
	if inner == nil {
		inner = h.build(pool, dialect)
		h.byPool[pool] = inner
	}
	h.mu.Unlock()

	inner.ServeHTTP(w, r)
}

// requestDatabase returns the application's connection pool for r and the
// adapter dialect it speaks.
//
// It recovers from db.From's panic (no application in the context) and turns
// it into an error for this one call, rather than letting an adapter bug hide
// behind a recover of every panic.
func requestDatabase(r *http.Request) (pool *sql.DB, dialect laravelgo.Dialect, err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("no database connection in the request context (%v): configure Laravel's database, or set Options.Adapter", value)
		}
	}()

	conn := db.From(r.Context())
	pool = conn.Pool()
	if pool == nil {
		return nil, "", fmt.Errorf("the database connection has no pool: check DATABASE_URL")
	}
	dialect, ok := adapterDialect(conn.Dialect())
	if !ok {
		return nil, "", fmt.Errorf("the database dialect %s has no Quaestor adapter: set Options.Dialect", conn.Dialect())
	}
	return pool, dialect, nil
}

// adapterDialect maps a Laravel database dialect to the adapter's.
//
// The adapter has no SQLite dialect: its non-PostgreSQL path (? placeholders,
// LastInsertId) is exactly what SQLite needs, and SQLite accepts MySQL's
// backtick quoting, so SQLite runs on DialectMySQL.
func adapterDialect(d db.Dialect) (laravelgo.Dialect, bool) {
	switch d {
	case db.Postgres:
		return laravelgo.DialectPostgres, true
	case db.MySQL, db.MariaDB, db.SQLite:
		return laravelgo.DialectMySQL, true
	}
	return "", false
}
