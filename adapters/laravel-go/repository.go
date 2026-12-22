package laravelgo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// ErrRecordNotFound reports that an UPDATE matched no row. It wraps
// sql.ErrNoRows so callers can test for either sentinel.
var ErrRecordNotFound = fmt.Errorf("repository: record not found: %w", sql.ErrNoRows)

// Repository abstracts persistence. SQLRepository implements it; tests can fake.
// CRUDRepository is persistence for records (Interface Segregation).
type CRUDRepository interface {
	List(ctx context.Context, res *Resource, q ListQuery) (records []map[string]any, total int, err error)
	Find(ctx context.Context, res *Resource, id string) (map[string]any, error)
	Create(ctx context.Context, res *Resource, data map[string]any) (id any, err error)
	Update(ctx context.Context, res *Resource, id string, data map[string]any) error
	Delete(ctx context.Context, res *Resource, id string) error
	BulkDelete(ctx context.Context, res *Resource, ids []string) error
}

// RelationOptionsRepository provides options for relation fields.
type RelationOptionsRepository interface {
	RelationOptions(ctx context.Context, model, labelField, valueField, search string, limit int) ([]Option, error)
}

// ColumnChecker is the optional capability for verifying that a schema field
// is a physical column of a table before a server-side default is written.
// SQLRepository implements it; repositories that cannot answer keep the
// schema-only behavior.
type ColumnChecker interface {
	HasColumn(ctx context.Context, table, column string) (bool, error)
}

// ValueChecker is the optional capability behind the server-only validation
// rules (`unique`, `exists`): it answers whether table.column already holds
// value, ignoring the row with id exceptID when exceptID is not nil. The
// identifiers are schema names (whitelisted by the implementation); the value
// and the excluded id are always bind parameters. SQLRepository implements it;
// a nil checker keeps the rules as no-ops.
type ValueChecker interface {
	ValueExists(ctx context.Context, table, column string, value any, exceptID any) (bool, error)
}

// Repository combines CRUD + relations.
type Repository interface {
	CRUDRepository
	RelationOptionsRepository
}

// SQLRepository is a database/sql-backed Repository with whitelisted SQL.
type SQLRepository struct {
	DB      *sql.DB
	Tx      *sql.Tx
	Dialect Dialect
	// Logger receives best-effort failures (e.g. relation preloads);
	// slog.Default() when nil.
	Logger *slog.Logger
	// Schemas optionally resolves resource schemas for related rows the
	// repository reads (preloaded belongsTo records). The Adapter wires its
	// SchemaLoader here in RegisterRoutes; nil leaves related rows as stored.
	Schemas *SchemaLoader
}

func NewSQLRepository(db *sql.DB, dialect Dialect) *SQLRepository {
	return &SQLRepository{DB: db, Dialect: dialect}
}

func (r *SQLRepository) dialect() Dialect {
	if r.Dialect == "" {
		return DialectPostgres
	}
	return r.Dialect
}

// HasColumn implements ColumnChecker: the column set of a table comes from a
// zero-row query, so no per-dialect information_schema SQL is needed. Both
// identifiers are validated schema names.
func (r *SQLRepository) HasColumn(ctx context.Context, table, column string) (bool, error) {
	if !IsValidIdentifier(table) || !IsValidIdentifier(column) {
		return false, fmt.Errorf("invalid identifier %q.%q", table, column)
	}
	rows, err := r.db().QueryContext(ctx, fmt.Sprintf("SELECT * FROM %s WHERE 1 = 0", quoteIdent(r.dialect(), table)))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return false, err
	}
	for _, c := range cols {
		if c == column {
			return true, nil
		}
	}
	return false, nil
}

// ValueExists implements ValueChecker: whether table.column holds value,
// optionally ignoring the row with id exceptID (the record being updated).
// Both identifiers are validated schema names and quoted per dialect; the
// value and the excluded id are bind parameters, never SQL text.
func (r *SQLRepository) ValueExists(ctx context.Context, table, column string, value any, exceptID any) (bool, error) {
	if !IsValidIdentifier(table) || !IsValidIdentifier(column) {
		return false, fmt.Errorf("invalid identifier %q.%q", table, column)
	}
	if isStructuredValue(value) {
		// The driver cannot bind a slice/map: fail with a clear message
		// instead of its opaque argument-type error.
		return false, fmt.Errorf("value checker: does not support array values")
	}
	d := r.dialect()
	query := fmt.Sprintf("SELECT 1 FROM %s WHERE %s = %s",
		quoteIdent(d, table), quoteIdent(d, column), placeholder(d, 1))
	args := []any{value}
	if exceptID != nil {
		query += fmt.Sprintf(" AND %s <> %s", quoteIdent(d, "id"), placeholder(d, 2))
		args = append(args, exceptID)
	}
	query += " LIMIT 1"
	var one int
	err := r.db().QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// logger returns the repository's logger or the process default.
func (r *SQLRepository) logger() *slog.Logger {
	if r.Logger != nil {
		return r.Logger
	}
	return slog.Default()
}

type sqlQueryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (r *SQLRepository) db() sqlQueryer {
	if r.Tx != nil {
		return r.Tx
	}
	return r.DB
}

// InTransaction implements TransactionalRepository.
func (r *SQLRepository) InTransaction(ctx context.Context, fn func(Repository) error) error {
	if r.Tx != nil {
		return fn(r)
	}
	if r.DB == nil {
		// No connection: fail instead of running fn against a nil *sql.DB (panic on Create/Update).
		return fmt.Errorf("sql repository: no database connection")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	txRepo := &SQLRepository{DB: r.DB, Tx: tx, Dialect: r.Dialect, Logger: r.Logger, Schemas: r.Schemas}
	if err := fn(txRepo); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (r *SQLRepository) List(ctx context.Context, res *Resource, q ListQuery) ([]map[string]any, int, error) {
	sqlStr, countSQL, args, countArgs := BuildSelect(res, q, r.dialect())

	var total int
	if err := r.db().QueryRowContext(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db().QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	records, err := scanRows(rows)
	if err != nil {
		return nil, 0, err
	}
	for _, rec := range records {
		DecodeJSONFields(res, rec)
	}
	if err := r.preloadRelations(ctx, res, records); err != nil {
		// preloading is best-effort: keep the listing, but never drop the error
		r.logger().Warn("preload relations failed", "resource", res.Resource, "error", err)
	}
	return records, total, nil
}

func (r *SQLRepository) Find(ctx context.Context, res *Resource, id string) (map[string]any, error) {
	table := quoteIdent(r.dialect(), res.Table)
	sqlStr := fmt.Sprintf("SELECT * FROM %s WHERE id = %s LIMIT 1", table, placeholder(r.dialect(), 1))
	rows, err := r.db().QueryContext(ctx, sqlStr, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recs, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, sql.ErrNoRows
	}
	DecodeJSONFields(res, recs[0])
	return recs[0], nil
}

func (r *SQLRepository) Create(ctx context.Context, res *Resource, data map[string]any) (any, error) {
	sqlStr, args := BuildInsert(res, data, r.dialect())
	if sqlStr == "" {
		return nil, fmt.Errorf("create: no whitelisted columns in data")
	}
	if r.dialect() == DialectPostgres {
		var id any
		err := r.db().QueryRowContext(ctx, sqlStr+" RETURNING id", args...).Scan(&id)
		return id, err
	}
	res2, err := r.db().ExecContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	id, _ := res2.LastInsertId()
	return id, nil
}

func (r *SQLRepository) Update(ctx context.Context, res *Resource, id string, data map[string]any) error {
	sqlStr, args := BuildUpdate(res, id, data, r.dialect())
	if sqlStr == "" {
		return nil // nothing whitelisted: no-op instead of invalid SQL
	}
	result, err := r.db().ExecContext(ctx, sqlStr, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil || affected > 0 {
		// Drivers that cannot report RowsAffected keep the old best-effort behavior.
		return nil
	}
	// Zero affected rows is ambiguous: MySQL counts changed rows, not matched
	// rows, so an idempotent re-save also reports 0. Only a missing row is an error.
	_, findErr := r.Find(ctx, res, id)
	switch {
	case findErr == nil:
		return nil
	case errors.Is(findErr, sql.ErrNoRows):
		return ErrRecordNotFound
	default:
		return findErr
	}
}

func (r *SQLRepository) Delete(ctx context.Context, res *Resource, id string) error {
	sqlStr, args := BuildDelete(res, id, r.dialect())
	_, err := r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

func (r *SQLRepository) BulkDelete(ctx context.Context, res *Resource, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	deleteAll := func(repo Repository) error {
		for _, id := range ids {
			if err := repo.Delete(ctx, res, id); err != nil {
				return err
			}
		}
		return nil
	}
	// All-or-nothing when the backend can open a transaction; plain repos keep
	// the old sequential behavior.
	if tr, ok := Repository(r).(TransactionalRepository); ok {
		return tr.InTransaction(ctx, deleteAll)
	}
	return deleteAll(r)
}

func (r *SQLRepository) RelationOptions(ctx context.Context, model, labelField, valueField, search string, limit int) ([]Option, error) {
	if !IsValidIdentifier(model) {
		return nil, fmt.Errorf("invalid model %q", model)
	}
	if !IsValidIdentifier(labelField) {
		labelField = "name"
	}
	if !IsValidIdentifier(valueField) {
		valueField = "id"
	}
	if limit <= 0 {
		limit = 50
	}
	table := quoteIdent(r.dialect(), model)
	lf := quoteIdent(r.dialect(), labelField)
	vf := quoteIdent(r.dialect(), valueField)
	where := ""
	var args []any
	if search != "" {
		where = fmt.Sprintf(" WHERE %s LIKE %s", lf, placeholder(r.dialect(), 1))
		args = append(args, "%"+search+"%")
	}
	sqlStr := fmt.Sprintf("SELECT %s, %s FROM %s%s ORDER BY %s LIMIT %d", vf, lf, table, where, lf, limit)
	rows, err := r.db().QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Option
	for rows.Next() {
		var val any
		var label string
		if err := rows.Scan(&val, &label); err != nil {
			return nil, err
		}
		out = append(out, Option{Value: val, Label: label})
	}
	return out, rows.Err()
}

// preloadRelations fills belongsTo relations under nested keys (best-effort).
// The related table is taken from the resource schema when declared (relation
// field `model` or `relationManager.relatedTable`, relation filter `model`);
// otherwise the relation name and its English plural are tried.
func (r *SQLRepository) preloadRelations(ctx context.Context, res *Resource, records []map[string]any) error {
	if len(records) == 0 {
		return nil
	}
	tables := relationPreloadTables(res)
	var errs []error
	for _, rel := range RelationPreloads(res) {
		// best-effort belongsTo by `<rel>_id` -> `<rel>.id`
		if !IsValidIdentifier(rel) {
			continue
		}
		fkCol := rel + "_id"
		// gather ids
		ids := map[string]bool{}
		for _, rec := range records {
			if v, ok := rec[fkCol]; ok && v != nil {
				ids[toString(v)] = true
			}
		}
		if len(ids) == 0 {
			continue
		}
		var idList []string
		for id := range ids {
			idList = append(idList, id)
		}
		candidates := preloadTableCandidates(rel, tables[rel])
		var rows *sql.Rows
		var lastErr error
		usedTable := ""
		for _, tableName := range candidates {
			table := quoteIdent(r.dialect(), tableName)
			sqlStr, args := inQuery(table, idList, r.dialect())
			r2, err := r.db().QueryContext(ctx, sqlStr, args...)
			if err == nil {
				rows = r2
				usedTable = tableName
				break
			}
			lastErr = err
		}
		if rows == nil {
			if lastErr == nil {
				lastErr = fmt.Errorf("no valid table name")
			}
			errs = append(errs, fmt.Errorf("preload %s: %w", rel, lastErr))
			continue
		}
		related, err := scanRows(rows)
		rows.Close()
		if err != nil {
			errs = append(errs, fmt.Errorf("preload %s: scan: %w", rel, err))
			continue
		}
		// The related rows are records of their own resource: decode their
		// JSON columns (repeater/taglist/...) so the UI gets arrays, like
		// top-level records. The schema is resolved by relation name, then by
		// the table that actually answered the query.
		relatedRes := r.resolveRelatedResource(rel, usedTable)
		for _, rr := range related {
			DecodeJSONFields(relatedRes, rr)
		}
		byID := map[string]map[string]any{}
		for _, rr := range related {
			byID[toString(rr["id"])] = rr
		}
		for _, rec := range records {
			if v, ok := rec[fkCol]; ok && v != nil {
				if rel2, ok := byID[toString(v)]; ok {
					rec[rel] = rel2
				}
			}
		}
	}
	return errors.Join(errs...)
}

// resolveRelatedResource returns the schema for a related row set: the loaded
// resource whose table is the one the query actually used, else the resource
// named like the relation - but only when it reads that same table. A resource
// named like the relation may be a different model on another table, and its
// schema would decode unrelated columns. nil means the schema is unknown and
// rows stay as stored (best effort, like the preload itself).
func (r *SQLRepository) resolveRelatedResource(rel, table string) *Resource {
	if r.Schemas == nil {
		return nil
	}
	if table != "" {
		for _, res := range r.Schemas.Resources() {
			if res.Table == table {
				return res
			}
		}
	}
	if rel == "" {
		return nil
	}
	res, ok := r.Schemas.Get(rel)
	if !ok {
		return nil
	}
	if table != "" && res.Table != table {
		return nil // same name, different table: it does not describe these rows
	}
	return res
}

// relationPreloadTables maps preloaded relation names to the related tables
// the resource schema declares. It mirrors RelationPreloads: relation form
// fields and relation filters. A relation field's `model` is the related table
// (the same value RelationOptions queries); `relationManager.relatedTable` is
// the explicit table for manager-backed fields.
func relationPreloadTables(res *Resource) map[string]string {
	out := map[string]string{}
	for _, f := range FlattenFields(res.Form) {
		if f.Type != "relation" || f.Relation == "" {
			continue
		}
		if IsValidIdentifier(f.Model) {
			out[f.Relation] = f.Model
			continue
		}
		if f.RelationManager != nil && IsValidIdentifier(f.RelationManager.RelatedTable) {
			out[f.Relation] = f.RelationManager.RelatedTable
		}
	}
	if res.List != nil {
		walkFilters(res.List.Filters, func(f Filter) {
			if f.Type == "relation" && IsValidIdentifier(f.Model) {
				out[f.Model] = f.Model
			}
		})
	}
	return out
}

// preloadTableCandidates orders the table names tried for one belongsTo
// relation: the schema-declared table first, then the relation name, then its
// English plural.
func preloadTableCandidates(rel, declared string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(t string) {
		if t == "" || seen[t] || !IsValidIdentifier(t) {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	add(declared)
	add(rel)
	add(pluralTable(rel))
	return out
}

// pluralTable returns the common English plural of a table name: category ->
// categories, status -> statuses, project -> projects. Irregular plurals
// (person -> people) need an explicit schema `model`/`relatedTable`.
func pluralTable(s string) string {
	switch {
	case strings.HasSuffix(s, "y") && len(s) > 1 && !isVowel(s[len(s)-2]):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "z"),
		strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	default:
		return s + "s"
	}
}

func isVowel(b byte) bool {
	switch b {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	}
	return false
}

func inQuery(table string, ids []string, dialect Dialect) (string, []any) {
	var ph []string
	var args []any
	for i, id := range ids {
		ph = append(ph, placeholder(dialect, i+1))
		args = append(args, id)
	}
	sqlStr := fmt.Sprintf("SELECT * FROM %s WHERE id IN (%s)", table, joinComma(ph))
	return sqlStr, args
}

func scanRows(rows *sql.Rows) ([]map[string]any, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		rec := map[string]any{}
		for i, c := range cols {
			rec[c] = normalizeDBValue(raw[i])
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func normalizeDBValue(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}
