package laravelgo

import (
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// NormalizeRawResource applies October CMS aliases before typed YAML unmarshal.
func NormalizeRawResource(in map[string]any) map[string]any {
	if in == nil {
		return in
	}
	if form, ok := in["form"].(map[string]any); ok {
		in["form"] = normalizeRawForm(form)
	}
	if list, ok := in["list"].(map[string]any); ok {
		if list["recordsPerPage"] != nil && list["perPage"] == nil {
			list["perPage"] = list["recordsPerPage"]
		}
		if sort, ok := list["defaultSort"].(map[string]any); ok {
			if sort["field"] == nil && sort["column"] != nil {
				sort["field"] = sort["column"]
			}
			if sort["dir"] == nil && sort["direction"] != nil {
				sort["dir"] = sort["direction"]
			}
		}
		// October filter options may be a map; normalize like form field options.
		// `scopes` is October's alias for `filters`; explicit filters win.
		if list["filters"] == nil && list["scopes"] != nil {
			list["filters"] = list["scopes"]
		}
		if list["filters"] != nil {
			list["filters"] = normalizeRawFilters(list["filters"])
		}
		in["list"] = list
	}
	// October's FormController falls back from flashCreate/flashUpdate to the
	// deprecated flashSave only when the specific key is missing (nullish).
	if messages, ok := in["customMessages"].(map[string]any); ok {
		in["customMessages"] = normalizeRawCustomMessages(messages)
	}
	// Per-page overrides (create/update/preview) go through the same alias
	// normalization as the top-level form and customMessages: October applies
	// the page form on top of the base form, so its fields/tabs need the same
	// canonical keys, and page flash messages fall back to flashSave too.
	for _, key := range []string{"create", "update", "preview"} {
		page, ok := in[key].(map[string]any)
		if !ok {
			continue
		}
		if form, ok := page["form"].(map[string]any); ok {
			page["form"] = normalizeRawForm(form)
		}
		if messages, ok := page["customMessages"].(map[string]any); ok {
			page["customMessages"] = normalizeRawCustomMessages(messages)
		}
		in[key] = page
	}
	return in
}

// normalizeRawForm canonicalizes fields and both tab maps of a form.
func normalizeRawForm(form map[string]any) map[string]any {
	form["fields"] = normalizeRawFields(asMap(form["fields"]))
	form["tabs"] = normalizeRawTabMap(form["tabs"])
	form["secondaryTabs"] = normalizeRawTabMap(form["secondaryTabs"])
	return form
}

// normalizeRawCustomMessages mirrors October: flashCreate/flashUpdate inherit
// flashSave only when the specific key is missing or null.
func normalizeRawCustomMessages(messages map[string]any) map[string]any {
	save := messages["flashSave"]
	for _, key := range []string{"flashCreate", "flashUpdate"} {
		if value, exists := messages[key]; (!exists || value == nil) && save != nil {
			messages[key] = save
		}
	}
	return messages
}

// normalizeRawFilters accepts a YAML sequence or an October-style map keyed by
// filter name. Nested group filters are normalized recursively.
func normalizeRawFilters(in any) any {
	switch raw := in.(type) {
	case []any:
		out := make([]any, 0, len(raw))
		for _, item := range raw {
			if fm, ok := item.(map[string]any); ok {
				out = append(out, normalizeRawFilter(fm))
			} else {
				out = append(out, item)
			}
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(raw))
		for key := range raw {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := make([]any, 0, len(keys))
		for _, key := range keys {
			fm, ok := raw[key].(map[string]any)
			if !ok {
				fm = map[string]any{"type": scalarType(raw[key])}
			}
			if fm["name"] == nil {
				fm["name"] = key
			}
			out = append(out, normalizeRawFilter(fm))
		}
		return out
	default:
		return in
	}
}

func normalizeRawFilter(fm map[string]any) map[string]any {
	fm = cloneMap(fm)
	// October's FilterScope defaults a filter without a type to `group`.
	if stringValue(fm["type"]) == "" {
		fm["type"] = "group"
	}
	if fm["options"] != nil {
		fm["options"] = normalizeRawOptions(fm["options"])
	}
	if fm["nameFrom"] != nil && fm["labelField"] == nil {
		fm["labelField"] = fm["nameFrom"]
	}
	if fm["labelField"] != nil && fm["nameFrom"] == nil {
		fm["nameFrom"] = fm["labelField"]
	}
	if nested, ok := fm["filters"]; ok {
		fm["filters"] = normalizeRawFilters(nested)
	}
	return fm
}

func normalizeRawTabMap(in any) any {
	m := asMap(in)
	out := map[string]any{}
	for tab, fields := range m {
		out[tab] = normalizeRawFields(asMap(fields))
	}
	return out
}

func normalizeRawFields(in map[string]any) map[string]any {
	names := make([]string, 0, len(in))
	for name := range in {
		names = append(names, name)
	}
	sort.Strings(names)
	out := map[string]any{}
	for _, name := range names {
		normalized := normalizeRawField(name, in[name])
		for key, val := range normalized {
			if prev, exists := out[key]; exists {
				// e.g. `title` + `title@update`: keep the base field and merge
				// suffix-only flags instead of letting one overwrite the other.
				out[key] = mergeRawField(asMap(prev), asMap(val))
				continue
			}
			out[key] = val
		}
	}
	return out
}

// mergeRawField fills keys missing from base with extra's values.
func mergeRawField(base, extra map[string]any) map[string]any {
	for k, v := range extra {
		if _, ok := base[k]; !ok {
			base[k] = v
		}
	}
	return base
}

func normalizeRawField(name string, in any) map[string]any {
	field, ok := in.(map[string]any)
	if !ok {
		field = map[string]any{"type": scalarType(in)}
	}
	field = cloneMap(field)

	clean, suffix := splitFieldSuffix(name)
	field["name"] = clean
	fieldType := stringValue(field["type"])

	switch suffix {
	case "@update":
		field["hiddenOnCreate"] = true
		field["updateOnly"] = true
	case "@create":
		field["hiddenOnUpdate"] = true
		field["createOnly"] = true
	case "@tab":
		field["tabSuffix"] = true
		if field["tab"] == nil {
			field["tab"] = clean
		}
	case "@vendor":
		field["vendor"] = true
	default:
		if strings.HasPrefix(suffix, "@") && suffix != "" {
			field["customSuffix"] = strings.TrimPrefix(suffix, "@")
		}
	}

	if fieldType == "dropdown" {
		fieldType = "select"
	}
	if fieldType == "datepicker" {
		mode := stringValue(field["mode"])
		if mode == "time" {
			fieldType = "time"
		} else if mode == "datetime" {
			fieldType = "datetime"
		} else {
			fieldType = "date"
		}
	}
	field["type"] = fieldType

	// `span: auto` is a valid contract span; keep it lossless (the UI maps
	// auto/adaptive), matching spec/normalize-resource.ts.

	// `readOnly` is October's documented key; `readonly` is a legacy alias.
	// The specific key wins when non-null and both keys mirror the result, so
	// `readOnly: false` + `readonly: true` resolves to false (like TS/PHP).
	var readOnly bool
	if field["readOnly"] != nil {
		readOnly = field["readOnly"] == true
	} else {
		readOnly = field["readonly"] == true
	}
	field["readOnly"] = readOnly
	field["readonly"] = readOnly
	// `disabled` is independent of readOnly (October omits disabled fields
	// from the save data); the contract declares it boolean, so coerce strictly.
	field["disabled"] = field["disabled"] == true

	// `required` is a boolean marker; a `required` validation rule implies it.
	// Only a literal boolean true counts (the contract type is boolean).
	rules := rulesString(field["rules"])
	rawRequired := field["required"] == true
	field["required"] = rawRequired || hasRule(rules, "required")
	field["rules"] = addRequiredRule(rules, rawRequired)
	hiddenByCss := false
	if cssClass, ok := field["cssClass"].(string); ok && containsWord(cssClass, "hidden") {
		hiddenByCss = true
	}
	field["hidden"] = field["hidden"] == true || hiddenByCss

	if nested, ok := field["form"].(map[string]any); ok {
		if inner, ok := nested["fields"].(map[string]any); ok {
			field["form"] = normalizeRawFields(inner)
		} else {
			field["form"] = normalizeRawFields(nested)
		}
	}
	if fieldType == "repeater" || fieldType == "nestedform" {
		if inner, ok := field["form"].(map[string]any); ok {
			field["form"] = normalizeRawFields(inner)
		}
	}

	if fieldType == "partial" || field["vendor"] == true {
		field["path"] = stringValue(field["path"])
	}
	if field["nameFrom"] != nil && field["labelField"] == nil {
		field["labelField"] = field["nameFrom"]
	}
	if field["labelField"] != nil && field["nameFrom"] == nil {
		field["nameFrom"] = field["labelField"]
	}
	field["options"] = normalizeRawOptions(field["options"])

	return map[string]any{clean: field}
}

// preserveOptionOrder rewrites October `options` mappings into ordered
// sequences of {value, label} entries before the YAML document is decoded into
// Go maps: map[string]any loses mapping order, while October (and the TS and
// PHP adapters) keep the author's order. The sequence survives both the raw
// normalization and the typed decode into []Option.
//
// The walk follows the typed Resource schema (like unknownResourceKeys), so
// only real option positions are rewritten: an arbitrary mapping under e.g.
// `props.options` keeps its mapping shape, matching the TS canon, which only
// normalizes options on fields, filters and columns. Alias targets are cloned
// before rewriting (optionMutableTarget), so an anchor shared between an options
// position and a pass-through map keeps its original shape in the latter;
// merge values are cloned as well (see walkOptionMerge).
func preserveOptionOrder(root *yaml.Node) {
	walkOptionOrder(root, reflect.TypeOf(Resource{}), map[optionVisit]bool{})
}

type optionVisit struct {
	node *yaml.Node
	typ  reflect.Type
}

var (
	optionSliceType    = reflect.TypeOf([]Option{})
	fieldSchemaType    = reflect.TypeOf(FieldSchema{})
	fieldSchemaMapType = reflect.TypeOf(map[string]FieldSchema{})
	listSchemaType     = reflect.TypeOf(ListSchema{})
	filterSliceType    = reflect.TypeOf([]Filter{})
)

func walkOptionOrder(node *yaml.Node, t reflect.Type, seen map[optionVisit]bool) {
	node = yamlNodeValue(node)
	if node == nil {
		return
	}
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	visit := optionVisit{node: node, typ: t}
	if seen[visit] {
		return
	}
	seen[visit] = true

	switch node.Kind {
	case yaml.AliasNode:
		walkOptionOrder(node.Alias, t, seen)
	case yaml.SequenceNode:
		if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
			for i, child := range node.Content {
				node.Content[i] = optionMutableTarget(child)
				walkOptionOrder(node.Content[i], t.Elem(), seen)
			}
		}
	case yaml.MappingNode:
		switch {
		case t == nil:
			return
		case t.Kind() == reflect.Struct:
			known := structYAMLFields(t)
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, value := node.Content[i], node.Content[i+1]
				if isYAMLMergeKey(key) { // YAML merge key: the merged keys join this mapping
					node.Content[i+1] = walkOptionMerge(value, t, seen)
					continue
				}
				if t == fieldSchemaType && key.Value == "form" {
					node.Content[i+1] = optionMutableTarget(value)
					walkFieldForm(node.Content[i+1], seen)
					continue
				}
				childType, ok := known[key.Value]
				if !ok && t == listSchemaType && key.Value == "scopes" {
					// `scopes` is October's alias for `filters` and is normalized
					// into it before the typed decode.
					childType, ok = filterSliceType, true
				}
				if !ok {
					continue
				}
				value = optionMutableTarget(value)
				node.Content[i+1] = value
				if key.Value == "options" && childType == optionSliceType {
					if seq := optionSequence(value); seq != nil {
						node.Content[i+1] = seq
						continue
					}
				}
				walkOptionOrder(value, childType, seen)
			}
		case t.Kind() == reflect.Map:
			for i := 0; i+1 < len(node.Content); i += 2 {
				if isYAMLMergeKey(node.Content[i]) {
					node.Content[i+1] = walkOptionMerge(node.Content[i+1], t, seen)
					continue
				}
				node.Content[i+1] = optionMutableTarget(node.Content[i+1])
				walkOptionOrder(node.Content[i+1], t.Elem(), seen)
			}
		case t.Kind() == reflect.Slice || t.Kind() == reflect.Array:
			// October writes name-keyed maps where the contract wants a list
			// (e.g. `filters:` keyed by filter name); the raw normalizer expands
			// them, so walk each value as the element type.
			for i := 0; i+1 < len(node.Content); i += 2 {
				node.Content[i+1] = optionMutableTarget(node.Content[i+1])
				walkOptionOrder(node.Content[i+1], t.Elem(), seen)
			}
		}
	}
}

// walkFieldForm walks a repeater/nestedform `form`. October wraps the field map
// in `fields:` (normalizeRawField unwraps it); otherwise the mapping already is
// the field map.
func walkFieldForm(node *yaml.Node, seen map[optionVisit]bool) {
	if target := yamlNodeValue(node); target != nil && target.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(target.Content); i += 2 {
			if target.Content[i].Value != "fields" {
				continue
			}
			if fields := yamlNodeValue(target.Content[i+1]); fields != nil && fields.Kind == yaml.MappingNode {
				walkOptionOrder(target.Content[i+1], fieldSchemaMapType, seen)
				return
			}
		}
	}
	walkOptionOrder(node, fieldSchemaMapType, seen)
}

// walkOptionMerge walks a YAML merge value (an alias or a sequence of aliases)
// with the type the merged keys will have in the destination mapping. Merged
// nodes are cloned first, so options inside them are rewritten in the clone: an
// anchor shared with a pass-through position keeps its original shape.
func walkOptionMerge(node *yaml.Node, t reflect.Type, seen map[optionVisit]bool) *yaml.Node {
	resolved := yamlNodeValue(node)
	if resolved == nil || yamlNodeHasCycle(resolved) {
		// A recursive merge is rejected by yaml.v3 while decoding ("anchor ...
		// value contains itself"); leave it untouched so that clean error
		// surfaces instead of cloning forever.
		return node
	}
	clone := cloneYAMLNode(resolved, map[*yaml.Node]*yaml.Node{})
	if clone.Kind == yaml.SequenceNode {
		for _, child := range clone.Content {
			walkOptionOrder(child, t, seen)
		}
		return clone
	}
	walkOptionOrder(clone, t, seen)
	return clone
}

// optionMutableTarget returns a node safe to rewrite in place. A plain alias is
// replaced by a clone of its target and an anchor definition by a clone that
// keeps the anchor name, so other uses of the anchor decode the original,
// untouched node. Merge values are cloned in walkOptionMerge.
func optionMutableTarget(node *yaml.Node) *yaml.Node {
	if node == nil {
		return node
	}
	if node.Kind == yaml.AliasNode {
		if node.Alias == nil || yamlNodeHasCycle(node.Alias) {
			return node
		}
		return cloneYAMLNode(node.Alias, map[*yaml.Node]*yaml.Node{})
	}
	if node.Anchor != "" {
		if yamlNodeHasCycle(node) {
			// Leave a recursive anchor untouched: yaml.v3 rejects it with a
			// clean error while decoding, and cloning would create a direct
			// self-reference that crashes the marshaller.
			return node
		}
		clone := cloneYAMLNode(node, map[*yaml.Node]*yaml.Node{})
		// Any alias not rewritten by the walk still resolves at decode time.
		clone.Anchor = node.Anchor
		return clone
	}
	return node
}

// cloneYAMLNode deep-copies a node tree and expands aliases into copies of
// their anchored target (anchors are dropped). A recursive alias reuses the
// copy of its ancestor instead of looping.
func cloneYAMLNode(node *yaml.Node, done map[*yaml.Node]*yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	if copy, ok := done[node]; ok {
		return copy
	}
	if node.Kind == yaml.AliasNode {
		return cloneYAMLNode(node.Alias, done)
	}
	out := &yaml.Node{Kind: node.Kind, Tag: node.Tag, Value: node.Value, Style: node.Style}
	done[node] = out
	switch node.Kind {
	case yaml.MappingNode, yaml.SequenceNode, yaml.DocumentNode:
		out.Content = make([]*yaml.Node, 0, len(node.Content))
		for _, child := range node.Content {
			out.Content = append(out.Content, cloneYAMLNode(child, done))
		}
	}
	return out
}

// yamlNodeValue resolves alias and document wrappers to the value node.
func yamlNodeValue(node *yaml.Node) *yaml.Node {
	for depth := 0; node != nil && depth < 100; depth++ {
		switch node.Kind {
		case yaml.AliasNode:
			node = node.Alias
		case yaml.DocumentNode:
			if len(node.Content) == 0 {
				return nil
			}
			node = node.Content[0]
		default:
			return node
		}
	}
	return nil
}

// yamlNodeHasCycle reports whether the node graph reachable from node contains
// an alias cycle (e.g. `options: &o {<<: *o}`). yaml.v3's decoder rejects such
// documents with "anchor ... value contains itself"; the rewrite must leave
// them untouched so that error still surfaces.
func yamlNodeHasCycle(node *yaml.Node) bool {
	const (
		unvisited = iota
		visiting
		done
	)
	state := map[*yaml.Node]int{}
	var visit func(*yaml.Node) bool
	visit = func(n *yaml.Node) bool {
		if n == nil {
			return false
		}
		switch state[n] {
		case visiting:
			return true
		case done:
			return false
		}
		state[n] = visiting
		for _, child := range n.Content {
			if visit(child) {
				return true
			}
		}
		if n.Kind == yaml.AliasNode && visit(n.Alias) {
			return true
		}
		state[n] = done
		return false
	}
	return visit(node)
}

// isYAMLMergeKey mirrors yaml.v3's isMerge: a scalar `<<` key (implicit or an
// explicit !!merge tag).
func isYAMLMergeKey(node *yaml.Node) bool {
	return node != nil && node.Kind == yaml.ScalarNode && node.Value == "<<" &&
		(node.Tag == "" || node.Tag == "!" || node.ShortTag() == "!!merge")
}

// yamlKeyValue decodes a mapping key the way yaml.v3 resolves it (int, bool,
// float, ...) and stringifies the result like the map[any]any options path, so
// `01`, `true` and `1.0` share the id "1" and `0x10` becomes "16".
func yamlKeyValue(node *yaml.Node) string {
	resolved := yamlNodeValue(node)
	if resolved == nil {
		return ""
	}
	var value any
	if err := resolved.Decode(&value); err != nil {
		return resolved.Value
	}
	return toString(value)
}

// optionSequence converts an October options mapping (value => label or
// value => {label, ...}) into the canonical ordered sequence, mirroring
// normalizeRawOptions. YAML merge keys are expanded with yaml.v3 precedence:
// explicit entries keep their document order and win, inherited entries follow
// in merge order (the first mapping of a merge sequence wins). Anything that is
// not a mapping (an explicit sequence, a scalar options source) is untouched.
func optionSequence(node *yaml.Node) *yaml.Node {
	target := yamlNodeValue(node)
	if target == nil || target.Kind != yaml.MappingNode {
		return nil
	}
	// A duplicate key is an error for yaml.v3 when a mapping decodes into a Go
	// map ("mapping key ... already defined"). Leave the mapping untouched in
	// that case so the decoder still reports it instead of silently emitting
	// both entries.
	explicit := map[string]bool{}
	for i := 0; i+1 < len(target.Content); i += 2 {
		if isYAMLMergeKey(target.Content[i]) {
			continue
		}
		id := yamlKeyValue(target.Content[i])
		if explicit[id] {
			return nil
		}
		explicit[id] = true
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Line: node.Line, Column: node.Column}
	for i := 0; i+1 < len(target.Content); i += 2 {
		key, label := target.Content[i], target.Content[i+1]
		if isYAMLMergeKey(key) {
			continue
		}
		seq.Content = append(seq.Content, optionEntry(key, label))
	}
	for i := 0; i+1 < len(target.Content); i += 2 {
		if isYAMLMergeKey(target.Content[i]) {
			if !appendMergedOptions(seq, target.Content[i+1], explicit, map[*yaml.Node]bool{}) {
				return nil // let yaml.v3 report the recursive/duplicate merge
			}
		}
	}
	return seq
}

// appendMergedOptions appends the options a YAML merge adds. A merged mapping's
// own explicit entries come before its nested merges, and a key that is
// explicit in the destination (or already inherited) is skipped, matching
// yaml.v3: explicit keys win and the earlier merge mapping wins. It reports
// false for a recursive merge or a duplicate key inside one merged mapping;
// the caller then leaves the mapping untouched so yaml.v3 can report the
// document error instead of looping or silently picking a value.
func appendMergedOptions(seq *yaml.Node, node *yaml.Node, emitted map[string]bool, visiting map[*yaml.Node]bool) bool {
	target := yamlNodeValue(node)
	if target == nil {
		return true
	}
	if visiting[target] {
		return false
	}
	visiting[target] = true
	defer delete(visiting, target)
	switch target.Kind {
	case yaml.SequenceNode:
		for _, child := range target.Content {
			if !appendMergedOptions(seq, child, emitted, visiting) {
				return false
			}
		}
	case yaml.MappingNode:
		local := map[string]bool{}
		for i := 0; i+1 < len(target.Content); i += 2 {
			key, label := target.Content[i], target.Content[i+1]
			if isYAMLMergeKey(key) {
				continue
			}
			id := yamlKeyValue(key)
			if local[id] {
				return false
			}
			local[id] = true
			if emitted[id] {
				continue
			}
			emitted[id] = true
			seq.Content = append(seq.Content, optionEntry(key, label))
		}
		for i := 0; i+1 < len(target.Content); i += 2 {
			if isYAMLMergeKey(target.Content[i]) {
				if !appendMergedOptions(seq, target.Content[i+1], emitted, visiting) {
					return false
				}
			}
		}
	}
	return true
}

// optionEntry builds one canonical {value, label} option from a mapping pair.
// A mapping label keeps its extra keys and gets `value` injected when missing
// or null, exactly like normalizeRawOptions; the option value is the decoded
// key stringified (Go maps decode keys through their YAML type).
func optionEntry(key, label *yaml.Node) *yaml.Node {
	entry := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: yamlKeyValue(key)}
	if resolved := yamlNodeValue(label); resolved != nil && resolved.Kind == yaml.MappingNode {
		entry.Content = append(entry.Content, resolved.Content...)
		for i := 0; i+1 < len(entry.Content); i += 2 {
			if entry.Content[i].Value != "value" {
				continue
			}
			var existing any
			if err := entry.Content[i+1].Decode(&existing); err == nil && existing != nil {
				return entry
			}
			entry.Content[i+1] = value // `value: null` falls back to the key
			return entry
		}
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: append([]*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "value"}, value,
		}, entry.Content...)}
	}
	entry.Content = []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "value"}, value,
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "label"}, label,
	}
	return entry
}

// normalizeRawOptions canonicalizes an October options map into the ordered
// {value, label} list. A plain Go map carries no order, so its keys are sorted
// for determinism; an already ordered sequence (rewritten from YAML by
// preserveOptionOrder) passes through untouched.
func normalizeRawOptions(in any) any {
	switch v := in.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := []any{}
		for _, value := range keys {
			label := v[value]
			switch l := label.(type) {
			case map[string]any:
				if l["value"] == nil {
					l["value"] = value
				}
				out = append(out, l)
			default:
				out = append(out, map[string]any{"value": value, "label": toString(label)})
			}
		}
		return out
	case map[any]any:
		// Keys are stringified, so distinct keys with the same text (int 1 and
		// bool true both become "1") collide and the surviving label depends on
		// Go's randomized map iteration order. The YAML loader never produces
		// this type (yaml.v3 decodes into map[string]any, and options mappings
		// arrive as ordered sequences), so it only affects direct callers.
		keys := make([]string, 0, len(v))
		values := map[string]any{}
		for value, label := range v {
			// keys may be ints (YAML `1: One`); toString preserves them.
			key := toString(value)
			keys = append(keys, key)
			values[key] = label
		}
		sort.Strings(keys)
		out := []any{}
		for _, value := range keys {
			out = append(out, map[string]any{"value": value, "label": toString(values[value])})
		}
		return out
	default:
		return in
	}
}

func splitFieldSuffix(name string) (string, string) {
	idx := strings.Index(name, "@")
	if idx <= 0 {
		return name, ""
	}
	return name[:idx], name[idx:]
}

func addRequiredRule(rules string, required bool) string {
	if !required || hasRule(rules, "required") {
		return rules
	}
	if rules == "" {
		return "required"
	}
	return "required|" + rules
}

func hasRule(rules, rule string) bool {
	for _, r := range strings.Split(rules, "|") {
		if strings.TrimSpace(strings.ToLower(r)) == rule {
			return true
		}
	}
	return false
}

// rulesString canonicalizes October `rules`: a pipe string stays as is, a YAML
// list is joined with `|` (the Laravel separator) and `required` is recognized
// the same way as in the TS and PHP normalizers. Non-scalar entries are ignored.
func rulesString(in any) string {
	switch v := in.(type) {
	case string:
		return v
	case []any:
		parts := make([]string, 0, len(v))
		for _, r := range v {
			switch r.(type) {
			case string, int, int64, float64:
				if s := toString(r); s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.Join(parts, "|")
	case []string:
		parts := make([]string, 0, len(v))
		for _, r := range v {
			if r != "" {
				parts = append(parts, r)
			}
		}
		return strings.Join(parts, "|")
	default:
		return ""
	}
}

func scalarType(in any) string {
	if s, ok := in.(string); ok {
		return s
	}
	return "text"
}

func stringValue(in any) string {
	if in == nil {
		return ""
	}
	if s, ok := in.(string); ok {
		return s
	}
	return ""
}

func containsWord(s, word string) bool {
	for _, part := range strings.Fields(s) {
		if part == word {
			return true
		}
	}
	return false
}

func asMap(in any) map[string]any {
	if m, ok := in.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}
