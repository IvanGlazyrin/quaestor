---
title: Resource examples
keywords: October CMS resource examples, YAML CRUD example, admin panel YAML
description: Complete Quaestor resource examples - minimal CRUD, lists, forms,
  relations, October aliases and a full widget gallery.
---

# Examples

Complete `admin/resources/*.yaml` files you can copy as a starting point.
Every complete example below validates against `spec/resource.schema.json`.
The reference file in the repository is `spec/examples/todos.yaml`.

## Minimal resource

```yaml
resource: notes
table: notes
label: Notes

list:
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: body, label: Body, type: text }

form:
  fields:
    body: { label: Body, type: textarea, rules: "required" }
```

That is all it takes: the adapter serves a CRUD list, create, edit and delete
UI for `notes`.

## List: search, filters, sorting, pagination

```yaml
resource: todos
table: todos
label: Todos
icon: check-square
permissions: { view: todos.todos.view, manage: todos.todos.manage }

list:
  defaultSort: { field: created_at, dir: desc }
  perPage: 20
  searchable: [title, description]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: title, label: Title, type: text, sortable: true }
    - { name: is_done, label: Done, type: switch }
    - { name: project.name, label: Project, type: relation }
  filters:
    - { name: is_done, label: Only done, type: checkbox }
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }

form:
  fields:
    title: { label: Title, type: text }
```

`name` accepts dot-paths for related columns (`project.name`); relation filters
load their options from `model` + `labelField`.

## Form: spans, tabs, secondary tabs

```yaml
resource: todos
table: todos
label: Todos

form:
  fields:
    title: { label: Title, type: text, span: full, rules: "required|max:255" }
    slug: { label: Slug, type: text, span: left }
    priority: { label: Priority, type: select, span: right, options: { low: Low, normal: Normal, high: High } }
  tabs:
    Details:
      description: { label: Description, type: textarea }
      due_at: { label: Due at, type: datepicker, mode: datetime, format: "Y-m-d H:i" }
  secondaryTabs:
    Metadata:
      created_at: { label: Created at, type: datetime, readonly: true }
```

`span` is `left`, `right`, `full`, `adaptive` or `auto`; secondary tabs render
in the right sidebar.

## Conditional fields

```yaml
resource: todos
table: todos
label: Todos

form:
  fields:
    is_done: { label: Done, type: switch, default: false }
    completed_at:
      label: Completed at
      type: datetime
      dependsOn: is_done
    reason:
      label: Reason
      type: textarea
      trigger: { field: is_done, action: show, condition: "checked" }
```

`dependsOn` shows the field when the referenced value is truthy. `trigger`
supports October conditions such as `checked`, `unchecked`, `empty`,
`value[a,b]` and `regex[/.../]`.

## Validation rules

```yaml
resource: todos
table: todos
label: Todos

form:
  fields:
    email: { label: Email, type: email, rules: "required|email|max:255" }
    age: { label: Age, type: number, rules: "nullable|integer|between:0,150" }
    code: { label: Code, type: text, rules: "required|in:alpha,beta" }
```

Supported rules include `required`, `nullable`, `string`, `numeric`,
`integer`, `boolean`, `array`, `email`, `url`, `min`, `max`, `between`, `in`,
`not_in` and `regex`. Rules are validated on the client and on the Go backend.

## Relations

```yaml
resource: todos
table: todos
label: Todos

form:
  fields:
    title: { label: Title, type: text }
    tags:
      label: Tags
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: tags
        labelField: name
        valueField: id
        pivotTable: todo_tag
        pivotForeignKey: todo_id
        pivotRelatedKey: tag_id
        allowCreate: true
        allowDetach: true
    comments:
      label: Comments
      type: repeater
      relationManager:
        kind: hasMany
        relatedTable: comments
        foreignKey: todo_id
        labelField: body
      form:
        body: { type: textarea }
```

Relation managers open from the form field, call
`/admin/{resource}/{id}/{relation}` and synchronize on form save.

## October-style field aliases

```yaml
resource: todos
table: todos
label: Todos

list:
  recordsPerPage: 20
  defaultSort: { column: created_at, direction: desc }

form:
  fields:
    id@update: { type: text, readOnly: true }
    title: { type: text, required: true, span: auto }
    status: { type: dropdown, options: { open: Open, done: Done } }
    due_at: { type: datepicker, mode: datetime, format: "Y-m-d H:i" }
    body@vendor: { type: partial, path: $/acme/todo/_body.htm }
    notes: { type: repeater, form: { fields: { text: { type: text } } } }
```

Field-name suffixes: `@update` (update only), `@create` (create only), `@tab`,
`@vendor`, and `@...` custom suffixes. Aliases: `dropdown` → `select`,
`datepicker` → `date`/`datetime`/`time` by `mode`; `span: auto` is kept as-is
(the UI renders `auto` and `adaptive` identically).

## Widget gallery

One field per widget family - a quick way to see them all in one form:

<WidgetPreview />

```yaml
resource: widget_gallery
table: widget_gallery
label: Widget Gallery

form:
  fields:
    title: { label: Title, type: text, span: left, rules: "required|max:255" }
    email: { label: Email, type: email, span: right }
    password: { label: Password, type: password }
    url: { label: URL, type: url }
    body: { label: Body, type: textarea }
    count: { label: Count, type: number, min: 0, max: 100, step: 1 }
    enabled: { label: Enabled, type: switch, default: true }
    accept_terms: { label: Accept terms, type: checkbox }
    token: { label: Token, type: hidden }
    score: { label: Score, type: slider, min: 0, max: 100, step: 5 }
    completion: { label: Completion, type: progress, default: 60 }
    pin: { label: PIN, type: otp, props: { length: 4 } }
    status: { label: Status, type: select, options: { open: Open, done: Done }, emptyOption: "All" }
    priority: { label: Priority, type: radio, options: [low, normal, high] }
    roles: { label: Roles, type: checkboxlist, options: { admin: Admin, editor: Editor } }
    tags: { label: Tags, type: taglist, placeholder: Add a tag }
    view: { label: View, type: segmented, options: [list, grid] }
    owner:
      { label: Owner, type: autocomplete, options: { ts: TypeScript, go: Go, rust: Rust }, emptyOption: "Any language" }
    starts_on: { label: Starts on, type: date, format: Y-m-d }
    due_at: { label: Due at, type: datetime, format: "Y-m-d H:i" }
    at_time: { label: At, type: time, format: H:i }
    owner_id: { label: Owner, type: relation, relation: owner, model: users, labelField: name }
    attachment: { label: Attachment, type: fileupload, mode: single, accept: ".pdf,.png" }
    items:
      label: Items
      type: repeater
      prompt: Add item
      form:
        name: { type: text }
        qty: { type: number }
    address:
      label: Address
      type: nestedform
      form:
        city: { type: text }
        zip: { type: text }
    notes: { label: Notes, type: markdown }
    rich: { label: Rich text, type: richtext }
    code: { label: Code, type: codeeditor, language: yaml }
    color: { label: Color, type: colorpicker }
    balloons: { label: Balloons, type: balloon-selector, options: { low: Low, high: High } }
    files: { label: Files, type: attach, relation: files, accept: ".pdf" }
    media_file: { label: Media, type: media }
    domain: { label: Domain, type: custom, widget: domain-picker }
    intro: { label: Intro, type: section, comment: "General information" }
    help: { label: Help, type: hint, hint: "Fill what you need" }
    banner: { label: Banner, type: html, html: "<strong>Hello</strong>" }
    legal: { label: Legal, type: markup, html: "<em>Markup block</em>" }
    action: { label: Action, type: button }
    docs: { label: Docs, type: partial, path: $/acme/gallery/_docs.htm }
    advanced: { label: Advanced, type: section, collapsible: true }
    cache_ttl: { label: Cache TTL, type: number }
    debug: { label: Debug, type: switch }
```

The per-widget reference (with aliases and options) is on the
[Widgets](/widgets) page.

## Navigation and permissions

```yaml
resource: todos
table: todos
label: Todos
icon: check-square
navigation: { group: Work, order: 10 }
permissions: { view: todos.todos.view, manage: todos.todos.manage }
```

The adapter enforces `view` for read routes and `manage` for create, update,
delete and relation routes. Groups and ordering feed the sidebar navigation.
To inject a recursive navigation tree yourself, see
[Customization → Navigation layout + branding](/customization#navigation-layout-branding).
