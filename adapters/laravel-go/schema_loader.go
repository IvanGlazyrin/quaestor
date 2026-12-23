package laravelgo

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

var identifierRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// IsValidIdentifier guards table/column names pulled from trusted schema.
func IsValidIdentifier(s string) bool { return identifierRe.MatchString(s) }

// SchemaLoader reads + validates admin/resources/*.yaml.
type SchemaLoader struct {
	Dir    string       // e.g. "admin/resources"
	Dev    bool         // hot-reload: re-scan on each access
	Logger *slog.Logger // optional; slog.Default() when nil
	// resources is published atomically: Load builds a fresh map and swaps it
	// in, so readers in Get/Resources/Navigation never see a map being
	// rewritten by a concurrent dev hot-reload. The map itself is never
	// mutated after it is stored.
	resources atomic.Pointer[map[string]*Resource]
	warned    map[string]bool // dev-mode warnings already emitted
	mu        sync.Mutex      // guards warned
}

func NewSchemaLoader(dir string, dev bool) *SchemaLoader {
	l := &SchemaLoader{Dir: dir, Dev: dev, Logger: nil, warned: map[string]bool{}}
	l.resources.Store(&map[string]*Resource{})
	return l
}

// snapshot returns the current resource map. Published maps are immutable,
// so callers may read the returned map without holding a lock.
func (l *SchemaLoader) snapshot() map[string]*Resource {
	if m := l.resources.Load(); m != nil {
		return *m
	}
	return nil
}

func (l *SchemaLoader) logger() *slog.Logger {
	if l.Logger != nil {
		return l.Logger
	}
	return slog.Default()
}

// warnOnce logs a dev-mode warning the first time key is seen. In production
// it is a no-op: unknown keys stay silently ignored exactly as before.
func (l *SchemaLoader) warnOnce(key, msg string, args ...any) {
	if !l.Dev {
		return
	}
	l.mu.Lock()
	if l.warned == nil {
		l.warned = map[string]bool{}
	}
	if l.warned[key] {
		l.mu.Unlock()
		return
	}
	l.warned[key] = true
	l.mu.Unlock()
	l.logger().Warn(msg, args...)
}

// Load (re)scans the directory.
func (l *SchemaLoader) Load() error {
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		return fmt.Errorf("schema loader: read dir %s: %w", l.Dir, err)
	}
	loaded := map[string]*Resource{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}
		path := filepath.Join(l.Dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("schema loader: read %s: %w", path, err)
		}
		// Decode through yaml.Node first: a plain map[string]any decode loses
		// mapping order, and October options maps must keep the author's order.
		var root yaml.Node
		if err := yaml.Unmarshal(data, &root); err != nil {
			return fmt.Errorf("schema loader: parse %s: %w", path, err)
		}
		preserveOptionOrder(&root)
		var raw map[string]any
		if root.Kind != 0 {
			if err := root.Decode(&raw); err != nil {
				return fmt.Errorf("schema loader: parse %s: %w", path, err)
			}
		}
		normalized := NormalizeRawResource(raw)
		for _, key := range unknownResourceKeys(normalized) {
			l.warnOnce(path+"#"+key, "unknown resource schema key",
				"file", path, "key", key,
				"hint", "it is ignored; check the spelling against spec/resource.schema.json")
		}
		for _, key := range contractOnlyResourceKeys(normalized) {
			l.warnOnce(path+"#"+key, "resource schema key has no effect",
				"file", path, "key", key,
				"hint", "it is accepted by the contract but ignored by the Go adapter; the bundled UI may still use it; see docs-site/resource-schema.md (Contract-only keys)")
		}
		normalizedData, err := yaml.Marshal(normalized)
		if err != nil {
			return fmt.Errorf("schema loader: normalize %s: %w", path, err)
		}
		var res Resource
		if err := yaml.Unmarshal(normalizedData, &res); err != nil {
			return fmt.Errorf("schema loader: parse %s: %w", path, err)
		}
		if err := ValidateResource(&res); err != nil {
			return fmt.Errorf("schema loader: invalid %s: %w", path, err)
		}
		loaded[res.Resource] = &res
	}
	l.resources.Store(&loaded)
	return nil
}

// Reload re-scans (used for hot-reload in dev).
func (l *SchemaLoader) Reload() error { return l.Load() }

func (l *SchemaLoader) ensure() {
	if l.Dev || len(l.snapshot()) == 0 {
		if err := l.Load(); err != nil {
			// Best-effort reload: explicit Load surfaces errors to the caller,
			// but a hot reload must not fail silently.
			l.logger().Error("schema loader: reload failed", "dir", l.Dir, "error", err)
		}
	}
}

// Resources returns all resources sorted by name.
func (l *SchemaLoader) Resources() []*Resource {
	l.ensure()
	resources := l.snapshot()
	out := make([]*Resource, 0, len(resources))
	for _, r := range resources {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Resource < out[j].Resource })
	return out
}

// Get returns a resource by name.
func (l *SchemaLoader) Get(name string) (*Resource, bool) {
	l.ensure()
	r, ok := l.snapshot()[name]
	return r, ok
}

// Navigation builds a navigation tree grouped by navigation.group.
func (l *SchemaLoader) Navigation(baseURL string, can func(permission string) bool) []NavigationGroup {
	l.ensure()
	groups := map[string][]NavigationItem{}
	var order []string
	for _, r := range l.Resources() {
		if r.Navigation != nil && r.Navigation.Hidden {
			continue
		}
		if can != nil && r.Permissions.View != "" && !can(r.Permissions.View) {
			continue
		}
		group := ""
		url := strings.TrimRight(baseURL, "/") + "/" + r.Resource
		if r.Navigation != nil {
			group = r.Navigation.Group
			if r.Navigation.URL != "" {
				url = r.Navigation.URL
			}
		}
		item := NavigationItem{
			Resource:   r.Resource,
			Label:      r.Label,
			Icon:       r.Icon,
			URL:        url,
			Permission: r.Permissions.View,
		}
		if r.Navigation != nil {
			item.Order = r.Navigation.Order
		}
		if _, seen := groups[group]; !seen {
			order = append(order, group)
		}
		groups[group] = append(groups[group], item)
	}
	// Groups inherit the smallest explicit item order (navigation.order), so a
	// resource can place its whole group; unordered groups stay alphabetical.
	groupOrder := make(map[string]int, len(groups))
	for g, items := range groups {
		best := 0
		for _, item := range items {
			if item.Order > 0 && (best == 0 || item.Order < best) {
				best = item.Order
			}
		}
		groupOrder[g] = best
	}
	sort.SliceStable(order, func(i, j int) bool {
		oi, oj := groupOrder[order[i]], groupOrder[order[j]]
		if oi != oj {
			if oi == 0 {
				return false
			}
			if oj == 0 {
				return true
			}
			return oi < oj
		}
		return order[i] < order[j]
	})
	out := make([]NavigationGroup, 0, len(order))
	for _, g := range order {
		items := filterNavigationItems(groups[g], can)
		if len(items) == 0 {
			continue
		}
		sortNavigation(items)
		label := g
		if label == "" {
			label = "Основное"
		}
		out = append(out, NavigationGroup{Label: label, Items: items, Order: groupOrder[g]})
	}
	return out
}

// filterNavigationItems enforces permissions recursively. A denied parent is kept
// only as a branch when a permitted descendant survives; leaves are removed.
func filterNavigationItems(items []NavigationItem, can func(string) bool) []NavigationItem {
	return filterNavigationItemsSafe(items, can, map[uintptr]bool{})
}

func filterNavigationItemsSafe(items []NavigationItem, can func(string) bool, ancestors map[uintptr]bool) []NavigationItem {
	if items == nil {
		return nil
	}
	identity := reflect.ValueOf(items).Pointer()
	if identity != 0 {
		if ancestors[identity] {
			return nil
		}
		ancestors[identity] = true
		defer delete(ancestors, identity)
	}
	out := make([]NavigationItem, 0, len(items))
	for _, item := range items {
		children := filterNavigationItemsSafe(item.Children, can, ancestors)
		visible := item.Permission == "" || can == nil || can(item.Permission)
		if !visible && len(children) == 0 {
			continue
		}
		item.Children = children
		out = append(out, item)
	}
	return out
}

// sortNavigation applies stable `order` sorting recursively. Children are optional.
func sortNavigation(items []NavigationItem) {
	sortNavigationSafe(items, map[uintptr]bool{})
}

func sortNavigationSafe(items []NavigationItem, ancestors map[uintptr]bool) {
	if len(items) == 0 {
		return
	}
	identity := reflect.ValueOf(items).Pointer()
	if identity != 0 {
		if ancestors[identity] {
			return
		}
		ancestors[identity] = true
		defer delete(ancestors, identity)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Order < items[j].Order })
	for i := range items {
		if len(items[i].Children) > 0 {
			sortNavigationSafe(items[i].Children, ancestors)
		}
	}
}

// ValidateResource checks required fields + identifier safety + schema sanity.
func ValidateResource(r *Resource) error {
	if r == nil {
		return fmt.Errorf("nil resource")
	}
	if r.Resource == "" {
		return fmt.Errorf("resource: required")
	}
	if !identifierRe.MatchString(r.Resource) {
		return fmt.Errorf("resource %q: invalid name", r.Resource)
	}
	if r.Table == "" {
		return fmt.Errorf("resource %q: table required", r.Resource)
	}
	if !IsValidIdentifier(r.Table) {
		return fmt.Errorf("resource %q: invalid table %q", r.Resource, r.Table)
	}
	if strings.TrimSpace(r.Label) == "" {
		return fmt.Errorf("resource %q: label required", r.Resource)
	}
	if r.List != nil {
		if r.List.DefaultSort != nil && r.List.DefaultSort.Dir != "" && r.List.DefaultSort.Dir != "asc" && r.List.DefaultSort.Dir != "desc" {
			return fmt.Errorf("resource %q: invalid defaultSort.dir %q", r.Resource, r.List.DefaultSort.Dir)
		}
		if r.List.ReorderColumn != "" && !IsValidIdentifier(r.List.ReorderColumn) {
			return fmt.Errorf("resource %q: invalid reorderColumn %q", r.Resource, r.List.ReorderColumn)
		}
		for _, c := range r.List.Columns {
			if c.Name == "" {
				return fmt.Errorf("resource %q: column name required", r.Resource)
			}
			for _, part := range strings.Split(c.Name, ".") {
				if !IsValidIdentifier(part) {
					return fmt.Errorf("resource %q: invalid column %q", r.Resource, c.Name)
				}
			}
		}
		for _, f := range r.List.Filters {
			if err := validateFilter(f); err != nil {
				return fmt.Errorf("resource %q: %w", r.Resource, err)
			}
		}
	}
	if r.Form != nil {
		if err := validateFields(r.Form.Fields); err != nil {
			return fmt.Errorf("resource %q: %w", r.Resource, err)
		}
		for _, tab := range r.Form.Tabs {
			if err := validateFields(tab); err != nil {
				return err
			}
		}
		for _, tab := range r.Form.SecondaryTabs {
			if err := validateFields(tab); err != nil {
				return err
			}
		}
	}
	for _, f := range FlattenFields(r.Form) {
		if err := validateRelationManager(f.RelationManager); err != nil {
			return fmt.Errorf("resource %q: %w", r.Resource, err)
		}
	}
	return nil
}

func validateFields(fields map[string]FieldSchema) error {
	for name, f := range fields {
		if !identifierRe.MatchString(name) {
			return fmt.Errorf("invalid field name %q", name)
		}
		if f.Type == "" {
			return fmt.Errorf("field %q: type required", name)
		}
		if f.Span != "" && f.Span != "left" && f.Span != "right" && f.Span != "full" && f.Span != "adaptive" && f.Span != "auto" {
			return fmt.Errorf("field %q: invalid span %q", name, f.Span)
		}
	}
	return nil
}

func validateFilter(f Filter) error {
	if f.Type == "" {
		return fmt.Errorf("filter %q: type required", f.Name)
	}
	if f.Type == "group" {
		// An empty group is accepted: October's FilterScope defaults an
		// unspecified type to "group", so a typeless filter normalizes to an
		// empty group and must still load (the UI simply renders nothing).
		for _, nested := range f.Filters {
			if err := validateFilter(nested); err != nil {
				return err
			}
		}
		return nil
	}
	if f.Name == "" {
		return fmt.Errorf("filter name required")
	}
	if !IsValidIdentifier(f.Name) {
		return fmt.Errorf("filter %q: invalid name", f.Name)
	}
	return nil
}

// validateRelationManager checks declarative relation metadata before it can reach SQL.
func validateRelationManager(m *RelationManager) error {
	if m == nil {
		return nil
	}
	switch m.Kind {
	case "hasMany", "hasOne", "belongsTo", "morphMany":
		if !IsValidIdentifier(m.RelatedTable) || !IsValidIdentifier(m.ForeignKey) {
			return fmt.Errorf("relation kind %q: relatedTable and foreignKey must be identifiers", m.Kind)
		}
	case "morphTo":
		// morphTo keeps the polymorphic pair on the owner: morphName names both
		// columns (<morphName>_type/_id), foreignKey may override the id column.
		// Without morphName there is no type column and attach would write a
		// half pair.
		if !IsValidIdentifier(m.RelatedTable) || !IsValidIdentifier(m.MorphName) {
			return fmt.Errorf("relation kind %q: relatedTable and morphName must be identifiers", m.Kind)
		}
		if m.ForeignKey != "" && !IsValidIdentifier(m.ForeignKey) {
			return fmt.Errorf("relation kind %q: invalid foreignKey %q", m.Kind, m.ForeignKey)
		}
	case "belongsToMany", "morphToMany":
		if !IsValidIdentifier(m.RelatedTable) || !IsValidIdentifier(m.PivotTable) ||
			!IsValidIdentifier(m.PivotForeignKey) || !IsValidIdentifier(m.PivotRelatedKey) {
			return fmt.Errorf("relation kind %q: relatedTable, pivotTable, pivotForeignKey, pivotRelatedKey required", m.Kind)
		}
	default:
		return fmt.Errorf("relation kind %q: unsupported", m.Kind)
	}
	for _, id := range []string{m.LabelField, m.ValueField, m.MorphName} {
		if id != "" && !IsValidIdentifier(id) {
			return fmt.Errorf("relation: invalid identifier %q", id)
		}
	}
	return nil
}

// unknownResourceKeys walks a normalized YAML document against the Resource
// schema and returns dotted paths of keys the typed decoder would silently
// drop (spec/resource.schema.json declares additionalProperties: false).
// Contract-only keys are excluded: they are reported by
// contractOnlyResourceKeys with a more useful message.
func unknownResourceKeys(raw map[string]any) []string {
	var out []string
	collectUnknownKeys(raw, reflect.TypeOf(Resource{}), "", &out)
	sort.Strings(out)
	return out
}

// contractOnlyField marks a schema key the shared contract accepts but the Go
// adapter ignores. The bundled UI may still honor the key (e.g. sortableItems,
// comment) - docs-site/resource-schema.md is the source of truth for which
// side uses which key. Unsupported, when set, limits the warning to values
// that are actually inert (e.g. bulkActions other than "delete").
type contractOnlyField struct {
	Unsupported func(value any) bool
}

func (f contractOnlyField) inert(value any) bool {
	return f.Unsupported == nil || f.Unsupported(value)
}

// contractOnlyFields is the single list of contract-accepted keys that have no
// effect in the Go adapter (the bundled UI may use some), grouped by the struct
// that decodes them. It mirrors the "Contract-only keys" section of
// docs-site/resource-schema.md - re-verify against the structs and packages/ui
// before adding or removing entries. Keys
// are matched through the typed structure, so map-valued sections (form fields,
// tabs, pivot fields, nested repeater forms) are covered wherever they appear.
var contractOnlyFields = map[reflect.Type]map[string]contractOnlyField{
	reflect.TypeOf(Resource{}): {
		"design": {},
	},
	reflect.TypeOf(FormPage{}): {
		"title":     {},
		"flashSave": {}, // honored only for customMessages; page-level flashSave is inert
		"design":    {},
	},
	reflect.TypeOf(ListSchema{}): {
		"showSetup":       {},
		"showPageNumbers": {},
		"toolbar":         {},
		"filter":          {},
		"bulkActions":     {Unsupported: unsupportedBulkActions},
	},
	reflect.TypeOf(FieldSchema{}): {
		"sortableItems": {},
		"comment":       {},
	},
}

// unsupportedBulkActions reports whether a bulkActions value asks for anything
// the bundled UI cannot run: only "delete" is wired (an empty list is honored
// by hiding the action, so it is supported).
func unsupportedBulkActions(value any) bool {
	actions, ok := value.([]any)
	if !ok {
		return false
	}
	for _, action := range actions {
		if stringValue(action) != "delete" {
			return true
		}
	}
	return false
}

// contractOnlyResourceKeys walks a normalized YAML document and returns dotted
// paths of contract-only keys that are present and inert.
func contractOnlyResourceKeys(raw map[string]any) []string {
	var out []string
	collectContractOnlyKeys(raw, reflect.TypeOf(Resource{}), "", &out)
	sort.Strings(out)
	return out
}

func collectContractOnlyKeys(value any, t reflect.Type, path string, out *[]string) {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return
	}
	switch v := value.(type) {
	case map[string]any:
		switch t.Kind() {
		case reflect.Struct:
			known := structYAMLFields(t)
			contractOnly := contractOnlyFields[t]
			for key, child := range v {
				childPath := joinSchemaPath(path, key)
				if spec, ok := contractOnly[key]; ok && spec.inert(child) {
					*out = append(*out, childPath)
					continue // the whole subtree is inert
				}
				if childType, ok := known[key]; ok {
					collectContractOnlyKeys(child, childType, childPath, out)
				}
			}
		case reflect.Map:
			for key, child := range v {
				collectContractOnlyKeys(child, t.Elem(), joinSchemaPath(path, key), out)
			}
		}
	case []any:
		if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			for i, child := range v {
				collectContractOnlyKeys(child, t.Elem(), fmt.Sprintf("%s[%d]", path, i), out)
			}
		}
	}
}

// collectUnknownKeys mirrors yaml.Unmarshal into t: struct fields match yaml
// tags, map values are checked against the element type (their keys are
// user-defined names such as form fields), slices are checked per item.
func collectUnknownKeys(value any, t reflect.Type, path string, out *[]string) {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return
	}
	switch v := value.(type) {
	case map[string]any:
		switch t.Kind() {
		case reflect.Struct:
			known := structYAMLFields(t)
			contractOnly := contractOnlyFields[t]
			for key, child := range v {
				if _, ok := contractOnly[key]; ok {
					continue // reported by contractOnlyResourceKeys instead
				}
				childType, ok := known[key]
				if !ok {
					*out = append(*out, joinSchemaPath(path, key))
					continue
				}
				collectUnknownKeys(child, childType, joinSchemaPath(path, key), out)
			}
		case reflect.Map:
			for key, child := range v {
				collectUnknownKeys(child, t.Elem(), joinSchemaPath(path, key), out)
			}
		}
	case []any:
		if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			for i, child := range v {
				collectUnknownKeys(child, t.Elem(), fmt.Sprintf("%s[%d]", path, i), out)
			}
		}
	}
}

// structYAMLFields maps yaml tag names to field types for an exported struct.
func structYAMLFields(t reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" { // unexported
			continue
		}
		name := strings.Split(f.Tag.Get("yaml"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		fields[name] = f.Type
	}
	return fields
}

func joinSchemaPath(base, key string) string {
	if base == "" {
		return key
	}
	return base + "." + key
}
