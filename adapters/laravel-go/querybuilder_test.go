package laravelgo

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func testResource() *Resource {
	return &Resource{
		Resource: "sensors",
		Table:    "sensors",
		Label:    "Датчики",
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
				{Name: "farm_id", Type: "relation"},
				{Name: "serial", Type: "text"},
			},
		},
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"serial": {Type: "text"},
			"location": {Type: "text"},
		}},
	}
}

func TestWhitelistSort(t *testing.T) {
	res := testResource()
	// safe sortable passes
	r := httptest.NewRequest("GET", "/admin/sensors?sort=serial&dir=desc", nil)
	q := ParseListQuery(r, res)
	if q.Sort != "serial" || q.Dir != "desc" {
		t.Fatalf("sort not applied: %+v", q)
	}
	// SQL injection attempt ignored
	r = httptest.NewRequest("GET", "/admin/sensors?sort=serial;DROP%20TABLE%20sensors", nil)
	q = ParseListQuery(r, res)
	if strings.Contains(q.Sort, ";") || strings.Contains(strings.ToUpper(q.Sort), "DROP") {
		t.Fatalf("unsafe sort accepted: %q", q.Sort)
	}
	// unknown column dropped
	r = httptest.NewRequest("GET", "/admin/sensors?sort=password", nil)
	q = ParseListQuery(r, res)
	if q.Sort == "password" {
		t.Fatalf("unsafe sort field accepted: %q", q.Sort)
	}
	// non-sortable column dropped
	r = httptest.NewRequest("GET", "/admin/sensors?sort=is_active", nil)
	q = ParseListQuery(r, res)
	if q.Sort == "is_active" {
		t.Fatalf("non-sortable column accepted: %q", q.Sort)
	}
	// dir whitelist
	r = httptest.NewRequest("GET", "/admin/sensors?sort=serial&dir=evil", nil)
	q = ParseListQuery(r, res)
	if q.Dir != "desc" && q.Dir != "asc" {
		t.Fatalf("bad dir: %q", q.Dir)
	}
}

func TestWhitelistFilters(t *testing.T) {
	res := testResource()
	r := httptest.NewRequest("GET", "/admin/sensors?filters[is_active]=1&filters[farm_id]=3&filters[evil]=x&filters[serial]=A", nil)
	q := ParseListQuery(r, res)
	if q.Filters["is_active"] != "1" || q.Filters["farm_id"] != "3" || q.Filters["serial"] != "A" {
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

	if !strings.Contains(sql, `"sensors".* FROM "sensors"`) {
		t.Fatalf("table quoting: %s", sql)
	}
	if !strings.Contains(sql, `ORDER BY "sensors"."serial" ASC`) {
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
		"serial":     "SN-1",
		"location":   "x",
		"evil":       "drop",       // not in schema -> dropped
		"id":         999,          // id not inserted
		"is_active":  true,         // not a form field -> dropped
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
	if !IsValidIdentifier("sensors") || !IsValidIdentifier("_x1") {
		t.Fatal("valid identifier rejected")
	}
}
