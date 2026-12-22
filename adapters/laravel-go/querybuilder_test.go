package laravelgo

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func testResource() *Resource {
	return &Resource{
		Resource: "todos",
		Table:    "todos",
		Label:    "Todos",
		List: &ListSchema{
			DefaultSort: &Sort{Field: "created_at", Dir: "desc"},
			Searchable:  []string{"serial", "location"},
			Columns: []Column{
				{Name: "id", Sortable: true},
				{Name: "serial", Sortable: true},
				{Name: "is_active"},
			},
			Filters: []Filter{
				{Name: "is_active", Type: "checkbox"},
				{Name: "project_id", Type: "relation"},
				{Name: "serial", Type: "text"},
			},
		},
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"serial":   {Type: "text"},
			"location": {Type: "text"},
		}},
	}
}

func TestWhitelistSort(t *testing.T) {
	res := testResource()
	// safe sortable passes
	r := httptest.NewRequest("GET", "/admin/todos?sort=serial&dir=desc", nil)
	q := ParseListQuery(r, res)
	if q.Sort != "serial" || q.Dir != "desc" {
		t.Fatalf("sort not applied: %+v", q)
	}
	// SQL injection attempt ignored
	r = httptest.NewRequest("GET", "/admin/todos?sort=serial;DROP%20TABLE%20todos", nil)
	q = ParseListQuery(r, res)
	if strings.Contains(q.Sort, ";") || strings.Contains(strings.ToUpper(q.Sort), "DROP") {
		t.Fatalf("unsafe sort accepted: %q", q.Sort)
	}
	// unknown column dropped
	r = httptest.NewRequest("GET", "/admin/todos?sort=password", nil)
	q = ParseListQuery(r, res)
	if q.Sort == "password" {
		t.Fatalf("unsafe sort field accepted: %q", q.Sort)
	}
	// non-sortable column dropped
	r = httptest.NewRequest("GET", "/admin/todos?sort=is_active", nil)
	q = ParseListQuery(r, res)
	if q.Sort == "is_active" {
		t.Fatalf("non-sortable column accepted: %q", q.Sort)
	}
	// dir whitelist
	r = httptest.NewRequest("GET", "/admin/todos?sort=serial&dir=evil", nil)
	q = ParseListQuery(r, res)
	if q.Dir != "desc" && q.Dir != "asc" {
		t.Fatalf("bad dir: %q", q.Dir)
	}
}

func TestWhitelistFilters(t *testing.T) {
	res := testResource()
	r := httptest.NewRequest("GET", "/admin/todos?filters[is_active]=1&filters[project_id]=3&filters[evil]=x&filters[serial]=A", nil)
	q := ParseListQuery(r, res)
	if q.Filters["is_active"] != "1" || q.Filters["project_id"] != "3" || q.Filters["serial"] != "A" {
		t.Fatalf("filters not applied: %+v", q.Filters)
	}
	if _, ok := q.Filters["evil"]; ok {
		t.Fatalf("undeclared filter accepted: %+v", q.Filters)
	}
}

func TestBuildSelectParameterizedSafe(t *testing.T) {
	res := testResource()
	q := ListQuery{Page: 1, PerPage: 15, Sort: "serial", Dir: "asc", Search: "x' OR '1'='1", Filters: map[string]string{"is_active": "1"}}
	sql, countSQL, args, _ := BuildSelect(res, q, DialectPostgres)

	if !strings.Contains(sql, `"todos".* FROM "todos"`) {
		t.Fatalf("table quoting: %s", sql)
	}
	if !strings.Contains(sql, `ORDER BY "todos"."serial" ASC`) {
		t.Fatalf("order: %s", sql)
	}
	if !strings.Contains(sql, "LIMIT $") || !strings.Contains(sql, "OFFSET $") {
		t.Fatalf("pagination params: %s", sql)
	}
	// injection string must be an ARG, not inlined
	if strings.Contains(sql, "OR '1'='1") {
		t.Fatalf("search inlined into SQL: %s", sql)
	}
	var found bool
	for _, a := range args {
		if s, ok := a.(string); ok && strings.Contains(s, "OR '1'='1") {
			found = true
		}
	}
	if !found {
		t.Fatalf("search not passed as arg: %v", args)
	}
	if !strings.Contains(countSQL, "COUNT(*)") {
		t.Fatalf("count sql: %s", countSQL)
	}
	// filter param present
	if len(args) < 2 {
		t.Fatalf("args: %v", args)
	}
}

func TestBuildInsertUpdateWhitelist(t *testing.T) {
	res := testResource()
	data := map[string]any{
		"serial":    "SN-1",
		"location":  "x",
		"evil":      "drop", // not in schema -> dropped
		"id":        999,    // id not inserted
		"is_active": true,   // not a form field -> dropped
	}
	sql, args := BuildInsert(res, data, DialectPostgres)
	if strings.Contains(sql, "evil") || strings.Contains(sql, "is_active") {
		t.Fatalf("non-whitelisted column inserted: %s", sql)
	}
	if !strings.Contains(sql, `"serial"`) || !strings.Contains(sql, `"location"`) {
		t.Fatalf("safe cols missing: %s", sql)
	}
	_ = args

	usql, _ := BuildUpdate(res, "5", map[string]any{"serial": "SN-2", "evil": "x"}, DialectPostgres)
	if strings.Contains(usql, "evil") {
		t.Fatalf("non-whitelisted column updated: %s", usql)
	}
	if !strings.Contains(usql, "WHERE id = $") {
		t.Fatalf("update where: %s", usql)
	}
}

func TestInvalidIdentifierRejected(t *testing.T) {
	if IsValidIdentifier("x; drop table y") {
		t.Fatal("invalid identifier accepted")
	}
	if IsValidIdentifier("1x") || IsValidIdentifier("a b") || IsValidIdentifier("a.b") {
		t.Fatal("invalid identifier accepted")
	}
	if !IsValidIdentifier("todos") || !IsValidIdentifier("_x1") {
		t.Fatal("valid identifier rejected")
	}
}

// conditionsResource exercises every supported `conditions` shape: a string
// with :filtered on a relation filter, :value on a select, :after/:before on a
// daterange, and the two-branch switch array.
func conditionsResource() *Resource {
	return &Resource{
		Resource: "items",
		Table:    "items",
		Label:    "Items",
		List: &ListSchema{
			Searchable: []string{"status"},
			Columns: []Column{
				{Name: "id"}, {Name: "region_id"}, {Name: "status"},
				{Name: "created_at"}, {Name: "is_active"},
			},
			Filters: []Filter{
				{Name: "region_id", Type: "relation", Conditions: "region_id in (:filtered)"},
				{Name: "status", Type: "select", Conditions: "status = :value"},
				{Name: "created_at", Type: "daterange", Conditions: "created_at >= :after AND created_at <= :before"},
				{Name: "is_active", Type: "switch", Conditions: []any{"is_active = 1", "is_active <> 1"}},
				{Name: "plain", Type: "text"},
				{Name: "legacy", Type: "select", Conditions: "legacy in (':filtered')"},
				{Name: "mystery", Type: "select", Conditions: "mystery = :nope"},
				{Name: "casted", Type: "text", Conditions: "created_at::date = ':value'"},
				{Name: "liked", Type: "text", Conditions: "status LIKE %:value%"},
				{Name: "flagged", Type: "checkbox", Conditions: "flagged = 1"},
				{Name: "arr", Type: "select", Conditions: []any{"arr = 1", "arr = 2"}},
				{Name: "multi", Type: "text", Conditions: "status LIKE %:filtered%"},
				{Name: "literal", Type: "text", Conditions: "code = 'prefix:value'"},
			},
		},
	}
}

// captureConditionWarnings swaps the package warning hook for a collector.
func captureConditionWarnings(t *testing.T) *[]string {
	t.Helper()
	prev := warnFilterCondition
	var got []string
	warnFilterCondition = func(msg string, args ...any) {
		got = append(got, msg)
	}
	t.Cleanup(func() { warnFilterCondition = prev })
	return &got
}

func TestBuildSelectConditionsFilteredExpandsToBinds(t *testing.T) {
	res := conditionsResource()

	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"region_id": "1, 2,3"}}
	sql, countSQL, args, countArgs := BuildSelect(res, q, DialectPostgres)
	if !strings.Contains(sql, "region_id in ($1, $2, $3)") {
		t.Fatalf("filtered condition not applied: %s", sql)
	}
	if !strings.Contains(countSQL, "region_id in ($1, $2, $3)") {
		t.Fatalf("count query lost the condition: %s", countSQL)
	}
	if len(args) != 5 || args[0] != "1" || args[1] != "2" || args[2] != "3" {
		t.Fatalf("args = %#v", args)
	}
	if len(countArgs) != 3 {
		t.Fatalf("count args = %#v", countArgs)
	}

	// A single value collapses to one bind.
	q.Filters["region_id"] = "42"
	sql, _, args, _ = BuildSelect(res, q, DialectPostgres)
	if !strings.Contains(sql, "region_id in ($1)") {
		t.Fatalf("single filtered value: %s", sql)
	}
	if len(args) != 3 || args[0] != "42" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildSelectConditionsSwitchBranches(t *testing.T) {
	res := conditionsResource()
	build := func(v string) (string, []any) {
		q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"is_active": v}}
		sql, _, args, _ := BuildSelect(res, q, DialectMySQL)
		return sql, args
	}

	sql, _ := build("1")
	if !strings.Contains(sql, "is_active = 1") || strings.Contains(sql, "is_active <> 1") {
		t.Fatalf("checked branch: %s", sql)
	}

	// October's switch value 2 is the unchecked branch.
	sql, _ = build("2")
	if !strings.Contains(sql, "is_active <> 1") || strings.Contains(sql, "is_active = 1") {
		t.Fatalf("unchecked branch: %s", sql)
	}

	// The boolean UI encoding maps false to the second branch as well.
	sql, _ = build("0")
	if !strings.Contains(sql, "is_active <> 1") {
		t.Fatalf("falsy branch: %s", sql)
	}

	// No filter value: no switch predicate at all.
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}}
	sql, _, _, _ = BuildSelect(res, q, DialectMySQL)
	if strings.Contains(sql, "is_active") {
		t.Fatalf("inactive switch leaked: %s", sql)
	}
}

func TestBuildSelectConditionsValueAndStatic(t *testing.T) {
	res := conditionsResource()
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"status": "open", "flagged": "1"}}
	sql, _, args, _ := BuildSelect(res, q, DialectMySQL)
	if !strings.Contains(sql, "status = ?") {
		t.Fatalf(":value condition missing: %s", sql)
	}
	if !strings.Contains(sql, "flagged = 1") {
		t.Fatalf("static condition missing: %s", sql)
	}
	if len(args) < 1 || args[0] != "open" {
		t.Fatalf("args = %#v", args)
	}
	// The static fragment carries no bind of its own.
	if len(args) != 3 {
		t.Fatalf("static condition added args: %#v", args)
	}
}

func TestBuildSelectConditionsDateRange(t *testing.T) {
	res := conditionsResource()
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"created_at": "2024-01-01|2024-01-31"}}
	sql, _, args, _ := BuildSelect(res, q, DialectPostgres)
	if !strings.Contains(sql, "created_at >= $1 AND created_at <= $2") {
		t.Fatalf("daterange condition missing: %s", sql)
	}
	if len(args) < 2 || args[0] != "2024-01-01" || args[1] != "2024-01-31" {
		t.Fatalf("args = %#v", args)
	}

	// A half-open range cannot be half-applied: the whole condition is skipped.
	warnings := captureConditionWarnings(t)
	q.Filters["created_at"] = "2024-01-01|"
	sql, _, args, _ = BuildSelect(res, q, DialectPostgres)
	if strings.Contains(sql, "created_at >=") || strings.Contains(sql, "created_at <=") {
		t.Fatalf("half-open daterange applied: %s", sql)
	}
	if len(args) != 2 { // pagination only
		t.Fatalf("args = %#v", args)
	}
	if len(*warnings) != 1 {
		t.Fatalf("warnings = %#v", *warnings)
	}
}

func TestBuildSelectConditionsInactiveFilterNotApplied(t *testing.T) {
	res := conditionsResource()
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"plain": "x"}}
	sql, _, _, _ := BuildSelect(res, q, DialectMySQL)
	for _, frag := range []string{"region_id in", "status =", "created_at >=", "is_active"} {
		if strings.Contains(sql, frag) {
			t.Fatalf("inactive condition %q leaked: %s", frag, sql)
		}
	}
}

func TestBuildSelectConditionsValueStaysParameter(t *testing.T) {
	res := conditionsResource()
	evil := "1); DROP TABLE items; --"
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"region_id": evil}}
	sql, _, args, _ := BuildSelect(res, q, DialectMySQL)
	if strings.Contains(sql, "DROP") {
		t.Fatalf("filter value inlined: %s", sql)
	}
	if !strings.Contains(sql, "region_id in (?)") {
		t.Fatalf("condition missing: %s", sql)
	}
	found := false
	for _, a := range args {
		if a == evil {
			found = true
		}
	}
	if !found {
		t.Fatalf("filter value not bound as an arg: %#v", args)
	}
}

func TestBuildSelectConditionsUnknownPlaceholderSkipped(t *testing.T) {
	res := conditionsResource()
	warnings := captureConditionWarnings(t)
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"mystery": "x", "status": "open"}}
	sql, _, args, _ := BuildSelect(res, q, DialectPostgres)
	if strings.Contains(sql, "mystery") {
		t.Fatalf("unknown placeholder applied: %s", sql)
	}
	if !strings.Contains(sql, "status = $1") {
		t.Fatalf("sibling filter lost its numbering: %s", sql)
	}
	if len(*warnings) != 1 {
		t.Fatalf("warnings = %#v", *warnings)
	}
	if len(args) < 1 || args[0] != "open" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildSelectConditionsCastQuotedAndLike(t *testing.T) {
	res := conditionsResource()
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"casted": "2024-02-03", "liked": "ab"}}
	sql, _, args, _ := BuildSelect(res, q, DialectPostgres)
	if !strings.Contains(sql, "created_at::date = $1") {
		t.Fatalf(":: cast or quoted placeholder mishandled: %s", sql)
	}
	if !strings.Contains(sql, "status LIKE $2") {
		t.Fatalf("percent-wrapped placeholder mishandled: %s", sql)
	}
	if len(args) < 2 || args[0] != "2024-02-03" || args[1] != "%ab%" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildSelectConditionsLegacyQuotedFiltered(t *testing.T) {
	res := conditionsResource()
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"legacy": "5"}}
	sql, _, args, _ := BuildSelect(res, q, DialectMySQL)
	if !strings.Contains(sql, "legacy in (?)") {
		t.Fatalf("quoted :filtered not adapted: %s", sql)
	}
	if len(args) < 1 || args[0] != "5" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildSelectConditionsMultiValueOutsideInSkipped(t *testing.T) {
	res := conditionsResource()
	warnings := captureConditionWarnings(t)
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"multi": "a,b"}}
	sql, _, args, _ := BuildSelect(res, q, DialectPostgres)
	if strings.Contains(sql, "LIKE") {
		t.Fatalf("multi-value placeholder outside in (...) applied: %s", sql)
	}
	if len(args) != 2 { // pagination only: no stray binds
		t.Fatalf("args = %#v", args)
	}
	if len(*warnings) != 1 {
		t.Fatalf("warnings = %#v", *warnings)
	}

	// A single value in the same context still binds normally.
	q.Filters["multi"] = "a"
	sql, _, args, _ = BuildSelect(res, q, DialectPostgres)
	if !strings.Contains(sql, "status LIKE $1") {
		t.Fatalf("single value not applied: %s", sql)
	}
	if len(args) != 3 || args[0] != "%a%" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildSelectConditionsPlaceholderInsideLiteralWarns(t *testing.T) {
	res := conditionsResource()
	warnings := captureConditionWarnings(t)
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"literal": "x"}}
	sql, _, args, _ := BuildSelect(res, q, DialectMySQL)
	if !strings.Contains(sql, "code = 'prefix:value'") {
		t.Fatalf("literal changed: %s", sql)
	}
	if len(args) != 2 { // pagination only: the literal carries no bind
		t.Fatalf("args = %#v", args)
	}
	if len(*warnings) != 1 {
		t.Fatalf("warnings = %#v", *warnings)
	}
}

func TestBuildSelectConditionsArrayFallsBackOutsideSwitch(t *testing.T) {
	res := conditionsResource()
	q := ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"arr": "x"}}
	sql, _, args, _ := BuildSelect(res, q, DialectMySQL)
	if !strings.Contains(sql, "`items`.`arr` = ?") {
		t.Fatalf("non-switch array conditions should fall back to column equality: %s", sql)
	}
	if len(args) < 1 || args[0] != "x" {
		t.Fatalf("args = %#v", args)
	}
}
