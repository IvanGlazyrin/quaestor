package laravelgo

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reorderDialect is the dialect of the in-memory SQLite these tests run on:
// standard double-quoted identifiers and no SELECT ... FOR UPDATE (SQLite has
// no row locks). The Postgres/MySQL locking clause is covered separately by
// TestSortOrderQueryLocksInsideTransactions.
const reorderDialect Dialect = "sqlite"

// reorderYAML enables list.reorder on a small resource. The permission keys let
// a test deny manage/modelUpdate independently.
const reorderYAML = `
resource: sheds
table: sheds
label: Sheds
permissions: { view: sheds.view, manage: sheds.manage, modelView: sheds.view, modelUpdate: sheds.update }
list:
  reorder: true
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: name, label: Name, type: text }
    - { name: sort_order, label: Order, type: number, sortable: true }
`

// openShedsDB creates an in-memory sqlite database with three sheds ordered
// 1,2,3 (id 1 first) plus a foreign table whose ids must never be reorderable
// through the sheds endpoint.
func openShedsDB(t *testing.T, orders ...int) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, sort_order INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE other (id INTEGER PRIMARY KEY AUTOINCREMENT, sort_order INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if len(orders) == 0 {
		orders = []int{1, 2, 3}
	}
	for _, order := range orders {
		if _, err := db.Exec(`INSERT INTO sheds (name, sort_order) VALUES (?, ?)`, "shed", order); err != nil {
			t.Fatal(err)
		}
	}
	// id 42 exists in another table only: the sheds endpoint must not see it.
	if _, err := db.Exec(`INSERT INTO other (id, sort_order) VALUES (42, 99)`); err != nil {
		t.Fatal(err)
	}
	return db
}

// newReorderAdapter builds an adapter over the sqlite repository with the
// reorder-enabled resource loaded from reorderYAML (or yaml).
func newReorderAdapter(t *testing.T, repo Repository, perms PermissionChecker, yaml string) (*Adapter, *http.ServeMux) {
	t.Helper()
	if yaml == "" {
		yaml = reorderYAML
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sheds.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: l, Repo: repo, Perms: perms, Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return a, mux
}

// postReorder sends a browser-like reorder request (same origin + JSON body).
func postReorder(t *testing.T, mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := sameOriginRequest(http.MethodPost, "/admin/sheds/reorder", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// shedOrder reads the ids in the order the reorder column defines.
func shedOrder(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT id FROM sheds ORDER BY sort_order, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, toString(id))
	}
	return out
}

func assertOrder(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

// reorderResponse mirrors the endpoint envelope.
type reorderResponseJSON struct {
	OK    bool     `json:"ok"`
	IDs   []string `json:"ids"`
	Error string   `json:"error"`
}

func decodeReorder(t *testing.T, w *httptest.ResponseRecorder) reorderResponseJSON {
	t.Helper()
	var resp reorderResponseJSON
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("reorder response is not JSON: %v (body=%q)", err, w.Body.String())
	}
	return resp
}

// The id-sequence form assigns the records' existing sort values to the new
// sequence: a move only permutes values inside the page, other pages keep
// their values.
func TestReorderIDsFormMovesRecords(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	w := postReorder(t, mux, `{"ids":[3,1,2]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("reorder -> %d, want 200 (%s)", w.Code, w.Body.String())
	}
	resp := decodeReorder(t, w)
	if !resp.OK || strings.Join(resp.IDs, ",") != "3,1,2" {
		t.Fatalf("response = %+v", resp)
	}
	assertOrder(t, shedOrder(t, db), []string{"3", "1", "2"})

	// Moving down is the same operation with the swapped sequence.
	w = postReorder(t, mux, `{"ids":[1,3,2]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("move down -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), []string{"1", "3", "2"})

	// Repeating an already-applied order changes nothing (stable).
	before := shedOrder(t, db)
	w = postReorder(t, mux, `{"ids":[1,3,2]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("repeat -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), before)
}

// A subset reorder only permutes the values of the listed records: a record
// outside the request keeps its value (and therefore its place between them).
func TestReorderSubsetKeepsOtherRecordsValues(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	// Values of {3,1} are {1,3}: 3 -> 1, 1 -> 3, record 2 keeps 2.
	if w := postReorder(t, mux, `{"ids":[3,1]}`); w.Code != http.StatusOK {
		t.Fatalf("subset reorder -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), []string{"3", "2", "1"})
}

// Equal sort values (the default-0 column case) must still reorder: the
// sequence is numbered from the smallest current value instead of permuting
// identical values into a no-op.
func TestReorderEqualSortValuesStillMoves(t *testing.T) {
	db := openShedsDB(t, 0, 0, 0)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	w := postReorder(t, mux, `{"ids":[2,1]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("reorder -> %d (%s)", w.Code, w.Body.String())
	}
	rows, err := db.Query(`SELECT id FROM sheds WHERE id IN (1,2) ORDER BY sort_order, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		got = append(got, toString(id))
	}
	assertOrder(t, got, []string{"2", "1"})
}

// The position form moves one record to an absolute 1-based rank.
func TestReorderPositionForm(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	w := postReorder(t, mux, `{"id":3,"position":1}`)
	if w.Code != http.StatusOK {
		t.Fatalf("position move -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), []string{"3", "1", "2"})
	if resp := decodeReorder(t, w); !resp.OK || strings.Join(resp.IDs, ",") != "3,1,2" {
		t.Fatalf("position response = %+v", resp)
	}

	if w := postReorder(t, mux, `{"id":1,"position":4}`); w.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range position -> %d, want 400 (%s)", w.Code, w.Body.String())
	}
	if w := postReorder(t, mux, `{"id":999,"position":1}`); w.Code != http.StatusNotFound {
		t.Fatalf("unknown id -> %d, want 404 (%s)", w.Code, w.Body.String())
	}
	if w := postReorder(t, mux, `{"id":1,"position":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("non-numeric position -> %d, want 400 (%s)", w.Code, w.Body.String())
	}
}

// The October wire form (record_ids + sort_orders from october.reorder.js)
// writes the posted order values as-is.
func TestReorderOctoberForm(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	w := postReorder(t, mux, `{"record_ids":[3,2,1],"sort_orders":[10,20,30]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("october form -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), []string{"3", "2", "1"})
	var order int
	if err := db.QueryRow(`SELECT sort_order FROM sheds WHERE id = 1`).Scan(&order); err != nil || order != 30 {
		t.Fatalf("id 1 sort_order = %d (%v), want 30", order, err)
	}

	// jQuery form posts send the values as strings; they are accepted too.
	if w := postReorder(t, mux, `{"record_ids":["1"],"sort_orders":["7"]}`); w.Code != http.StatusOK {
		t.Fatalf("string sort order -> %d (%s)", w.Code, w.Body.String())
	}
	if err := db.QueryRow(`SELECT sort_order FROM sheds WHERE id = 1`).Scan(&order); err != nil || order != 7 {
		t.Fatalf("id 1 sort_order = %d (%v), want 7", order, err)
	}

	if w := postReorder(t, mux, `{"record_ids":[1,2],"sort_orders":[1]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("length mismatch -> %d, want 400 (%s)", w.Code, w.Body.String())
	}
}

func TestReorderRequestValidation(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")
	before := shedOrder(t, db)

	cases := []struct {
		name, body string
		status     int
	}{
		{"unknown id", `{"ids":[1,999]}`, http.StatusNotFound},
		{"id from another table", `{"ids":[42]}`, http.StatusNotFound},
		{"duplicate ids", `{"ids":[1,1]}`, http.StatusBadRequest},
		{"empty ids", `{"ids":[]}`, http.StatusBadRequest},
		{"missing form", `{}`, http.StatusBadRequest},
		{"malformed json", `{"ids":`, http.StatusBadRequest},
		{"non-numeric sort order", `{"record_ids":[1],"sort_orders":["x"]}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if w := postReorder(t, mux, tc.body); w.Code != tc.status {
				t.Fatalf("%s -> %d, want %d (%s)", tc.body, w.Code, tc.status, w.Body.String())
			}
			assertOrder(t, shedOrder(t, db), before)
		})
	}
}

// A url-encoded body (October's AJAX form posts) is accepted too.
func TestReorderFormEncodedBody(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	r := sameOriginRequest(http.MethodPost, "/admin/sheds/reorder", strings.NewReader("ids[]=3&ids[]=1&ids[]=2"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("form reorder -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), []string{"3", "1", "2"})
}

// A mid-way write failure rolls the whole reorder back: the transaction is
// not decorative.
func TestReorderRollsBackOnWriteError(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")
	if _, err := db.Exec(`CREATE TRIGGER fail_second BEFORE UPDATE ON sheds WHEN NEW.id = 2
		BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	before := shedOrder(t, db)

	w := postReorder(t, mux, `{"ids":[3,1,2]}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("trigger failure -> %d, want 500 (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), before)
}

// The endpoint exists for every resource, but a resource that did not opt in
// answers 400 and writes nothing.
func TestReorderDisabled(t *testing.T) {
	repo := &fakeRepo{}
	yaml := strings.Replace(reorderYAML, "  reorder: true\n", "", 1)
	_, mux := newReorderAdapter(t, repo, nil, yaml)
	w := postReorder(t, mux, `{"ids":[1]}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("reorder on a resource without list.reorder -> %d, want 400 (%s)", w.Code, w.Body.String())
	}
	if repo.updated != nil {
		t.Fatal("disabled reorder must not write")
	}
}

// A repository without the reorder capability answers 501 instead of
// pretending to save.
func TestReorderRepositoryUnsupported(t *testing.T) {
	_, mux := newReorderAdapter(t, &fakeRepo{}, nil, "")
	if w := postReorder(t, mux, `{"ids":[1]}`); w.Code != http.StatusNotImplemented {
		t.Fatalf("unsupported repository -> %d, want 501 (%s)", w.Code, w.Body.String())
	}
}

// The route is guarded by manage + modelUpdate.
func TestReorderPermissions(t *testing.T) {
	db := openShedsDB(t)
	repo := NewSQLRepository(db, reorderDialect)

	denyManage := func(r *http.Request, key string) bool { return key != "sheds.manage" }
	if _, mux := newReorderAdapter(t, repo, denyManage, ""); postReorder(t, mux, `{"ids":[2,1,3]}`).Code != http.StatusForbidden {
		t.Fatal("missing manage must answer 403")
	}

	denyUpdate := func(r *http.Request, key string) bool { return key != "sheds.update" }
	if _, mux := newReorderAdapter(t, repo, denyUpdate, ""); postReorder(t, mux, `{"ids":[2,1,3]}`).Code != http.StatusForbidden {
		t.Fatal("missing modelUpdate must answer 403")
	}
	assertOrder(t, shedOrder(t, db), []string{"1", "2", "3"})
}

// An Inertia request gets a redirect back to the list (with a flash), not JSON.
func TestReorderInertiaRedirectsBack(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	r := sameOriginRequest(http.MethodPost, "/admin/sheds/reorder", strings.NewReader(`{"ids":[2,1,3]}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("inertia reorder -> %d, want 303 (%s)", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); loc != "/admin/sheds" {
		t.Fatalf("redirect = %q, want /admin/sheds", loc)
	}
	assertOrder(t, shedOrder(t, db), []string{"2", "1", "3"})
}

// reorderColumn selects the column; the default is sort_order.
func TestReorderCustomColumn(t *testing.T) {
	db := openShedsDB(t)
	if _, err := db.Exec(`ALTER TABLE sheds ADD COLUMN position INTEGER`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE sheds SET position = id * 10`); err != nil {
		t.Fatal(err)
	}
	yaml := strings.Replace(reorderYAML, "  reorder: true", "  reorder: true\n  reorderColumn: position", 1)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, yaml)

	if w := postReorder(t, mux, `{"ids":[3,1,2]}`); w.Code != http.StatusOK {
		t.Fatalf("custom column reorder -> %d (%s)", w.Code, w.Body.String())
	}
	rows, err := db.Query(`SELECT id FROM sheds ORDER BY position, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		got = append(got, toString(id))
	}
	assertOrder(t, got, []string{"3", "1", "2"})
}

// A reorderColumn that is not a plain identifier never reaches SQL.
func TestValidateResourceRejectsInvalidReorderColumn(t *testing.T) {
	res := &Resource{Resource: "sheds", Table: "sheds", Label: "Sheds",
		List: &ListSchema{Reorder: true, ReorderColumn: "sort order; drop table"}}
	if err := ValidateResource(res); err == nil {
		t.Fatal("invalid reorderColumn must be rejected")
	}
}

// N1: five records share sort_order 0; a page of two moves its first row down.
// The sequence must stay inside the page instead of numbering from the minimum
// and flooding the untouched records (the old result was [2 3 4 5 1]).
func TestReorderDuplicateSortValuesKeepsPageTogether(t *testing.T) {
	db := openShedsDB(t, 0, 0, 0, 0, 0)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")

	w := postReorder(t, mux, `{"ids":[2,1]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("reorder -> %d (%s)", w.Code, w.Body.String())
	}
	assertOrder(t, shedOrder(t, db), []string{"2", "1", "3", "4", "5"})
}

// N7: a reorderColumn that is not a column of the table is caught with a clear
// error before any SQL with that column runs.
func TestReorderMissingColumnFailsCleanly(t *testing.T) {
	db := openShedsDB(t)
	yaml := strings.Replace(reorderYAML, "  reorder: true", "  reorder: true\n  reorderColumn: position", 1)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, yaml)

	w := postReorder(t, mux, `{"ids":[1,2]}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("missing reorder column -> %d, want 500 (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "does not exist") {
		t.Fatalf("error should name the missing column, got %s", w.Body.String())
	}
}

// N9: ids must be strings or integral numbers - a bool or a fractional number
// is rejected instead of being stringified into an existing id ("true" -> "1").
func TestReorderRejectsNonIDValues(t *testing.T) {
	db := openShedsDB(t)
	_, mux := newReorderAdapter(t, NewSQLRepository(db, reorderDialect), nil, "")
	before := shedOrder(t, db)

	for _, body := range []string{
		`{"ids":[true]}`,
		`{"ids":[1.5]}`,
		`{"ids":[{"id":1}]}`,
		`{"id":true,"position":1}`,
	} {
		if w := postReorder(t, mux, body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s -> %d, want 400 (%s)", body, w.Code, w.Body.String())
		}
	}
	assertOrder(t, shedOrder(t, db), before)
}

// reorderTxRepo is a Repository + ReorderRepository + TransactionalRepository
// that records whether the sort read ran inside the transaction.
type reorderTxRepo struct {
	*fakeRepo
	inTx     bool
	readInTx bool
	reads    int
	txs      int
	rows     []SortOrderEntry
	writes   []SortOrderUpdate
}

func newReorderTxRepo() *reorderTxRepo {
	return &reorderTxRepo{
		fakeRepo: &fakeRepo{},
		rows: []SortOrderEntry{
			{ID: "1", Order: 10, Valid: true},
			{ID: "2", Order: 20, Valid: true},
			{ID: "3", Order: 30, Valid: true},
		},
	}
}

func (f *reorderTxRepo) SortOrderEntries(ctx context.Context, res *Resource, column string) ([]SortOrderEntry, error) {
	f.reads++
	f.readInTx = f.inTx
	return append([]SortOrderEntry(nil), f.rows...), nil
}

func (f *reorderTxRepo) SetSortOrders(ctx context.Context, res *Resource, column string, updates []SortOrderUpdate) error {
	f.writes = append(f.writes, updates...)
	return nil
}

func (f *reorderTxRepo) InTransaction(ctx context.Context, fn func(Repository) error) error {
	f.txs++
	f.inTx = true
	defer func() { f.inTx = false }()
	return fn(f)
}

// N2: reading the sort values outside the transaction lets two administrators
// plan from the same snapshot and lose an update; the read must happen inside
// the transaction that writes (with a row lock where the dialect has one).
func TestReorderReadsInsideTransaction(t *testing.T) {
	repo := newReorderTxRepo()
	_, mux := newReorderAdapter(t, repo, nil, "")

	if w := postReorder(t, mux, `{"ids":[2,1,3]}`); w.Code != http.StatusOK {
		t.Fatalf("reorder -> %d (%s)", w.Code, w.Body.String())
	}
	if !repo.readInTx {
		t.Fatal("SortOrderEntries must run inside the reorder transaction (lost update otherwise)")
	}
	if repo.txs != 1 {
		t.Fatalf("transactions = %d, want 1", repo.txs)
	}
	if len(repo.writes) != 3 {
		t.Fatalf("writes = %d, want 3", len(repo.writes))
	}
}

// reorderOnlyRepo implements ReorderRepository but not TransactionalRepository:
// without a transaction the read and the write cannot be one unit, so the
// endpoint must answer 501 before doing any work.
type reorderOnlyRepo struct {
	*fakeRepo
	reads int
}

func (f *reorderOnlyRepo) SortOrderEntries(ctx context.Context, res *Resource, column string) ([]SortOrderEntry, error) {
	f.reads++
	return []SortOrderEntry{{ID: "1", Order: 1, Valid: true}}, nil
}

func (f *reorderOnlyRepo) SetSortOrders(ctx context.Context, res *Resource, column string, updates []SortOrderUpdate) error {
	return nil
}

// N10: Repo implements ReorderRepository but not TransactionalRepository -> 501
// without a read (the write could not be transactional anyway).
func TestReorderRequiresTransactionalRepository(t *testing.T) {
	repo := &reorderOnlyRepo{fakeRepo: &fakeRepo{}}
	_, mux := newReorderAdapter(t, repo, nil, "")

	if w := postReorder(t, mux, `{"ids":[1]}`); w.Code != http.StatusNotImplemented {
		t.Fatalf("non-transactional reorder repo -> %d, want 501 (%s)", w.Code, w.Body.String())
	}
	if repo.reads != 0 {
		t.Fatalf("reads = %d, want 0: no work without a transaction", repo.reads)
	}
}

// N2: inside a transaction the read locks the rows on dialects with row locks;
// SQLite has none, and a plain (non-transactional) read never locks.
func TestSortOrderQueryLocksInsideTransactions(t *testing.T) {
	cases := []struct {
		dialect   Dialect
		forUpdate bool
		wantLock  bool
	}{
		{DialectPostgres, true, true},
		{DialectMySQL, true, true},
		{reorderDialect, true, false},
		{DialectPostgres, false, false},
	}
	for _, tc := range cases {
		q := sortOrderQuery(tc.dialect, "sheds", "sort_order", tc.forUpdate)
		if !strings.Contains(q, `ORDER BY`) {
			t.Fatalf("sortOrderQuery(%q) = %q: missing ORDER BY", tc.dialect, q)
		}
		if got := strings.HasSuffix(q, " FOR UPDATE"); got != tc.wantLock {
			t.Fatalf("sortOrderQuery(%q, forUpdate=%v) = %q: lock = %v, want %v",
				tc.dialect, tc.forUpdate, q, got, tc.wantLock)
		}
	}
}

// N3: MySQL returns a TEXT primary key as []byte; it must stay the id text,
// not become a quoted base64 JSON string (which made every string/UUID id 404).
func TestSortOrderEntryNormalizesScannedValues(t *testing.T) {
	e := scanSortOrderEntry([]byte("tenant-42"), []byte("7"))
	if e.ID != "tenant-42" {
		t.Fatalf("ID = %q, want tenant-42 (raw []byte must be normalized)", e.ID)
	}
	if !e.Valid || e.Order != 7 {
		t.Fatalf("order = %d valid = %v, want 7 true", e.Order, e.Valid)
	}
	if e := scanSortOrderEntry("uuid-1", nil); e.ID != "uuid-1" || e.Valid {
		t.Fatalf("NULL order entry = %+v, want id uuid-1 invalid", e)
	}
}
