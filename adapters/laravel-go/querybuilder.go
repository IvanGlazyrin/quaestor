package laravelgo

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Dialect controls placeholder + identifier quoting.
type Dialect string

const (
	DialectPostgres Dialect = "postgres"
	DialectMySQL    Dialect = "mysql"
)

// maxPerPage caps normal list requests; exports use a separate limit.
const maxPerPage = 500

// ListQuery is the normalized, sanitized list request.
type ListQuery struct {
	Page    int
	PerPage int
	Sort    string
	Dir     string // asc|desc
	Search  string
	Filters map[string]string
}

// ParseListQuery extracts a safe ListQuery from HTTP, whitelisting against schema.
func ParseListQuery(r *http.Request, res *Resource) ListQuery {
	q := ListQuery{Page: 1, PerPage: 15, Dir: "asc", Filters: map[string]string{}}
	v := r.URL.Query()

	if res.List != nil {
		if res.List.PerPage > 0 {
			q.PerPage = res.List.PerPage
		} else if res.List.RecordsPerPage > 0 {
			q.PerPage = res.List.RecordsPerPage
		}
		if res.List.DefaultSort != nil {
			q.Sort = res.List.DefaultSort.Field
			if q.Sort == "" {
				q.Sort = res.List.DefaultSort.Column
			}
			// Canonical keys win over October aliases (same as the UI normalizer).
			dir := res.List.DefaultSort.Dir
			if dir == "" {
				dir = res.List.DefaultSort.Direction
			}
			if dir == "desc" {
				q.Dir = "desc"
			}
		}
	}

	if p := atoi(v.Get("page")); p > 0 {
		q.Page = p
	}
	if pp := atoi(v.Get("perPage")); pp > 0 {
		q.PerPage = pp
	}
	if q.PerPage > maxPerPage {
		q.PerPage = maxPerPage
	}
	if s := v.Get("search"); s != "" {
		q.Search = s
	}

	// sort: must be whitelisted; ignore otherwise
	if sort := v.Get("sort"); sort != "" && isSortable(res, sort) {
		q.Sort = sort
	} else if q.Sort != "" && !isSortable(res, q.Sort) {
		q.Sort = "" // drop unsafe schema default too
	}
	if dir := strings.ToLower(v.Get("dir")); dir == "asc" || dir == "desc" {
		q.Dir = dir
	}

	// filters: only declared filter names accepted
	allowed := allowedFilters(res)
	// filters[name]=value  AND  filters[name][]=value
	for key, vals := range v {
		if !strings.HasPrefix(key, "filters[") || !strings.HasSuffix(key, "]") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(key, "filters["), "]")
		name = strings.TrimSuffix(name, "[]")
		if _, ok := allowed[name]; !ok {
			continue
		}
		if len(vals) > 0 && vals[0] != "" {
			q.Filters[name] = vals[0]
		}
	}
	return q
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func isSortable(res *Resource, field string) bool {
	if !IsValidIdentifier(strings.Split(field, ".")[0]) {
		return false
	}
	if strings.Contains(field, ".") {
		return false // relation sorting not whitelisted by default
	}
	if field == "id" {
		return true
	}
	if res.List == nil {
		return false
	}
	for _, c := range res.List.Columns {
		if c.Name == field && c.Sortable {
			return true
		}
	}
	return false
}

func allowedFilters(res *Resource) map[string]Filter {
	out := map[string]Filter{}
	if res.List == nil {
		return out
	}
	walkFilters(res.List.Filters, func(f Filter) { out[f.Name] = f })
	return out
}

// walkFilters visits every non-group filter, descending into groups.
func walkFilters(filters []Filter, visit func(Filter)) {
	for _, f := range filters {
		if f.Type == "group" {
			walkFilters(f.Filters, visit)
			continue
		}
		visit(f)
	}
}

func searchableFields(res *Resource) []string {
	var out []string
	if res.List == nil {
		return out
	}
	out = append(out, res.List.Searchable...)
	// also columns marked searchable
	for _, c := range res.List.Columns {
		if c.Searchable && !strings.Contains(c.Name, ".") {
			out = append(out, c.Name)
		}
	}
	// dedupe
	seen := map[string]bool{}
	var uniq []string
	for _, s := range out {
		if !IsValidIdentifier(s) || seen[s] {
			continue
		}
		seen[s] = true
		uniq = append(uniq, s)
	}
	sort.Strings(uniq)
	return uniq
}

func quoteIdent(dialect Dialect, ident string) string {
	parts := strings.Split(ident, ".")
	for i, p := range parts {
		if dialect == DialectMySQL {
			parts[i] = "`" + p + "`"
		} else {
			parts[i] = `"` + p + `"`
		}
	}
	return strings.Join(parts, ".")
}

// placeholder generates $N for postgres, ? for mysql.
func placeholder(dialect Dialect, n int) string {
	if dialect == DialectPostgres {
		return "$" + strconv.Itoa(n)
	}
	return "?"
}

// BuildSelect builds a parameterized SELECT + COUNT with whitelisted identifiers.
// Table name comes from trusted YAML (validated identifier), never raw HTTP.
func BuildSelect(res *Resource, q ListQuery, dialect Dialect) (sql, countSQL string, args, countArgs []any) {
	table := quoteIdent(dialect, res.Table)

	var where []string
	var wargs []any

	// global search across searchable fields (parameterized LIKE)
	if strings.TrimSpace(q.Search) != "" {
		var fields = searchableFields(res)
		if len(fields) > 0 {
			var ors []string
			like := "%" + q.Search + "%"
			for _, f := range fields {
				n := len(wargs) + 1
				ors = append(ors, fmt.Sprintf("%s LIKE %s", quoteIdent(dialect, res.Table+"."+f), placeholder(dialect, n)))
				wargs = append(wargs, like)
			}
			where = append(where, "("+strings.Join(ors, " OR ")+")")
		}
	}

	// filters (parameterized; names whitelisted + identifier-checked)
	allowed := allowedFilters(res)
	// stable order
	var fnames []string
	for name := range q.Filters {
		fnames = append(fnames, name)
	}
	sort.Strings(fnames)
	for _, name := range fnames {
		f, ok := allowed[name]
		if !ok || !IsValidIdentifier(name) {
			continue
		}
		col := quoteIdent(dialect, res.Table+"."+name)
		val := q.Filters[name]
		// October's `conditions` replace the scope's default predicate. A
		// handled condition either contributed SQL or was skipped on purpose;
		// the default branch only runs when conditions did not decide.
		if condSQL, condArgs, handled := filterConditionSQL(f, val, dialect, len(wargs)+1); handled {
			if condSQL != "" {
				where = append(where, "("+condSQL+")")
				wargs = append(wargs, condArgs...)
			}
			continue
		}
		switch f.Type {
		case "group":
			continue
		case "checkbox", "switch":
			n := len(wargs) + 1
			where = append(where, fmt.Sprintf("%s = %s", col, placeholder(dialect, n)))
			wargs = append(wargs, boolFromStr(val))
		case "text":
			n := len(wargs) + 1
			where = append(where, fmt.Sprintf("%s LIKE %s", col, placeholder(dialect, n)))
			wargs = append(wargs, "%"+val+"%")
		case "daterange":
			from, to := splitDateRange(val)
			if from != "" {
				n := len(wargs) + 1
				where = append(where, fmt.Sprintf("%s >= %s", col, placeholder(dialect, n)))
				wargs = append(wargs, from)
			}
			if to != "" {
				n := len(wargs) + 1
				where = append(where, fmt.Sprintf("%s <= %s", col, placeholder(dialect, n)))
				wargs = append(wargs, to)
			}
		default: // relation, select, date, number, ...
			n := len(wargs) + 1
			where = append(where, fmt.Sprintf("%s = %s", col, placeholder(dialect, n)))
			wargs = append(wargs, val)
		}
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	// ORDER BY whitelisted
	orderSQL := ""
	if q.Sort != "" && IsValidIdentifier(q.Sort) {
		dir := "ASC"
		if strings.ToLower(q.Dir) == "desc" {
			dir = "DESC"
		}
		orderSQL = fmt.Sprintf(" ORDER BY %s %s", quoteIdent(dialect, res.Table+"."+q.Sort), dir)
	}

	// count
	countSQL = "SELECT COUNT(*) FROM " + table + whereSQL
	countArgs = append([]any{}, wargs...)

	// pagination (parameterized)
	limitN := len(wargs) + 1
	offsetN := len(wargs) + 2
	offset := (q.Page - 1) * q.PerPage
	if offset < 0 {
		offset = 0
	}
	sql = fmt.Sprintf("SELECT %s.* FROM %s%s%s LIMIT %s OFFSET %s",
		table, table, whereSQL, orderSQL, placeholder(dialect, limitN), placeholder(dialect, offsetN))
	args = append(append([]any{}, wargs...), q.PerPage, offset)
	return sql, countSQL, args, countArgs
}

func boolFromStr(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// splitDateRange parses the UI's "from|to" date-range filter encoding.
func splitDateRange(s string) (string, string) {
	parts := strings.SplitN(s, "|", 2)
	from := strings.TrimSpace(parts[0])
	to := ""
	if len(parts) == 2 {
		to = strings.TrimSpace(parts[1])
	}
	return from, to
}

// warnFilterCondition reports a filter condition that was skipped because it
// could not be compiled (unknown placeholder, a placeholder without a value,
// or a missing switch branch). A broken fragment must not break the listing:
// the condition is dropped. It is a package variable so tests can capture the
// messages; the default logs through slog.
var warnFilterCondition = func(msg string, args ...any) {
	slog.Warn(msg, args...)
}

// filterConditionSQL compiles October's filter `conditions` into a WHERE
// fragment. handled reports that the conditions decided the predicate: when
// the SQL is empty the condition was skipped on purpose, so the caller must not
// run the default column predicate. With handled=false the caller keeps the
// default predicate (no conditions, or a shape October also ignores).
//
// The general shape follows October's Backend\Widgets\Filter, but the
// placeholders and branches are Quaestor's own extensions: multi-value
// :filtered, :after/:before and truthiness-based switch branches go beyond
// October, which only adapts :filtered/:value to :value and applies conditions
// to checkbox/switch/dropdown scopes. The documented contract is
// docs-site/list.md.
func filterConditionSQL(f Filter, value string, d Dialect, start int) (sql string, args []any, handled bool) {
	if f.Conditions == nil {
		return "", nil, false
	}
	var fragment string
	switch f.Type {
	case "checkbox", "switch":
		if value == "" {
			return "", nil, true // unset scope: October applies nothing
		}
		active := boolFromStr(value)
		if branches, ok := conditionBranches(f.Conditions); ok {
			idx := 1
			if active {
				idx = 0
			}
			if idx >= len(branches) {
				warnFilterCondition("filter condition branch missing",
					"filter", f.Name, "branch", idx, "branches", len(branches))
				return "", nil, true
			}
			fragment = branches[idx]
		} else if s, ok := f.Conditions.(string); ok {
			if !active {
				return "", nil, true // October: string condition only when checked
			}
			fragment = s
		} else {
			return "", nil, false
		}
	default:
		s, ok := f.Conditions.(string)
		if !ok {
			return "", nil, false // October: non-string conditions fall back
		}
		if value == "" {
			return "", nil, true // October: dropdown condition needs a value
		}
		fragment = s
	}
	if strings.TrimSpace(fragment) == "" {
		return "", nil, true
	}
	compiled, cargs, ok := compileConditionFragment(fragment, f, value, d, start)
	if !ok {
		return "", nil, true
	}
	return compiled, cargs, true
}

// conditionBranches reads a switch conditions array (YAML decodes it to
// []any; programmatic schemas may use []string).
func conditionBranches(v any) ([]string, bool) {
	switch list := v.(type) {
	case []string:
		return list, true
	case []any:
		out := make([]string, len(list))
		for i, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out[i] = s
		}
		return out, true
	}
	return nil, false
}

// conditionValues resolves the placeholders a fragment may use:
//   - :value    the raw filter value (a daterange keeps its from|to form);
//   - :filtered the comma-separated list the UI sends for array filters, each
//     element becoming its own bind (for `in (...)`);
//   - :after / :before the from/to sides of a daterange.
func conditionValues(f Filter, value string) map[string][]any {
	vals := map[string][]any{}
	if value != "" {
		vals["value"] = []any{value}
	}
	if parts := splitConditionList(value); len(parts) > 0 {
		list := make([]any, len(parts))
		for i, p := range parts {
			list[i] = p
		}
		vals["filtered"] = list
	}
	if f.Type == "daterange" {
		from, to := splitDateRange(value)
		if from != "" {
			vals["after"] = []any{from}
		}
		if to != "" {
			vals["before"] = []any{to}
		}
	}
	return vals
}

func splitConditionList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isConditionPlaceholder(name string) bool {
	switch name {
	case "value", "filtered", "after", "before":
		return true
	}
	return false
}

// inListContext reports whether the emitted SQL so far ends with an
// `in (` list opener - the only place where a multi-value bind may expand to
// several placeholders. The `in` must be a whole word (`login (` is not).
func inListContext(out []byte) bool {
	s := strings.TrimRight(string(out), " \t\r\n")
	if !strings.HasSuffix(s, "(") {
		return false
	}
	s = strings.TrimRight(s[:len(s)-1], " \t\r\n")
	if len(s) < 2 || !strings.EqualFold(s[len(s)-2:], "in") {
		return false
	}
	return len(s) == 2 || !isPlaceholderByte(s[len(s)-3])
}

// compileConditionFragment replaces condition placeholders with dialect bind
// placeholders starting at index start. Values are only ever appended as
// args: the fragment is trusted YAML, the filter value is HTTP input.
//
// Supported forms: :name, ':name' (a whole quoted literal) and %:name% (a
// LIKE pattern, the percent signs move into the bound value). A doubled colon
// (postgres cast, `created_at::date`) is left untouched. Unknown placeholders
// and placeholders without a value make the whole condition unusable (ok
// false): half an SQL expression is worse than no predicate.
func compileConditionFragment(fragment string, f Filter, value string, d Dialect, start int) (string, []any, bool) {
	values := conditionValues(f, value)
	out := make([]byte, 0, len(fragment))
	args := make([]any, 0, 2)
	n := start

	bind := func(name string, pctBefore, pctAfter bool) bool {
		vals, ok := values[name]
		if !ok || len(vals) == 0 {
			warnFilterCondition("filter condition placeholder has no value",
				"filter", f.Name, "placeholder", ":"+name)
			return false
		}
		if len(vals) > 1 && (pctBefore || pctAfter || !inListContext(out)) {
			// A multi-value bind expands to `?, ?, ...`: only an `in (...)`
			// list can consume it. Anywhere else it would leave stray
			// placeholders and binds (broken SQL), so the whole condition is
			// skipped, exactly like an unknown placeholder.
			warnFilterCondition("filter condition placeholder has multiple values outside in (...)",
				"filter", f.Name, "placeholder", ":"+name, "values", len(vals))
			return false
		}
		for k, v := range vals {
			if k > 0 {
				// Multi-value :filtered feeds `in (...)`: keep the binds a list.
				out = append(out, ',', ' ')
			}
			s := toString(v)
			if pctBefore {
				s = "%" + s
			}
			if pctAfter {
				s = s + "%"
			}
			out = append(out, placeholder(d, n)...)
			n++
			args = append(args, s)
		}
		return true
	}

	for i := 0; i < len(fragment); {
		c := fragment[i]
		// A quoted literal: ':value' and '%:filtered%' adapt, other text stays.
		if c == '\'' {
			j := i + 1
			for j < len(fragment) {
				if fragment[j] == '\'' {
					if j+1 < len(fragment) && fragment[j+1] == '\'' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			if j >= len(fragment) {
				out = append(out, fragment[i:]...)
				break
			}
			if name, before, after, ok := quotedPlaceholder(fragment[i+1 : j]); ok && isConditionPlaceholder(name) {
				if !bind(name, before, after) {
					return "", nil, false
				}
				i = j + 1
				continue
			}
			// The literal is kept verbatim, but a placeholder embedded in
			// longer text ('prefix:value') is never expanded: warn instead of
			// silently dropping the filter value.
			if name, ok := literalPlaceholder(fragment[i+1 : j]); ok {
				warnFilterCondition("filter condition placeholder inside a literal is not expanded",
					"filter", f.Name, "placeholder", ":"+name)
			}
			out = append(out, fragment[i:j+1]...)
			i = j + 1
			continue
		}
		// `::` is a cast, not a placeholder.
		if c == ':' && i+1 < len(fragment) && fragment[i+1] == ':' {
			out = append(out, ':', ':')
			i += 2
			continue
		}
		if c == ':' {
			j := i + 1
			for j < len(fragment) && isPlaceholderByte(fragment[j]) {
				j++
			}
			if j == i+1 {
				out = append(out, ':')
				i++
				continue
			}
			name := fragment[i+1 : j]
			if !isConditionPlaceholder(name) {
				warnFilterCondition("unknown filter condition placeholder",
					"filter", f.Name, "placeholder", ":"+name)
				return "", nil, false
			}
			pctBefore := len(out) > 0 && out[len(out)-1] == '%'
			if pctBefore {
				out = out[:len(out)-1]
			}
			pctAfter := j < len(fragment) && fragment[j] == '%'
			if pctAfter {
				j++
			}
			if !bind(name, pctBefore, pctAfter) {
				return "", nil, false
			}
			i = j
			continue
		}
		out = append(out, c)
		i++
	}
	return string(out), args, true
}

// quotedPlaceholder recognizes the whole content of a SQL string literal as
// an optionally percent-wrapped placeholder.
func quotedPlaceholder(inner string) (name string, pctBefore, pctAfter, ok bool) {
	s := strings.TrimSpace(inner)
	if strings.HasPrefix(s, "%") {
		pctBefore = true
		s = s[1:]
	}
	if strings.HasSuffix(s, "%") {
		pctAfter = true
		s = s[:len(s)-1]
	}
	if len(s) < 2 || s[0] != ':' {
		return "", false, false, false
	}
	name = s[1:]
	for i := 0; i < len(name); i++ {
		if !isPlaceholderByte(name[i]) {
			return "", false, false, false
		}
	}
	return name, pctBefore, pctAfter, true
}

// literalPlaceholder finds a known condition placeholder left inside a larger
// SQL string literal (for example 'prefix:value'), which compileConditionFragment
// deliberately keeps verbatim. The caller warns: silently ignoring the filter
// value would hide the schema mistake. A doubled colon is a cast, not a
// placeholder.
func literalPlaceholder(inner string) (string, bool) {
	for i := 0; i < len(inner); i++ {
		if inner[i] != ':' {
			continue
		}
		if i+1 < len(inner) && inner[i+1] == ':' {
			i++
			continue
		}
		j := i + 1
		for j < len(inner) && isPlaceholderByte(inner[j]) {
			j++
		}
		if j == i+1 {
			continue
		}
		if name := inner[i+1 : j]; isConditionPlaceholder(name) {
			return name, true
		}
		i = j - 1
	}
	return "", false
}

func isPlaceholderByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// SafeColumns returns the set of whitelisted column names for INSERT/UPDATE,
// derived from schema form fields (never raw HTTP keys).
func SafeColumns(res *Resource) map[string]bool {
	out := map[string]bool{}
	for name, field := range FlattenFields(res.Form) {
		if field.RelationManager != nil {
			continue // relation data is saved by saveRelations, not as a column
		}
		if !isDataField(field) {
			continue
		}
		if IsValidIdentifier(name) && !strings.Contains(name, ".") {
			out[name] = true
		}
	}
	return out
}

// writeSpec narrows a write statement. Allowed whitelists the columns (nil
// accepts any valid identifier), Skip always excludes columns, and Scope adds
// owner predicates to an UPDATE's WHERE clause.
type writeSpec struct {
	Allowed map[string]bool
	Skip    map[string]bool
	Scope   []updateWhere
}

// updateWhere is an additional owner-scoping predicate for related updates.
type updateWhere struct {
	Column string
	Value  any
}

// writeColumns returns the writable columns in data: valid identifiers only,
// narrowed by spec, sorted so SQL and args are deterministic.
func writeColumns(data map[string]any, spec writeSpec) []string {
	cols := make([]string, 0, len(data))
	for k := range data {
		if !IsValidIdentifier(k) || spec.Skip[k] {
			continue
		}
		if spec.Allowed != nil && !spec.Allowed[k] {
			continue
		}
		cols = append(cols, k)
	}
	sort.Strings(cols)
	return cols
}

// bindValue prepares one value for a SQL placeholder. Values database/sql
// already understands reach the driver untouched: driver.Valuer
// implementations (sql.NullString, custom column types) are invoked by
// database/sql itself, pointers to scalars are dereferenced by it, and scalars
// (including named types) are converted by reflection. Pointers to maps/slices
// and structured values - JSON request bodies decode structured fields
// (repeater, nested form, pivot payloads) to []any/map[string]any, which
// database/sql rejects as an argument - are marshaled to their JSON text: the
// pointer is resolved first (database/sql only dereferences pointers down to
// scalar kinds) and the pointee is encoded. The Builder creates JSON/JSONB
// columns for those fields, and MySQL/Postgres/SQLite all accept a string
// binding for them. Byte slices ([]byte and named types like json.RawMessage)
// stay raw bytes: they are detected by kind, not by the exact []byte type.
func bindValue(v any) any {
	if v == nil {
		return nil
	}
	if _, ok := v.(driver.Valuer); ok {
		return v
	}
	rv := reflect.ValueOf(v)
	target := rv
	for target.Kind() == reflect.Ptr {
		if target.IsNil() {
			return nil
		}
		target = target.Elem()
	}
	// A named byte slice (type blob []byte) is a blob, not a JSON array:
	// database/sql converts any slice of uint8 to []byte, while json.Marshal
	// would base64-encode it.
	if target.Kind() == reflect.Slice && target.Type().Elem().Kind() == reflect.Uint8 {
		return v
	}
	switch target.Kind() {
	case reflect.Map, reflect.Slice:
		b, err := json.Marshal(target.Interface())
		if err != nil {
			return v // let the driver report the unsupported type
		}
		return string(b)
	}
	return v
}

// buildInsert is the single INSERT implementation shared by resource and
// relation writes.
func buildInsert(table string, data map[string]any, dialect Dialect, spec writeSpec) (sql string, args []any) {
	cols := writeColumns(data, spec)
	if len(cols) == 0 {
		return "", nil // no writable data: caller must not run an empty INSERT
	}
	placeholders := make([]string, len(cols))
	args = make([]any, len(cols))
	for i, c := range cols {
		placeholders[i] = placeholder(dialect, i+1)
		args[i] = bindValue(data[c])
	}
	sql = fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quoteIdent(dialect, table), quoteCols(dialect, cols), strings.Join(placeholders, ", "))
	return sql, args
}

// buildUpdate is the single UPDATE implementation shared by resource and
// relation writes; spec.Scope predicates follow the id predicate.
func buildUpdate(table string, id any, data map[string]any, dialect Dialect, spec writeSpec) (sql string, args []any) {
	cols := writeColumns(data, spec)
	if len(cols) == 0 {
		return "", nil // nothing to update: caller treats as no-op
	}
	sets := make([]string, len(cols))
	args = make([]any, 0, len(cols)+1+len(spec.Scope))
	for i, c := range cols {
		sets[i] = fmt.Sprintf("%s = %s", quoteIdent(dialect, c), placeholder(dialect, i+1))
		args = append(args, bindValue(data[c]))
	}
	where, whereArgs := scopedWhere(dialect, len(cols)+1, id, spec.Scope)
	args = append(args, whereArgs...)
	sql = fmt.Sprintf("UPDATE %s SET %s WHERE %s", quoteIdent(dialect, table), strings.Join(sets, ", "), where)
	return sql, args
}

// scopedWhere builds `id = ?` plus the owner predicates, starting at the given
// placeholder index so it can be shared by SELECT and UPDATE statements.
func scopedWhere(d Dialect, n int, id any, scope []updateWhere) (string, []any) {
	args := []any{id}
	where := "id = " + placeholder(d, n)
	for _, s := range scope {
		if !IsValidIdentifier(s.Column) {
			continue
		}
		n++
		where += " AND " + quoteIdent(d, s.Column) + " = " + placeholder(d, n)
		args = append(args, s.Value)
	}
	return where, args
}

// BuildInsert builds a parameterized INSERT for whitelisted columns present in data.
func BuildInsert(res *Resource, data map[string]any, dialect Dialect) (sql string, args []any) {
	return buildInsert(res.Table, data, dialect, writeSpec{
		Allowed: SafeColumns(res),
		Skip:    map[string]bool{"id": true},
	})
}

// BuildUpdate builds a parameterized UPDATE for whitelisted columns present in data.
func BuildUpdate(res *Resource, id any, data map[string]any, dialect Dialect) (sql string, args []any) {
	return buildUpdate(res.Table, id, data, dialect, writeSpec{
		Allowed: SafeColumns(res),
		Skip:    map[string]bool{"id": true},
	})
}

// BuildDelete builds a parameterized DELETE.
func BuildDelete(res *Resource, id any, dialect Dialect) (sql string, args []any) {
	return fmt.Sprintf("DELETE FROM %s WHERE id = %s", quoteIdent(dialect, res.Table), placeholder(dialect, 1)), []any{id}
}

// jsonValueFields returns the columns whose UI widget expects a structured
// value (array or object), taken from the form schema and list columns. These
// are the columns stored as JSON text: the widgets hand back arrays, and the
// write path (bindValue) JSON-encodes them, so reads must decode them back.
func jsonValueFields(res *Resource) map[string]bool {
	out := map[string]bool{}
	for name, f := range FlattenFields(res.Form) {
		if fieldStoresJSON(f) {
			out[name] = true
		}
	}
	if res.List != nil {
		for _, c := range res.List.Columns {
			if listColumnStoresJSON(c) && !strings.Contains(c.Name, ".") {
				out[c.Name] = true
			}
		}
	}
	return out
}

// fieldStoresJSON reports whether a form widget's value is an array/object
// rather than a scalar, so its column holds JSON text:
//   - repeater / nestedform: arrays of rows / objects;
//   - taglist and checkboxlist: WidgetProps<string[]> in the UI;
//   - balloon-selector: an alias of checkboxlist;
//   - fileupload with mode=multiple: string[] of uploaded paths;
//   - relation with multiple: true: string[] of selected ids (a single
//     relation stays a scalar id).
func fieldStoresJSON(f FieldSchema) bool {
	switch f.Type {
	case "repeater", "nestedform", "taglist", "checkboxlist", "balloon-selector":
		return true
	case "fileupload":
		return strings.EqualFold(f.Mode, "multiple")
	case "relation":
		return f.Multiple
	}
	return false
}

// listColumnStoresJSON is the list-column counterpart of fieldStoresJSON. A
// fileupload column carries no mode, so it is not included.
func listColumnStoresJSON(c Column) bool {
	switch c.Type {
	case "repeater", "taglist", "checkboxlist", "balloon-selector":
		return true
	}
	return false
}

// DecodeJSONFields turns JSON column text back into the arrays/objects the
// repeater and nested-form widgets expect (the read counterpart of
// bindValue). Only structured columns are touched: plain text that happens to
// look like JSON stays a string, and invalid JSON is left as stored.
func DecodeJSONFields(res *Resource, record map[string]any) {
	if res == nil || record == nil {
		return
	}
	for name := range jsonValueFields(res) {
		raw, ok := record[name]
		if !ok {
			continue
		}
		record[name] = decodeJSONValue(raw)
	}
}

// decodeJSONValue decodes one stored JSON string. Non-strings (already-decoded
// values, numbers), empty strings and invalid JSON are returned unchanged.
func decodeJSONValue(v any) any {
	s, ok := v.(string)
	if !ok || s == "" {
		return v
	}
	var decoded any
	if err := json.Unmarshal([]byte(s), &decoded); err != nil {
		return v
	}
	return decoded
}

func quoteCols(dialect Dialect, cols []string) string {
	q := make([]string, len(cols))
	for i, c := range cols {
		q[i] = quoteIdent(dialect, c)
	}
	return strings.Join(q, ", ")
}

// RelationPreloads returns relation names to preload (dot columns + relation fields + relation filters).
func RelationPreloads(res *Resource) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	if res.List != nil {
		for _, c := range res.List.Columns {
			if i := strings.Index(c.Name, "."); i > 0 {
				add(c.Name[:i])
			}
			if c.Relation != "" {
				add(c.Relation)
			}
		}
		walkFilters(res.List.Filters, func(f Filter) {
			if f.Type == "relation" && f.Model != "" {
				add(f.Model)
			}
		})
	}
	for _, field := range FlattenFields(res.Form) {
		if field.Type == "relation" && field.Relation != "" {
			add(field.Relation)
		}
	}
	sort.Strings(out)
	return out
}
