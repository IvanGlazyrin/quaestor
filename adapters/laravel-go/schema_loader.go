package laravelgo

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var identifierRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// IsValidIdentifier guards table/column names pulled from trusted schema.
func IsValidIdentifier(s string) bool { return identifierRe.MatchString(s) }

// SchemaLoader reads + validates admin/resources/*.yaml.
type SchemaLoader struct {
	Dir       string // e.g. "admin/resources"
	Dev       bool   // hot-reload: re-scan on each access
	resources map[string]*Resource
}

func NewSchemaLoader(dir string, dev bool) *SchemaLoader {
	return &SchemaLoader{Dir: dir, Dev: dev, resources: map[string]*Resource{}}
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
		var raw map[string]any
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return fmt.Errorf("schema loader: parse %s: %w", path, err)
		}
		normalizedData, err := yaml.Marshal(NormalizeRawResource(raw))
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
	l.resources = loaded
	return nil
}

// Reload re-scans (used for hot-reload in dev).
func (l *SchemaLoader) Reload() error { return l.Load() }

func (l *SchemaLoader) ensure() {
	if l.Dev || len(l.resources) == 0 {
		_ = l.Load() // best-effort; explicit Load surfaces errors
	}
}

// Resources returns all resources sorted by name.
func (l *SchemaLoader) Resources() []*Resource {
	l.ensure()
	out := make([]*Resource, 0, len(l.resources))
	for _, r := range l.resources {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Resource < out[j].Resource })
	return out
}

// Get returns a resource by name.
func (l *SchemaLoader) Get(name string) (*Resource, bool) {
	l.ensure()
	r, ok := l.resources[name]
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
	sort.Strings(order)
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
		out = append(out, NavigationGroup{Label: label, Items: items})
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
		if len(f.Filters) == 0 {
			return fmt.Errorf("filter %q: group requires nested filters", f.Name)
		}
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
	case "hasMany", "hasOne", "belongsTo", "morphMany", "morphTo":
		if !IsValidIdentifier(m.RelatedTable) || !IsValidIdentifier(m.ForeignKey) {
			return fmt.Errorf("relation kind %q: relatedTable and foreignKey must be identifiers", m.Kind)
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
