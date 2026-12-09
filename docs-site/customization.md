---
title: Customization
description: Extend Quaestor - custom widgets, custom list column renderers, flash messages, dark mode and theming.
keywords: custom admin widget, column renderer, shadcn theme, dark mode admin, flash messages
---

# Customization

Quaestor is designed to be extended without forking it: custom widgets,
custom list cell renderers, your own flash messages and a themeable UI.

## Custom widgets

Register a React component under a name, then reference it from YAML:

```ts
import { registerWidget } from "@quaestor/ui";

registerWidget("rating", RatingWidget);
```

```yaml
form:
  fields:
    score: { label: Score, type: custom, widget: rating }
```

A widget receives the standard `WidgetProps`:

```tsx
import type { WidgetProps } from "@quaestor/ui";

function RatingWidget({ value, onChange, schema, disabled, readonly }: WidgetProps<number>) {
  const current = Number(value) || 0;
  return (
    <div role="radiogroup" aria-label={schema.label ?? "Rating"}>
      {[1, 2, 3, 4, 5].map((n) => (
        <button
          key={n}
          type="button"
          role="radio"
          aria-checked={n === current}
          aria-label={`${n} stars`}
          disabled={disabled || readonly}
          onClick={() => onChange(n)}
        >
          {n <= current ? "★" : "☆"}
        </button>
      ))}
    </div>
  );
}
```

`WidgetProps` includes `name`, `value`, `onChange`, `onBlur`, `schema`,
`disabled`, `readonly`, `error`, `options`, `control`, `uploadUrl` and
relation helpers. Register the same name under `widget:` for aliases.

You can see a live `rating` widget on the [Widgets](/widgets) page.

### Registering at runtime

The widget registry is global (`registerCustomWidget`/`registerWidget`) and
both are part of the `@quaestor/ui` public API
(`packages/ui/src/index.ts`). The prebuilt embed bundle (`quaestor-ui.js`)
does not expose them at runtime yet - today you register custom widgets where
you build the UI bundle. A runtime registration API is a planned addition.

## Custom column renderers

List cells are resolved through a renderer registry:

```ts
import { registerColumnRenderer } from "@quaestor/ui";

registerColumnRenderer("link", (value, column, record) => (
  <a href={String(value)}>{String(record.title ?? value)}</a>
));

registerColumnRenderer("dot", (value) => (
  <span className={value ? "text-green-600" : "text-muted-foreground"}>
    {value ? "●" : "○"}
  </span>
));
```

```yaml
list:
  columns:
    - { name: website, label: Site, renderer: link }
    - { name: is_done, label: Done, renderer: dot }
```

A renderer is `(value, column, record) => ReactNode`. `column.renderer` wins
over the column `type`, so you can keep the type hint and override only the
display.

## Flash messages

Backends send flash messages as Inertia shared props; the layout shows them as
Sonner toasts:

```ts
{ flash: { success: "Saved.", error: "Delete failed." } }
```

In the Go adapter the save/delete responses set them automatically, and the
text comes from the resource:

```yaml
customMessages:
  flashSave: Saved.
  flashCreate: Created.
  flashUpdate: Updated.
  flashDelete: Deleted.
```

## Dark mode

The UI ships light and dark themes and follows the system preference with a
manual toggle in the header. Custom widgets should use the shared CSS
variables so both themes work:

```tsx
<div className="rounded-md border bg-card p-3 text-card-foreground">
  <span className="text-muted-foreground">Works in light and dark</span>
</div>
```

Prefer Tailwind tokens (`bg-card`, `text-muted-foreground`, `border`) or the
raw CSS variables (`var(--border)`, `var(--foreground)`) over hardcoded colors.

## Theming the panel

The base design tokens live in `packages/ui/src/styles/globals.css`
(shadcn/ui variables: `--background`, `--foreground`, `--primary`, `--border`,
`--radius`, ...). Override them in your app stylesheet to match your brand -
every component reads from the same tokens.
