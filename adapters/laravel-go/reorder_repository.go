package laravelgo

import (
	"context"
	"fmt"
)

// SQLRepository implements ReorderRepository: the persistence half of list
// reordering (the HTTP half lives in reorder.go).

// SortOrderEntries implements ReorderRepository: every record ordered by the
// sort column (ties by id), together with the current sort value. Both
// identifiers are schema names validated here before they reach SQL.
func (r *SQLRepository) SortOrderEntries(ctx context.Context, res *Resource, column string) ([]SortOrderEntry, error) {
	if res == nil || !IsValidIdentifier(res.Table) || !IsValidIdentifier(column) {
		return nil, fmt.Errorf("reorder: invalid table/column identifier")
	}
	// Inside a transaction the rows are locked where the dialect supports it,
	// so a concurrent reorder cannot read the same values and lose an update.
	rows, err := r.db().QueryContext(ctx, sortOrderQuery(r.dialect(), res.Table, column, r.Tx != nil))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SortOrderEntry
	for rows.Next() {
		var rawID, rawOrder any
		if err := rows.Scan(&rawID, &rawOrder); err != nil {
			return nil, err
		}
		out = append(out, scanSortOrderEntry(rawID, rawOrder))
	}
	return out, rows.Err()
}

// sortOrderQuery builds the reorder read: every record ordered by the sort
// column, ties by id. NULL sort values sort first in MySQL and SQLite and last
// in Postgres under ASC, so the order is the database's own; the renumber
// fallback in assignSortOrders then replaces NULLs with ranks. forUpdate
// appends the row lock on dialects that have one (Postgres, MySQL) - SQLite
// has no row locks and serializes writers instead.
func sortOrderQuery(d Dialect, table, column string, forUpdate bool) string {
	q := fmt.Sprintf("SELECT id, %s FROM %s ORDER BY %s ASC, id ASC",
		quoteIdent(d, column), quoteIdent(d, table), quoteIdent(d, column))
	if forUpdate && supportsRowLock(d) {
		q += " FOR UPDATE"
	}
	return q
}

// supportsRowLock reports whether the dialect's SELECT ... FOR UPDATE exists.
func supportsRowLock(d Dialect) bool {
	return d == DialectPostgres || d == DialectMySQL
}

// scanSortOrderEntry builds one entry from a scanned row. The id is normalized
// first: MySQL returns a TEXT primary key as []byte, and toString on []byte
// JSON-encodes it (a quoted base64 string), which would 404 every string/UUID
// id.
func scanSortOrderEntry(rawID, rawOrder any) SortOrderEntry {
	entry := SortOrderEntry{ID: toString(normalizeDBValue(rawID))}
	entry.Order, entry.Valid = reorderInt64(normalizeDBValue(rawOrder))
	return entry
}

// SetSortOrders implements ReorderRepository: one UPDATE per record. The
// caller runs it inside a transaction (Adapter.ResourceReorder), so a failure
// leaves the previous order intact.
func (r *SQLRepository) SetSortOrders(ctx context.Context, res *Resource, column string, updates []SortOrderUpdate) error {
	if res == nil || !IsValidIdentifier(res.Table) || !IsValidIdentifier(column) {
		return fmt.Errorf("reorder: invalid table/column identifier")
	}
	d := r.dialect()
	query := fmt.Sprintf("UPDATE %s SET %s = %s WHERE id = %s",
		quoteIdent(d, res.Table), quoteIdent(d, column), placeholder(d, 1), placeholder(d, 2))
	for _, u := range updates {
		if _, err := r.db().ExecContext(ctx, query, u.Order, u.ID); err != nil {
			return err
		}
	}
	return nil
}
