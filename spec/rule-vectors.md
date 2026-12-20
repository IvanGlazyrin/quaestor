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
