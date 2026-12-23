package quaestor

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

// A panicking build must not leave dbHandler's mutex locked: the next request
// would then hang forever, with no way to recover without a restart.
func TestDBHandlerUnlocksWhenTheBuildPanics(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	panicOnce := true
	h := &dbHandler{
		build: func(*sql.DB, laravelgo.Dialect) http.Handler {
			if panicOnce {
				panicOnce = false
				panic("the adapter refused to register")
			}
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
		},
		byPool: map[*sql.DB]http.Handler{},
	}
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req = req.WithContext(conn.Context(req.Context()))

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the build panic was swallowed")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), req)
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(httptest.NewRecorder(), req)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("dbHandler kept its mutex after a panicking build: the next request hangs")
	}
}
