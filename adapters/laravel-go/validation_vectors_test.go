package laravelgo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type ruleVectorContext struct {
	Label string `json:"label"`
}

type ruleVector struct {
	ID      string             `json:"id"`
	Rules   string             `json:"rules"`
	Value   any                `json:"value"`
	Valid   bool               `json:"valid"`
	Context *ruleVectorContext `json:"context"`
}

type ruleVectorFile struct {
	Version int          `json:"version"`
	Vectors []ruleVector `json:"vectors"`
}

// The vectors live in spec/ so TS, Go and PHP assert the exact same verdicts.
func loadRuleVectors(t *testing.T) ruleVectorFile {
	t.Helper()
	path := filepath.Join("..", "..", "spec", "rule-vectors.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var file ruleVectorFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if len(file.Vectors) == 0 {
		t.Fatalf("%s has no vectors", path)
	}
	return file
}

func ruleVectorJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func TestSharedRuleVectors(t *testing.T) {
	file := loadRuleVectors(t)
	for _, v := range file.Vectors {
		t.Run(v.ID, func(t *testing.T) {
			label := "Field"
			if v.Context != nil && v.Context.Label != "" {
				label = v.Context.Label
			}
			form := &FormSchema{Fields: map[string]FieldSchema{
				"field": {Type: "text", Rules: v.Rules, Label: label},
			}}
			errs := ValidateForm(form, map[string]any{"field": v.Value})
			valid := len(errs["field"]) == 0
			if valid != v.Valid {
				t.Fatalf("rules %q on %s: expected valid=%v, got valid=%v (%v)",
					v.Rules, ruleVectorJSON(v.Value), v.Valid, valid, errs["field"])
			}
		})
	}
}
