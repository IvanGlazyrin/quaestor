---
title: October CMS compatibility
keywords: October CMS compatibility, fields.yaml aliases, @update @create field suffix
description: October CMS compatibility - update/create/tab/vendor field
  suffixes, aliases and normalization rules.
---

# October CMS compatibility

Quaestor reads October CMS `fields.yaml` / `columns.yaml` conventions and
normalizes them into its canonical schema. Normalization happens before YAML
is decoded, so both October-style and canonical keys work.

## Field-name suffixes

| Suffix        | Effect                                                         |
| ------------- | -------------------------------------------------------------- |
| `name@update` | field is shown on update only (`hiddenOnCreate`, `updateOnly`) |
| `name@create` | field is shown on create only (`hiddenOnUpdate`, `createOnly`) |
| `name@tab`    | field is grouped into a tab (`tab`, `tabSuffix`)               |
| `name@vendor` | field belongs to a vendor partial (`vendor`)                   |
| `name@custom` | arbitrary suffix preserved as `customSuffix`                   |

```yaml
form:
  fields:
    id@update: { type: text, readOnly: true }
    note@create: { type: text }
```

The suffix is stripped from the field name. If both `title` and `title@update`
are declared, they are merged into one field (base values win, suffix-only
flags are added) instead of one silently overwriting the other.

## Field aliases

| October                              | Quaestor                                                                            |
| ------------------------------------ | ----------------------------------------------------------------------------------- |
| `dropdown`                           | `select`                                                                            |
| `datepicker` + `mode: time/datetime` | `time` / `datetime`                                                                 |
| `span: auto`                         | kept as `auto` - the UI renders `auto` and `adaptive` identically                   |
| `readOnly` / `readonly`              | both set on the normalized field                                                    |
| `required: true`                     | `required` rule added to `rules`                                                    |
| `nameFrom`                           | `labelField`                                                                        |
| `cssClass: hidden`                   | `hidden: true`                                                                      |
| `form.fields`                        | `form` map                                                                          |
| `type: partial`                      | `path` preserved; the Go adapter renders it into `html` (see [Partials](#partials)) |

## List aliases

| October                 | Quaestor               |
| ----------------------- | ---------------------- |
| `recordsPerPage`        | `perPage`              |
| `defaultSort.column`    | `defaultSort.field`    |
| `defaultSort.direction` | `defaultSort.dir`      |
| `filters[].options` map | normalized option list |

## Options

Option maps are normalized to `{ value, label }` lists. In the Go adapter map
keys are sorted, so output is deterministic. Numeric keys (`1: One`) are
preserved.

## Saving behavior

- `@update` fields are dropped on create; `@create` fields are dropped on update.
- `NO_SAVE_DATA` values and keys starting with `_` are purged before persistence.
- `formBeforeSave` / `formBeforeCreate` / `formBeforeUpdate` /
  `formAfterSave` / `formAfterCreate` / `formAfterUpdate` /
  `formAfterSaveRelations` / `formAfterDelete` hooks are supported.

## Partials

A `partial` field is a non-data widget: its `path` points at an October
partial file. The Go adapter renders it server-side into the field's `html`
prop before the page is sent to the UI:

- Paths resolve against `Adapter.ResourceDir`. The October symbols `$/`
  (plugins root), `@/` (current plugin) and `~/` (app root) all map to that
  single root, as does a path without a symbol. Leading slashes are stripped,
  so `/x.htm` and `//x.htm` are relative to the root too; drive-letter and UNC
  paths (`C:\...`, `\\server\...`) are rejected. Paths that escape the root
  (traversal, symlinks, junctions) are rejected; on Windows any reparse-point
  traversal is refused, even a junction that stays inside the root.
- `.htm`, `.html` and `.php` files are read and rendered as Go
  `html/template` with this context: `.Path`, `.FieldName`, `.Field`,
  `.Record` (record values, empty on create), `.Resource` and `.Mode`
  (`create`/`edit`/`preview`). Ordinary record values are escaped by
  `html/template`; a `template.HTML` value is emitted verbatim.
- Only Go template actions run. October/Twig `{% %}` tags and PHP are never
  executed, and a file containing a PHP open tag is rejected. Partials that
  need Twig or PHP logic must be rendered by a hook.
- `Adapter.PartialRenderer` replaces the built-in renderer with a custom
  `func(path string, ctx PartialContext) (template.HTML, error)`, for example
  to support a richer template dialect or to load partials from elsewhere.
  The returned HTML is injected into the page as-is: the hook must escape
  untrusted data itself (the YAML author and the hook code are trusted, like
  October PHP partials).
- A render error is logged. In `local`/`development` the field shows the
  error text; in production it shows a `Partial: <path>` placeholder and the
  page still renders.

```yaml
form:
  fields:
    docs: { label: Docs, type: partial, path: $/acme/gallery/_docs.htm }
```

```go
adapter.PartialRenderer = func(path string, ctx laravelgo.PartialContext) (template.HTML, error) {
	return template.HTML("<em>" + path + "</em>"), nil
}
```

## Import/export

`ImportExportController`-style CSV import/export is available through
`list.importable` / `list.exportable`; see [Lists → Import & export](/list#import-export).

## Not implemented yet

- Executing October PHP or Twig inside partials - the Go adapter renders
  partials as Go templates only (see [Partials](#partials)).
- October custom widgets that depend on PHP (for example graph/grid editors).
