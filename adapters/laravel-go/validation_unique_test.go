package laravelgo

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite" // test-only pure-Go SQL driver, as in integration_test.go
)

// ruleCheckRepo is a real SQLRepository over an in-memory sqlite database with
// one `users` row (id=1, email=taken@example.com): the ValueChecker capability
// is exercised against actual SQL, not a fake.
func ruleCheckRepo(t *testing.T) *SQLRepository {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (id, email) VALUES (1, 'taken@example.com')`); err != nil {
		t.Fatal(err)
	}
	return NewSQLRepository(db, DialectMySQL) // sqlite accepts ? + backticks
}

func rulesForm(rules string) *FormSchema {
	return &FormSchema{Fields: map[string]FieldSchema{
		"email": {Type: "email", Label: "Email", Rules: rules},
	}}
}

func validateChecked(t *testing.T, repo ValueChecker, rules string, value any, mode SaveMode, currentID any) (map[string][]string, error) {
	t.Helper()
	return ValidateFormWithChecker(context.Background(), rulesForm(rules), map[string]any{"email": value}, mode, currentID, repo)
}

func TestUniqueRuleRejectsDuplicate(t *testing.T) {
	repo := ruleCheckRepo(t)
	errs, err := validateChecked(t, repo, "unique:users,email", "taken@example.com", SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) == 0 {
		t.Fatal("duplicate value accepted by unique")
	}
}

func TestUniqueRuleAcceptsFreeValue(t *testing.T) {
	repo := ruleCheckRepo(t)
	errs, err := validateChecked(t, repo, "unique:users,email", "free@example.com", SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("free value rejected: %+v", errs)
	}
}

func TestUniqueRuleSkipsCurrentRecordOnUpdate(t *testing.T) {
	repo := ruleCheckRepo(t)
	// Updating row 1 keeps its own email: it must not collide with itself.
	errs, err := validateChecked(t, repo, "unique:users,email", "taken@example.com", SaveUpdate, "1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("current record rejected as duplicate of itself: %+v", errs)
	}
	// Another record cannot take row 1's email.
	errs, err = validateChecked(t, repo, "unique:users,email", "taken@example.com", SaveUpdate, "2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) == 0 {
		t.Fatal("duplicate of another record accepted on update")
	}
}

func TestUniqueRuleExplicitExceptID(t *testing.T) {
	repo := ruleCheckRepo(t)
	// The explicit third parameter wins over the current record id.
	errs, err := validateChecked(t, repo, "unique:users,email,1", "taken@example.com", SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("explicit except id ignored: %+v", errs)
	}
}

func TestUniqueRuleDefaultsColumnToFieldName(t *testing.T) {
	repo := ruleCheckRepo(t)
	// `unique:users` checks users.email for the `email` field.
	errs, err := validateChecked(t, repo, "unique:users", "taken@example.com", SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) == 0 {
		t.Fatal("default column (field name) not checked")
	}
}

func TestExistsRule(t *testing.T) {
	repo := ruleCheckRepo(t)
	// users.id=1 exists, 999 does not.
	errs, err := validateChecked(t, repo, "exists:users,id", 1, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("existing value rejected: %+v", errs)
	}
	errs, err = validateChecked(t, repo, "exists:users,id", 999, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) == 0 {
		t.Fatal("missing value accepted by exists")
	}
}

func TestUniqueRuleEmptyValueSkipsDatabase(t *testing.T) {
	repo := ruleCheckRepo(t)
	// An optional empty value passes like every other non-required rule; the
	// unknown table proves the database is never queried.
	errs, err := validateChecked(t, repo, "unique:no_such_table,email", "", SaveCreate, nil)
	if err != nil {
		t.Fatalf("empty value queried the database: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("empty value rejected: %+v", errs)
	}
}

func TestUniqueRuleValueIsBoundNotInterpolated(t *testing.T) {
	repo := ruleCheckRepo(t)
	// A classic SQL-injection payload is a literal value: it matches no row.
	errs, err := validateChecked(t, repo, "unique:users,email", "x' OR '1'='1", SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("injected value treated as SQL: %+v", errs)
	}
}

func TestUniqueExistsRuleRejectArrayValue(t *testing.T) {
	repo := ruleCheckRepo(t)
	for _, rules := range []string{"unique:users,email", "exists:users,id"} {
		for _, value := range []any{[]any{"a", "b"}, map[string]any{"a": "b"}} {
			_, err := validateChecked(t, repo, rules, value, SaveCreate, nil)
			if err == nil {
				t.Fatalf("%s accepted %T without an error", rules, value)
			}
			if !strings.Contains(err.Error(), "does not support array values") {
				t.Fatalf("%s: unexpected error: %v", rules, err)
			}
		}
	}
}

func TestUniqueRuleUnknownTableIsError(t *testing.T) {
	repo := ruleCheckRepo(t)
	_, err := validateChecked(t, repo, "unique:no_such_table,email", "x", SaveCreate, nil)
	if err == nil {
		t.Fatal("unknown table silently accepted")
	}
}

func TestUniqueRuleUnknownColumnIsError(t *testing.T) {
	repo := ruleCheckRepo(t)
	_, err := validateChecked(t, repo, "unique:users,no_such_column", "x", SaveCreate, nil)
	if err == nil {
		t.Fatal("unknown column silently accepted")
	}
}

func TestUniqueRuleInvalidIdentifierIsError(t *testing.T) {
	repo := ruleCheckRepo(t)
	_, err := validateChecked(t, repo, `unique:users;DROP TABLE users,email`, "x", SaveCreate, nil)
	if err == nil {
		t.Fatal("invalid identifier silently accepted")
	}
}

func TestUniqueRuleWithoutCheckerKeepsLegacyBehavior(t *testing.T) {
	// No checker (nil): the rule stays a no-op, exactly like before this change.
	errs, err := ValidateFormWithChecker(context.Background(), rulesForm("unique:users,email"), map[string]any{"email": "taken@example.com"}, SaveCreate, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("nil checker must not reject: %+v", errs)
	}
	// The pure entry points keep working unchanged.
	if errs := ValidateForm(rulesForm("unique:users,email"), map[string]any{"email": "taken@example.com"}); len(errs["email"]) != 0 {
		t.Fatalf("ValidateForm changed behavior: %+v", errs)
	}
}

// nestedRulesForm builds a one-field nested widget: a repeater or nestedform
// whose child `email` carries rules. itemKey configures the row-key prop.
func nestedRulesForm(fieldType, rules, itemKey string) *FormSchema {
	field := FieldSchema{Type: fieldType, Form: map[string]FieldSchema{
		"email": {Type: "email", Label: "Email", Rules: rules},
	}}
	if itemKey != "" {
		field.Props = map[string]any{"itemKey": itemKey}
	}
	return &FormSchema{Fields: map[string]FieldSchema{"items": field}}
}

func validateNestedChecked(t *testing.T, repo ValueChecker, form *FormSchema, data map[string]any, mode SaveMode, currentID any) (map[string][]string, error) {
	t.Helper()
	return ValidateFormWithChecker(context.Background(), form, data, mode, currentID, repo)
}

func TestNestedUniqueRuleExcludesChildRowID(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("repeater", "unique:users,email", "")
	// Even on create, a child row carrying its own id updates that row: its
	// unchanged email must not collide with itself (the parent id is no help).
	errs, err := validateNestedChecked(t, repo, form, map[string]any{"items": []any{
		map[string]any{"id": float64(1), "email": "taken@example.com"},
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("child row rejected as duplicate of itself: %+v", errs)
	}
}

func TestNestedUniqueRuleRejectsAnotherRowID(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("repeater", "unique:users,email", "")
	errs, err := validateNestedChecked(t, repo, form, map[string]any{"items": []any{
		map[string]any{"id": float64(2), "email": "taken@example.com"},
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["items.0.email"]) == 0 {
		t.Fatalf("duplicate of another row accepted: %+v", errs)
	}
}

func TestNestedUniqueRuleWithoutRowIDExcludesNothing(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("repeater", "unique:users,email", "")
	errs, err := validateNestedChecked(t, repo, form, map[string]any{"items": []any{
		map[string]any{"email": "taken@example.com"},
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["items.0.email"]) == 0 {
		t.Fatalf("duplicate accepted without a row id: %+v", errs)
	}
}

func TestNestedUniqueRuleExplicitExceptWins(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("repeater", "unique:users,email,1", "")
	errs, err := validateNestedChecked(t, repo, form, map[string]any{"items": []any{
		map[string]any{"id": float64(2), "email": "taken@example.com"},
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("explicit except id ignored: %+v", errs)
	}
}

func TestNestedUniqueRuleConfiguredItemKey(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("repeater", "unique:users,email", "uuid")
	errs, err := validateNestedChecked(t, repo, form, map[string]any{"items": []any{
		map[string]any{"uuid": "1", "email": "taken@example.com"},
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("configured item key ignored: %+v", errs)
	}
}

func TestNestedFormDatabaseRules(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("nestedform", "exists:users,id", "")
	errs, err := validateNestedChecked(t, repo, form, map[string]any{"items": map[string]any{
		"id": float64(1), "email": 1,
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("existing nested value rejected: %+v", errs)
	}
	errs, err = validateNestedChecked(t, repo, form, map[string]any{"items": map[string]any{
		"id": float64(1), "email": 999,
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["items.email"]) == 0 {
		t.Fatalf("missing nested value accepted by exists: %+v", errs)
	}

	// A nested form is one row too: its own id is excluded from unique.
	form = nestedRulesForm("nestedform", "unique:users,email", "")
	errs, err = validateNestedChecked(t, repo, form, map[string]any{"items": map[string]any{
		"id": float64(1), "email": "taken@example.com",
	}}, SaveCreate, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("nested form rejected as duplicate of itself: %+v", errs)
	}
}

func TestNestedDatabaseRuleErrorPropagates(t *testing.T) {
	repo := ruleCheckRepo(t)
	form := nestedRulesForm("repeater", "unique:no_such_table,email", "")
	_, err := validateNestedChecked(t, repo, form, map[string]any{"items": []any{
		map[string]any{"id": float64(1), "email": "x"},
	}}, SaveCreate, nil)
	if err == nil {
		t.Fatal("unknown table inside a nested row silently accepted")
	}
}

func TestAdapterWiresValueCheckerAndCurrentID(t *testing.T) {
	repo := ruleCheckRepo(t)
	a := &Adapter{Repo: repo}
	res := &Resource{Form: rulesForm("unique:users,email")}

	// Update of row 1 keeps its own email: the controller passes the path id.
	errs, err := a.validateFormWithHooks(context.Background(), res, map[string]any{"email": "taken@example.com"}, SaveUpdate, "1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) != 0 {
		t.Fatalf("current record rejected as duplicate: %+v", errs)
	}

	// Create has no current id: the same email is a duplicate.
	errs, err = a.validateFormWithHooks(context.Background(), res, map[string]any{"email": "taken@example.com"}, SaveCreate, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs["email"]) == 0 {
		t.Fatal("duplicate accepted on create")
	}

	// A failing database check surfaces as an error (the controller answers 500).
	if _, err := a.validateFormWithHooks(context.Background(), &Resource{Form: rulesForm("unique:no_such_table,email")}, map[string]any{"email": "x"}, SaveCreate, ""); err == nil {
		t.Fatal("unknown table must surface as an error")
	}
}
