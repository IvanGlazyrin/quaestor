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
The adapter preloads `relationOptions` into the form props.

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

| Kind | Required metadata | Behavior |
| --- | --- | --- |
| `hasMany` | `relatedTable`, `foreignKey` | list / create / update / delete children |
| `belongsTo` | `relatedTable`, `foreignKey` | list / attach / detach / create |
| `morphMany` | `relatedTable`, `foreignKey`, `morphName` | like hasMany scoped by `<morphName>_type` |
| `belongsToMany` | `relatedTable`, `pivotTable`, `pivotForeignKey`, `pivotRelatedKey` | attach / detach / sync / pivot update |
| `morphToMany` | same as belongsToMany + `morphName` | pivot scoped by morph type |

All table and column names are validated as identifiers, and all values are
bound SQL parameters.

### HTTP endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/admin/{resource}/{id}/{relation}` | attached records + attachable options |
| POST | `/admin/{resource}/{id}/{relation}` | attach (`{ "attach": ["1", "2"], "pivot": {...} }`) or create (`{ "data": {...} }`) |
| PUT | `/admin/{resource}/{id}/{relation}/{relatedId}` | update a related record |
| DELETE | `/admin/{resource}/{id}/{relation}/{relatedId}` | detach (pivot) or delete (hasMany) |

The GET response is `{ "attached": [...], "available": [{ "value": 1, "label": "..." }] }`.
Routes require the resource's `manage` permission. Mutations are
owner-scoped: a related id that does not belong to the owner is rejected.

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
  in the relation manager.
- Attached records and attachable options come from the `relationManagers`
  prop preloaded on the form page.
- Pivot-field editing in the UI is a later iteration; the backend contract
  (`pivotFields`, pivot payloads, sync) already supports it.
