---
title: Widget reference
keywords: Quaestor widgets, October CMS field types, shadcn form controls,
  repeater widget, relation widget
description: The 44 built-in Quaestor widget types - YAML examples, October
  CMS aliases, common field options and a live preview of most of them.
---

# Widgets

Every form field is rendered by a widget from the `WidgetRegistry`, selected by
the field's `type`. Built-ins are registered eagerly by
`registerBuiltinWidgets()`; aliases map October CMS names onto the same
component.

## Live preview

<WidgetPreview />

The preview above renders the standalone demo set; `fileupload`, `url`, `media`,
`attachOne` and `attachMany` are not part of it (the per-widget playgrounds
below cover `fileupload`) - see the tables for their options.

## Available widgets

### Basic

| Type       | Renders                                            | Useful options                                      |
| ---------- | -------------------------------------------------- | --------------------------------------------------- |
| `text`     | single-line text input                             | `placeholder`                                       |
| `email`    | email input                                        | `placeholder`                                       |
| `password` | password input                                     | `placeholder`                                       |
| `url`      | URL input (`type="url"`)                           | `placeholder`                                       |
| `textarea` | multi-line text area                               | `placeholder`                                       |
| `number`   | numeric input                                      | `min`, `max`, `step`                                |
| `switch`   | boolean toggle                                     | `default`                                           |
| `checkbox` | single boolean checkbox                            | `default`                                           |
| `hidden`   | hidden input (value round-trips)                   | `default`                                           |
| `slider`   | range slider with numeric readout                  | `min`, `max`, `step`                                |
| `progress` | read-only progress bar for a 0-100 value (clamped) | `label` (used as the aria-label, not shown as text) |
| `otp`      | one-time code input (one real input, styled slots) | `props.length` (default 6, capped at 12)            |

```yaml
form:
  fields:
    title: { label: Title, type: text, placeholder: "Short title" }
    email: { label: Email, type: email }
    bio: { label: Bio, type: textarea }
    age: { label: Age, type: number, min: 0, max: 150, step: 1 }
    enabled: { label: Enabled, type: switch, default: true }
    accept_terms: { label: Accept terms, type: checkbox }
    score: { label: Score, type: slider, min: 0, max: 100, step: 5 }
    completion: { label: Completion, type: progress, default: 60 }
    code: { label: Code, type: otp, props: { length: 4 } }
```

#### Playgrounds

Each playground is driven by `?type=<widget>` and renders through the real
`FieldRenderer` + `WidgetRegistry`; every control edits the field schema live.

<WidgetPreview page="/widget-demo/demo/playground.html?type=text" height="560px" title="text widget playground" />
<WidgetPreview page="/widget-demo/demo/playground.html?type=textarea" height="560px" title="textarea widget playground" />
<WidgetPreview page="/widget-demo/demo/playground.html?type=number" height="560px" title="number widget playground" />
<WidgetPreview page="/widget-demo/demo/playground.html?type=switch" height="480px" title="switch widget playground" />

### Choice

| Type               | Renders                                            | Useful options                          |
| ------------------ | -------------------------------------------------- | --------------------------------------- |
| `select`           | dropdown select                                    | `options`, `emptyOption`                |
| `autocomplete`     | searchable select (combobox) for long option lists | `options`, `emptyOption`, `placeholder` |
| `dropdown`         | alias of `select` (October)                        | `options`                               |
| `radio`            | radio group                                        | `options`                               |
| `segmented`        | segmented toggle group                             | `options`                               |
| `checkboxlist`     | list of checkboxes (string array)                  | `options`                               |
| `balloon-selector` | alias of `checkboxlist` (October)                  | `options`                               |
| `taglist`          | editable list of string tags                       | `placeholder`                           |

```yaml
form:
  fields:
    status: { label: Status, type: select, options: { open: Open, done: Done }, emptyOption: "All" }
    priority: { label: Priority, type: radio, options: [low, normal, high] }
    roles: { label: Roles, type: checkboxlist, options: { admin: Admin, editor: Editor } }
    tags: { label: Tags, type: taglist, placeholder: Add a tag }
    view: { label: View, type: segmented, options: [list, grid] }
    owner:
      { label: Owner, type: autocomplete, options: { ts: TypeScript, go: Go, rust: Rust }, emptyOption: "Any language" }
```

`options` accepts either an array of `{value, label}` (or plain scalars) or a
map `{ value: label }`; map keys are emitted as option values.

<WidgetPreview page="/widget-demo/demo/playground.html?type=select" height="520px" title="select widget playground" />

### Date & time

| Type         | Renders                                                            | Useful options |
| ------------ | ------------------------------------------------------------------ | -------------- |
| `date`       | date picker                                                        | -              |
| `daterange`  | date range picker (stores `from\|to`)                              | `placeholder`  |
| `datetime`   | date + time picker                                                 | -              |
| `time`       | time picker                                                        | -              |
| `datepicker` | alias of `date` (October); `mode: time`/`datetime` switches widget | `mode`         |

The date widgets currently render in the browser locale and ignore `format`;
`format` is honored for list columns (PHP/October tokens such as `Y-m-d H:i`).

```yaml
form:
  fields:
    starts_on: { label: Starts on, type: date, format: Y-m-d }
    due_at: { label: Due at, type: datetime, format: "Y-m-d H:i" }
    at_time: { label: At, type: time, format: H:i }
```

<WidgetPreview page="/widget-demo/demo/playground.html?type=date" height="480px" title="date widget playground" />

### Relations & files

| Type                                         | Renders                                                                                                                                     | Useful options                                                                                                                                  |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `relation`                                   | select backed by a related table; selected multi options open a hover-card preview on hover/focus                                           | `relation`, `model`, `labelField`, `valueField`, `multiple`, `relationManager`                                                                  |
| `fileupload`                                 | upload to `POST /admin/upload?resource=<resource>`                                                                                          | `mode` (`single`/`multiple`/`image`), `accept`, `maxSize` (KB), `uploadUrl`; `disk` is echoed in the response but storage is always `UploadDir` |
| `attach`, `attachOne`, `attachMany`, `media` | file attachment input; uploads to the upload endpoint when one is known and stores the returned path, otherwise keeps the file name locally | `relation`, `accept`, `uploadUrl`, `disk`                                                                                                       |

```yaml
form:
  fields:
    owner_id: { label: Owner, type: relation, relation: owner, model: users, labelField: name }
    attachment: { label: Attachment, type: fileupload, mode: single, accept: ".pdf,.png", maxSize: 5120 }
```

A `relation` field can also declare a `relationManager` (see
[Examples](/examples#relations)).

<WidgetPreview page="/widget-demo/demo/playground.html?type=relation" height="560px" title="relation widget playground" />
<WidgetPreview page="/widget-demo/demo/playground.html?type=fileupload" height="560px" title="fileupload widget playground" />

### Structured

| Type         | Renders                          | Useful options                                            |
| ------------ | -------------------------------- | --------------------------------------------------------- |
| `repeater`   | repeatable rows of a nested form | `form`, `prompt`, `minItems`, `maxItems`, `sortableItems` |
| `nestedform` | a single embedded form           | `form` (or `form.fields`), `default`                      |

Nested fields are full field schemas, so repeaters can contain repeaters and
their rules are validated recursively (`items.0.name`, ...).

```yaml
form:
  fields:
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
```

<WidgetPreview page="/widget-demo/demo/playground.html?type=repeater" height="680px" title="repeater widget playground" />

### Content

| Type          | Renders                                                                | Useful options            |
| ------------- | ---------------------------------------------------------------------- | ------------------------- |
| `richtext`    | rich text editor (TipTap) with a formatting toolbar; the value is HTML | `toolbar`                 |
| `markdown`    | CodeMirror markdown editor                                             | `placeholder`             |
| `codeeditor`  | CodeMirror editor with syntax highlighting                             | `language`, `placeholder` |
| `colorpicker` | color input                                                            | -                         |

Supported `language` values for highlighting: `json`, `html`, `sql`, `yaml`
(`yml`), `markdown` (`md`); anything else renders as plain text.
`richtext` accepts `toolbar` as an ordered list of button names: `bold`,
`italic`, `strike`, `bulletList`, `orderedList`, `blockquote`, `codeBlock`,
`undo`, `redo`; unknown names are ignored and an empty list renders no toolbar.
`richtext` does not render `placeholder` yet.

```yaml
form:
  fields:
    rich: { label: Rich, type: richtext }
    notes: { label: Notes, type: markdown }
    code: { label: Code, type: codeeditor, language: yaml }
    color: { label: Color, type: colorpicker }
```

<WidgetPreview page="/widget-demo/demo/playground.html?type=richtext" height="560px" title="richtext widget playground" />
<WidgetPreview page="/widget-demo/demo/playground.html?type=codeeditor" height="600px" title="codeeditor widget playground" />

### Layout & meta

| Type      | Renders                                                                                                | Useful options                                 |
| --------- | ------------------------------------------------------------------------------------------------------ | ---------------------------------------------- |
| `section` | section heading/divider (no data); with `collapsible` it groups the following fields into an accordion | `label`, `comment`, `collapsible`, `collapsed` |
| `partial` | server-rendered partial HTML (when the adapter provides it) + hidden value                             | `path`                                         |
| `hint`    | read-only help box                                                                                     | `hint`, `comment`, `label`                     |
| `html`    | HTML shown as text, escaped and never executed (XSS-safe)                                              | `html`                                         |
| `markup`  | alias of `html`, same text-only rendering                                                              | `html`                                         |
| `button`  | form button (link, or October `data-request` action)                                                   | `label`, `prompt`, `attributes`                |

`section` and `partial` are non-data fields: they are skipped by validation,
save filtering and column whitelisting.

A `partial` is rendered on the server: the Go adapter resolves `$/` paths
inside the resource directory and renders the file as a Go `html/template`.
The built-in renderer escapes ordinary record values, but a `template.HTML`
value in the record is emitted verbatim. A custom renderer can be supplied
through `Adapter.PartialRenderer`: whatever it returns is injected into the
page as HTML, so the hook must escape untrusted data itself. Quaestor does not
sanitize this markup - the YAML author and the consumer code are trusted, the
same trust model as October's server-rendered PHP partials. See
[October compatibility](/october-compatibility#partials) for the supported
template subset.

`html` and `markup` display their HTML source as plain text for safety: the
markup is escaped, not injected into the page, so untrusted values cannot run
scripts. The example below therefore shows `<strong>Hello</strong>` literally.

A `section` with `collapsible: true` (also accepted as `props.collapsible`)
groups every following field until the next `section` into a collapsible
accordion block; `collapsed: true` starts it closed. A collapsible section
with no fields after it falls back to a plain heading. The same options work
inside tabs and secondary tabs.

```yaml
form:
  fields:
    intro: { label: Intro, type: section, comment: "General information" }
    help: { label: Help, type: hint, hint: "Fill what you need" }
    banner: { label: Banner, type: html, html: "<strong>Hello</strong>" }
    docs: { label: Docs, type: partial, path: $/acme/gallery/_docs.htm }
    advanced: { label: Advanced, type: section, collapsible: true }
    cache_ttl: { label: Cache TTL, type: number }
    debug: { label: Debug, type: switch }
    legacy: { label: Legacy, type: section, collapsible: true, collapsed: true }
    api_url: { label: API URL, type: url }
```

### Button actions (October `onXxx`)

A `button` with `attributes.data-request` runs a backend action instead of
submitting the form: the click posts to
`POST {BaseURL}/{resource}/{id}/actions/{handler}` (the record id comes from the
current edit page URL; the preview form is read-only, so its buttons are
disabled) and the Go adapter dispatches it to a hook registered with
`Hooks.RegisterAction`. See
[Customization → Record actions](/customization#record-actions-october-onxxx)
for the Go side.

```yaml
form:
  fields:
    check_device:
      type: button
      label: Check device
      attributes:
        data-request: onCheckDevice
        data-request-data: "id: 7, force: true"
        data-request-confirm: "Check the device now?"
        data-request-update: "form: #form"
```

Supported attributes:

- `data-request` - handler name (required to make the button an action).
- `data-request-data` - extra payload: a YAML map, a JSON object string, or
  October's `key: value, key2: value2` pairs.
- `data-request-confirm` - confirmation text; the request is cancelled when
  the dialog is dismissed.
- `data-request-update` - after a successful action, reload the current page
  props (the October partial-name mapping is not interpreted yet).
- `data-request-url` - Quaestor extension: explicit action URL, overriding the
  URL derived from the current page.

The response may carry `flash` (shown as a toast), `redirect` (navigated to) and
`data` (the handler result, returned as-is - the UI reloads props for
`data-request-update` instead of merging it). A `button` with `attributes.href`
stays a plain link.

### Extension

| Type     | Renders                                   | Useful options |
| -------- | ----------------------------------------- | -------------- |
| `custom` | a widget registered under `schema.widget` | `widget`       |

```yaml
form:
  fields:
    domain:
      type: custom
      widget: domain-picker
```

```ts
import { registerWidget } from "@quaestor/ui";

registerWidget("domain-picker", DomainPicker);
```

To register widgets in an already built bundle, use the
`window.Quaestor` runtime API described in
[Customization → Registering at runtime](/customization#registering-at-runtime).

## Common field options

These apply to every widget:

| Option                           | Meaning                                                                                |
| -------------------------------- | -------------------------------------------------------------------------------------- |
| `label`                          | field label (defaults to a humanized field name)                                       |
| `span`                           | grid width: `left`, `right`, `full`, `adaptive`, `auto`                                |
| `rules`                          | Laravel-style validation string, e.g. `required\|max:64\|email`                        |
| `required`                       | shorthand that prepends the `required` rule                                            |
| `readOnly` / `readonly`          | render read-only                                                                       |
| `disabled`                       | render disabled                                                                        |
| `hidden`                         | never render                                                                           |
| `default`                        | initial value                                                                          |
| `placeholder`, `hint`, `comment` | helper text                                                                            |
| `dependsOn`                      | show only when the referenced field(s) are truthy                                      |
| `trigger`                        | October-style `{ field, action, condition }` visibility/enablement                     |
| `attributes`                     | extra HTML attributes; `button` reads `href` and the `data-request*` action attributes |

Conditional display is evaluated against the live form values, so a field can
appear as soon as its dependency is filled in.
