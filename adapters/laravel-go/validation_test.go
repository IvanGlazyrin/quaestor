package laravelgo

import "testing"

func TestParseRules(t *testing.T) {
	rules := ParseRules("required|max:64|email")
	if len(rules) != 3 {
		t.Fatalf("rules: %+v", rules)
	}
	if rules[1].Name != "max" || rules[1].Params[0] != "64" {
		t.Fatalf("max param: %+v", rules[1])
	}
}

func TestValidateForm(t *testing.T) {
	form := &FormSchema{Fields: map[string]FieldSchema{
		"serial":      {Type: "text", Label: "Серийный номер", Rules: "required|max:64"},
		"email":       {Type: "email", Rules: "nullable|email"},
		"n":           {Type: "number", Rules: "integer"},
		"calibration": {Type: "repeater", MinItems: 1, MaxItems: 3, Form: map[string]FieldSchema{"key": {Type: "text"}}},
	}}

	// missing required + bad email + bad integer + repeater empty
	errs := ValidateForm(form, map[string]any{"email": "nope", "n": "x", "calibration": []any{}})
	if len(errs["serial"]) == 0 {
		t.Fatal("required not enforced")
	}
	if len(errs["email"]) == 0 {
		t.Fatal("email not enforced")
	}
	if len(errs["n"]) == 0 {
		t.Fatal("integer not enforced")
	}
	if len(errs["calibration"]) == 0 {
		t.Fatal("repeater minItems not enforced")
	}

	// valid passes
	errs = ValidateForm(form, map[string]any{
		"serial": "SN", "email": "a@b.co", "n": 3,
		"calibration": []any{map[string]any{"key": "k"}},
	})
	if len(errs) != 0 {
		t.Fatalf("valid form rejected: %+v", errs)
	}

	// nullable empty passes
	errs = ValidateForm(form, map[string]any{"serial": "SN", "email": "", "calibration": []any{map[string]any{"key": "k"}}})
	if len(errs["email"]) != 0 {
		t.Fatalf("nullable empty rejected: %+v", errs)
	}

	// max length
	long := make([]byte, 100)
	for i := range long {
		long[i] = 'a'
	}
	errs = ValidateForm(form, map[string]any{"serial": string(long), "calibration": []any{map[string]any{"key": "k"}}})
	if len(errs["serial"]) == 0 {
		t.Fatal("max not enforced")
	}
}

func TestFlattenFieldsAcrossTabs(t *testing.T) {
	form := &FormSchema{
		Fields:        map[string]FieldSchema{"a": {Type: "text"}},
		Tabs:          map[string]map[string]FieldSchema{"T": {"b": {Type: "text"}}},
		SecondaryTabs: map[string]map[string]FieldSchema{"S": {"c": {Type: "switch"}}},
	}
	flat := FlattenFields(form)
	if len(flat) != 3 || flat["a"].Type != "text" || flat["b"].Type != "text" || flat["c"].Type != "switch" {
		t.Fatalf("flatten: %+v", flat)
	}
}
