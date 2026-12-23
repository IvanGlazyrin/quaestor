//! Schema-driven form validation for the shared rule subset.
//!
//! Resource YAML declares Laravel-style rule strings per field
//! (`required|max:255|email`). This module parses them and evaluates the
//! guaranteed subset documented in `spec/rule-vectors.md` - the same contract
//! the TS, Go and PHP engines implement - plus the database-backed `unique` and
//! `exists` rules on Laravel's query builder.
//!
//! Unknown rules pass, as they do in the other adapters: the subset is a
//! guarantee, not a closed list.

use std::collections::BTreeMap;
use std::sync::LazyLock;

use laravel::db::{Connection, col};
use laravel::validation::regex::{Regex, RegexBuilder};
use serde_json::{Map, Value};

use crate::form::{
    SaveMode, bind_value, effective_rules, flatten_fields, is_data_field, is_hidden, item_limit,
    nested_fields, visible_in,
};
use crate::schema::{FieldSchema, FormSchema, is_valid_identifier};

/// A JSON number as the rule engines define it: optional sign, digits with an
/// optional fraction, and an optional exponent. Hex, `Infinity` and `NaN` are
/// not numbers.
static NUMERIC: LazyLock<Regex> = LazyLock::new(|| {
    Regex::new(r"^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$")
        .expect("numeric regex")
});
static INTEGER: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"^[+-]?[0-9]+$").expect("integer regex"));
static EMAIL: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"^[^\s@]+@[^\s@]+\.[^\s@]+$").expect("email regex"));
static DATE: LazyLock<Regex> = LazyLock::new(|| {
    Regex::new(r"^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:[T ]([0-9]{2}):([0-9]{2})(?::([0-9]{2}))?)?$")
        .expect("date regex")
});

/// One parsed rule: `max:255` is name `max` with parameter `255`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Rule {
    /// Lowercased rule name.
    pub name: String,
    /// Parameters after the colon, split on commas (quotes protect commas).
    pub params: Vec<String>,
}

/// Parse a pipe-separated Laravel rule string.
///
/// `regex`/`not_regex` keep everything after the colon as one parameter, since
/// a pattern may contain commas.
#[must_use]
pub fn parse_rules(rules: &str) -> Vec<Rule> {
    let mut out = Vec::new();
    for token in rules.split('|') {
        let token = token.trim();
        if token.is_empty() {
            continue;
        }
        let (name, arg) = match token.split_once(':') {
            Some((name, arg)) => (name.trim().to_ascii_lowercase(), Some(arg)),
            None => (token.to_ascii_lowercase(), None),
        };
        let params = match arg {
            None => Vec::new(),
            Some(arg) if name == "regex" || name == "not_regex" => vec![arg.to_owned()],
            Some(arg) => split_params(arg),
        };
        out.push(Rule { name, params });
    }
    out
}

fn split_params(arg: &str) -> Vec<String> {
    let mut out = Vec::new();
    let mut current = String::new();
    let mut quoted = false;
    for ch in arg.chars() {
        match ch {
            '"' => quoted = !quoted,
            ',' if !quoted => out.push(std::mem::take(&mut current)),
            _ => current.push(ch),
        }
    }
    out.push(current);
    out.into_iter()
        .map(|param| param.trim().to_owned())
        .collect()
}

/// Validate one value against a rule string, with the field present.
///
/// This is the vector-level entry point: it returns the messages of every
/// failing rule (empty when the value is valid) and is what
/// `spec/rule-vectors.json` is checked against.
#[must_use]
pub fn validate_value(rules: &str, value: &Value, label: &str) -> Vec<String> {
    parse_rules(rules)
        .iter()
        .filter_map(|rule| check_rule(value, true, rule, label))
        .collect()
}

/// Validate a whole submitted form against a resource's form schema.
///
/// Only data fields that are not hidden and are visible in `mode` are
/// validated. `current_id` lets `unique` ignore the record being updated
/// (nested rows use their own id instead), and `connection` evaluates
/// `unique`/`exists` (without one they are skipped, as in the client engine).
pub async fn validate_form(
    form: Option<&FormSchema>,
    data: &Map<String, Value>,
    mode: SaveMode,
    current_id: Option<i64>,
    connection: Option<&Connection>,
) -> laravel::Result<BTreeMap<String, Vec<String>>> {
    let mut errors: BTreeMap<String, Vec<String>> = BTreeMap::new();

    for (name, field) in flatten_fields(form) {
        if !is_data_field(&field) || is_hidden(&field) || !visible_in(&field, mode) {
            continue;
        }
        let present = data.contains_key(&name);
        let value = data.get(&name).cloned().unwrap_or(Value::Null);
        let label = field
            .label
            .clone()
            .filter(|label| !label.is_empty())
            .unwrap_or_else(|| humanize(&name));

        for rule in parse_rules(&effective_rules(&field)) {
            match rule.name.as_str() {
                "unique" | "exists" => {
                    if is_empty(&value) {
                        continue;
                    }
                    let Some(connection) = connection else {
                        continue;
                    };
                    let fallback_except = if mode == SaveMode::Update {
                        current_id.map(Value::from)
                    } else {
                        None
                    };
                    if let Some(message) = check_database_rule(
                        connection,
                        &rule,
                        &name,
                        &value,
                        fallback_except,
                        &label,
                    )
                    .await?
                    {
                        errors.entry(name.clone()).or_default().push(message);
                    }
                }
                _ => {
                    if let Some(message) = check_rule(&value, present, &rule, &label) {
                        errors.entry(name.clone()).or_default().push(message);
                    }
                }
            }
        }

        validate_nested(&name, &field, &value, &label, connection, &mut errors).await?;
    }

    Ok(errors)
}

/// Validate the child fields of a `nestedform` or `repeater`, keyed
/// `field.child` and `field.index.child` like the Go adapter.
///
/// Only one level is walked: a nested field's own `form` children are not
/// validated further. Each child row is a record of its own, so its
/// database-backed `unique` rules exclude the row's own id (from `id`, or the
/// widget's `props.itemKey`), never the parent's.
async fn validate_nested(
    name: &str,
    field: &FieldSchema,
    value: &Value,
    label: &str,
    connection: Option<&Connection>,
    errors: &mut BTreeMap<String, Vec<String>>,
) -> laravel::Result<()> {
    match field.field_type.as_str() {
        "nestedform" => {
            let item_key = nested_item_key(field);
            let row_id = row_id(value, &item_key);
            for (child_name, child) in nested_fields(field) {
                let child_value = object_get(value, &child_name);
                if let Some(message) = validate_one_checked(
                    connection,
                    &child_value,
                    &child,
                    &child_name,
                    &nested_label(&child_name, &child),
                    row_id.clone(),
                )
                .await?
                {
                    errors
                        .entry(format!("{name}.{child_name}"))
                        .or_default()
                        .push(message);
                }
            }
        }
        "repeater" => {
            let Some(items) = value.as_array() else {
                return Ok(());
            };
            if let Some(min) = item_limit(field, "minItems")
                && items.len() < min
            {
                errors
                    .entry(name.to_owned())
                    .or_default()
                    .push(format!("{label}: минимум {min} элементов."));
            }
            if let Some(max) = item_limit(field, "maxItems")
                && items.len() > max
            {
                errors
                    .entry(name.to_owned())
                    .or_default()
                    .push(format!("{label}: максимум {max} элементов."));
            }
            let item_key = nested_item_key(field);
            for (index, item) in items.iter().enumerate() {
                let row_id = row_id(item, &item_key);
                for (child_name, child) in nested_fields(field) {
                    let child_value = object_get(item, &child_name);
                    if let Some(message) = validate_one_checked(
                        connection,
                        &child_value,
                        &child,
                        &child_name,
                        &nested_label(&child_name, &child),
                        row_id.clone(),
                    )
                    .await?
                    {
                        errors
                            .entry(format!("{name}.{index}.{child_name}"))
                            .or_default()
                            .push(message);
                    }
                }
            }
        }
        _ => {}
    }
    Ok(())
}

/// The child row key holding its id: the widget's `props.itemKey` when
/// configured, `id` otherwise.
fn nested_item_key(field: &FieldSchema) -> String {
    field
        .extra
        .get("props")
        .and_then(|props| props.get("itemKey"))
        .and_then(Value::as_str)
        .map(str::trim)
        .filter(|key| !key.is_empty())
        .unwrap_or("id")
        .to_owned()
}

/// The scalar id of one nested row under `key`, or `None` when the row has
/// none - `unique` then excludes nothing, like a top-level field without a
/// current record.
fn row_id(row: &Value, key: &str) -> Option<Value> {
    match row.as_object()?.get(key)? {
        Value::String(text) if text.trim().is_empty() => None,
        id @ (Value::String(_) | Value::Number(_)) => Some(id.clone()),
        _ => None,
    }
}

/// One nested value: a child key of an object, or `null`.
fn object_get(value: &Value, key: &str) -> Value {
    value
        .as_object()
        .and_then(|object| object.get(key))
        .cloned()
        .unwrap_or(Value::Null)
}

fn nested_label(name: &str, field: &FieldSchema) -> String {
    field
        .label
        .clone()
        .filter(|label| !label.is_empty())
        .unwrap_or_else(|| humanize(name))
}

/// The first rule failure of one nested field, like the Go adapter's
/// `validateOneChecked`: non-data and hidden fields are skipped, only the
/// first message is reported, and database-backed rules run through
/// `connection` with `fallback_except` as the default `unique` except id.
async fn validate_one_checked(
    connection: Option<&Connection>,
    value: &Value,
    field: &FieldSchema,
    field_name: &str,
    label: &str,
    fallback_except: Option<Value>,
) -> laravel::Result<Option<String>> {
    if !is_data_field(field) || is_hidden(field) {
        return Ok(None);
    }
    let present = !value.is_null();
    for rule in parse_rules(&effective_rules(field)) {
        match rule.name.as_str() {
            "unique" | "exists" => {
                let Some(connection) = connection else {
                    continue;
                };
                if is_empty(value) {
                    continue;
                }
                if let Some(message) = check_database_rule(
                    connection,
                    &rule,
                    field_name,
                    value,
                    fallback_except.clone(),
                    label,
                )
                .await?
                {
                    return Ok(Some(message));
                }
            }
            _ => {
                if let Some(message) = check_rule(value, present, &rule, label) {
                    return Ok(Some(message));
                }
            }
        }
    }
    Ok(None)
}

fn check_rule(value: &Value, present: bool, rule: &Rule, label: &str) -> Option<String> {
    match rule.name.as_str() {
        "required" => {
            return (!present || is_empty(value)).then(|| format!("{label} обязательно."));
        }
        "nullable" | "sometimes" => return None,
        _ => {}
    }

    // Optional empty values pass every other rule.
    if is_empty(value) {
        return None;
    }

    match rule.name.as_str() {
        "string" => {
            (!matches!(value, Value::String(_))).then(|| format!("{label} должно быть строкой."))
        }
        "numeric" => (!is_numeric(value)).then(|| format!("{label} должно быть числом.")),
        "integer" => (!is_integer(value)).then(|| format!("{label} должно быть целым числом.")),
        "boolean" => (!is_boolean(value)).then(|| format!("{label} должно быть булевым.")),
        "array" => (!value.is_array()).then(|| format!("{label} должно быть массивом.")),
        "email" => (!EMAIL.is_match(&to_text(value)))
            .then(|| format!("{label} должно быть корректным email.")),
        "url" => {
            (!is_http_url(&to_text(value))).then(|| format!("{label} должно быть корректным URL."))
        }
        "date" => {
            (!is_date(&to_text(value))).then(|| format!("{label} должно быть корректной датой."))
        }
        "max" => numeric_param(rule, 0).and_then(|max| {
            (measure_length(value) > max).then(|| format!("{label} не должно превышать {max}."))
        }),
        "min" => numeric_param(rule, 0).and_then(|min| {
            (measure_length(value) < min).then(|| format!("{label} должно быть не менее {min}."))
        }),
        "between" => {
            let (min, max) = (numeric_param(rule, 0)?, numeric_param(rule, 1)?);
            let length = measure_length(value);
            (length < min || length > max)
                .then(|| format!("{label} должно быть между {min} и {max}."))
        }
        "size" => numeric_param(rule, 0).and_then(|size| {
            (measure_length(value) != size).then(|| format!("{label} должно быть размером {size}."))
        }),
        "in" => (!rule.params.iter().any(|param| *param == to_text(value)))
            .then(|| format!("{label} содержит недопустимое значение.")),
        "not_in" => rule
            .params
            .iter()
            .any(|param| *param == to_text(value))
            .then(|| format!("{label} содержит недопустимое значение.")),
        "regex" => match compile_laravel_regex(param(rule, 0)) {
            Some(regex) if !regex.is_match(&to_text(value)) => {
                Some(format!("{label} не соответствует формату."))
            }
            _ => None,
        },
        "not_regex" => match compile_laravel_regex(param(rule, 0)) {
            Some(regex) if regex.is_match(&to_text(value)) => {
                Some(format!("{label} не соответствует формату."))
            }
            _ => None,
        },
        _ => None,
    }
}

async fn check_database_rule(
    connection: &Connection,
    rule: &Rule,
    field: &str,
    value: &Value,
    fallback_except: Option<Value>,
    label: &str,
) -> laravel::Result<Option<String>> {
    if value.is_array() || value.is_object() {
        return Err(laravel::abort_with(
            500,
            format!("rule {}: does not support array values", rule.name),
        ));
    }

    let table = param(rule, 0);
    let column = {
        let column = param(rule, 1);
        if column.is_empty() { field } else { column }
    };
    if !is_valid_identifier(table) || !is_valid_identifier(column) {
        return Err(laravel::abort_with(
            500,
            format!(
                "rule {}: invalid table or column `{table}`.`{column}`",
                rule.name
            ),
        ));
    }

    let mut query = connection
        .table(table)
        .filter(col(column).eq(bind_value(value)));

    if rule.name == "unique" {
        if rule.params.len() > 3 {
            return Err(laravel::abort_with(
                500,
                format!(
                    "rule unique: too many parameters ({}), want unique:table,column[,exceptId]",
                    rule.params.len()
                ),
            ));
        }
        let explicit = rule
            .params
            .get(2)
            .filter(|raw| !raw.is_empty() && !raw.eq_ignore_ascii_case("NULL"))
            .map(|raw| Value::String(raw.clone()));
        if let Some(except) = explicit.or(fallback_except) {
            query = query.filter(col("id").ne(bind_value(&except)));
        }
    } else if rule.params.len() > 2 {
        return Err(laravel::abort_with(
            500,
            format!(
                "rule exists: too many parameters ({}), want exists:table,column",
                rule.params.len()
            ),
        ));
    }

    let found = query.exists().await?;
    Ok(match rule.name.as_str() {
        "unique" if found => Some(format!("{label} уже занято.")),
        "exists" if !found => Some(format!("{label}: выбранное значение не существует.")),
        _ => None,
    })
}

fn param(rule: &Rule, index: usize) -> &str {
    rule.params.get(index).map(String::as_str).unwrap_or("")
}

/// A numeric rule parameter, or `None` when missing or not a strict decimal
/// number (hex, `Infinity` and `NaN` make the rule a no-op).
fn numeric_param(rule: &Rule, index: usize) -> Option<f64> {
    let raw = param(rule, index).trim();
    if !NUMERIC.is_match(raw) {
        return None;
    }
    let number: f64 = raw.parse().ok()?;
    number.is_finite().then_some(number)
}

fn humanize(name: &str) -> String {
    let name = name.replace('_', " ");
    let mut chars = name.chars();
    match chars.next() {
        Some(first) => first.to_uppercase().collect::<String>() + chars.as_str(),
        None => name,
    }
}

fn is_empty(value: &Value) -> bool {
    match value {
        Value::Null => true,
        Value::String(text) => text.trim().is_empty(),
        Value::Array(items) => items.is_empty(),
        _ => false,
    }
}

fn is_numeric(value: &Value) -> bool {
    match value {
        Value::Number(_) => true,
        Value::String(text) => NUMERIC.is_match(text.trim()),
        _ => false,
    }
}

fn is_integer(value: &Value) -> bool {
    match value {
        Value::Number(number) => {
            number.is_i64()
                || number.is_u64()
                || number.as_f64().is_some_and(|float| float.fract() == 0.0)
        }
        Value::String(text) => INTEGER.is_match(text.trim()),
        _ => false,
    }
}

fn is_boolean(value: &Value) -> bool {
    match value {
        Value::Bool(_) => true,
        Value::String(text) => text == "0" || text == "1",
        Value::Number(number) => number
            .as_f64()
            .is_some_and(|float| float == 0.0 || float == 1.0),
        _ => false,
    }
}

/// The scalar-to-string conversion `in`, `regex` and `email` compare against:
/// `null` is `""`, booleans are `1`/`0`, numbers their shortest decimal form.
fn to_text(value: &Value) -> String {
    match value {
        Value::Null => String::new(),
        Value::Bool(true) => "1".to_owned(),
        Value::Bool(false) => "0".to_owned(),
        Value::String(text) => text.clone(),
        Value::Number(number) => {
            if let Some(int) = number.as_i64() {
                int.to_string()
            } else if let Some(uint) = number.as_u64() {
                uint.to_string()
            } else {
                let float = number.as_f64().unwrap_or_default();
                if float.is_finite()
                    && float.fract() == 0.0
                    && float.abs() <= 9_007_199_254_740_992.0
                {
                    format!("{}", float as i64)
                } else {
                    format!("{float}")
                }
            }
        }
        other => other.to_string(),
    }
}

/// The length `max`/`min`/`between`/`size` compare: Unicode code points for
/// strings, item count for lists, the number itself for numbers, `1`/`0` for
/// booleans, and `0` for null and objects.
fn measure_length(value: &Value) -> f64 {
    match value {
        Value::String(text) => text.chars().count() as f64,
        Value::Array(items) => items.len() as f64,
        Value::Bool(true) => 1.0,
        Value::Bool(false) => 0.0,
        Value::Number(number) => number.as_f64().unwrap_or(0.0),
        _ => 0.0,
    }
}

fn is_http_url(raw: &str) -> bool {
    let candidate = raw.trim();
    if candidate.is_empty() || candidate.chars().any(|ch| ch.is_ascii_whitespace()) {
        return false;
    }
    let Some((scheme, rest)) = candidate.split_once("://") else {
        return false;
    };
    if !scheme.eq_ignore_ascii_case("http") && !scheme.eq_ignore_ascii_case("https") {
        return false;
    }

    let authority = rest.split(['/', '?', '#']).next().unwrap_or("");
    let host_port = authority
        .rsplit_once('@')
        .map_or(authority, |(_, host)| host);
    if host_port.is_empty() {
        return false;
    }

    let (host, port) = if let Some(stripped) = host_port.strip_prefix('[') {
        let Some((host, tail)) = stripped.split_once(']') else {
            return false;
        };
        (host, tail.strip_prefix(':'))
    } else {
        match host_port.rsplit_once(':') {
            Some((host, port)) => (host, Some(port)),
            None => (host_port, None),
        }
    };
    if host.is_empty() {
        return false;
    }
    match port {
        Some(port) if !port.is_empty() => {
            matches!(port.parse::<u32>(), Ok(port) if (1..=65535).contains(&port))
        }
        Some(_) | None => true,
    }
}

fn is_date(raw: &str) -> bool {
    let Some(captures) = DATE.captures(raw.trim()) else {
        return false;
    };
    let number = |index: usize| {
        captures
            .get(index)
            .map_or(0, |capture| capture.as_str().parse::<i32>().unwrap_or(0))
    };
    let (year, month, day) = (number(1), number(2), number(3));
    let (hour, minute, second) = (number(4), number(5), number(6));
    if !(1..=12).contains(&month) || hour > 23 || minute > 59 || second > 59 {
        return false;
    }
    let leap = (year % 4 == 0 && year % 100 != 0) || year % 400 == 0;
    let days = [
        31,
        if leap { 29 } else { 28 },
        31,
        30,
        31,
        30,
        31,
        31,
        30,
        31,
        30,
        31,
    ];
    (1..=days[month as usize - 1]).contains(&day)
}

/// Compile a Laravel regex (`/body/flags` or a bare body).
///
/// Only `i`, `m` and `s` are honored; other flags are dropped, never an error.
/// `\d`, `\w` and `\s` are rewritten to ASCII classes, because the engines all
/// agree on ASCII semantics while the Rust regex crate is Unicode by default.
/// An invalid pattern returns `None` and the rule passes, as in every engine.
fn compile_laravel_regex(pattern: &str) -> Option<Regex> {
    let (body, flags) = match pattern.strip_prefix('/') {
        Some(rest) => match rest.rfind('/') {
            Some(index) => (&rest[..index], &rest[index + 1..]),
            None => (pattern, ""),
        },
        None => (pattern, ""),
    };

    let mut builder = RegexBuilder::new(&ascii_escapes(body));
    builder
        .case_insensitive(flags.contains('i'))
        .multi_line(flags.contains('m'))
        .dot_matches_new_line(flags.contains('s'));
    builder.build().ok()
}

/// Rewrite `\d`, `\w`, `\s` to ASCII character classes, keeping every other
/// escape and the rest of the pattern untouched (inside a class, the class body
/// is used instead of a nested class).
fn ascii_escapes(pattern: &str) -> String {
    let mut out = String::with_capacity(pattern.len());
    let mut in_class = false;
    let mut chars = pattern.chars();
    while let Some(ch) = chars.next() {
        match ch {
            '\\' => {
                let Some(next) = chars.next() else {
                    out.push('\\');
                    break;
                };
                match (next, in_class) {
                    ('d', true) => out.push_str("0-9"),
                    ('d', false) => out.push_str("[0-9]"),
                    ('w', true) => out.push_str("0-9A-Za-z_"),
                    ('w', false) => out.push_str("[0-9A-Za-z_]"),
                    ('s', true) => out.push_str(" \\t\\n\\r\\x0B\\x0C"),
                    ('s', false) => out.push_str("[ \\t\\n\\r\\x0B\\x0C]"),
                    (other, _) => {
                        out.push('\\');
                        out.push(other);
                    }
                }
            }
            '[' => {
                in_class = true;
                out.push(ch);
            }
            ']' => {
                in_class = false;
                out.push(ch);
            }
            _ => out.push(ch),
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::schema::Resource;

    #[test]
    fn parses_pipe_strings_and_params() {
        let rules = parse_rules("required|max:255|in:\"a,b\",c|regex:/^a,b$/i");
        assert_eq!(
            rules,
            vec![
                Rule {
                    name: "required".into(),
                    params: vec![]
                },
                Rule {
                    name: "max".into(),
                    params: vec!["255".into()]
                },
                Rule {
                    name: "in".into(),
                    params: vec!["a,b".into(), "c".into()]
                },
                Rule {
                    name: "regex".into(),
                    params: vec!["/^a,b$/i".into()]
                },
            ]
        );
        assert_eq!(
            parse_rules(" Max : 5 "),
            vec![Rule {
                name: "max".into(),
                params: vec!["5".into()]
            }]
        );
    }

    #[test]
    fn required_and_optional_empties() {
        assert_eq!(
            validate_value("required", &Value::Null, "F"),
            ["F обязательно."]
        );
        assert!(validate_value("required", &Value::from(0), "F").is_empty());
        assert!(validate_value("nullable|email", &Value::Null, "F").is_empty());
        assert!(!validate_value("nullable|email", &Value::from("nope"), "F").is_empty());
        assert!(validate_value("unknown_rule", &Value::from("x"), "F").is_empty());
    }

    #[test]
    fn scalar_rules_follow_the_contract() {
        assert!(validate_value("string", &Value::from(1), "F").len() == 1);
        assert!(validate_value("numeric", &Value::from(" 1.5e2 "), "F").is_empty());
        assert!(validate_value("numeric", &Value::from("0x10"), "F").len() == 1);
        assert!(validate_value("integer", &Value::from(42.0), "F").is_empty());
        assert!(validate_value("integer", &Value::from("42.0"), "F").len() == 1);
        assert!(validate_value("boolean", &Value::from("1"), "F").is_empty());
        assert!(validate_value("boolean", &Value::from("true"), "F").len() == 1);
        assert!(validate_value("array", &serde_json::json!([1]), "F").is_empty());
    }

    #[test]
    fn length_rules_count_code_points_and_ignore_bad_params() {
        assert!(validate_value("max:2", &Value::from("😀😀"), "F").is_empty());
        assert!(validate_value("max:1", &Value::from("ab"), "F").len() == 1);
        assert!(validate_value("min:2", &serde_json::json!([1]), "F").len() == 1);
        assert!(validate_value("between:1,2", &Value::from(3), "F").len() == 1);
        assert!(validate_value("size:2", &Value::from("ab"), "F").is_empty());
        assert!(
            validate_value("max:0x10", &Value::from("abcdefghijklmnopq"), "F").is_empty(),
            "a non-decimal parameter is a no-op"
        );
    }

    #[test]
    fn url_and_date_subset() {
        assert!(validate_value("url", &Value::from("https://пример.рф"), "F").is_empty());
        assert!(validate_value("url", &Value::from("https://example.com:99999"), "F").len() == 1);
        assert!(validate_value("url", &Value::from("ftp://example.com"), "F").len() == 1);
        assert!(validate_value("date", &Value::from("2024-02-29"), "F").is_empty());
        assert!(validate_value("date", &Value::from("2023-02-29"), "F").len() == 1);
    }

    #[tokio::test]
    async fn validates_form_fields_and_skips_readonly_and_hidden() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: todos
table: todos
label: Todos
form:
  fields:
    title: { type: text, rules: "required|max:5" }
    done: { type: switch }
    slug: { type: text, readonly: true, rules: "required" }
    secret: { type: text, hidden: true, rules: "required" }
    updated_only: { type: text, rules: "required", updateOnly: true }
"#,
        )
        .unwrap();
        let data = serde_json::json!({ "title": "toolong" })
            .as_object()
            .unwrap()
            .clone();
        let errors = validate_form(resource.form.as_ref(), &data, SaveMode::Create, None, None)
            .await
            .unwrap();
        assert_eq!(errors["title"], ["Title не должно превышать 5."]);
        assert!(
            !errors.contains_key("slug"),
            "readonly fields are not validated"
        );
        assert!(
            !errors.contains_key("secret"),
            "hidden fields are not validated"
        );
        assert!(
            !errors.contains_key("updated_only"),
            "updateOnly fields are skipped on create"
        );

        let errors = validate_form(
            resource.form.as_ref(),
            &Map::new(),
            SaveMode::Update,
            None,
            None,
        )
        .await
        .unwrap();
        assert!(errors.contains_key("title"));
        assert!(errors.contains_key("updated_only"));
    }

    #[tokio::test]
    async fn validates_nested_form_and_repeater_children() {
        let form: FormSchema = serde_yaml_ng::from_str(
            r#"
fields:
  profile:
    type: nestedform
    form:
      bio: { type: text, rules: "required|max:5" }
      age: { type: number, rules: "integer" }
      secret: { type: text, hidden: true, rules: "required" }
  items:
    type: repeater
    minItems: 1
    maxItems: 2
    form:
      qty: { type: number, rules: "required|integer" }
"#,
        )
        .unwrap();
        let data = |value: Value| value.as_object().unwrap().clone();

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({
                "profile": { "bio": "toolong" },
                "items": [{ "qty": "" }],
            })),
            SaveMode::Create,
            None,
            None,
        )
        .await
        .unwrap();
        assert_eq!(errors["profile.bio"], ["Bio не должно превышать 5."]);
        assert_eq!(errors["items.0.qty"], ["Qty обязательно."]);
        assert!(
            !errors.contains_key("profile.secret"),
            "hidden nested fields are not validated"
        );

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({
                "profile": { "bio": "ok", "age": "x" },
                "items": [{}, {}, {}],
            })),
            SaveMode::Create,
            None,
            None,
        )
        .await
        .unwrap();
        assert_eq!(errors["profile.age"], ["Age должно быть целым числом."]);
        assert_eq!(errors["items"], ["Items: максимум 2 элементов."]);
        assert_eq!(errors["items.1.qty"], ["Qty обязательно."]);

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({ "profile": { "bio": "ok" }, "items": [] })),
            SaveMode::Create,
            None,
            None,
        )
        .await
        .unwrap();
        assert_eq!(errors["items"], ["Items: минимум 1 элементов."]);
    }

    #[tokio::test]
    async fn nested_database_rules_use_the_child_row_id() {
        use laravel::config::database::{ConnectionConfig, Database};
        use laravel::db::DatabaseManager;

        let connection = DatabaseManager::new(&Database::default(), "/tmp")
            .connect(ConnectionConfig::new("sqlite::memory:"))
            .unwrap();
        connection
            .query("CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT)")
            .statement()
            .await
            .unwrap();
        for (id, name) in [(1, "rust"), (2, "go")] {
            connection
                .query("INSERT INTO tags (id, name) VALUES (?, ?)")
                .bind(id)
                .bind(name)
                .insert()
                .await
                .unwrap();
        }

        let form: FormSchema = serde_yaml_ng::from_str(
            r#"
fields:
  items:
    type: repeater
    form:
      name: { type: text, rules: "unique:tags,name" }
      tag_id: { type: number, rules: "exists:tags,id" }
  profile:
    type: nestedform
    form:
      name: { type: text, rules: "unique:tags,name" }
"#,
        )
        .unwrap();
        let data = |value: Value| value.as_object().unwrap().clone();

        // A child row carrying its own id updates that row, even on create:
        // its unchanged name is not a duplicate of itself.
        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({
                "items": [{ "id": 1, "name": "rust", "tag_id": 1 }],
                "profile": { "id": 1, "name": "rust" },
            })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap();
        assert!(
            errors.is_empty(),
            "child rows rejected as duplicates: {errors:?}"
        );

        // Another row id cannot take the stored name.
        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({
                "items": [{ "id": 2, "name": "rust" }],
            })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap();
        assert_eq!(errors["items.0.name"], ["Name уже занято."]);

        // Without a row id nothing is excluded, and exists checks the value.
        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({
                "items": [{ "name": "rust", "tag_id": 999 }],
            })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap();
        assert_eq!(errors["items.0.name"], ["Name уже занято."]);
        assert_eq!(
            errors["items.0.tag_id"],
            ["Tag id: выбранное значение не существует."]
        );
    }

    #[tokio::test]
    async fn database_rules_check_the_table_and_ignore_the_current_record() {
        use laravel::config::database::{ConnectionConfig, Database};
        use laravel::db::DatabaseManager;

        let connection = DatabaseManager::new(&Database::default(), "/tmp")
            .connect(ConnectionConfig::new("sqlite::memory:"))
            .unwrap();
        connection
            .query("CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT)")
            .statement()
            .await
            .unwrap();
        connection
            .query("INSERT INTO tags (id, name) VALUES (?, ?)")
            .bind(1)
            .bind("rust")
            .insert()
            .await
            .unwrap();
        connection
            .query("INSERT INTO tags (id, name) VALUES (?, ?)")
            .bind(2)
            .bind("go")
            .insert()
            .await
            .unwrap();

        let form: FormSchema = serde_yaml_ng::from_str(
            r#"
fields:
  name: { type: text, rules: "unique:tags,name" }
  other: { type: text, rules: "exists:tags,name" }
  broken: { type: text, rules: "unique:tags;drop,id" }
"#,
        )
        .unwrap();
        let data = |value: Value| value.as_object().unwrap().clone();

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({ "name": "rust" })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap();
        assert_eq!(errors["name"], ["Name уже занято."]);

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({ "name": "rust" })),
            SaveMode::Update,
            Some(1),
            Some(&connection),
        )
        .await
        .unwrap();
        assert!(!errors.contains_key("name"), "the updated row is excluded");

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({ "other": "missing" })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap();
        assert_eq!(
            errors["other"],
            ["Other: выбранное значение не существует."]
        );

        let errors = validate_form(
            Some(&form),
            &data(serde_json::json!({ "other": "rust" })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap();
        assert!(errors.is_empty());

        let error = validate_form(
            Some(&form),
            &data(serde_json::json!({ "broken": "x" })),
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await
        .unwrap_err();
        assert_eq!(
            error.status(),
            500,
            "an invalid identifier is a schema error"
        );
    }
}
