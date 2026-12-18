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

| October                              | Quaestor                                                          |
| ------------------------------------ | ----------------------------------------------------------------- |
| `dropdown`                           | `select`                                                          |
| `datepicker` + `mode: time/datetime` | `time` / `datetime`                                               |
| `span: auto`                         | kept as `auto` - the UI renders `auto` and `adaptive` identically |
| `readOnly` / `readonly`              | both set on the normalized field                                  |
| `required: true`                     | `required` rule added to `rules`                                  |
| `nameFrom`                           | `labelField`                                                      |
| `cssClass: hidden`                   | `hidden: true`                                                    |
| `form.fields`                        | `form` map                                                        |
| `type: partial`                      | path preserved as `path`                                          |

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

## Import/export

`ImportExportController`-style CSV import/export is available through
`list.importable` / `list.exportable`; see [Lists → Import & export](/list#import-export).

## Not implemented yet

- Executing October PHP partials (`.htm` / `.php`) - partials render as a
  placeholder in the UI.
- October custom widgets that depend on PHP (for example graph/grid editors).
