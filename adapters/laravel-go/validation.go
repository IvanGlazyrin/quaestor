package laravelgo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// FlattenFields returns all field schemas across fields + tabs + secondaryTabs.
func FlattenFields(form *FormSchema) map[string]FieldSchema {
	out := map[string]FieldSchema{}
	if form == nil {
		return out
	}
	for k, v := range form.Fields {
		out[k] = v
	}
	for _, tab := range form.Tabs {
		for k, v := range tab {
			out[k] = v
		}
	}
	for _, tab := range form.SecondaryTabs {
		for k, v := range tab {
			out[k] = v
		}
	}
	return out
}

// ValidateForm applies Laravel-style `rules` from schema to submitted data.
// Returns map field -> messages. Only scalar + top-level repeater count checks.
func ValidateForm(form *FormSchema, data map[string]any) map[string][]string {
	return validateForm(form, data, "")
}
func ValidateFormCreate(form *FormSchema, data map[string]any) map[string][]string {
	return validateForm(form, data, SaveCreate)
}
func ValidateFormUpdate(form *FormSchema, data map[string]any) map[string][]string {
	return validateForm(form, data, SaveUpdate)
}

func validateForm(form *FormSchema, data map[string]any, mode SaveMode) map[string][]string {
	errs := map[string][]string{}
	for name, schema := range FlattenFields(form) {
		if !isDataField(schema) || schema.Hidden || !fieldVisibleForMode(schema, mode) {
			continue
		}
		value, present := data[name]
		label := schema.Label
		if label == "" {
			label = humanize(name)
		}
		for _, rule := range ParseRules(effectiveRules(schema)) {
			if msg := checkRule(value, present, rule, label); msg != "" {
				errs[name] = append(errs[name], msg)
			}
		}
		// nested validation (nestedform + repeater, incl. nested repeater)
		switch schema.Type {
		case "nestedform":
			for n, s := range schema.Form {
				key := name + "." + n
				v := nestedValue(value, n)
				if msg := validateOne(v, s, humanizeOr(n, s)); msg != "" {
					errs[key] = append(errs[key], msg)
				}
			}
		case "repeater":
			if arr, ok := value.([]any); ok {
				if schema.MinItems > 0 && len(arr) < schema.MinItems {
					errs[name] = append(errs[name], fmt.Sprintf("%s: минимум %d элементов.", label, schema.MinItems))
				}
				if schema.MaxItems > 0 && len(arr) > schema.MaxItems {
					errs[name] = append(errs[name], fmt.Sprintf("%s: максимум %d элементов.", label, schema.MaxItems))
				}
				for i := range arr {
					for n, s := range schema.Form {
						key := fmt.Sprintf("%s.%d.%s", name, i, n)
						v := nestedValue(arr[i], n)
						if msg := validateOne(v, s, humanizeOr(n, s)); msg != "" {
							errs[key] = append(errs[key], msg)
						}
					}
				}
			}
		}
	}
	return errs
}

// fieldVisibleForMode reports whether a field renders/validates/saves in the given mode.
func fieldVisibleForMode(schema FieldSchema, mode SaveMode) bool {
	if mode == SaveCreate {
		if schema.HiddenOnCreate || schema.UpdateOnly {
			return false
		}
	}
	if mode == SaveUpdate {
		if schema.HiddenOnUpdate || schema.CreateOnly {
			return false
		}
	}
	return true
}

// isDataField reports whether a field carries submittable/persistable data
// (not a read-only/disabled field and not a non-data `section`/`partial`).
func isDataField(schema FieldSchema) bool {
	return !schema.Readonly && !schema.ReadOnly && !schema.Disabled && schema.Type != "section" && schema.Type != "partial"
}

func effectiveRules(schema FieldSchema) string { return addRequiredRule(schema.Rules, schema.Required) }

type Rule struct {
	Name   string
	Params []string
}

func ParseRules(rules string) []Rule {
	if strings.TrimSpace(rules) == "" {
		return nil
	}
	var out []Rule
	for _, token := range strings.Split(rules, "|") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		name := token
		var params []string
		if i := strings.Index(token, ":"); i >= 0 {
			name = strings.ToLower(token[:i])
			params = splitParams(token[i+1:])
		} else {
			name = strings.ToLower(token)
		}
		out = append(out, Rule{Name: name, Params: params})
	}
	return out
}

func splitParams(arg string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, ch := range arg {
		switch {
		case ch == '"':
			inQuote = !inQuote
		case ch == ',' && !inQuote:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(ch)
		}
	}
	out = append(out, cur.String())
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

func checkRule(value any, present bool, rule Rule, label string) string {
	s := toString(value)

	switch rule.Name {
	case "required":
		if !present || isEmpty(value) {
			return label + " обязательно."
		}
		return ""
	case "nullable", "sometimes":
		return ""
	}

	if isEmpty(value) {
		return "" // optional empty passes remaining rules
	}

	switch rule.Name {
	case "string":
		if _, ok := value.(string); !ok {
			return label + " должно быть строкой."
		}
	case "numeric":
		if !isNumeric(s) {
			return label + " должно быть числом."
		}
	case "integer":
		if _, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err != nil {
			// accept "1.0"-free integers only
			if f, e := strconv.ParseFloat(s, 64); e != nil || f != float64(int64(f)) {
				return label + " должно быть целым числом."
			}
		}
	case "boolean":
		if !isBool(value) {
			return label + " должно быть булевым."
		}
	case "array":
		if _, ok := value.([]any); !ok {
			return label + " должно быть массивом."
		}
	case "email":
		if !emailRe.MatchString(s) {
			return label + " должно быть корректным email."
		}
	case "url":
		if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
			return label + " должно быть корректным URL."
		}
	case "max":
		if len(rule.Params) == 0 {
			return ""
		}
		if n, err := strconv.ParseFloat(rule.Params[0], 64); err == nil {
			if measureLength(value) > n {
				return fmt.Sprintf("%s не должно превышать %v.", label, n)
			}
		}
	case "min":
		if len(rule.Params) == 0 {
			return ""
		}
		if n, err := strconv.ParseFloat(rule.Params[0], 64); err == nil {
			if measureLength(value) < n {
				return fmt.Sprintf("%s должно быть не менее %v.", label, n)
			}
		}
	case "between":
		if len(rule.Params) >= 2 {
			a, _ := strconv.ParseFloat(rule.Params[0], 64)
			b, _ := strconv.ParseFloat(rule.Params[1], 64)
			l := measureLength(value)
			if l < a || l > b {
				return fmt.Sprintf("%s должно быть между %v и %v.", label, a, b)
			}
		}
	case "in":
		if !contains(rule.Params, s) {
			return label + " содержит недопустимое значение."
		}
	case "not_in":
		if contains(rule.Params, s) {
			return label + " содержит недопустимое значение."
		}
	case "regex":
		if len(rule.Params) >= 1 {
			if re, err := compileLaravelRegex(rule.Params[0]); err == nil && !re.MatchString(s) {
				return label + " не соответствует формату."
			}
		}
	}
	return ""
}

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func compileLaravelRegex(pattern string) (*regexp.Regexp, error) {
	// Laravel regex: regex:/pattern/flags
	if strings.HasPrefix(pattern, "/") {
		// strip trailing /flags
		rest := pattern[1:]
		if i := strings.LastIndex(rest, "/"); i >= 0 {
			body := rest[:i]
			flags := rest[i+1:]
			if strings.Contains(flags, "i") {
				body = "(?i)" + body
			}
			return regexp.Compile(body)
		}
	}
	return regexp.Compile(pattern)
}

func isEmpty(value any) bool {
	if value == nil {
		return true
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	}
	return false
}

func isNumeric(s string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return err == nil && strings.TrimSpace(s) != ""
}

func isBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return true
	case string:
		return v == "0" || v == "1" || v == "true" || v == "false"
	case int, int64, float64:
		return true
	}
	return false
}

func measureLength(value any) float64 {
	switch v := value.(type) {
	case string:
		return float64(len(v))
	case []any:
		return float64(len(v))
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func toString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return "0"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	default:
		return jsonString(v)
	}
}

func humanize(name string) string {
	name = strings.ReplaceAll(name, "_", " ")
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func validateOne(value any, schema FieldSchema, label string) string {
	if !isDataField(schema) || schema.Hidden {
		return ""
	}
	for _, rule := range ParseRules(effectiveRules(schema)) {
		if msg := checkRule(value, value != nil, rule, label); msg != "" {
			return msg
		}
	}
	return ""
}

func nestedValue(v any, key string) any {
	if m, ok := v.(map[string]any); ok {
		return m[key]
	}
	return nil
}

func humanizeOr(name string, schema FieldSchema) string {
	if schema.Label != "" {
		return schema.Label
	}
	return humanize(name)
}
