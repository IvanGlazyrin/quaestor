package laravelgo

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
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
// Database-backed rules (`unique`, `exists`) are no-ops here: use
// ValidateFormWithChecker on the server to evaluate them.
func ValidateForm(form *FormSchema, data map[string]any) map[string][]string {
	return validateForm(form, data, "")
}
func ValidateFormCreate(form *FormSchema, data map[string]any) map[string][]string {
	return validateForm(form, data, SaveCreate)
}
func ValidateFormUpdate(form *FormSchema, data map[string]any) map[string][]string {
	return validateForm(form, data, SaveUpdate)
}

// ValidateFormWithChecker applies the schema rules and evaluates the
// server-only rules (`unique`, `exists`) through checker. currentID is the id
// of the record being updated: `unique` ignores that row unless the rule names
// an explicit except id. A nil checker keeps the pure behavior - the
// server-only rules pass as no-ops. A database failure is returned as an
// error, never swallowed: the caller must answer 500 instead of accepting a
// value it could not check.
func ValidateFormWithChecker(ctx context.Context, form *FormSchema, data map[string]any, mode SaveMode, currentID any, checker ValueChecker) (map[string][]string, error) {
	return validateFormChecked(ctx, form, data, mode, currentID, checker)
}

func validateForm(form *FormSchema, data map[string]any, mode SaveMode) map[string][]string {
	errs, _ := validateFormChecked(context.Background(), form, data, mode, nil, nil)
	return errs
}

func validateFormChecked(ctx context.Context, form *FormSchema, data map[string]any, mode SaveMode, currentID any, checker ValueChecker) (map[string][]string, error) {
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
		var fallbackExcept any
		if mode == SaveUpdate {
			fallbackExcept = currentID
		}
		for _, rule := range ParseRules(effectiveRules(schema)) {
			if isServerOnlyRule(rule.Name) {
				// Optional empty values pass, like every other non-required
				// rule; a nil checker is the documented client-side no-op.
				if checker == nil || isEmpty(value) {
					continue
				}
				msg, err := checkValueRule(ctx, checker, rule, name, value, fallbackExcept, label)
				if err != nil {
					return nil, err
				}
				if msg != "" {
					errs[name] = append(errs[name], msg)
				}
				continue
			}
			if msg := checkRule(value, present, rule, label); msg != "" {
				errs[name] = append(errs[name], msg)
			}
		}
		// nested validation (nestedform + repeater, incl. nested repeater)
		switch schema.Type {
		case "nestedform":
			// A nested form is one child record: its own id is the fallback
			// except id of its unique rules.
			childID := nestedRecordID(value, nestedItemKey(schema))
			for n, s := range schema.Form {
				key := name + "." + n
				v := nestedValue(value, n)
				msg, err := validateOneChecked(ctx, checker, v, s, n, humanizeOr(n, s), childID)
				if err != nil {
					return nil, err
				}
				if msg != "" {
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
					childID := nestedRecordID(arr[i], nestedItemKey(schema))
					for n, s := range schema.Form {
						key := fmt.Sprintf("%s.%d.%s", name, i, n)
						v := nestedValue(arr[i], n)
						msg, err := validateOneChecked(ctx, checker, v, s, n, humanizeOr(n, s), childID)
						if err != nil {
							return nil, err
						}
						if msg != "" {
							errs[key] = append(errs[key], msg)
						}
					}
				}
			}
		}
	}
	return errs, nil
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
			arg := token[i+1:]
			if name == "regex" || name == "not_regex" {
				// The regex body (which may contain commas) is one parameter.
				params = []string{arg}
			} else {
				params = splitParams(arg)
			}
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
		if !isNumericValue(value) {
			return label + " должно быть числом."
		}
	case "integer":
		if !isIntegerValue(value) {
			return label + " должно быть целым числом."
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
		if !isHTTPURL(s) {
			return label + " должно быть корректным URL."
		}
	case "date":
		if !isDateString(s) {
			return label + " должно быть корректной датой."
		}
	case "max":
		if n, ok := numericParam(paramAt(rule, 0)); ok && measureLength(value) > n {
			return fmt.Sprintf("%s не должно превышать %v.", label, n)
		}
	case "min":
		if n, ok := numericParam(paramAt(rule, 0)); ok && measureLength(value) < n {
			return fmt.Sprintf("%s должно быть не менее %v.", label, n)
		}
	case "between":
		a, okA := numericParam(paramAt(rule, 0))
		b, okB := numericParam(paramAt(rule, 1))
		if okA && okB {
			l := measureLength(value)
			if l < a || l > b {
				return fmt.Sprintf("%s должно быть между %v и %v.", label, a, b)
			}
		}
	case "size":
		if n, ok := numericParam(paramAt(rule, 0)); ok && measureLength(value) != n {
			return fmt.Sprintf("%s должно быть размером %v.", label, n)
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
	case "not_regex":
		if len(rule.Params) >= 1 {
			if re, err := compileLaravelRegex(rule.Params[0]); err == nil && re.MatchString(s) {
				return label + " не соответствует формату."
			}
		}
	}
	return ""
}

// isServerOnlyRule reports whether the rule needs a database and therefore
// cannot be evaluated by the client engines (they document it as a no-op).
func isServerOnlyRule(name string) bool {
	return name == "unique" || name == "exists"
}

// checkValueRule evaluates a server-only rule through the ValueChecker
// capability. Supported grammar: `unique:table,column[,exceptId]` and
// `exists:table,column`; the column defaults to the field name. fallbackExcept
// is the id a `unique` rule without an explicit third parameter ignores: the
// record being updated on the top level, the child row's own id inside a
// nested widget. The table and column come from trusted YAML but are still
// whitelisted - an invalid identifier or an out-of-grammar parameter is a
// schema error returned as an error (500), never interpolated into SQL or
// silently dropped.
func checkValueRule(ctx context.Context, checker ValueChecker, rule Rule, field string, value any, fallbackExcept any, label string) (string, error) {
	if isStructuredValue(value) {
		// A JSON array/object cannot be bound as one parameter: without this
		// guard the driver error would surface as an opaque 500.
		return "", fmt.Errorf("rule %s: does not support array values", rule.Name)
	}
	table := paramAt(rule, 0)
	column := paramAt(rule, 1)
	if column == "" {
		column = field
	}
	if !IsValidIdentifier(table) || !IsValidIdentifier(column) {
		return "", fmt.Errorf("rule %s: invalid table or column %q.%q", rule.Name, table, column)
	}
	var exceptID any
	if rule.Name == "unique" {
		switch {
		case len(rule.Params) > 3:
			return "", fmt.Errorf("rule unique: too many parameters (%d), want unique:table,column[,exceptId]", len(rule.Params))
		case paramAt(rule, 2) != "" && !strings.EqualFold(paramAt(rule, 2), "NULL"):
			exceptID = paramAt(rule, 2)
		default:
			exceptID = fallbackExcept
		}
	} else if len(rule.Params) > 2 {
		return "", fmt.Errorf("rule exists: too many parameters (%d), want exists:table,column", len(rule.Params))
	}
	if s, ok := exceptID.(string); ok && s == "" {
		exceptID = nil
	}
	found, err := checker.ValueExists(ctx, table, column, value, exceptID)
	if err != nil {
		return "", fmt.Errorf("rule %s: %w", rule.Name, err)
	}
	switch {
	case rule.Name == "unique" && found:
		return label + " уже занято.", nil
	case rule.Name == "exists" && !found:
		return label + ": выбранное значение не существует.", nil
	}
	return "", nil
}

var (
	emailRe   = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	numericRe = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)
	integerRe = regexp.MustCompile(`^[+-]?\d+$`)
	dateRe    = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2})(?::(\d{2}))?)?$`)
)

func compileLaravelRegex(pattern string) (*regexp.Regexp, error) {
	// Laravel regex: regex:/pattern/flags
	body := pattern
	flags := ""
	if strings.HasPrefix(pattern, "/") {
		rest := pattern[1:]
		if i := strings.LastIndex(rest, "/"); i >= 0 {
			body = rest[:i]
			flags = rest[i+1:]
		}
	}
	var prefix strings.Builder
	for _, f := range flags {
		switch f {
		case 'i':
			prefix.WriteString("(?i)")
		case 'm':
			prefix.WriteString("(?m)")
		case 's':
			prefix.WriteString("(?s)")
		}
	}
	return regexp.Compile(prefix.String() + body)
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

// isStructuredValue reports JSON structured values (arrays and objects):
// unique/exists compare a single column value and cannot bind them.
func isStructuredValue(value any) bool {
	switch value.(type) {
	case []any, map[string]any:
		return true
	}
	return false
}

func isNumericValue(value any) bool {
	switch v := value.(type) {
	case string:
		return numericRe.MatchString(strings.TrimSpace(v))
	case float64:
		return !math.IsNaN(v) && !math.IsInf(v, 0)
	case int, int64:
		return true
	}
	return false
}

func isIntegerValue(value any) bool {
	switch v := value.(type) {
	case string:
		return integerRe.MatchString(strings.TrimSpace(v))
	case float64:
		return !math.IsNaN(v) && !math.IsInf(v, 0) && v == math.Trunc(v)
	case int, int64:
		return true
	}
	return false
}

func isBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return true
	case string:
		return v == "0" || v == "1"
	case int:
		return v == 0 || v == 1
	case int64:
		return v == 0 || v == 1
	case float64:
		return v == 0 || v == 1
	}
	return false
}

func isLeapYear(year int) bool {
	return (year%4 == 0 && year%100 != 0) || year%400 == 0
}

func isDateString(s string) bool {
	m := dateRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return false
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, minute, second := 0, 0, 0
	if m[4] != "" {
		hour, _ = strconv.Atoi(m[4])
	}
	if m[5] != "" {
		minute, _ = strconv.Atoi(m[5])
	}
	if m[6] != "" {
		second, _ = strconv.Atoi(m[6])
	}
	if month < 1 || month > 12 || hour > 23 || minute > 59 || second > 59 {
		return false
	}
	days := [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	lastDay := days[month-1]
	if month == 2 && isLeapYear(year) {
		lastDay = 29
	}
	return day >= 1 && day <= lastDay
}

func isHTTPURL(s string) bool {
	s = strings.TrimSpace(s)
	// Internal whitespace never belongs in a URL (parsers silently strip or
	// encode it, hiding typos).
	if s == "" || strings.ContainsAny(s, " \t\r\n\v\f") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if u.Hostname() == "" {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}

// paramAt returns the i-th rule parameter, or "" when it is missing.
func paramAt(rule Rule, i int) string {
	if i < len(rule.Params) {
		return rule.Params[i]
	}
	return ""
}

// numericParam parses a rule parameter with the same strict decimal grammar
// as the numeric value rule; hex, Infinity and NaN are no-ops.
func numericParam(param string) (float64, bool) {
	s := strings.TrimSpace(param)
	if !numericRe.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func measureLength(value any) float64 {
	switch v := value.(type) {
	case string:
		return float64(utf8.RuneCountInString(v))
	case []any:
		return float64(len(v))
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case bool:
		if v {
			return 1
		}
		return 0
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
		if !math.IsNaN(v) && !math.IsInf(v, 0) && v == math.Trunc(v) && math.Abs(v) <= 9.007199254740992e15 {
			return strconv.FormatInt(int64(v), 10)
		}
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

// validateOneChecked validates one child field of a nested widget: the scalar
// rules report their first failure, and the server-only rules run through the
// checker with except as the fallback id for `unique`. A nil checker keeps the
// pure behavior (the database rules pass as no-ops).
func validateOneChecked(ctx context.Context, checker ValueChecker, value any, schema FieldSchema, field, label string, except any) (string, error) {
	if !isDataField(schema) || schema.Hidden {
		return "", nil
	}
	for _, rule := range ParseRules(effectiveRules(schema)) {
		if isServerOnlyRule(rule.Name) {
			if checker == nil || isEmpty(value) {
				continue
			}
			msg, err := checkValueRule(ctx, checker, rule, field, value, except, label)
			if err != nil {
				return "", err
			}
			if msg != "" {
				return msg, nil
			}
			continue
		}
		if msg := checkRule(value, value != nil, rule, label); msg != "" {
			return msg, nil
		}
	}
	return "", nil
}

// nestedItemKey is the row key that holds a child row's id: the widget's
// `props.itemKey` when configured, `id` otherwise.
func nestedItemKey(schema FieldSchema) string {
	if key, ok := schema.Props["itemKey"].(string); ok && strings.TrimSpace(key) != "" {
		return strings.TrimSpace(key)
	}
	return "id"
}

// nestedRecordID returns the scalar id of one nested row under key, or nil
// when the row has none - `unique` then excludes nothing, exactly like a
// top-level field without a current record.
func nestedRecordID(row any, key string) any {
	m, ok := row.(map[string]any)
	if !ok {
		return nil
	}
	switch v := m[key].(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return v
	case float64, int, int64:
		return v
	}
	return nil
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
