package laravelgo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// The resource contract is handwritten in several mirrors: TS types
// (spec/inertia-contract.ts), JSON Schema (spec/resource.schema.json), Go
// structs (adapters/laravel-go/schema.go) and Rust structs
// (adapters/laravel-rust/src/lib.rs). Version numbers are checked separately
// (contract_sync_test.go); this test checks the field sets, because mirror
// drift already happened once (DEVLOG W4, `collapsible`; RISK_REGISTER R32).
// Any unexplained member difference fails the test.
//
// The Rust mirror is deliberately out of scope: the adapter is a parked,
// non-compiling skeleton (RISK_REGISTER R12), so its structs are not a
// trustworthy mirror to compare against until the adapter work is resumed.
func TestContractMirrorsDoNotDrift(t *testing.T) {
	schema := loadResourceJSONSchema(t)

	assertMirrorsPartition(t,
		mirrorCase{
			name:     "ResourceSchema vs JSON Schema top-level properties",
			contract: contractMembers(t, "ResourceSchema"),
			mirror:   jsonObjectKeys(t, schema, "properties"),
			// No exclusions: both mirrors describe exactly the same top-level
			// keys. Nested objects (navigation, permissions, list, form, ...)
			// are represented here by their single top-level member.
		},
		mirrorCase{
			name:     "ListSchema vs JSON Schema $defs.listSchema",
			contract: contractMembers(t, "ListSchema"),
			mirror:   jsonObjectKeys(t, schema, "$defs", "listSchema", "properties"),
			// No exclusions: the TS list document and the JSON Schema list
			// definition carry the same keys.
		},
		mirrorCase{
			name:     "FieldSchema vs JSON Schema $defs.fieldSchema",
			contract: contractMembers(t, "FieldSchema"),
			mirror:   jsonObjectKeys(t, schema, "$defs", "fieldSchema", "properties"),
			mirrorOnly: []mirrorExclusion{
				{
					key:    "name",
					reason: "adapter-only: pivotFields entries are a YAML sequence without a map key, so the field name is declared explicitly; the TS interface accepts it through its index signature",
				},
			},
		},
		mirrorCase{
			name:         "FieldSchema vs Go FieldSchema json tags",
			contract:     contractMembers(t, "FieldSchema"),
			mirror:       sortedKeys(structTagNames(reflect.TypeOf(FieldSchema{}))),
			contractOnly: fieldSchemaGoContractOnly,
			mirrorOnly: []mirrorExclusion{
				{
					key:    "name",
					reason: "adapter-only: pivotFields entries are a YAML sequence, so the Go struct keeps the field name",
				},
			},
		},
	)
}

// fieldSchemaGoContractOnly lists every TS FieldSchema member that the Go
// FieldSchema struct (adapters/laravel-go/schema.go) cannot represent, with the
// reason. The keys are the same boundary as contractOnlyFieldKeys
// (october_aliases_test.go) used by the shared fixture projection;
// TestContractMirrorExclusionsMatchSharedLists keeps both lists identical.
var fieldSchemaGoContractOnly = []mirrorExclusion{
	{key: "comment", reason: "Go only models the October alias commentAbove"},
	{key: "relationSearchUrl", reason: "the UI builds relation search URLs; no Go field"},
	{key: "sortableItems", reason: "the UI honors repeater row ordering; the Go adapter ignores it"},
	{key: "conditions", reason: "October condition metadata; no Go FieldSchema field"},
	{key: "valueFrom", reason: "October list attribute; no Go FieldSchema field"},
	{key: "select", reason: "October list attribute; no Go FieldSchema field"},
	{key: "clickable", reason: "October list attribute; no Go FieldSchema field"},
	{key: "nested", reason: "October repeater flag consumed by the UI"},
	{key: "useTabs", reason: "October repeater flag consumed by the UI"},
	{key: "style", reason: "October repeater flag consumed by the UI"},
	{key: "placement", reason: "October repeater flag consumed by the UI"},
	{key: "groups", reason: "October repeater flag consumed by the UI"},
	{key: "deferredBinding", reason: "October deferred binding is resolved by the UI"},
	{key: "pivot", reason: "pivot data is modeled by RelationManager.PivotFields"},
}

// TestContractMirrorExclusionsMatchSharedLists keeps the explicit exclusion
// list above in sync with the list the shared fixture projection uses
// (contractOnlyFieldKeys in october_aliases_test.go): two handwritten copies of
// the same boundary would be one more mirror to drift.
func TestContractMirrorExclusionsMatchSharedLists(t *testing.T) {
	got := sortedSet(exclusionKeys(fieldSchemaGoContractOnly))
	want := sortedSet(contractOnlyFieldKeys)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FieldSchema Go contract-only exclusions = %v, shared contractOnlyFieldKeys = %v", got, want)
	}
}

// mirrorCase is one "TS contract vs another mirror" comparison. Both sides are
// explicit member sets; every difference must be declared as an exclusion with
// a reason, so the test doubles as documentation of where the mirrors diverge.
type mirrorCase struct {
	name     string
	contract []string
	mirror   []string
	// contractOnly: present in the TS contract, intentionally absent from the
	// mirror.
	contractOnly []mirrorExclusion
	// mirrorOnly: present in the mirror, intentionally absent from the TS
	// contract (adapter-only extensions).
	mirrorOnly []mirrorExclusion
}

// mirrorExclusion documents one intentional asymmetry between two mirrors.
type mirrorExclusion struct {
	key    string
	reason string
}

// assertMirrorsPartition checks the final partition for every case: each
// member is either matched on the other side or excluded with a reason, and
// every exclusion is live (present on its side, absent from the other).
func assertMirrorsPartition(t *testing.T, cases ...mirrorCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			contract := sortedSet(c.contract)
			mirror := sortedSet(c.mirror)
			if len(contract) == 0 || len(mirror) == 0 {
				t.Fatalf("empty side: contract %d, mirror %d members", len(contract), len(mirror))
			}
			contractSet := stringSet(contract)
			mirrorSet := stringSet(mirror)

			contractOnly := assertExclusions(t, "contractOnly", contractSet, mirrorSet, c.contractOnly)
			mirrorOnly := assertExclusions(t, "mirrorOnly", mirrorSet, contractSet, c.mirrorOnly)

			for _, member := range contract {
				if !mirrorSet[member] && !contractOnly[member] {
					t.Errorf("contract member %q is missing from the mirror: add it there or to contractOnly with a reason", member)
				}
			}
			for _, member := range mirror {
				if !contractSet[member] && !mirrorOnly[member] {
					t.Errorf("mirror member %q is not in the contract: add it there or to mirrorOnly with a reason", member)
				}
			}
		})
	}
}

// assertExclusions validates one side's exclusion list and returns it as a
// set: every key exists on its own side, does not exist on the other side, has
// a reason and is listed once.
func assertExclusions(t *testing.T, side string, own, other map[string]bool, exclusions []mirrorExclusion) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, exclusion := range exclusions {
		if exclusion.key == "" {
			t.Errorf("%s: empty exclusion key", side)
			continue
		}
		if strings.TrimSpace(exclusion.reason) == "" {
			t.Errorf("%s: exclusion %q has no reason", side, exclusion.key)
		}
		if out[exclusion.key] {
			t.Errorf("%s: duplicate exclusion %q", side, exclusion.key)
			continue
		}
		out[exclusion.key] = true
		if !own[exclusion.key] {
			t.Errorf("%s: excluded key %q is not present on its side (stale exclusion)", side, exclusion.key)
		}
		if other[exclusion.key] {
			t.Errorf("%s: key %q is excluded but also present on the other side - drop the exclusion", side, exclusion.key)
		}
	}
	return out
}

// loadResourceJSONSchema reads the YAML resource schema definition.
func loadResourceJSONSchema(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "spec", "resource.schema.json"))
	if err != nil {
		t.Fatalf("read resource schema: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse resource schema: %v", err)
	}
	return doc
}

// jsonObjectKeys returns the sorted keys of the object at path inside a
// decoded JSON document, failing with the full path when a step is missing.
func jsonObjectKeys(t *testing.T, doc map[string]any, path ...string) []string {
	t.Helper()
	var node any = doc
	for i, step := range path {
		object, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("resource schema: %q is not an object", strings.Join(path[:i], "."))
		}
		node, ok = object[step]
		if !ok {
			t.Fatalf("resource schema: %q not found", strings.Join(path[:i+1], "."))
		}
	}
	object, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("resource schema: %q is not an object", strings.Join(path, "."))
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// sortedSet sorts values and drops duplicates, so a comparison is stable and a
// repeated member is not counted twice.
func sortedSet(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func stringSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func exclusionKeys(exclusions []mirrorExclusion) []string {
	out := make([]string, 0, len(exclusions))
	for _, exclusion := range exclusions {
		out = append(out, exclusion.key)
	}
	return out
}
