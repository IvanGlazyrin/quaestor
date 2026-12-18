---
title: Validation rules
keywords: Laravel validation rules Go, YAML validation, required email max regex
description: Laravel-style validation rules in Quaestor YAML - nested validation, server errors and skipped fields.
---

# Validation

Rules are declared per field in YAML and are validated both in the React UI
and on the Go backend:

```yaml
form:
  fields:
    email: { label: Email, type: email, rules: "required|email|max:255" }
    age: { label: Age, type: number, rules: "nullable|integer|between:0,150" }
```

<WidgetPreview page="/widget-demo/demo/validation.html" height="700px" title="Validation preview" />

The form above runs the same `validateValue` the admin uses - submit it empty,
then fix the fields one by one.

## Supported rules

The Go adapter implements:

| Rule                   | Meaning                                    |
| ---------------------- | ------------------------------------------ |
| `required`             | value must be present and non-empty        |
| `nullable`             | empty value passes the other rules         |
| `sometimes`            | no-op marker for optional fields           |
| `string`               | value must be a string                     |
| `numeric`              | value must parse as a number               |
| `integer`              | value must be an integer                   |
| `boolean`              | value must be boolean-like                 |
| `array`                | value must be an array                     |
| `email`                | valid email address                        |
| `url`                  | starts with `http://` or `https://`        |
| `max:n`                | length (string/array) or value must be ≤ n |
| `min:n`                | length (string/array) or value must be ≥ n |
| `between:a,b`          | length/value must be within `[a, b]`       |
| `in:a,b,c`             | value must be one of the listed values     |
| `not_in:a,b`           | value must not be one of the listed values |
| `regex:/pattern/flags` | value must match the regex                 |

The client validator implements the same core plus `date`, `size`,
`not_regex`. The Go validator ignores rules with missing parameters (for
example a bare `max`) instead of panicking.

## Rule examples

| Rule               | Value      | Result   |
| ------------------ | ---------- | -------- |
| `required`         | `""`       | ❌ error |
| `required`         | `"x"`      | ✅ ok    |
| `email`            | `"a@b.co"` | ✅ ok    |
| `email`            | `"nope"`   | ❌ error |
| `integer`          | `"42"`     | ✅ ok    |
| `integer`          | `"4.5"`    | ❌ error |
| `between:0,150`    | `"151"`    | ❌ error |
| `in:alpha,beta`    | `"gamma"`  | ❌ error |
| `regex:/^[a-z]+$/` | `"ABC"`    | ❌ error |
| `max:5`            | `"abcdef"` | ❌ error |

## More YAML examples

### Regex and enumerated values

```yaml
form:
  fields:
    handle: { label: Handle, type: text, rules: "required|regex:/^[a-z0-9_]+$/" }
    status: { label: Status, type: select, rules: "required|in:open,done", options: { open: Open, done: Done } }
    slug: { label: Slug, type: text, rules: "required|not_in:admin,api" }
```

### `required` shorthand

`required: true` prepends the `required` rule to `rules` if it is not already
there - so both styles are equivalent:

```yaml
form:
  fields:
    title: { label: Title, type: text, required: true }
    slug: { label: Slug, type: text, rules: "required|max:64" }
```

### Nullable and optional

```yaml
form:
  fields:
    website: { label: Website, type: url, rules: "nullable|url" }
    age: { label: Age, type: number, rules: "nullable|integer|between:0,150" }
```

Empty `nullable`/optional values pass the remaining rules; `required` still
fails on empty input.

### Nested fields

Repeaters and nested forms validate recursively, with dot paths in the
error map (`items.0.name`, `address.city`):

```yaml
form:
  fields:
    items:
      type: repeater
      form:
        name: { type: text, rules: "required" }
        qty: { type: number, rules: "integer|min:1" }
```

## Server-side errors

Validation failures are returned as Inertia errors keyed by field path.
`FormEngine` applies them to React Hook Form once (`applyServerErrors`), so
they appear inline under the field and clear on the next submit. Generic
failure messages are used - SQL and internal errors never reach the client.

Validation messages are currently hardcoded in Russian in both the Go and the
UI validators; localization is not wired yet.

## Skipped fields

Fields that are non-data (`section`, `partial`), read-only, disabled or
hidden are not validated. Fields hidden by the current mode
(`@update`/`@create`) are skipped by the Go validator too. Conditional
visibility (`dependsOn`/`trigger`) and deeply nested structures are fully
handled by the client-side resolver; the Go validator evaluates only the
create/update mode and one nesting level, so do not rely on it alone for
conditional fields.
