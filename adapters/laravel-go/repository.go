package laravelgo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	txRepo := &SQLRepository{DB: r.DB, Tx: tx, Dialect: r.Dialect}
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
	if err := r.preloadRelations(ctx, res, records); err != nil {
		// preloading is best-effort; don't fail listing
		_ = err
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
func (r *SQLRepository) preloadRelations(ctx context.Context, res *Resource, records []map[string]any) error {
	if len(records) == 0 {
		return nil
	}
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
		// query related; try singular table name then naive plural (project -> projects)
		var idList []string
		for id := range ids {
			idList = append(idList, id)
		}
		var rows *sql.Rows
		for _, tableName := range []string{rel, rel + "s"} {
			table := quoteIdent(r.dialect(), tableName)
			sqlStr, args := inQuery(table, idList, r.dialect())
			r2, err := r.db().QueryContext(ctx, sqlStr, args...)
			if err == nil {
				rows = r2
				break
			}
		}
		if rows == nil {
			continue
		}
		related, _ := scanRows(rows)
		rows.Close()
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
	return nil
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

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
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
