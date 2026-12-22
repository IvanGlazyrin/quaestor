---
title: Lists
description: Quaestor list schema - columns, column types, filters, search, sorting, pagination, bulk actions and row navigation.
keywords: admin list table, October CMS columns.yaml, server-side pagination, filters, bulk actions
---

# Lists

A resource's `list` section drives the index page: columns, filters, search,
sorting, pagination and bulk actions. All of it is server-side - the query
travels as Inertia props and every change is a new request.

## Full example

```yaml
resource: todos
table: todos
label: Todos

list:
  defaultSort: { field: created_at, dir: desc }
  perPage: 20
  searchable: [title, description]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: title, label: Title, type: text, sortable: true, searchable: true }
    - { name: is_done, label: Done, type: switch }
    - { name: due_at, label: Due, type: datetime, format: "Y-m-d H:i" }
    - { name: project.name, label: Project, type: relation }
    - { name: status, label: Status, type: badge }
  filters:
    - { name: is_done, label: Only done, type: checkbox }
    - {
        name: status,
        label: Status,
        type: select,
        options: [{ value: open, label: Open }, { value: done, label: Done }],
      }
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }
    - { name: created_at, label: Created, type: date }
  bulkActions: [delete]

form:
  fields:
    title: { label: Title, type: text }
```

## Columns

```yaml
list:
  columns:
    - { name: title, label: Title, type: text, sortable: true }
    - { name: project.name, label: Project, type: relation }
```

Common column renderers:

```yaml
list:
  columns:
    - { name: price, label: Price, type: currency, currency: EUR, format: "€ #,##0.00" }
    - { name: status, label: Status, type: selectable, options: { open: Open, done: Done } }
    - { name: website, label: Site, type: link }
    - { name: photo, label: Photo, type: image }
```

| Option                                     | Meaning                                                                                             |
| ------------------------------------------ | --------------------------------------------------------------------------------------------------- |
| `name`                                     | column name; dot-path reads related data (`project.name`)                                           |
| `label`                                    | header label (defaults to a humanized name)                                                         |
| `type`                                     | render hint                                                                                         |
| `sortable`                                 | allow sorting by this column                                                                        |
| `searchable`                               | include in the search box                                                                           |
| `renderer`                                 | column renderer name - built-in (`badge`, `avatar`) or custom (see [Customization](/customization)) |
| `invisible`, `cssClass`, `width`, `format` | October-compatible display options                                                                  |
| `conditions`                               | per-record visibility predicate (see [Conditions](#conditions))                                     |

### Column types

The contract defines `text`, `number`, `boolean`, `switch`, `date`,
`datetime`, `relation`, `badge`, `link`, `time`, `partial`, `image`,
`currency`, `selectable`, `timetense`, `html` and `custom`. The UI has
dedicated rendering for `switch`/`boolean`, `badge`, `avatar`, `number`,
`currency`, `relation`, `image`, `link`, `timetense` and `selectable`; other
types fall back to formatted text. Any type can be overridden with `renderer`.

### Built-in renderers

Renderer names are built-in - pass them as `renderer` (or `type`) without
registering anything:

- `badge` - renders the value inside a secondary badge.
- `avatar` - renders a circular avatar: an image for URL-like values
  (`http(s)://`, `/`, `data:image/`), initials otherwise (from the value, or
  the record's `name` / `title` / `label` when the value is empty).

```yaml
resource: users
table: users
label: Users

list:
  defaultSort: { field: name, dir: asc }
  perPage: 20
  columns:
    - { name: name, label: Name, type: text, sortable: true }
    - { name: status, label: Status, renderer: badge }
    - { name: photo, label: Photo, renderer: avatar }
```

## Filters

```yaml
list:
  filters:
    - { name: is_done, label: Only done, type: checkbox }
    - {
        name: status,
        label: Status,
        type: select,
        options: [{ value: open, label: Open }, { value: done, label: Done }],
      }
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }
```

Filter types: `checkbox`, `switch`, `select`, `relation`, `text`, `date`,
`daterange`, `group`, `number`. Filters may also be written as an October map
keyed by filter name (the key supplies `name`):

```yaml
list:
  filters:
    created_at: { label: Created, type: daterange }
    meta:
      label: Meta
      type: group
      filters:
        qty: { type: number }
```

`daterange` sends `from|to`, `number` sends the raw value, and `group` renders
its nested `filters` (recursively). Relation filters get their options
preloaded from `model` + `labelField`, including inside groups. `emptyOption`
sets the placeholder of a select filter. A filter's `conditions` is the SQL
predicate the server applies while the filter is active (see
[Conditions](#conditions)); it is not the UI-gating mechanism - October gates
filter scopes with `dependsOn`.

## Conditions

`conditions` is October metadata carried by columns and filter scopes. In
October a filter's `conditions` is a raw SQL fragment that the **backend**
applies when the filter is active (`region_id in (:filtered)`, `active = 1`,
a `CASE ...` expression); on a column it is opaque backend metadata. The UI
never executes SQL.

Quaestor's UI evaluates the subset that is a pure predicate over data and
leaves everything else to the backend:

```yaml
list:
  columns:
    - { name: secret, label: Secret, conditions: is_active[1] }
    - { name: note, label: Note, conditions: { status: [draft, review] } }
  filters:
    - { name: status, label: Status, type: select, options: [open, rejected] }
    - { name: region_id, label: Region, type: relation, conditions: "region_id in (:filtered)" }
```

UI predicates are a Quaestor extension (L2-B) meant for **columns** and safe
condition forms; they do not replace a filter's SQL. Do not mix the two forms:
`conditions: status[rejected]` on a filter would only gate the control in the
UI (October gates filter scopes with `dependsOn`), while the Go adapter treats
the same string as SQL - once the filter has a value it sends
`WHERE (status[rejected])` to the database, which is a syntax error (500). Use
SQL in filter conditions and UI predicates on columns.

| Form                                                                    | Meaning                                                                                             |
| ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `field[value1,value2]`                                                  | the field equals one of the values                                                                  |
| `field`                                                                 | the field is truthy                                                                                 |
| `{ field: expected }`                                                   | every entry matches: scalar equality, array membership, `true`/`false` truthiness, `null` emptiness |
| array of conditions                                                     | all of them must match (AND)                                                                        |
| `checked`, `unchecked`, `empty`, `notEmpty`, `value[...]`, `regex[...]` | October trigger keywords, evaluated against the control's own value                                 |

How the result is used:

- **Columns** are evaluated per record. A cell whose condition does not match
  renders empty; the column header stays, so the table keeps its shape.
- **Filters** are evaluated against the current filter values. A filter whose
  condition does not match is not rendered. Its value is not cleared: hiding
  is presentational, so an already-set filter value still travels to the
  server (which owns any SQL `conditions`).

Opaque conditions never hide anything: SQL fragments, backend named scopes
(`isActive`) and bare names the data does not contain count as satisfied.
Explicit `field[...]` and map comparisons against a missing field do not
match. Values compare as strings, with booleans written as `1`/`0` (the
October form convention), so `is_active[1]` matches both `1` and `true`.

### Server-side SQL conditions

The Go adapter compiles a filter's `conditions` into the list `WHERE` clause
when the filter is active. The YAML fragment is trusted schema text, and every
request value is bound as a SQL parameter - never concatenated into the
statement:

```yaml
list:
  filters:
    - { name: region_id, type: relation, conditions: "region_id in (:filtered)" }
    - { name: status, type: select, conditions: "status = :value" }
    - { name: created_at, type: daterange, conditions: "created_at >= :after AND created_at <= :before" }
    - { name: is_active, type: switch, conditions: ["is_active = 1", "is_active <> 1"] }
```

| Placeholder         | Bound value                                                                   |
| ------------------- | ----------------------------------------------------------------------------- |
| `:filtered`         | the filter value split on commas - one bind per element, for `in (:filtered)` |
| `:value`            | the raw filter value (a daterange keeps its `from`/`to` form)                 |
| `:after`, `:before` | the `from` / `to` side of a daterange                                         |

- A string `conditions` replaces the filter's default predicate while the
  filter is active.
- An array `conditions` on a `switch`/`checkbox` holds two SQL branches: the
  first for a checked value (`1`/`true`), the second for an unchecked one
  (`2`/`0`/`false`). On other filter types the default column predicate stays,
  as in October.
- `':value'` (a quoted placeholder) and `%:value%` (a LIKE pattern) are adapted
  too; a `::` cast such as `created_at::date` is not a placeholder.
- A multi-value `:filtered` (a comma list) expands to several binds only inside
  an `in (...)` list; in any other context (`status LIKE %:filtered%`) the
  condition is skipped instead of producing stray binds.
- A condition that cannot be compiled - an unknown placeholder, a placeholder
  with no value (for example a half-open daterange), a multi-value placeholder
  outside `in (...)`, or a missing switch branch - is skipped with a server
  warning instead of failing the request.
- A placeholder embedded in a longer literal (`code = 'prefix:value'`) is not
  expanded; the literal is kept verbatim and the server logs a warning.
- The fragment is otherwise used verbatim, so qualify columns when the
  generated query needs it (`items.region_id`).

## Search, sorting, pagination

- `searchable: [title, description]` enables the search box; a per-column
  `searchable: true` only adds that column to the server-side search fields
  (the box itself requires the list-level key).
- `defaultSort: { field, dir }` sets the initial order; sortable columns can
  change it.
- `perPage` sets the page size; October's `recordsPerPage` is accepted too.
  The server caps the page size at 500, and `perPageOptions` lists the choices
  offered in the footer.

The query object (`page`, `perPage`, `sort`, `dir`, `search`, `filters`) is
part of the Inertia props, so the URL fully describes the current view.

## Bulk actions

```yaml
list:
  bulkActions: [delete]
```

Checkbox selection in the table posts the selected ids to
`POST /admin/{resource}/bulk-delete`. The bundled UI currently implements only
the `delete` action; other `bulkActions` strings are ignored.

## Row navigation

```yaml
list:
  recordUrl: todos/:id/edit
```

`recordUrl` turns a row into a link (`:id` is replaced); it resolves against
the admin URL, and the bundled edit page is
`GET /admin/{resource}/{id}/edit`. `recordOnClick` accepts the same URL
template; any other expression dispatches a `quaestor:record-click`
CustomEvent with `detail: { record, expression }` instead of navigating, so
host scripts can handle it.

A row also opens the edit page by default when the user may update the
resource: `rowClickToEdit` defaults to `canUpdate`. Pass
`rowClickToEdit={false}` to disable that. The click handler prefers, in order:
the UI-level `onRowClick`, `recordUrl`, `recordOnClick`, and finally the edit
navigation. Clicks on controls inside a row (buttons, links, checkboxes,
inputs) never navigate, and row clicks do nothing in `mock` preview mode.

## Reordering records

`list.reorder: true` makes the list sortable: every row gets up/down controls
and the new order is posted to `POST /admin/{resource}/reorder`.

```yaml
list:
  reorder: true
  reorderColumn: sort_order # optional; default sort_order
  defaultSort: { field: sort_order, dir: asc }
  columns:
    - { name: name, label: Name, type: text }
    - { name: sort_order, label: Order, type: number, sortable: true }
```

- `reorderColumn` names the numeric column holding the sort value (the
  October `Sortable` trait uses `sort_order`). It must be a plain identifier;
  a resource with an invalid one is rejected when the schema loads. The
  adapter checks that the column exists in the table on the first reorder
  request (the schema loader has no database access): a missing column answers
  `500` instead of failing inside the SQL.
- Sort the list by that column (`defaultSort`) so the table shows the order
  the controls change. When the list is sorted by a different column the
  controls are hidden - moving rows of an arbitrarily sorted page would not
  change what the user sees.
- The controls render only when the user may manage and update the resource
  (`list.reorder` plus `canManage` and `canUpdate`); the endpoint requires
  `manage` and `modelUpdate`.
- Moving a row updates the table immediately (optimistic); a failed request
  reverts the order and shows an error toast. The controls are disabled while
  a request is in flight.

Ordering details: records are ordered by the sort value with ties broken by
`id`. NULL sort values come first in MySQL and SQLite and last in Postgres
under `ASC` - the database's own order. The reorder read runs inside the write
transaction and locks the rows on Postgres/MySQL (`SELECT ... FOR UPDATE`), so
two administrators cannot plan from the same snapshot; SQLite has no row locks
and a conflicting write fails instead of silently losing an update.

### HTTP protocol

`POST /admin/{resource}/reorder` accepts a JSON object or a url-encoded form
(PHP-style `ids[]=...` keys included) with exactly one of these forms:

| Body                                                     | Meaning                                                                                                         |
| -------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `{"ids": [3, 1, 2]}`                                     | New order of the listed records. Their current sort values are permuted, so records on other pages keep theirs. |
| `{"record_ids": [3, 2, 1], "sort_orders": [10, 20, 30]}` | October's `october.reorder.js` wire form: each record is written the posted sort value.                         |
| `{"id": 3, "position": 1}`                               | Move one record to the absolute 1-based rank in the reorder column order.                                       |

`ids` wins when several forms are present. The `ids` form preserves the
multiset of existing sort values - a move swaps two values instead of
renumbering the page - so records on other pages keep theirs. When those
values are duplicated or NULL (an all-zero column), permuting them would be a
no-op, and the whole table is renumbered along the resulting global order
instead: records outside the request keep their relative order, and later
moves take the cheap permutation path again. All ids must exist in the
resource's table, positions must be in range, and ids must not repeat; an id
must be a string or an integral number (a bool or an object is rejected).

The writes run in one transaction: a failure leaves the previous order
intact. The response is JSON:

```json
{ "ok": true, "ids": ["3", "1", "2"] }
```

Errors answer `{"ok": false, "error": "..."}`: `400` for a malformed request,
a resource without `list.reorder`, or an out-of-range position; `404` for an
unknown id; `501` when the repository cannot reorder or cannot run
transactions; `413` for a body over 8 MiB. A missing permission answers `403`
as the plain-text `forbidden` of the permission middleware, not the JSON
envelope. An Inertia request (`X-Inertia: true`) is redirected back to the list
with a flash message instead of receiving JSON.

October's `ReorderController` is a separate reorder page using the
`Sortable` trait; Quaestor folds it into the list and accepts October's
`record_ids`/`sort_orders` pair as-is. Only simple (flat) sorting is
supported - nested-set tree reordering is not.

## Import & export

CSV import/export is opt-in per resource:

```yaml
list:
  importable: true
  exportable: true
```

- `GET /admin/{resource}/export` streams the current selection
  (search/sort/filters) as UTF-8 CSV with a BOM for Excel, up to 10 000 rows.
  Columns are the visible `list.columns`; when none are declared, the sorted
  keys of the first row are used.
- `POST /admin/{resource}/import` accepts a CSV as multipart field `file` or
  as a raw body. Headers are matched against writable form columns, each row
  is validated with the form rules and saved through the normal save pipeline.
  It returns `{ "imported": n, "skipped": n, "errors": [...] }` (at most 20
  error strings). Requests are limited to 10 MB and 10 000 rows.

```bash
curl -o todos.csv "http://localhost:8000/admin/todos/export?search=open"
curl -F "file=@todos.csv" http://localhost:8000/admin/todos/import
```

```csv
id,title,project.name
1,Write docs,Quaestor
2,Ship it,Quaestor
```

```json
{ "imported": 2, "skipped": 0 }
```

Formula-like cells (`=`, `+`, `-`, `@`, ...) are neutralized with a leading
apostrophe on export to prevent spreadsheet formula injection. The toolbar
buttons appear automatically; the bundled import button reloads the page on
success and shows a toast only on failure (the JSON counts are available to
custom handlers via `onImportFile`).

Export requires `view` (plus `modelView` when configured); import requires
`manage` (plus `modelCreate`).

## October-compatible options

`recordsPerPage`, `perPageOptions`, `noRecordsMessage`, `recordOnClick`,
`showCheckboxes`, `showSorting`, `showSetup`, `showPageNumbers`, `toolbar` and
`filter` are accepted and normalized. See
[October compatibility](/october-compatibility).
