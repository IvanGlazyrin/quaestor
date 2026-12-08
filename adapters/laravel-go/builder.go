package laravelgo

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ---- Phase 3: DB introspection + schema diff + migration + YAML persistence ----

// DbColumnInfo mirrors spec DbColumnInfo.
type DbColumnInfo struct {
	Name          string   `json:"name"`
	DBType        string   `json:"dbType"`
	Type          string   `json:"type"` // normalized widget/column type
	Nullable      bool     `json:"nullable"`
	Default       any      `json:"default,omitempty"`
	Primary       bool     `json:"primary,omitempty"`
	AutoIncrement bool     `json:"autoIncrement,omitempty"`
	Length        *int     `json:"length,omitempty"`
	EnumValues    []string `json:"enumValues,omitempty"`
}

// ForeignKeyInfo mirrors spec ForeignKeyInfo.
type ForeignKeyInfo struct {
	Column           string `json:"column"`
	ReferencedTable  string `json:"referencedTable"`
	ReferencedColumn string `json:"referencedColumn"`
	Name             string `json:"name,omitempty"`
}

// TableInfo mirrors spec TableInfo.
type TableInfo struct {
	Name        string           `json:"name"`
	Columns     []DbColumnInfo   `json:"columns"`
	PrimaryKey  []string         `json:"primaryKey,omitempty"`
	ForeignKeys []ForeignKeyInfo `json:"foreignKeys,omitempty"`
}

// SchemaChange mirrors spec SchemaChange.
type SchemaChange struct {
	Type   string        `json:"type"` // create_table|drop_table|add_column|drop_column|rename_column|alter_column
	Table  string        `json:"table"`
	Column *DbColumnInfo `json:"column,omitempty"`
	From   string        `json:"from,omitempty"`
	To     string        `json:"to,omitempty"`
}

// Introspector reads database structure. Implemented by SQLIntrospector.
type Introspector interface {
	Tables(ctx context.Context) ([]TableInfo, error)
	Table(ctx context.Context, name string) (TableInfo, error)
}

// SQLIntrospector reads information_schema for PostgreSQL / MySQL.
type SQLIntrospector struct {
	DB      *sql.DB
	Dialect Dialect
}

func NewSQLIntrospector(db *sql.DB, dialect Dialect) *SQLIntrospector {
	return &SQLIntrospector{DB: db, Dialect: dialect}
}

func (i *SQLIntrospector) dialect() Dialect {
	if i.Dialect == DialectMySQL {
		return DialectMySQL
	}
	return DialectPostgres
}

func (i *SQLIntrospector) Tables(ctx context.Context) ([]TableInfo, error) {
	names, err := i.tableNames(ctx)
	if err != nil {
		return nil, err
	}
	var out []TableInfo
	for _, name := range names {
		t, err := i.Table(ctx, name)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}

func (i *SQLIntrospector) tableNames(ctx context.Context) ([]string, error) {
	var query string
	if i.dialect() == DialectMySQL {
		query = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`
	} else {
		query = `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' ORDER BY table_name`
	}
	rows, err := i.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (i *SQLIntrospector) Table(ctx context.Context, name string) (TableInfo, error) {
	if !IsValidIdentifier(name) {
		return TableInfo{}, fmt.Errorf("invalid table name %q", name)
	}
	t := TableInfo{Name: name}
	cols, err := i.columns(ctx, name)
	if err != nil {
		return t, err
	}
	t.Columns = cols
	pk, err := i.primaryKey(ctx, name)
	if err == nil {
		t.PrimaryKey = pk
		for idx, c := range t.Columns {
			for _, k := range pk {
				if c.Name == k {
					t.Columns[idx].Primary = true
				}
			}
		}
	}
	fks, err := i.foreignKeys(ctx, name)
	if err == nil {
		t.ForeignKeys = fks
	}
	return t, nil
}

func (i *SQLIntrospector) columns(ctx context.Context, table string) ([]DbColumnInfo, error) {
	var query string
	if i.dialect() == DialectMySQL {
		query = `SELECT column_name, column_type, data_type, is_nullable, column_default, extra, character_maximum_length
			FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? ORDER BY ordinal_position`
	} else {
		query = `SELECT column_name, data_type, data_type, is_nullable, column_default, '', character_maximum_length
			FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 ORDER BY ordinal_position`
	}
	rows, err := i.DB.QueryContext(ctx, query, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DbColumnInfo
	for rows.Next() {
		var name, colType, dataType, nullable, extra string
		var def sql.NullString
		var length sql.NullInt64
		var colTypeFull string
		if i.dialect() == DialectMySQL {
			if err := rows.Scan(&name, &colTypeFull, &dataType, &nullable, &def, &extra, &length); err != nil {
				return nil, err
			}
			colType = colTypeFull
		} else {
			if err := rows.Scan(&name, &colType, &dataType, &nullable, &def, &extra, &length); err != nil {
				return nil, err
			}
		}
		c := DbColumnInfo{
			Name:     name,
			DBType:   dataType,
			Nullable: strings.EqualFold(nullable, "YES"),
			Type:     NormalizeDBType(dataType),
		}
		if def.Valid {
			c.Default = def.String
		}
		if length.Valid {
			l := int(length.Int64)
			c.Length = &l
		}
		if strings.Contains(strings.ToLower(extra), "auto_increment") ||
			strings.Contains(strings.ToLower(c.DefaultOrEmpty()), "nextval") ||
			strings.Contains(strings.ToLower(colType), "serial") {
			c.AutoIncrement = true
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (c DbColumnInfo) DefaultOrEmpty() string {
	if s, ok := c.Default.(string); ok {
		return s
	}
	return ""
}

func (i *SQLIntrospector) primaryKey(ctx context.Context, table string) ([]string, error) {
	var query string
	if i.dialect() == DialectMySQL {
		query = `SELECT column_name FROM information_schema.key_column_usage
			WHERE table_schema = DATABASE() AND table_name = ? AND constraint_name = 'PRIMARY' ORDER BY ordinal_position`
	} else {
		query = `SELECT kcu.column_name FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
			WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_name = $1 ORDER BY kcu.ordinal_position`
	}
	rows, err := i.DB.QueryContext(ctx, query, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (i *SQLIntrospector) foreignKeys(ctx context.Context, table string) ([]ForeignKeyInfo, error) {
	var query string
	if i.dialect() == DialectMySQL {
		query = `SELECT kcu.column_name, kcu.referenced_table_name, kcu.referenced_column_name, kcu.constraint_name
			FROM information_schema.key_column_usage kcu
			WHERE kcu.table_schema = DATABASE() AND kcu.table_name = ? AND kcu.referenced_table_name IS NOT NULL`
	} else {
		query = `SELECT kcu.column_name, ccu.table_name, ccu.column_name, tc.constraint_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
			JOIN information_schema.constraint_column_usage ccu
			  ON ccu.constraint_name = tc.constraint_name AND ccu.table_schema = tc.table_schema
			WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_name = $1`
	}
	rows, err := i.DB.QueryContext(ctx, query, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ForeignKeyInfo
	for rows.Next() {
		var fk ForeignKeyInfo
		if err := rows.Scan(&fk.Column, &fk.ReferencedTable, &fk.ReferencedColumn, &fk.Name); err != nil {
			return nil, err
		}
		out = append(out, fk)
	}
	return out, rows.Err()
}

// NormalizeDBType maps a raw DB type to a widget/column type.
func NormalizeDBType(dbType string) string {
	t := strings.ToLower(dbType)
	switch {
	case strings.Contains(t, "int"), strings.Contains(t, "serial"):
		return "number"
	case strings.Contains(t, "bool"):
		return "switch"
	case strings.Contains(t, "timestamp"), strings.Contains(t, "datetime"):
		return "datetime"
	case t == "date":
		return "date"
	case strings.Contains(t, "time"):
		return "time"
	case strings.Contains(t, "json"):
		return "repeater"
	case strings.Contains(t, "char"), strings.Contains(t, "text"), strings.Contains(t, "uuid"):
		return "text"
	case strings.Contains(t, "enum"):
		return "select"
	default:
		return "text"
	}
}

// ---- schema diff ----

// DiffSchema computes changes to turn `current` into `desired`.
func DiffSchema(current, desired TableInfo) []SchemaChange {
	var changes []SchemaChange
	table := desired.Name
	if table == "" {
		table = current.Name
	}

	// table creation
	if current.Name == "" {
		changes = append(changes, SchemaChange{Type: "create_table", Table: table, Column: nil})
		// emit add_column for each desired column too? create_table covers; return
		return append(changes, columnAdds(table, desired.Columns)...)
	}

	curByName := map[string]DbColumnInfo{}
	for _, c := range current.Columns {
		curByName[c.Name] = c
	}
	desByName := map[string]DbColumnInfo{}
	for _, c := range desired.Columns {
		desByName[c.Name] = c
	}

	// added
	for _, c := range desired.Columns {
		if _, ok := curByName[c.Name]; !ok {
			cc := c
			changes = append(changes, SchemaChange{Type: "add_column", Table: table, Column: &cc})
		}
	}
	// removed
	for _, c := range current.Columns {
		if _, ok := desByName[c.Name]; !ok {
			cc := c
			changes = append(changes, SchemaChange{Type: "drop_column", Table: table, Column: &cc})
		}
	}
	// altered
	for _, c := range desired.Columns {
		if prev, ok := curByName[c.Name]; ok && columnChanged(prev, c) {
			cc := c
			changes = append(changes, SchemaChange{Type: "alter_column", Table: table, Column: &cc})
		}
	}

	sort.SliceStable(changes, func(a, b int) bool { return changes[a].Type < changes[b].Type })
	return changes
}

func columnAdds(table string, cols []DbColumnInfo) []SchemaChange {
	var out []SchemaChange
	for _, c := range cols {
		// a synthetic PK `id` is created by CREATE TABLE; don't re-add it
		if c.Name == "id" && (c.Primary || c.AutoIncrement) {
			continue
		}
		cc := c
		out = append(out, SchemaChange{Type: "add_column", Table: table, Column: &cc})
	}
	return out
}

func columnChanged(a, b DbColumnInfo) bool {
	return a.DBType != b.DBType || a.Nullable != b.Nullable ||
		toString(a.Default) != toString(b.Default) ||
		(a.Length == nil) != (b.Length == nil) ||
		(a.Length != nil && b.Length != nil && *a.Length != *b.Length)
}

// ---- migration generation ----

// SQLType maps a normalized type to a SQL column type for a dialect.
func SQLType(dialect Dialect, c DbColumnInfo) string {
	if c.DBType != "" {
		// already a raw DB type; reuse safely (no injection; from introspection/schema)
		return sanitizeType(c.DBType)
	}
	switch c.Type {
	case "number":
		return "INTEGER"
	case "switch", "checkbox", "boolean":
		if dialect == DialectMySQL {
			return "TINYINT(1)"
		}
		return "BOOLEAN"
	case "datetime", "timestamp":
		if dialect == DialectMySQL {
			return "DATETIME"
		}
		return "TIMESTAMP"
	case "date":
		return "DATE"
	case "time":
		return "TIME"
	case "text", "textarea", "email", "password":
		if c.Length != nil && *c.Length > 0 {
			return fmt.Sprintf("VARCHAR(%d)", *c.Length)
		}
		return "TEXT"
	case "repeater", "relation":
		return jsonType(dialect)
	default:
		if c.Length != nil && *c.Length > 0 {
			return fmt.Sprintf("VARCHAR(%d)", *c.Length)
		}
		return "VARCHAR(255)"
	}
}

func jsonType(dialect Dialect) string {
	if dialect == DialectMySQL {
		return "JSON"
	}
	return "JSONB"
}

var sqlTypeRe = regexp.MustCompile(`(?i)^[a-z][a-z0-9_]*(\s*\(\s*\d+\s*(,\s*\d+\s*)?\))?(\s+(without|with)\s+time\s+zone|\s+varying|\s+precision)?$`)

func sanitizeType(t string) string {
	// strict whitelist; truncate at statement terminator; reject anything else
	t = strings.TrimSpace(t)
	if i := strings.IndexAny(t, ";"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	if sqlTypeRe.MatchString(t) {
		return t
	}
	return ""
}

// GenerateMigration produces SQL for the given changes. Identifiers are
// validated + quoted; nothing is interpolated unsafely.
func GenerateMigration(dialect Dialect, changes []SchemaChange) string {
	var stmts []string
	// order: create tables first, then add, rename, alter, drop column, drop table
	sorted := append([]SchemaChange{}, changes...)
	sort.SliceStable(sorted, func(a, b int) bool { return changeRank(sorted[a].Type) < changeRank(sorted[b].Type) })
	for _, ch := range sorted {
		if !IsValidIdentifier(ch.Table) {
			continue
		}
		table := quoteIdent(dialect, ch.Table)
		switch ch.Type {
		case "create_table":
			// columns added separately as add_column changes; emit a minimal table
			stmts = append(stmts, fmt.Sprintf("CREATE TABLE %s (id %s PRIMARY KEY)", table, pkType(dialect)))
		case "drop_table":
			stmts = append(stmts, "DROP TABLE IF EXISTS "+table)
		case "add_column":
			if ch.Column == nil || !IsValidIdentifier(ch.Column.Name) {
				continue
			}
			col := quoteIdent(dialect, ch.Column.Name)
			stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, col, SQLType(dialect, *ch.Column))
			if !ch.Column.Nullable {
				stmt += " NOT NULL"
			}
			stmts = append(stmts, stmt)
		case "drop_column":
			if ch.Column == nil || !IsValidIdentifier(ch.Column.Name) {
				continue
			}
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", table, quoteIdent(dialect, ch.Column.Name)))
		case "rename_column":
			if !IsValidIdentifier(ch.From) || !IsValidIdentifier(ch.To) {
				continue
			}
			if dialect == DialectMySQL {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", table, quoteIdent(dialect, ch.From), quoteIdent(dialect, ch.To)))
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", table, quoteIdent(dialect, ch.From), quoteIdent(dialect, ch.To)))
			}
		case "alter_column":
			if ch.Column == nil || !IsValidIdentifier(ch.Column.Name) {
				continue
			}
			col := quoteIdent(dialect, ch.Column.Name)
			typ := SQLType(dialect, *ch.Column)
			if dialect == DialectMySQL {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s %s", table, col, typ))
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s", table, col, typ))
			}
		}
	}
	return strings.Join(stmts, ";\n") + terminator(stmts)
}

func changeRank(t string) int {
	switch t {
	case "create_table":
		return 0
	case "add_column":
		return 1
	case "rename_column":
		return 2
	case "alter_column":
		return 3
	case "drop_column":
		return 4
	case "drop_table":
		return 5
	default:
		return 9
	}
}

func terminator(stmts []string) string {
	if len(stmts) == 0 {
		return ""
	}
	return ";\n"
}

func pkType(dialect Dialect) string {
	if dialect == DialectMySQL {
		return "BIGINT AUTO_INCREMENT"
	}
	return "BIGSERIAL"
}

// CreateTableSQL emits a full CREATE TABLE for a desired table (safe).
func CreateTableSQL(dialect Dialect, table TableInfo) string {
	if !IsValidIdentifier(table.Name) {
		return ""
	}
	var cols []string
	pkSet := map[string]bool{}
	for _, k := range table.PrimaryKey {
		// PK names go into raw SQL: validate like every other identifier.
		if !IsValidIdentifier(k) {
			return ""
		}
		pkSet[k] = true
	}
	hasPK := len(table.PrimaryKey) > 0
	for _, c := range table.Columns {
		if !IsValidIdentifier(c.Name) {
			continue
		}
		def := fmt.Sprintf("%s %s", quoteIdent(dialect, c.Name), SQLType(dialect, c))
		if !c.Nullable {
			def += " NOT NULL"
		}
		if c.Primary && !hasPK {
			def += " PRIMARY KEY"
		}
		cols = append(cols, def)
	}
	if !hasPK {
		// default id pk
		cols = append([]string{"id " + pkType(dialect) + " PRIMARY KEY"}, cols...)
	} else {
		cols = append(cols, "PRIMARY KEY ("+quoteCols(dialect, table.PrimaryKey)+")")
	}
	// foreign keys (names validated)
	for _, fk := range table.ForeignKeys {
		if !IsValidIdentifier(fk.Column) || !IsValidIdentifier(fk.ReferencedTable) || !IsValidIdentifier(fk.ReferencedColumn) {
			continue
		}
		cols = append(cols, fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s (%s)",
			quoteIdent(dialect, fk.Column), quoteIdent(dialect, fk.ReferencedTable), quoteIdent(dialect, fk.ReferencedColumn)))
	}
	return fmt.Sprintf("CREATE TABLE %s (\n  %s\n);", quoteIdent(dialect, table.Name), strings.Join(cols, ",\n  "))
}

// ApplyMigration executes generated SQL on db (dev only).
func ApplyMigration(ctx context.Context, db *sql.DB, sqlStr string) error {
	for _, stmt := range strings.Split(sqlStr, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// ---- YAML persistence (single source of truth) ----

// WriteResource writes admin/resources/{name}.yaml. Name is sanitized; no DB.
func WriteResource(dir string, res *Resource) (string, error) {
	if err := ValidateResource(res); err != nil {
		return "", err
	}
	if !IsValidIdentifier(res.Resource) {
		return "", fmt.Errorf("invalid resource name %q", res.Resource)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := safeResourceFileName(res.Resource)
	path := filepath.Join(dir, name+".yaml")
	data, err := yaml.Marshal(res)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func safeResourceFileName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}

// GenerateModel emits a minimal model stub (optional; Phase 3).
func GenerateModel(res *Resource) string {
	return fmt.Sprintf("// generated model stub for %s (table %s)\n// schema-driven; no DB tags required\ntype %s struct {\n\tID int64 `json:\"id\"`\n}\n",
		res.Resource, res.Table, modelName(res.Resource))
}

func modelName(resource string) string {
	parts := strings.FieldsFunc(resource, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	if b.Len() == 0 {
		return "Model"
	}
	return b.String()
}

// PermissionKeys generates view+manage keys for a resource (Navigation & Permissions tab).
func PermissionKeys(res *Resource) []PermissionKeyGo {
	base := res.Resource
	view := res.Permissions.View
	if view == "" {
		view = base + ".view"
	}
	manage := res.Permissions.Manage
	if manage == "" {
		manage = base + ".manage"
	}
	return []PermissionKeyGo{
		{Key: view, Label: res.Label + " — просмотр", Action: "view"},
		{Key: manage, Label: res.Label + " — управление", Action: "manage"},
	}
}

// PermissionKeyGo mirrors spec PermissionKey.
type PermissionKeyGo struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Action string `json:"action"`
}

// (removed unused jsonOK)
