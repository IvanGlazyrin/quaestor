package laravelgo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// RelationContext identifies one RelationManager instance for an owner record.
type RelationContext struct {
	Manager *RelationManager
	Owner   *Resource
	OwnerID string
	// Related is the related resource schema when Manager.Resource resolves;
	// used to whitelist create/update payloads.
	Related *Resource
	// Limit/Offset page Related and Available (SQL LIMIT/OFFSET). Limit <= 0
	// means defaultRelationLimit and is capped at maxRelationLimit; Offset < 0
	// means 0.
	Limit  int
	Offset int
	// Search filters Available by a case-insensitive substring of the label or
	// value (parameterized LIKE).
	Search string
	// allRows disables paging for internal reads that must see every row
	// (Sync diffing, ownership checks). Only this package sets it.
	allRows bool
}

const (
	// defaultRelationLimit bounds Related/Available responses: unbounded reads
	// stop the relation form from opening on large tables.
	defaultRelationLimit = 50
	// maxRelationLimit caps perPage overrides coming from the HTTP query.
	maxRelationLimit = 200
)

// RelationRepository manages related records for RelationManager.
// ISP: an optional capability; Repository does not include it, so fakes stay small.
type RelationRepository interface {
	Related(ctx context.Context, rc RelationContext) ([]map[string]any, error)
	Available(ctx context.Context, rc RelationContext) ([]Option, error)
	Attach(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error
	Detach(ctx context.Context, rc RelationContext, relatedID string) error
	Sync(ctx context.Context, rc RelationContext, relatedIDs []string, pivot map[string]map[string]any) error
	CreateRelated(ctx context.Context, rc RelationContext, data map[string]any) (any, error)
	UpdateRelated(ctx context.Context, rc RelationContext, relatedID string, data map[string]any) error
	DeleteRelated(ctx context.Context, rc RelationContext, relatedID string) error
}

// PivotRepository is the optional capability for updating pivot columns.
// Kept separate so existing RelationRepository implementations stay valid.
type PivotRepository interface {
	UpdatePivot(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error
}

var _ PivotRepository = (*SQLRepository)(nil)

func (rc RelationContext) validate() error {
	m := rc.Manager
	if m == nil || rc.Owner == nil {
		return fmt.Errorf("relation: missing context")
	}
	if !IsValidIdentifier(m.RelatedTable) {
		return fmt.Errorf("relation: invalid relatedTable %q", m.RelatedTable)
	}
	if isPivotKind(m.Kind) {
		if !IsValidIdentifier(m.PivotTable) || !IsValidIdentifier(m.PivotForeignKey) || !IsValidIdentifier(m.PivotRelatedKey) {
			return fmt.Errorf("relation: invalid pivot identifiers")
		}
	} else if m.Kind == "morphTo" {
		// morphTo keeps the polymorphic pair on the owner: foreignKey is the
		// morph id column (or derives from morphName), and morphName names the
		// type column. The owner table is addressed by id, so it must be valid.
		if !IsValidIdentifier(m.morphToIDColumn()) || !IsValidIdentifier(m.MorphName) || !IsValidIdentifier(rc.Owner.Table) {
			return fmt.Errorf("relation: invalid morphTo identifiers (morphName is required)")
		}
	} else if !IsValidIdentifier(m.ForeignKey) {
		return fmt.Errorf("relation: invalid foreignKey %q", m.ForeignKey)
	}
	if isMorphKind(m.Kind) && !IsValidIdentifier(m.MorphName) {
		return fmt.Errorf("relation: invalid morphName %q", m.MorphName)
	}
	return nil
}

func isPivotKind(kind string) bool { return kind == "belongsToMany" || kind == "morphToMany" }

func isMorphKind(kind string) bool { return kind == "morphMany" || kind == "morphToMany" }

// morphToIDColumn is the owner column holding the polymorphic id: the declared
// foreignKey, or <morphName>_id.
func (m *RelationManager) morphToIDColumn() string {
	if IsValidIdentifier(m.ForeignKey) {
		return m.ForeignKey
	}
	if IsValidIdentifier(m.MorphName) {
		return m.MorphName + "_id"
	}
	return ""
}

// morphToTypeColumn is the owner column holding the polymorphic type.
func (m *RelationManager) morphToTypeColumn() string {
	if IsValidIdentifier(m.MorphName) {
		return m.MorphName + "_type"
	}
	return ""
}

// morphToTypeValue is the class name stored in <morphName>_type for this
// relation: the related resource's modelClass (Laravel morph map value), else
// the manager's model. Empty means unknown: reads still resolve by id, writes
// refuse instead of writing a half pair.
func (rc RelationContext) morphToTypeValue() string {
	if rc.Related != nil && rc.Related.ModelClass != "" {
		return rc.Related.ModelClass
	}
	if rc.Manager != nil {
		return rc.Manager.Model
	}
	return ""
}

// morphToType resolves the owner's type column and the value stored in it.
// Both are required for operations that address a related row: resolving by id
// alone could return or mutate a row of another morph type.
func (rc RelationContext) morphToType() (column, value string, err error) {
	if rc.Manager == nil {
		return "", "", fmt.Errorf("relation: missing context")
	}
	column = rc.Manager.morphToTypeColumn()
	if column == "" {
		return "", "", fmt.Errorf("morphTo: morphName is required to address the type column")
	}
	value = rc.morphToTypeValue()
	if value == "" {
		return "", "", fmt.Errorf("morphTo: unknown morph type: set relationManager.model or the related resource modelClass")
	}
	return column, value, nil
}

func (m *RelationManager) relatedKey() string {
	if IsValidIdentifier(m.ValueField) {
		return m.ValueField
	}
	return "id"
}

func (m *RelationManager) relatedLabel() string {
	if IsValidIdentifier(m.LabelField) {
		return m.LabelField
	}
	return "name"
}

// ownerMorphType is the value stored in `<morphName>_type`.
func (rc RelationContext) ownerMorphType() string {
	if rc.Owner.ModelClass != "" {
		return rc.Owner.ModelClass
	}
	return rc.Owner.Resource
}

// page resolves the effective LIMIT/OFFSET for Related/Available; limit 0
// means the query stays unpaged (internal full reads only).
func (rc RelationContext) page() (limit, offset int) {
	if rc.allRows {
		return 0, 0
	}
	limit = rc.Limit
	if limit <= 0 {
		limit = defaultRelationLimit
	}
	if limit > maxRelationLimit {
		limit = maxRelationLimit
	}
	offset = rc.Offset
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// appendLimit adds a parameterized LIMIT/OFFSET clause; limit <= 0 leaves the
// query untouched.
func appendLimit(d Dialect, sqlStr string, args []any, limit, offset int) (string, []any) {
	if limit <= 0 {
		return sqlStr, args
	}
	n := len(args)
	sqlStr += fmt.Sprintf(" LIMIT %s OFFSET %s", placeholder(d, n+1), placeholder(d, n+2))
	return sqlStr, append(args, limit, offset)
}

// textCast renders an expression as text so LIKE also works on numeric keys
// (Postgres rejects LIKE on an integer column).
func textCast(d Dialect, expr string) string {
	if d == DialectMySQL {
		return "CAST(" + expr + " AS CHAR)"
	}
	return "CAST(" + expr + " AS TEXT)"
}

// likeEscaper escapes LIKE metacharacters in a literal search term; the
// queries pair it with ESCAPE '!'. A backslash escape character is avoided
// because it needs dialect-specific string quoting: MySQL treats it as an
// escape inside string literals, SQLite and Postgres (with standard strings)
// do not.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// orderByRelated builds an ORDER BY over the given columns of the `r` alias,
// always tie-breaking on id. Label/value columns come from the schema and are
// not necessarily unique, and LIMIT/OFFSET paging over a partial order may
// repeat or drop rows between pages. id is the row identity the adapter
// assumes everywhere (belongsTo, CreateRelated, DeleteRelated address rows by
// id), so a related table without an id column is not supported.
func orderByRelated(d Dialect, cols ...string) string {
	parts := make([]string, 0, len(cols)+1)
	hasID := false
	for _, c := range cols {
		parts = append(parts, "r."+quoteIdent(d, c))
		hasID = hasID || c == "id"
	}
	if !hasID {
		parts = append(parts, "r."+quoteIdent(d, "id"))
	}
	return " ORDER BY " + strings.Join(parts, ", ")
}

// relatedSafeColumns whitelists create/update payload keys for the related
// resource. Uses the related resource schema when resolvable; otherwise falls
// back to the declarative relation columns (label, FK, morph type).
func (rc RelationContext) relatedSafeColumns() map[string]bool {
	if rc.Related != nil {
		return SafeColumns(rc.Related)
	}
	m := rc.Manager
	out := map[string]bool{}
	add := func(name string) {
		if IsValidIdentifier(name) {
			out[name] = true
		}
	}
	add(m.LabelField)
	if m.Kind != "morphTo" {
		// For morphTo the FK and morph type live on the owner, not on the
		// related table, so they are not related payload columns.
		add(m.ForeignKey)
		if m.MorphName != "" {
			add(m.MorphName + "_type")
		}
	}
	return out
}

func (r *SQLRepository) Related(ctx context.Context, rc RelationContext) ([]map[string]any, error) {
	if err := rc.validate(); err != nil {
		return nil, err
	}
	m := rc.Manager
	d := r.dialect()
	if isPivotKind(m.Kind) {
		cols := []string{"r.*"}
		for _, f := range m.PivotFields {
			if IsValidIdentifier(f.Name) {
				cols = append(cols, "p."+quoteIdent(d, f.Name)+" AS "+quoteIdent(d, "__pivot_"+f.Name))
			}
		}
		sqlStr := fmt.Sprintf("SELECT %s FROM %s r JOIN %s p ON p.%s = r.%s WHERE p.%s = %s",
			strings.Join(cols, ", "),
			quoteIdent(d, m.RelatedTable), quoteIdent(d, m.PivotTable),
			quoteIdent(d, m.PivotRelatedKey), quoteIdent(d, m.relatedKey()),
			quoteIdent(d, m.PivotForeignKey), placeholder(d, 1))
		args := []any{rc.OwnerID}
		if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
			sqlStr += fmt.Sprintf(" AND p.%s = %s", quoteIdent(d, m.MorphName+"_type"), placeholder(d, 2))
			args = append(args, rc.ownerMorphType())
		}
		sqlStr += orderByRelated(d, m.relatedKey())
		limit, offset := rc.page()
		sqlStr, args = appendLimit(d, sqlStr, args, limit, offset)
		rows, err := r.db().QueryContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		records, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		decodeRelatedRecords(r.relatedResource(rc), records)
		return shapePivotRows(records, m.PivotFields), nil
	}
	switch m.Kind {
	case "hasMany", "hasOne", "morphMany":
		sqlStr := fmt.Sprintf("SELECT * FROM %s WHERE %s = %s",
			quoteIdent(d, m.RelatedTable), quoteIdent(d, m.ForeignKey), placeholder(d, 1))
		args := []any{rc.OwnerID}
		if m.Kind == "morphMany" && IsValidIdentifier(m.MorphName) {
			sqlStr += fmt.Sprintf(" AND %s = %s", quoteIdent(d, m.MorphName+"_type"), placeholder(d, 2))
			args = append(args, rc.ownerMorphType())
		}
		// Stable LIMIT/OFFSET paging needs a unique sort key: ORDER BY id. This
		// assumes the related table has an `id` primary key, like the rest of
		// the adapter (belongsTo, CreateRelated and DeleteRelated address rows
		// by id). The manager's relatedKey is not used because it need not be
		// unique.
		sqlStr += " ORDER BY " + quoteIdent(d, "id")
		if m.Kind == "hasOne" {
			// hasOne is the singular form: one row, no paging controls.
			sqlStr += " LIMIT 1"
		} else {
			limit, offset := rc.page()
			sqlStr, args = appendLimit(d, sqlStr, args, limit, offset)
		}
		rows, err := r.db().QueryContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		records, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		decodeRelatedRecords(r.relatedResource(rc), records)
		return records, nil
	case "belongsTo":
		sqlStr := fmt.Sprintf("SELECT r.* FROM %s r WHERE r.id = (SELECT o.%s FROM %s o WHERE o.id = %s)",
			quoteIdent(d, m.RelatedTable), quoteIdent(d, m.ForeignKey), quoteIdent(d, rc.Owner.Table), placeholder(d, 1))
		rows, err := r.db().QueryContext(ctx, sqlStr, rc.OwnerID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		records, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		decodeRelatedRecords(r.relatedResource(rc), records)
		return records, nil
	case "morphTo":
		// The inverse of morphMany: the owner carries <morphName>_type/_id and
		// the related row lives in RelatedTable. Type scoping is mandatory:
		// resolving by id alone could return a row of another morph type.
		typeCol, typ, err := rc.morphToType()
		if err != nil {
			return nil, err
		}
		idCol := m.morphToIDColumn()
		sqlStr := fmt.Sprintf("SELECT r.* FROM %s r WHERE r.id = (SELECT o.%s FROM %s o WHERE o.id = %s",
			quoteIdent(d, m.RelatedTable), quoteIdent(d, idCol), quoteIdent(d, rc.Owner.Table), placeholder(d, 1))
		args := []any{rc.OwnerID}
		sqlStr += fmt.Sprintf(" AND o.%s = %s)", quoteIdent(d, typeCol), placeholder(d, 2))
		args = append(args, typ)
		rows, err := r.db().QueryContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		records, err := scanRows(rows)
		if err != nil {
			return nil, err
		}
		decodeRelatedRecords(r.relatedResource(rc), records)
		return records, nil
	}
	return nil, fmt.Errorf("relation kind %q: not implemented", m.Kind)
}

// relatedResource resolves the schema of the related rows: the context's
// explicit schema first (the controller sets it from the loader), then a
// loaded resource matching the manager's resource name or related table.
func (r *SQLRepository) relatedResource(rc RelationContext) *Resource {
	if rc.Related != nil {
		return rc.Related
	}
	if rc.Manager == nil {
		return nil
	}
	return r.resolveRelatedResource(rc.Manager.Resource, rc.Manager.RelatedTable)
}

// decodeRelatedRecords applies the read-side JSON decoding to related rows:
// their repeater/taglist/... columns are JSON text in the database and the
// widgets expect arrays, exactly as for top-level records.
func decodeRelatedRecords(res *Resource, records []map[string]any) {
	for _, rec := range records {
		DecodeJSONFields(res, rec)
	}
}

// shapePivotRows moves `__pivot_*` aliases into a `_pivot` object so the UI can
// bind pivot fields without leaking internal column names. Pivot values go
// through the same JSON decoding as record columns: the write path stores
// structured pivot values (repeater, taglist, ...) as JSON text, and the
// widget expects its array back.
func shapePivotRows(records []map[string]any, fields []FieldSchema) []map[string]any {
	if len(fields) == 0 {
		return records
	}
	for _, rec := range records {
		pivot := map[string]any{}
		for _, f := range fields {
			if !IsValidIdentifier(f.Name) {
				continue
			}
			key := "__pivot_" + f.Name
			if v, ok := rec[key]; ok {
				if fieldStoresJSON(f) {
					v = decodeJSONValue(v)
				}
				pivot[f.Name] = v
				delete(rec, key)
			}
		}
		if len(pivot) > 0 {
			rec["_pivot"] = pivot
		}
	}
	return records
}

func (r *SQLRepository) Available(ctx context.Context, rc RelationContext) ([]Option, error) {
	if err := rc.validate(); err != nil {
		return nil, err
	}
	m := rc.Manager
	d := r.dialect()
	if !isPivotKind(m.Kind) {
		return []Option{}, nil
	}
	sqlStr := fmt.Sprintf("SELECT r.%s, r.%s FROM %s r WHERE r.%s NOT IN (SELECT p.%s FROM %s p WHERE p.%s = %s",
		quoteIdent(d, m.relatedKey()), quoteIdent(d, m.relatedLabel()),
		quoteIdent(d, m.RelatedTable), quoteIdent(d, m.relatedKey()),
		quoteIdent(d, m.PivotRelatedKey), quoteIdent(d, m.PivotTable),
		quoteIdent(d, m.PivotForeignKey), placeholder(d, 1))
	args := []any{rc.OwnerID}
	if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
		sqlStr += fmt.Sprintf(" AND p.%s = %s", quoteIdent(d, m.MorphName+"_type"), placeholder(d, 2))
		args = append(args, rc.ownerMorphType())
	}
	sqlStr += ")"
	if s := strings.TrimSpace(rc.Search); s != "" {
		like := "%" + likeEscaper.Replace(strings.ToLower(s)) + "%"
		n := len(args)
		// ESCAPE '!' makes % and _ from the term literal. Note SQLite's
		// LOWER() folds ASCII only, so non-ASCII text (e.g. Cyrillic) is
		// matched case-sensitively there; MySQL/Postgres fold per collation.
		sqlStr += fmt.Sprintf(" AND (LOWER(%s) LIKE %s ESCAPE '!' OR LOWER(%s) LIKE %s ESCAPE '!')",
			textCast(d, "r."+quoteIdent(d, m.relatedLabel())), placeholder(d, n+1),
			textCast(d, "r."+quoteIdent(d, m.relatedKey())), placeholder(d, n+2))
		args = append(args, like, like)
	}
	sqlStr += orderByRelated(d, m.relatedLabel(), m.relatedKey())
	limit, offset := rc.page()
	sqlStr, args = appendLimit(d, sqlStr, args, limit, offset)
	rows, err := r.db().QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Option{}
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

func (r *SQLRepository) Attach(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error {
	if err := rc.validate(); err != nil {
		return err
	}
	if relatedID == "" {
		return fmt.Errorf("attach: related id required")
	}
	if rc.Manager.Kind == "belongsTo" {
		// belongsTo: the owner holds the FK, so attaching points it at the related row.
		m := rc.Manager
		d := r.dialect()
		sqlStr := fmt.Sprintf("UPDATE %s SET %s = %s WHERE id = %s",
			quoteIdent(d, rc.Owner.Table), quoteIdent(d, m.ForeignKey), placeholder(d, 1), placeholder(d, 2))
		_, err := r.db().ExecContext(ctx, sqlStr, relatedID, rc.OwnerID)
		return err
	}
	if rc.Manager.Kind == "morphTo" {
		return r.attachMorphTo(ctx, rc, relatedID)
	}
	if !isPivotKind(rc.Manager.Kind) {
		return fmt.Errorf("attach: not a pivot relation")
	}
	m := rc.Manager
	d := r.dialect()
	cols := []string{m.PivotForeignKey, m.PivotRelatedKey}
	args := []any{rc.OwnerID, relatedID}
	if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
		cols = append(cols, m.MorphName+"_type")
		args = append(args, rc.ownerMorphType())
	}
	for _, f := range m.PivotFields {
		if !IsValidIdentifier(f.Name) {
			continue
		}
		cols = append(cols, f.Name)
		args = append(args, bindValue(pivot[f.Name]))
	}
	ph := make([]string, len(cols))
	for i := range cols {
		ph[i] = placeholder(d, i+1)
	}
	sqlStr := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quoteIdent(d, m.PivotTable), quoteCols(d, cols), joinComma(ph))
	_, err := r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

func (r *SQLRepository) Detach(ctx context.Context, rc RelationContext, relatedID string) error {
	if err := rc.validate(); err != nil {
		return err
	}
	if rc.Manager.Kind == "belongsTo" {
		// belongsTo: detaching clears the owner's FK.
		m := rc.Manager
		d := r.dialect()
		sqlStr := fmt.Sprintf("UPDATE %s SET %s = %s WHERE id = %s",
			quoteIdent(d, rc.Owner.Table), quoteIdent(d, m.ForeignKey), placeholder(d, 1), placeholder(d, 2))
		_, err := r.db().ExecContext(ctx, sqlStr, nil, rc.OwnerID)
		return err
	}
	if rc.Manager.Kind == "morphTo" {
		return r.detachMorphTo(ctx, rc)
	}
	if !isPivotKind(rc.Manager.Kind) {
		return fmt.Errorf("detach: not a pivot relation")
	}
	m := rc.Manager
	d := r.dialect()
	where := fmt.Sprintf("%s = %s AND %s = %s",
		quoteIdent(d, m.PivotForeignKey), placeholder(d, 1),
		quoteIdent(d, m.PivotRelatedKey), placeholder(d, 2))
	args := []any{rc.OwnerID, relatedID}
	if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
		where = fmt.Sprintf("%s AND %s = %s", where, quoteIdent(d, m.MorphName+"_type"), placeholder(d, 3))
		args = append(args, rc.ownerMorphType())
	}
	sqlStr := fmt.Sprintf("DELETE FROM %s WHERE %s", quoteIdent(d, m.PivotTable), where)
	_, err := r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

func (r *SQLRepository) Sync(ctx context.Context, rc RelationContext, relatedIDs []string, pivot map[string]map[string]any) error {
	// Diffing needs the full attached set: paging here would re-attach rows
	// beyond the first page.
	rc.allRows = true
	current, err := r.Related(ctx, rc)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(relatedIDs))
	seen := map[string]bool{}
	for _, id := range relatedIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	have := map[string]bool{}
	for _, rec := range current {
		id := toString(rec[rc.Manager.relatedKey()])
		have[id] = true
		if !want[id] {
			if err := r.Detach(ctx, rc, id); err != nil {
				return err
			}
		}
	}
	for _, id := range ids {
		if !have[id] {
			if err := r.Attach(ctx, rc, id, pivot[id]); err != nil {
				return err
			}
			continue
		}
		if err := r.updatePivot(ctx, rc, id, pivot[id]); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePivot exposes pivot updates through the RelationRepository interface.
func (r *SQLRepository) UpdatePivot(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error {
	if err := rc.validate(); err != nil {
		return err
	}
	if !isPivotKind(rc.Manager.Kind) {
		return fmt.Errorf("update pivot: not a pivot relation")
	}
	if relatedID == "" {
		return fmt.Errorf("update pivot: related id required")
	}
	return r.updatePivot(ctx, rc, relatedID, pivot)
}

// updatePivot writes whitelisted pivot columns for an already-attached relation.
// Pivot columns absent from the map (or a nil map) are skipped; never write NULL.
func (r *SQLRepository) updatePivot(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error {
	m := rc.Manager
	d := r.dialect()
	var sets []string
	var vals []any
	n := 0
	if pivot != nil {
		for _, f := range m.PivotFields {
			if !IsValidIdentifier(f.Name) {
				continue
			}
			v, ok := pivot[f.Name]
			if !ok || v == nil {
				continue // never overwrite a pivot column that was not provided
			}
			sets = append(sets, quoteIdent(d, f.Name)+" = "+placeholder(d, n+1))
			vals = append(vals, bindValue(v))
			n++
		}
	}
	if n == 0 {
		return nil // nothing to update
	}
	where := fmt.Sprintf("%s = %s AND %s = %s",
		quoteIdent(d, m.PivotForeignKey), placeholder(d, n+1),
		quoteIdent(d, m.PivotRelatedKey), placeholder(d, n+2))
	args := append([]any{}, vals...)
	args = append(args, rc.OwnerID, relatedID)
	if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
		where = fmt.Sprintf("%s AND %s = %s", where, quoteIdent(d, m.MorphName+"_type"), placeholder(d, n+3))
		args = append(args, rc.ownerMorphType())
	}
	sqlStr := fmt.Sprintf("UPDATE %s SET %s WHERE %s", quoteIdent(d, m.PivotTable), joinComma(sets), where)
	_, err := r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

func (r *SQLRepository) CreateRelated(ctx context.Context, rc RelationContext, data map[string]any) (any, error) {
	if err := rc.validate(); err != nil {
		return nil, err
	}
	if r.Tx == nil {
		// Run the create as one unit: the hasOne check and insert, or the
		// related-row insert and the follow-up pivot attach, must not commit
		// half-way. When the caller already opened a transaction (form save),
		// that one is reused.
		var id any
		err := r.InTransaction(ctx, func(tx Repository) error {
			tr, ok := tx.(*SQLRepository)
			if !ok {
				return fmt.Errorf("create related: transaction repository %T is not SQL", tx)
			}
			var err error
			id, err = tr.CreateRelated(ctx, rc, data)
			return err
		})
		return id, err
	}
	m := rc.Manager
	d := r.dialect()
	safe := rc.relatedSafeColumns()
	values := map[string]any{}
	for k, v := range data {
		if safe[k] {
			values[k] = v
		}
	}
	switch m.Kind {
	case "hasMany", "hasOne", "morphMany":
		if !IsValidIdentifier(m.ForeignKey) {
			return nil, fmt.Errorf("create related: invalid foreignKey %q", m.ForeignKey)
		}
		values[m.ForeignKey] = rc.OwnerID
		if m.Kind == "morphMany" && IsValidIdentifier(m.MorphName) {
			values[m.MorphName+"_type"] = rc.ownerMorphType()
		}
		if m.Kind == "hasOne" {
			// hasOne is singular: refuse a second child instead of silently
			// breaking the relation (update the existing record instead).
			// Best effort: the check and the insert share this transaction,
			// but under READ COMMITTED two concurrent transactions can both
			// see no child and both insert. The adapter cannot add a
			// constraint to a user table: declare a unique index on the FK to
			// close the race, otherwise two children can commit.
			exists, err := r.relatedExists(ctx, m.RelatedTable, []updateWhere{{Column: m.ForeignKey, Value: rc.OwnerID}})
			if err != nil {
				return nil, err
			}
			if exists {
				return nil, fmt.Errorf("create related: hasOne already has a record for this owner; update it instead")
			}
		}
	case "morphTo":
		// A morphTo target is chosen from a heterogeneous set of tables: its
		// type comes from the owner's existing morph type, not from the
		// payload, so creating a row here could write the wrong pair. Attach an
		// existing record instead (or create it through its own resource).
		return nil, fmt.Errorf("create related: morphTo does not create records; attach an existing related record")
	}
	sqlStr, args := insertInto(m.RelatedTable, values, d)
	if sqlStr == "" {
		return nil, fmt.Errorf("create related: no columns")
	}
	var id any
	if r.dialect() == DialectPostgres {
		if err := r.db().QueryRowContext(ctx, sqlStr+" RETURNING id", args...).Scan(&id); err != nil {
			return nil, err
		}
	} else {
		res2, err := r.db().ExecContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		inserted, err := res2.LastInsertId()
		if err != nil {
			return nil, err
		}
		id = inserted
	}
	if isPivotKind(m.Kind) || m.Kind == "belongsTo" {
		// belongsTo: create the related row, then point the owner's FK at it.
		if err := r.Attach(ctx, rc, toString(id), nil); err != nil {
			return nil, err
		}
	}
	return id, nil
}

func (r *SQLRepository) UpdateRelated(ctx context.Context, rc RelationContext, relatedID string, data map[string]any) error {
	if err := rc.validate(); err != nil {
		return err
	}
	m := rc.Manager
	safe := rc.relatedSafeColumns()
	// Ownership columns are never payload-writable: the FK and morph type bind
	// a child to its owner and are set by CreateRelated, not by the client.
	blocked := map[string]bool{"id": true}
	if m.ForeignKey != "" {
		blocked[m.ForeignKey] = true
	}
	if m.MorphName != "" {
		blocked[m.MorphName+"_type"] = true
	}
	values := map[string]any{}
	for k, v := range data {
		if safe[k] && !blocked[k] {
			values[k] = v
		}
	}
	// A related row may only be mutated through its owner: hasMany/morphMany
	// children by FK (+ morph type), pivot rows only while attached to the
	// owner, and belongsTo rows only while the owner FK points at them.
	// Check ownership explicitly: RowsAffected is a changed-row count on MySQL,
	// so it cannot tell a foreign (or missing) row from an idempotent re-save.
	scope := rc.ownerScope()
	effectiveID, _, owned, err := r.resolveOwnedRelated(ctx, rc, relatedID)
	if err != nil {
		return err
	}
	if !owned {
		return fmt.Errorf("update related: no matching related row")
	}
	relatedID = effectiveID
	sqlStr, args := updateTable(m.RelatedTable, relatedID, values, r.dialect(), scope...)
	if sqlStr == "" {
		return nil
	}
	_, err = r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

// ownsRelated verifies that relatedID belongs to the current owner.
func (r *SQLRepository) ownsRelated(ctx context.Context, table, id string, scope []updateWhere) (bool, error) {
	d := r.dialect()
	where, args := scopedWhere(d, 1, id, scope)
	sqlStr := fmt.Sprintf("SELECT 1 FROM %s WHERE %s LIMIT 1", quoteIdent(d, table), where)
	var one int
	err := r.db().QueryRowContext(ctx, sqlStr, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// relatedExists reports whether table has a row matching every scope
// predicate (an empty scope matches nothing, so callers must pass one).
func (r *SQLRepository) relatedExists(ctx context.Context, table string, scope []updateWhere) (bool, error) {
	d := r.dialect()
	var where []string
	var args []any
	for _, s := range scope {
		if !IsValidIdentifier(s.Column) {
			continue
		}
		where = append(where, quoteIdent(d, s.Column)+" = "+placeholder(d, len(args)+1))
		args = append(args, s.Value)
	}
	if len(where) == 0 {
		return false, nil
	}
	sqlStr := fmt.Sprintf("SELECT 1 FROM %s WHERE %s LIMIT 1", quoteIdent(d, table), strings.Join(where, " AND "))
	var one int
	err := r.db().QueryRowContext(ctx, sqlStr, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ownerScope returns the owner predicates for hasMany/hasOne/morphMany
// children: the FK column, plus the morph type column for morphMany.
func (rc RelationContext) ownerScope() []updateWhere {
	m := rc.Manager
	if m == nil || (m.Kind != "hasMany" && m.Kind != "hasOne" && m.Kind != "morphMany") {
		return nil
	}
	scope := []updateWhere{{Column: m.ForeignKey, Value: rc.OwnerID}}
	if m.Kind == "morphMany" && IsValidIdentifier(m.MorphName) {
		scope = append(scope, updateWhere{Column: m.MorphName + "_type", Value: rc.ownerMorphType()})
	}
	return scope
}

// resolveOwnedRelated verifies that relatedID belongs to the current owner
// for the manager kind, and canonicalizes the identifiers used to address the
// row afterwards. It returns the related row's `id` value (effectiveID), the
// pivot related-key value (pivotID, for pivot kinds), and whether the row is
// owned by the owner. A foreign or missing row reports owned=false.
func (r *SQLRepository) resolveOwnedRelated(ctx context.Context, rc RelationContext, relatedID string) (effectiveID, pivotID string, owned bool, err error) {
	m := rc.Manager
	switch {
	case m.Kind == "hasMany" || m.Kind == "hasOne" || m.Kind == "morphMany":
		owned, err := r.ownsRelated(ctx, m.RelatedTable, relatedID, rc.ownerScope())
		if err != nil {
			return "", "", false, err
		}
		return relatedID, relatedID, owned, nil
	case isPivotKind(m.Kind):
		// Related() already scopes by pivot FK and, for morphToMany, morph
		// type. Callers address the row either by its `id` (the relation UI)
		// or by the related-key value stored in the pivot (Sync/attach
		// clients); accept either and canonicalize both forms.
		// Ownership must not be paged: the addressed row can be anywhere.
		rc.allRows = true
		rows, err := r.Related(ctx, rc)
		if err != nil {
			return "", "", false, err
		}
		key := m.relatedKey()
		for _, row := range rows {
			rowID := toString(row["id"])
			pivotValue := toString(row[key])
			if (rowID != "" && rowID == relatedID) || (pivotValue != "" && pivotValue == relatedID) {
				if rowID == "" {
					rowID = relatedID
				}
				if pivotValue == "" {
					pivotValue = relatedID
				}
				return rowID, pivotValue, true, nil
			}
		}
		return relatedID, relatedID, false, nil
	case m.Kind == "belongsTo":
		owned, err := r.belongsToOwned(ctx, rc, relatedID)
		if err != nil {
			return "", "", false, err
		}
		return relatedID, relatedID, owned, nil
	case m.Kind == "morphTo":
		owned, err := r.morphToOwned(ctx, rc, relatedID)
		if err != nil {
			return "", "", false, err
		}
		return relatedID, relatedID, owned, nil
	}
	return "", "", false, fmt.Errorf("relation kind %q: not implemented", m.Kind)
}

// belongsToOwned reports whether the owner row's FK currently points at
// relatedID.
func (r *SQLRepository) belongsToOwned(ctx context.Context, rc RelationContext, relatedID string) (bool, error) {
	m := rc.Manager
	if rc.Owner == nil || !IsValidIdentifier(rc.Owner.Table) || !IsValidIdentifier(m.ForeignKey) {
		return false, fmt.Errorf("relation: invalid belongsTo identifiers")
	}
	d := r.dialect()
	sqlStr := fmt.Sprintf("SELECT 1 FROM %s WHERE id = %s AND %s = %s LIMIT 1",
		quoteIdent(d, rc.Owner.Table), placeholder(d, 1), quoteIdent(d, m.ForeignKey), placeholder(d, 2))
	var one int
	err := r.db().QueryRowContext(ctx, sqlStr, rc.OwnerID, relatedID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// morphToOwned reports whether the owner's polymorphic pair currently points
// at relatedID and at the known morph type. An unknown type is an error: an
// id-only check could match a row of another morph type.
func (r *SQLRepository) morphToOwned(ctx context.Context, rc RelationContext, relatedID string) (bool, error) {
	m := rc.Manager
	idCol := m.morphToIDColumn()
	if rc.Owner == nil || !IsValidIdentifier(rc.Owner.Table) || !IsValidIdentifier(idCol) {
		return false, fmt.Errorf("relation: invalid morphTo identifiers")
	}
	typeCol, typ, err := rc.morphToType()
	if err != nil {
		return false, err
	}
	d := r.dialect()
	sqlStr := fmt.Sprintf("SELECT 1 FROM %s WHERE id = %s AND %s = %s",
		quoteIdent(d, rc.Owner.Table), placeholder(d, 1), quoteIdent(d, idCol), placeholder(d, 2))
	args := []any{rc.OwnerID, relatedID}
	sqlStr += fmt.Sprintf(" AND %s = %s", quoteIdent(d, typeCol), placeholder(d, 3))
	args = append(args, typ)
	sqlStr += " LIMIT 1"
	var one int
	err = r.db().QueryRowContext(ctx, sqlStr, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// attachMorphTo points the owner's polymorphic pair at relatedID. The type is
// required: writing an id without its type would corrupt the pair.
func (r *SQLRepository) attachMorphTo(ctx context.Context, rc RelationContext, relatedID string) error {
	m := rc.Manager
	idCol := m.morphToIDColumn()
	if rc.Owner == nil || !IsValidIdentifier(rc.Owner.Table) || !IsValidIdentifier(idCol) {
		return fmt.Errorf("attach: invalid morphTo identifiers")
	}
	typeCol, typ, err := rc.morphToType()
	if err != nil {
		return fmt.Errorf("attach: %w", err)
	}
	d := r.dialect()
	sets := []string{
		quoteIdent(d, idCol) + " = " + placeholder(d, 1),
		quoteIdent(d, typeCol) + " = " + placeholder(d, 2),
	}
	args := []any{relatedID, typ}
	args = append(args, rc.OwnerID)
	sqlStr := fmt.Sprintf("UPDATE %s SET %s WHERE id = %s",
		quoteIdent(d, rc.Owner.Table), joinComma(sets), placeholder(d, len(args)))
	_, err = r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

// detachMorphTo clears the owner's polymorphic pair.
func (r *SQLRepository) detachMorphTo(ctx context.Context, rc RelationContext) error {
	m := rc.Manager
	idCol := m.morphToIDColumn()
	if rc.Owner == nil || !IsValidIdentifier(rc.Owner.Table) || !IsValidIdentifier(idCol) {
		return fmt.Errorf("detach: invalid morphTo identifiers")
	}
	d := r.dialect()
	sets := []string{quoteIdent(d, idCol) + " = NULL"}
	if typeCol := m.morphToTypeColumn(); typeCol != "" {
		sets = append(sets, quoteIdent(d, typeCol)+" = NULL")
	}
	sqlStr := fmt.Sprintf("UPDATE %s SET %s WHERE id = %s",
		quoteIdent(d, rc.Owner.Table), joinComma(sets), placeholder(d, 1))
	_, err := r.db().ExecContext(ctx, sqlStr, rc.OwnerID)
	return err
}

func (r *SQLRepository) DeleteRelated(ctx context.Context, rc RelationContext, relatedID string) error {
	if err := rc.validate(); err != nil {
		return err
	}
	// Only a row owned by this owner may be deleted: a hasMany/morphMany child
	// by FK (+ morph type), a pivot row only while attached to the owner, and
	// a belongsTo row only while the owner FK points at it.
	effectiveID, pivotID, owned, err := r.resolveOwnedRelated(ctx, rc, relatedID)
	if err != nil {
		return err
	}
	if !owned {
		return fmt.Errorf("delete related: no matching related row")
	}
	if isPivotKind(rc.Manager.Kind) {
		if err := r.Detach(ctx, rc, pivotID); err != nil {
			return err
		}
	} else if rc.Manager.Kind == "belongsTo" || rc.Manager.Kind == "morphTo" {
		// Clear the owner FK/morph pair first, then remove the related row.
		// Ownership was verified above, so it is known to point at this row.
		if err := r.Detach(ctx, rc, effectiveID); err != nil {
			return err
		}
	}
	d := r.dialect()
	if scope := rc.ownerScope(); len(scope) > 0 {
		where, args := scopedWhere(d, 1, effectiveID, scope)
		sqlStr := fmt.Sprintf("DELETE FROM %s WHERE %s", quoteIdent(d, rc.Manager.RelatedTable), where)
		_, err := r.db().ExecContext(ctx, sqlStr, args...)
		return err
	}
	sqlStr := fmt.Sprintf("DELETE FROM %s WHERE id = %s", quoteIdent(d, rc.Manager.RelatedTable), placeholder(d, 1))
	_, err = r.db().ExecContext(ctx, sqlStr, effectiveID)
	return err
}

// insertInto adapts the shared INSERT builder for relation writes: the table
// must be a valid identifier, and the builder drops invalid column keys.
func insertInto(table string, values map[string]any, d Dialect) (string, []any) {
	if !IsValidIdentifier(table) {
		return "", nil
	}
	return buildInsert(table, values, d, writeSpec{})
}

// updateTable adapts the shared UPDATE builder for relation writes, adding
// owner-scoping predicates after the id predicate.
func updateTable(table, id string, values map[string]any, d Dialect, scope ...updateWhere) (string, []any) {
	if !IsValidIdentifier(table) {
		return "", nil
	}
	return buildUpdate(table, id, values, d, writeSpec{Scope: scope})
}
