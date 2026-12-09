# Widgets

Every form field is rendered by a widget from the `WidgetRegistry`, selected by
the field's `type`. Built-ins are registered eagerly by
`registerBuiltinWidgets()`; aliases map October CMS names onto the same
component.

## Available widgets

### Basic

| Type | Renders | Useful options |
| --- | --- | --- |
| `text` | single-line text input | `placeholder` |
| `email` | email input | `placeholder` |
| `password` | password input | `placeholder` |
| `url` | URL text input (alias of `text`) | `placeholder` |
| `textarea` | multi-line text area | `placeholder` |
| `number` | numeric input | `min`, `max`, `step` |
| `switch` | boolean toggle | `default` |
| `checkbox` | single boolean checkbox | `default` |
| `hidden` | hidden input (value round-trips) | `default` |

### Choice

| Type | Renders | Useful options |
| --- | --- | --- |
| `select` | dropdown select | `options`, `emptyOption` |
| `dropdown` | alias of `select` (October) | `options` |
| `radio` | radio group | `options` |
| `checkboxlist` | list of checkboxes (string array) | `options` |
| `balloon-selector` | alias of `checkboxlist` (October) | `options` |
| `taglist` | editable list of string tags | `placeholder` |

`options` accepts either an array of `{value, label}` (or plain scalars) or a
map `{ value: label }`; map keys are emitted as option values.

### Date & time

| Type | Renders | Useful options |
| --- | --- | --- |
| `date` | date picker | `format` |
| `datetime` | date + time picker | `format` |
| `time` | time picker | `format` |
| `datepicker` | alias of `date` (October); `mode: time`/`datetime` switches widget | `mode`, `format` |

### Relations & files

| Type | Renders | Useful options |
| --- | --- | --- |
| `relation` | select backed by a related table | `relation`, `model`, `labelField`, `valueField`, `multiple`, `relationManager` |
| `fileupload` | upload to `POST /admin/upload` | `mode` (`single`/`multiple`/`image`), `accept`, `maxSize`, `disk`, `uploadUrl` |
| `attach`, `attachOne`, `attachMany`, `media` | file attachment input | `relation`, `accept` |

A `relation` field can also declare a `relationManager` (see
[Examples](/examples#relations)).

### Structured

| Type | Renders | Useful options |
| --- | --- | --- |
| `repeater` | repeatable rows of a nested form | `form`, `prompt`, `minItems`, `maxItems`, `sortableItems` |
| `nestedform` | a single embedded form | `form` (or `form.fields`), `default` |

Nested fields are full field schemas, so repeaters can contain repeaters and
their rules are validated recursively (`items.0.name`, ...).

### Content

| Type | Renders | Useful options |
| --- | --- | --- |
| `richtext` | rich text area | `placeholder` |
| `markdown` | markdown source editor | `placeholder` |
| `codeeditor` | monospace code area | `language`, `placeholder` |
| `colorpicker` | color input | - |

### Layout & meta

| Type | Renders | Useful options |
| --- | --- | --- |
| `section` | section heading/divider (no data) | `label`, `comment` |
| `partial` | October partial placeholder + hidden value | `path` |
| `hint` | read-only help box | `hint`, `comment`, `label` |
| `html` | raw HTML block | `html` |
| `markup` | alias of `html` | `html` |
| `button` | form button | `label`, `prompt` |

`section` and `partial` are non-data fields: they are skipped by validation,
save filtering and column whitelisting.

### Extension

| Type | Renders | Useful options |
| --- | --- | --- |
| `custom` | a widget registered under `schema.widget` | `widget` |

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

## Common field options

These apply to every widget:

| Option | Meaning |
| --- | --- |
| `label` | field label (defaults to a humanized field name) |
| `span` | grid width: `left`, `right`, `full`, `adaptive`, `auto` |
| `rules` | Laravel-style validation string, e.g. `required\|max:64\|email` |
| `required` | shorthand that prepends the `required` rule |
| `readOnly` / `readonly` | render read-only |
| `disabled` | render disabled |
| `hidden` | never render |
| `default` | initial value |
| `placeholder`, `hint`, `comment` | helper text |
| `dependsOn` | show only when the referenced field(s) are truthy |
| `trigger` | October-style `{ field, action, condition }` visibility/enablement |
| `attributes` | extra HTML attributes passed to the widget |

Conditional display is evaluated against the live form values, so a field can
appear as soon as its dependency is filled in.
