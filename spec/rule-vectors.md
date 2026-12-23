# Shared validation-rule vectors (contract)

The validation-rule engine is implemented three times: TypeScript
(`packages/ui/src/lib/rules.ts`), Go (`adapters/laravel-go/validation.go`) and
PHP (`adapters/laravel-php/src/Validation.php`). This contract and its
executable fixture `spec/rule-vectors.json` keep the three in lockstep: every
vector must produce the same valid/invalid verdict in every stack.

Consumers of the fixture:

- `packages/ui/src/lib/rules.vectors.test.ts` (vitest)
- `adapters/laravel-go/validation_vectors_test.go` (go test)
- `adapters/laravel-php/tests/RuleVectorsTest.php` (php)

```sh
cd packages/ui        && npx.cmd vitest run src/lib/rules
cd adapters/laravel-go && go test ./...
cd adapters/laravel-php && php -d zend.assertions=1 tests/RuleVectorsTest.php
```

## Vector format

```json
{ "id": "max/emoji", "rules": "max:2", "value": "😀😀", "valid": true, "context": { "label": "Field" } }
```

| key       | meaning                                                                     |
| --------- | --------------------------------------------------------------------------- |
| `id`      | unique name, convention `<rule>/<case>`                                     |
| `rules`   | pipe string, exactly as in `FieldSchema.rules`                              |
| `value`   | JSON scalar or array (no objects - see limitations)                         |
| `valid`   | expected verdict: `true` means no error                                     |
| `context` | optional metadata: `label` is passed to the validator; `params` is reserved |

Each vector is one present field: the data map contains the key even when the
value is `null` (`required` fails on emptiness, not on absence).

## Guaranteed subset

All three engines guarantee the same behaviour for:

`required`, `nullable`, `sometimes`, `string`, `numeric`, `integer`,
`boolean`, `array`, `email`, `url`, `date`, `max`, `min`, `between`, `size`,
`in`, `not_in`, `regex`, `not_regex`.

The table is the post-W15-A state: the wave added the missing rules to PHP/Go
and aligned semantics (strict decimal parameters, end-of-string `$`, ASCII
`\d \w \s`, explicit `url` parsing, integral-float booleans) across all stacks.

| rule                                     | TS  | Go  | PHP |
| ---------------------------------------- | --- | --- | --- |
| required, nullable, sometimes            | yes | yes | yes |
| string, numeric, integer, boolean, array | yes | yes | yes |
| email, url, date                         | yes | yes | yes |
| max, min, between, size                  | yes | yes | yes |
| in, not_in                               | yes | yes | yes |
| regex, not_regex                         | yes | yes | yes |
| same, accepted                           | no  | no  | no  |

## Server-only rules (`unique`, `exists`)

`unique` and `exists` need a database, so they are **not** part of the shared
subset above and have no vectors in `spec/rule-vectors.json`: the TypeScript
engine documents them as an explicit no-op, and the Go/PHP adapters enforce
them server-side. The UI still submits and shows the adapter's 422 error.

Syntax (Laravel-style, pipe-separated like every other rule):

```text
unique:table,column[,exceptId]
exists:table,column
```

- `column` defaults to the field name (`unique:users` on field `email` checks
  `users.email`).
- Quoted parameters (`unique:"users","email"`) are unquoted by the shared
  parameter splitter.
- Anything beyond this grammar (`unique:users,email,7,id`,
  `exists:users,id,deleted_at,0`, a `connection.table` prefix) is an error, not
  a silently ignored constraint.

Semantics:

- An empty optional value (`null`, `""`, whitespace, `[]`) is skipped, exactly
  like the other non-`required` rules. `required|unique:...` still fails on
  empty first.
- `unique`: invalid when a row already has `column = value`. The row with
  `id = exceptId` is ignored: an explicit third parameter wins, otherwise a
  fallback id is used - the id of the record being updated for a top-level
  field (nothing on create), and the child row's own id inside a
  `nestedform`/`repeater` (on create and update alike). The child id is read
  from the row's `id` key, or from `props.itemKey` when the widget configures
  another key; a row without an id excludes nothing, like a top-level field
  without a current record.
- `exists`: invalid when no row has `column = value`.
- Values are compared by the database using `=`, so the column type decides
  (e.g. `"1"` matches integer `1` on MySQL/Postgres/SQLite affinity rules).
- `table` and `column` must match `^[A-Za-z_][A-Za-z0-9_]*$` and are quoted per
  dialect; the value and `exceptId` are always bind parameters. An invalid
  identifier is a schema error (500), never SQL text.
- A database failure (unknown table/column, connection error) is **not**
  swallowed: Go returns it from `ValidateFormWithChecker` and the controller
  answers 500 with a log line; PHP lets the `QueryException` propagate. A value
  that could not be checked is never accepted silently.
- Values must be scalar. A JSON array/object is not a column value: the Go
  adapter rejects it with an explicit `does not support array values` error
  (the driver would otherwise fail with an opaque argument-type error), and PHP
  has no guard - Laravel's query builder would turn an array into an `IN`
  clause, which is not a uniqueness check.

Real-world examples (October `farm` project models):

```php
'region_id' => 'required|exists:progforce_farm_regions,id',
'name'      => 'required|unique:progforce_farm_regions,name',
'code'      => 'required|unique:system_mail_templates', // column = field name
'zone_id'   => 'required|regex:/^[0-9]{4}$/|unique:progforce_farm_activators,zone_id',
```

Adapter notes:

- Go: `SQLRepository` implements the optional `ValueChecker` capability
  (`ValueExists(ctx, table, column, value, exceptID)`); `Adapter` passes it to
  the form validation together with the current record id. A repository without
  the capability keeps the old behavior (the rules pass as no-ops).
- PHP: `Validation::validate($form, $data, $mode, $currentId)` uses
  `DB::table($table)->where($column, $value)->exists()` (plus
  `where('id', '!=', $exceptId)` for `unique`).
- Nested widgets: all three adapters walk one level of `nestedform`/`repeater`
  children (dot paths `field.child` and `field.index.child`) and evaluate
  `unique`/`exists` there. Each child row is a record of its own, so its
  `unique` fallback except id is the row's id, never the parent's; the parent
  id would exclude the wrong row. Deeper nesting is not walked.

## Semantics

### Empty values

An **empty** value is `null`/`undefined`, `""`, a whitespace-only string, or an
empty array. Optional empty values pass every rule except `required`; `in`,
`regex`, `email`, `min`... are not evaluated at all. `required|nullable` still
fails on empty - `nullable` never overrides `required`. `sometimes` is parsed
but a no-op: field presence is the caller's concern.

### Strict types

- `string`: only real strings.
- `numeric`: finite numbers, or strings matching
  `^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$` after trimming. No hex, `Infinity`,
  `NaN`, booleans.
- `integer`: integral numbers, or strings of optional sign plus digits
  (`"42"`, `"-7"`, `"+7"`, `"007"`). `"42.0"` and `"1e3"` are **not** integers.
- `boolean` (Laravel strict semantics): `true`, `false`, `0`, `1`, `"0"`, `"1"`.
  `"true"`/`"false"` strings are rejected; JSON booleans are accepted.
  Integral floats `0.0`/`1.0` (how JSON numbers may decode in PHP) are accepted
  too; `0.5` is not a boolean.
- `array`: JSON arrays only.

### Length (`max`, `min`, `between`, `size`)

- string -> Unicode **code points** (not bytes, not grapheme clusters)
- array -> item count
- number -> the number itself
- boolean -> `1`/`0`
- `null` -> `0`

A missing or non-numeric parameter makes the rule a no-op (it never blocks).
Numeric parameters use the same strict decimal grammar as the `numeric` value
rule: hex (`0x10`), `Infinity` and `NaN` are not numbers here.

### Scalar-to-string (`in`, `not_in`, `regex`, `email`)

`null` -> `""`, booleans -> `"1"`/`"0"`, strings unchanged, numbers -> shortest
decimal form (integral values within 2^53 have no exponent). `in`/`not_in` are
strict, case-sensitive string comparisons.

### Parameters

Parameters are split on commas; double quotes protect commas and are stripped
(`in:"a,b",c` -> `["a,b", "c"]`). `regex`/`not_regex` take the whole argument
after the colon, commas included.

### Regular expressions

`/body/flags` or a bare body. Supported flags: `i`, `m`, `s`; any other flag
is dropped, never an error. The guaranteed dialect is the intersection of JS
RegExp, Go RE2 and PCRE: literals, `.`, anchors, classes, groups, alternation,
quantifiers, `\d \w \s`. No lookaround or backreferences (RE2 cannot do them).
An invalid pattern is ignored (the rule passes) in all engines.

Shared details the engines must agree on:

- `$` matches only at the very end of the subject: a trailing newline is not
  accepted (`/^abc$/` does not match `"abc\n"`). With `m`, `$` also matches
  before a newline, as usual.
- `\d`, `\w`, `\s` are ASCII-only (PHP runs PCRE in UTF mode without UCP).
- `.` matches one code point (UTF mode everywhere; JS counts UTF-16 code units
  for astral characters - see limitations).

### `url` and `date`

- `url`: trimmed, scheme `http`/`https` (case-insensitive), non-empty host, no
  internal ASCII whitespace, and an explicit port must be `1..65535`. `ftp:`,
  `mailto:`, bare hosts, `https://example.com:99999`, `https://example.com:0`
  and `http://example.com/a b` are rejected. IDN hosts (`https://пример.рф`)
  and underscore hosts (`http://exa_mple.com`) are accepted - the host is
  whatever the platform parser yields, only emptiness is checked.
- `date`: `YYYY-MM-DD`, optionally followed by ` HH:MM`, `THH:MM`,
  ` HH:MM:SS` or `THH:MM:SS`. Must be a real calendar date (leap years
  included), hour <= 23. No timezone, no locale formats.
- `email`: simple `local@domain.tld` shape (`^[^\s@]+@[^\s@]+\.[^\s@]+$`),
  intentionally not RFC-complete; identical in all stacks. `$` is
  end-of-string, so a trailing newline is rejected (`"a@b.co\n"` is invalid).

## Known limitations (outside the guaranteed subset)

- `same` and `accepted` are not implemented in any engine. `same` needs
  cross-field data plumbed through the validator API; `accepted` needs a new
  i18n message key. Both stay open until a dedicated change.
- Object values: PHP decodes JSON objects as associative arrays, so object
  cases cannot be shared. Vectors use scalars and arrays only.
- Grapheme clusters: length counts code points, so a combined character
  (`e` + combining accent) counts as 2.
- Exotic numbers: non-finite values, `-0`, and floats whose decimal formatting
  differs between runtimes (large exponents) are outside the subset.
- Regex dialect beyond the common subset (lookaround, backreferences, Unicode
  classes) and timezone-aware dates.
- Astral characters under regex `.`/classes: JS works in UTF-16 code units,
  Go and PHP count code points.

## Adding a vector

1. Add the case to `spec/rule-vectors.json` with a unique `<rule>/<case>` id.
2. Run all three test commands above. If one stack disagrees, fix that engine
   (or, for an intentionally unsupported feature, document it here instead of
   hiding the failure).
