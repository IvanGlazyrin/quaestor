package laravelgo

import (
	"sort"
	"strings"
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
