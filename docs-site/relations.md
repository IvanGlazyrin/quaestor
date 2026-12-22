---
title: Relation managers
keywords: October CMS RelationController, belongsToMany, hasMany, pivot table,
  relation manager
description: Relation managers for hasMany, belongsToMany, belongsTo, morphMany
  and morphToMany, plus relation synchronization on form save.
---

# Relations

Quaestor has two related mechanisms:

1. **Relation fields** (`type: relation`) - a select backed by another table.
2. **Relation managers** (`relationManager` on a field) - a full attach / detach
   / create / update / delete UI for related records, plus synchronization on
   form save.

## Relation fields

```yaml
form:
  fields:
    owner_id: { label: Owner, type: relation, relation: owner, model: users, labelField: name }
```

Options: `relation`, `model`, `labelField`, `valueField`, `multiple`.
The adapter preloads `relationOptions` into the form props (up to 50 options
per relation). `relationSearchUrl` is part of the contract and
`RelationWidget` supports `onRelationSearch` - a `FieldRenderer`/widget prop,
not a `FormEngine` one - but the built-in pages do not wire it yet; hosts can
pass it when rendering `FieldRenderer` directly or from a custom widget.

```yaml
form:
  fields:
    tags: { label: Tags, type: relation, multiple: true, model: tags, labelField: name }
```

With `multiple: true` each selected option is shown as a badge; hovering or
focusing a badge opens a hover-card preview with the option label and its raw
value.

## Relation managers

```yaml
form:
  fields:
    tags:
      type: relation
      label: Tags
      relationManager:
        kind: belongsToMany
        relatedTable: tags
        labelField: name
        valueField: id
        pivotTable: todo_tag
        pivotForeignKey: todo_id
        pivotRelatedKey: tag_id
        pivotFields:
          - { name: weight, type: number, label: Weight }
        columns:
          - { name: name, label: Name, type: text }
        allowCreate: true
        allowDetach: true
```

### Relation kinds

Implemented by the Go adapter:

| Kind            | Required metadata                                                  | Behavior                                  |
| --------------- | ------------------------------------------------------------------ | ----------------------------------------- |
| `hasMany`       | `relatedTable`, `foreignKey`                                       | list / create / update / delete children  |
| `belongsTo`     | `relatedTable`, `foreignKey`                                       | list / attach / detach / create           |
| `morphMany`     | `relatedTable`, `foreignKey`, `morphName`                          | like hasMany scoped by `<morphName>_type` |
| `belongsToMany` | `relatedTable`, `pivotTable`, `pivotForeignKey`, `pivotRelatedKey` | attach / detach / sync / pivot update     |
| `morphToMany`   | same as belongsToMany + `morphName`                                | pivot scoped by morph type                |

All table and column names are validated as identifiers, and all values are
bound SQL parameters. For morph relations, the `<morphName>_type` column
stores the owner's `ModelClass` when it is set, otherwise the owner resource
name. `hasOne` reads a single child row and saves a single payload (object or
one-item list). `morphTo` reads and attaches the related record through the
owner's `<morphName>_id`/`<morphName>_type` pair; creating a related record
through it is rejected - attach an existing one or use its own resource.

Every `pivotFields` entry must have a `name`: it is the pivot column read and
written by that field. Entries without a name are skipped.

### HTTP endpoints

| Method | Path                                            | Purpose                                                                             |
| ------ | ----------------------------------------------- | ----------------------------------------------------------------------------------- |
| GET    | `/admin/{resource}/{id}/{relation}`             | attached records + attachable options                                               |
| POST   | `/admin/{resource}/{id}/{relation}`             | attach (`{ "attach": ["1", "2"], "pivot": {...} }`) or create (`{ "data": {...} }`) |
| PUT    | `/admin/{resource}/{id}/{relation}/{relatedId}` | update a related record and/or pivot columns (`{ "pivot": {...} }`)                 |
| DELETE | `/admin/{resource}/{id}/{relation}/{relatedId}` | detach (pivot) or delete (hasMany)                                                  |

The GET response is `{ "attached": [...], "available": [{ "value": 1, "label": "..." }] }`.
For pivot relations each attached record carries its pivot columns under
`_pivot`:

```json
{
  "attached": [{ "id": 2, "name": "urgent", "_pivot": { "weight": 5 } }],
  "available": [{ "value": 3, "label": "later" }]
}
```

The PUT body may contain `{ "pivot": { ... } }`, `{ "data": { ... } }`, or both;
a bare record body is treated as `data` for backwards compatibility.

Routes require the resource's `manage` permission. Mutations are
owner-scoped: a related id that does not belong to the owner is rejected, and
`allowCreate` / `allowDetach` are enforced on the server (`create` related and
detach/delete respectively).

### Saving relations with the form

On submit, `FormModelSaver` splits relation-manager payloads from column data
and synchronizes them **inside the same transaction**, after the parent row
exists (deferred binding, so create mode works):

- `belongsToMany` / `morphToMany` - sync: attach new ids, detach missing ids,
  update pivot columns for existing ids.
- `hasMany` / `morphMany` - create items without `id`, update items with one.
- `belongsTo` - set the owner's foreign key.

```yaml
form:
  fields:
    tags: { type: relation, relationManager: { kind: belongsToMany } } # plus pivot metadata
```

The payload is an array of ids or objects:

```json
{ "tags": ["1", { "id": "2", "weight": 5 }] }
```

`sync` accepts `[]any`, `[]string` and a single scalar id; other shapes are
rejected instead of detaching everything. Foreign-key and morph-type columns
are always taken from the owner, never from the request.

## UI behavior

- `allowCreate` / `allowDetach` (`*bool`, default `true`) control the buttons
  in the relation manager and are enforced by the server.
- Attached records and attachable options come from the `relationManagers`
  prop preloaded on the form page, or from the relation endpoint when the
  manager pages or searches: `GET <resource>/<id>/<relation>?page=&perPage=&q=`
  pages both lists with one offset and applies `q` to available rows.
- Pivot fields can be edited on attach and for already attached records; the
  updated values come back in the `_pivot` object of each record.
