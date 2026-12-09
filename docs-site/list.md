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
    - { name: status, label: Status, type: select, options: [{ value: open, label: Open }, { value: done, label: Done }] }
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

| Option | Meaning |
| --- | --- |
| `name` | column name; dot-path reads related data (`project.name`) |
| `label` | header label (defaults to a humanized name) |
| `type` | render hint |
| `sortable` | allow sorting by this column |
| `searchable` | include in the search box |
| `renderer` | name of a custom column renderer (see [Customization](/customization)) |
| `invisible`, `cssClass`, `width`, `format` | October-compatible display options |

### Column types

The contract defines `text`, `number`, `boolean`, `switch`, `date`,
`datetime`, `relation`, `badge`, `link`, `time`, `partial`, `image`,
`currency`, `selectable`, `timetense`, `html` and `custom`. The UI has
dedicated rendering for `switch`/`boolean`, `badge`, `number` and `relation`;
other types fall back to formatted text. Any type can be overridden with
`renderer`.

## Filters

```yaml
list:
  filters:
    - { name: is_done, label: Only done, type: checkbox }
    - { name: status, label: Status, type: select, options: [{ value: open, label: Open }, { value: done, label: Done }] }
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }
```

Filter types: `checkbox`, `switch`, `select`, `relation`, `text`, `date`,
`daterange`, `group`, `number`. Relation filters get their options preloaded
from `model` + `labelField`.

## Search, sorting, pagination

- `searchable: [title, description]` (or per-column `searchable`) enables the
  search box; values are matched server-side.
- `defaultSort: { field, dir }` sets the initial order; sortable columns can
  change it.
- `perPage` sets the page size; October's `recordsPerPage` is accepted too.

The query object (`page`, `perPage`, `sort`, `dir`, `search`, `filters`) is
part of the Inertia props, so the URL fully describes the current view.

## Bulk actions

```yaml
list:
  bulkActions: [delete]
```

Checkbox selection in the table posts the selected ids to
`POST /admin/{resource}/bulk-delete`.

## Row navigation

```yaml
list:
  recordUrl: todos/update/:id
```

`recordUrl` turns a row into a link (`:id` is replaced); without it, clicking a
row does nothing.

## October-compatible options

`recordsPerPage`, `perPageOptions`, `noRecordsMessage`, `recordOnClick`,
`showCheckboxes`, `showSorting`, `showSetup`, `showPageNumbers`, `toolbar` and
`filter` are accepted and normalized. See
[October compatibility](/october-compatibility).
