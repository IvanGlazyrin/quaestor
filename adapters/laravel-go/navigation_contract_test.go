package laravelgo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNavigationContractRecursiveIconsAndOrdering(t *testing.T) {
	items := []NavigationItem{
		{Resource: "later", Label: "Later", URL: "/later", Order: 20},
		{
			Resource: "core", Label: "Core", URL: "/core", Order: 10, Icon: "check-square", IconURL: "/core.svg",
			Children: []NavigationItem{
				{Resource: "z", Label: "Z", URL: "/z", Order: 20},
				{Resource: "a", Label: "A", URL: "/a", Order: 10, Children: []NavigationItem{{Resource: "leaf", Label: "Leaf", URL: "/leaf", Order: 1}}},
			},
		},
	}
	groups := []NavigationGroup{{Label: "Core", Items: items, Icon: "folder", IconURL: "/folder.svg", Order: 1}}

	sortNavigation(groups[0].Items)
	// Sorting in place must recurse; expose package helper used by SchemaLoader.
	if groups[0].Items[0].Resource != "core" || groups[0].Items[1].Resource != "later" {
		t.Fatalf("top-level not sorted: %+v", groups[0].Items)
	}
	children := groups[0].Items[0].Children
	if children[0].Resource != "a" || children[1].Resource != "z" {
		t.Fatalf("children not sorted: %+v", children)
	}

	encoded, err := json.Marshal(groups)
	if err != nil {
		t.Fatal(err)
	}
	var raw []map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	group := raw[0]
	if group["icon"] != "folder" || group["iconUrl"] != "/folder.svg" {
		t.Fatalf("group icons missing: %#v", group)
	}
	nestedItems := group["items"].([]any)
	core := nestedItems[0].(map[string]any)
	if core["icon"] != "check-square" || core["iconUrl"] != "/core.svg" {
		t.Fatalf("item icons missing: %#v", core)
	}
	if _, ok := core["children"].([]any); !ok {
		t.Fatalf("children missing: %#v", core)
	}
}

func TestFilterNavigationItemsRecursive(t *testing.T) {
	items := []NavigationItem{
		{
			Resource: "parent", Label: "Parent", Permission: "parent.view",
			Children: []NavigationItem{
				{Resource: "denied", Label: "Denied", Permission: "denied.view"},
				{Resource: "allowed", Label: "Allowed", Permission: "allowed.view"},
			},
		},
		{Resource: "hidden", Label: "Hidden", Permission: "hidden.view"},
	}
	can := func(permission string) bool { return permission == "parent.view" || permission == "allowed.view" }
	got := filterNavigationItems(items, can)
	if len(got) != 1 || got[0].Resource != "parent" {
		t.Fatalf("denied leaf not removed / parent lost: %+v", got)
	}
	if len(got[0].Children) != 1 || got[0].Children[0].Resource != "allowed" {
		t.Fatalf("denied child not removed: %+v", got[0].Children)
	}

	// A denied parent survives as a branch when a permitted descendant survives.
	deniedParent := []NavigationItem{{
		Resource: "group", Label: "Group", Permission: "group.view",
		Children: []NavigationItem{{Resource: "child", Label: "Child", Permission: "child.view"}},
	}}
	got = filterNavigationItems(deniedParent, func(p string) bool { return p == "child.view" })
	if len(got) != 1 || len(got[0].Children) != 1 {
		t.Fatalf("permitted descendant lost: %+v", got)
	}

	// No permission information keeps the existing "show" behavior; nil stays nil.
	if got := filterNavigationItems(nil, can); got != nil {
		t.Fatalf("nil children should stay nil: %#v", got)
	}
	if got := filterNavigationItems(items, nil); len(got) != 2 {
		t.Fatalf("nil checker should keep all: %+v", got)
	}

	// Cyclic children are cut rather than recursed forever.
	cyclic := make([]NavigationItem, 1)
	cyclic[0] = NavigationItem{Resource: "cycle", Label: "Cycle", Children: cyclic}
	if got := filterNavigationItems(cyclic, can); len(got) == 0 {
		t.Fatalf("cycle root should survive with its cycle cut: %+v", got)
	}
}

func TestSharedPropsPermissionsProvider(t *testing.T) {
	loader := NewSchemaLoader(t.TempDir(), false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	adapter := &Adapter{
		Loader: loader,
		Permissions: func(*http.Request) []string {
			return []string{"todos.view", "todos.manage"}
		},
	}
	props := adapter.sharedProps(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin", nil))
	granted, ok := props["permissions"].([]string)
	if !ok || len(granted) != 2 || granted[0] != "todos.view" {
		t.Fatalf("permissions not forwarded: %#v", props["permissions"])
	}
}

func TestSharedPropsCurrentURL(t *testing.T) {
	loader := NewSchemaLoader(t.TempDir(), false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	adapter := &Adapter{Loader: loader}
	req := httptest.NewRequest(http.MethodGet, "/admin/todos?page=2", nil)
	props := adapter.sharedProps(httptest.NewRecorder(), req)
	if props["currentUrl"] != "/admin/todos?page=2" {
		t.Fatalf("currentUrl lost: %#v", props["currentUrl"])
	}
}

func TestSharedPropsNavigationConfigAndBranding(t *testing.T) {
	loader := NewSchemaLoader(t.TempDir(), false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	absent := (&Adapter{Loader: loader}).sharedProps(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin", nil))
	if _, ok := absent["navigationConfig"]; ok {
		t.Fatal("navigationConfig should be optional")
	}
	if _, ok := absent["branding"]; ok {
		t.Fatal("branding should be optional")
	}

	tree := false
	collapsible := false
	adapter := &Adapter{
		Loader: loader,
		NavigationConfig: &NavigationConfig{
			Layout: "top", Side: "right", Style: "modern", Tree: &tree, Collapsible: &collapsible,
		},
		Branding: &NavigationBranding{
			Title: "Acme", LogoURL: "/logo.svg", LogoAlt: "Acme logo", Href: "/home", Icon: "check-square",
		},
	}
	props := adapter.sharedProps(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin", nil))
	encoded, err := json.Marshal(props)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	navigationConfig, ok := decoded["navigationConfig"].(map[string]any)
	if !ok {
		t.Fatalf("navigationConfig missing/invalid: %#v", decoded["navigationConfig"])
	}
	if navigationConfig["layout"] != "top" || navigationConfig["side"] != "right" || navigationConfig["style"] != "modern" {
		t.Fatalf("navigationConfig values lost: %#v", navigationConfig)
	}
	if navigationConfig["tree"] != false || navigationConfig["collapsible"] != false {
		t.Fatalf("explicit false lost: %#v", navigationConfig)
	}

	branding, ok := decoded["branding"].(map[string]any)
	if !ok {
		t.Fatalf("branding missing/invalid: %#v", decoded["branding"])
	}
	if branding["title"] != "Acme" || branding["logoUrl"] != "/logo.svg" || branding["logoAlt"] != "Acme logo" || branding["href"] != "/home" || branding["icon"] != "check-square" {
		t.Fatalf("branding values lost: %#v", branding)
	}
}

// The UI refuses to boot unless the adapter advertises the same Inertia
// contract version (spec/inertia-contract.ts CONTRACT_VERSION).
func TestSharedPropsContractVersion(t *testing.T) {
	loader := NewSchemaLoader(t.TempDir(), false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	adapter := &Adapter{Loader: loader}
	props := adapter.sharedProps(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin", nil))
	if got := props["contractVersion"]; got != 1 {
		t.Fatalf("contractVersion = %#v, want 1", got)
	}
}

// The version must survive into the actual Inertia JSON response, not just
// the in-memory shared props map.
func TestInertiaResponseCarriesContractVersion(t *testing.T) {
	loader := NewSchemaLoader(t.TempDir(), false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	adapter := &Adapter{Loader: loader}
	r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	render(w, r, "ResourceIndex", adapter.sharedProps(w, r), "")

	var page InertiaPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatalf("inertia response is not valid JSON: %v (%s)", err, w.Body.String())
	}
	if got := page.Props["contractVersion"]; got != float64(1) {
		t.Fatalf("inertia props contractVersion = %#v, want 1", got)
	}
}

func TestSortNavigationCycleSafe(t *testing.T) {
	// Self-cycle.
	self := make([]NavigationItem, 1)
	self[0] = NavigationItem{Resource: "self", Label: "Self", URL: "/self"}
	self[0].Children = self
	sortNavigation(self)

	// Two-node cycle.
	a := make([]NavigationItem, 1)
	b := make([]NavigationItem, 1)
	a[0] = NavigationItem{Resource: "a", Label: "A", URL: "/a", Children: b}
	b[0] = NavigationItem{Resource: "b", Label: "B", URL: "/b", Children: a}
	sortNavigation(a)

	// Repeated references in separate branches are not cycles; shared children are still sorted.
	shared := []NavigationItem{{Resource: "z", Label: "Z", URL: "/z", Order: 2}, {Resource: "a", Label: "A", URL: "/a", Order: 1}}
	root := []NavigationItem{
		{Resource: "x", Label: "X", URL: "/x", Children: shared},
		{Resource: "y", Label: "Y", URL: "/y", Children: shared},
	}
	sortNavigation(root)
	if shared[0].Resource != "a" || shared[1].Resource != "z" {
		t.Fatalf("repeated shared child not sorted: %+v", shared)
	}

	// Nil + explicitly empty children are valid; equal `order` remains stable.
	empty := []NavigationItem{
		{Resource: "b", Label: "B", URL: "/b", Order: 1, Children: []NavigationItem{}},
		{Resource: "a", Label: "A", URL: "/a", Order: 1, Children: nil},
	}
	sortNavigation(empty)
	if empty[0].Resource != "b" || empty[1].Resource != "a" {
		t.Fatalf("equal order not stable: %+v", empty)
	}
}
