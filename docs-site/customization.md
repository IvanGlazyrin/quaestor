---
title: Customization
description: Extend Quaestor - custom widgets, custom list column renderers, flash messages, dark mode and theming.
keywords: custom admin widget, column renderer, shadcn theme, dark mode admin, flash messages
---

# Customization

Quaestor is designed to be extended without forking it: custom widgets,
custom list cell renderers, your own flash messages and a themeable UI.

## Importing the UI package

`@quaestor/ui` is an internal workspace package (`"private": true`): it is not
published to npm, but inside this repository a host app can import it as a
normal React library.

- `@quaestor/ui` - the library entry (`dist/lib/index.js`, types in
  `dist/lib/index.d.ts`). React, React DOM and Inertia are externals: the host
  app provides them.
- `@quaestor/ui/styles.css` - the compiled stylesheet (Tailwind + shadcn
  tokens).
- `@quaestor/ui/embed` - the standalone browser bundle (`quaestor-ui.js`) that
  backend adapters embed. It boots Inertia from the page's `data-page` and is
  not meant to be imported as a module.

```tsx
import { Button, Input, Field, FieldLabel, FieldError, cn } from "@quaestor/ui";
import "@quaestor/ui/styles.css";
```

Alongside the engines and registries, the library entry exports the primitives
custom widgets usually need: `Button` (+ `buttonVariants`), `Input`, the
`Field` family (`Field`, `FieldLabel`, `FieldDescription`, `FieldError`,
`FieldGroup`, `FieldLegend`, `FieldSeparator`, `FieldSet`, `FieldContent`,
`FieldTitle`) and `cn`. Contract types and runtime helpers from
`@quaestor/spec` are re-exported too - including `emptyListQuery`, which a
type-only re-export would have dropped.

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
`disabled`, `readonly`, `error`, `options`, `control`, `uploadUrl` /
`resourceName` and relation helpers. Register the same name under `widget:`
for aliases.

The live gallery below includes the `rating` widget (the "custom -> rating"
card) alongside the built-ins:

<WidgetPreview />

### Registering at runtime

The prebuilt embed bundle (`quaestor-ui.js`) exposes a runtime API on
`window.Quaestor` before the Inertia app mounts, so custom widgets and column
renderers can be registered from a plain script without rebuilding the bundle:

```html
<script>
  window.QuaestorCustomizations = [
    (api) => {
      api.registerWidget("rating", RatingWidget);
      api.registerColumnRenderer("dot", dotRenderer);
    },
  ];
</script>
<script src="/_quaestor/assets/quaestor-ui.js"></script>
```

`window.Quaestor` exposes `registerWidget`, `registerColumnRenderer`,
`widgetRegistry`, `columnRendererRegistry` and `registerBuiltinWidgets`. If the
host page installed an API earlier, its properties win over the library
defaults; customizers run after the API object is installed.

Customizers can also be added after the bundle has loaded: pushing onto
`window.QuaestorCustomizations` (or assigning a new array) runs them
immediately against the installed API, and each customizer runs at most once.

```html
<script src="/_quaestor/assets/quaestor-ui.js"></script>
<script>
  // Late registration - no rebuild, no reload.
  window.QuaestorCustomizations.push((api) => {
    api.registerWidget("rating", RatingWidget);
  });
</script>
```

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
display. `columnRendererRegistry` mirrors `widgetRegistry`: `register`,
`registerCustomRenderer`, `unregister`, `has`, `get`, `list` and `resolve`.

## Localization

The UI ships Russian (default) and English dictionaries (`ru`, `en` are
exported from `@quaestor/ui`). Backends localize it through shared Inertia
props:

- `locale` - language tag (`en`, `en-US`, ...); anything not starting with
  `en` falls back to Russian.
- `translations` - flat overrides keyed by translation key (`common.save`) or
  by the canonical Russian source text (`"Сохранить"`).

The Go adapter forwards `Adapter.Locale` and `Adapter.Translations`:

```go
adapter.Locale = "en"
adapter.Translations = map[string]string{"common.save": "Apply"}
```

Embedding the UI yourself? Wrap the tree in `I18nProvider` and translate in
components with `useT()` / `useLocale()`, or call `translate()` outside React:

```tsx
import { I18nProvider, useT, useLocale, translate } from "@quaestor/ui";

function Toolbar() {
  const t = useT();
  const locale = useLocale(); // "en"
  return (
    <button>
      {t("common.save")} ({locale})
    </button>
  );
}

<I18nProvider locale="en" translations={{ "common.save": "Apply" }}>
  <Toolbar />
</I18nProvider>;

translate("common.range", { from: 1, to: 20, total: 42 }, undefined, "en");
// "1–20 of 42"
```

The full key list lives in `packages/ui/src/lib/i18n.tsx` (`ru` is the source
dictionary; every key must exist in both dictionaries). Prefer key overrides:
a source-text override affects every key that shares that Russian text.

Backend-generated text is separate: Go breadcrumbs follow `Adapter.Locale`,
but flash and validation messages are not translated by the adapter unless the
host supplies them.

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
  flashCreate: Created.
  flashUpdate: Updated.
  flashDelete: Deleted.
```

The Go adapter reads `flashCreate`, `flashUpdate`, `flashDelete` and
`notFound`; `flashSave` is accepted by the contract but currently unused.

## Record actions (October `onXxx`)

October controllers answer AJAX handlers (`onSave`, `onDelete`, `onMove`,
`onCheckDevice`, ...) declared on buttons as `data-request: onSave`. Quaestor
keeps the same YAML shape and adds one universal endpoint:

```
POST {BaseURL}/{resource}/{id}/actions/{handler}
```

- Body: the action payload as JSON (or form fields) - `data-request-data`,
  flat, like October's form post but without `_handler` (the handler is in the
  path).
- Permissions: `permissions.manage` **and** the October model permission
  `permissions.modelUpdate` by default (actions mutate a record). Register a
  narrower or wider key per action with
  `Hooks.RegisterActionPermission(resource, handler, key)` - e.g. `modelDelete`
  for `onDelete`; an empty key skips the model check. Delete-like handlers can
  still perform their own extra checks.
- Unknown handler: `404`; a hook error or panic: `500` (logged, never a crash).
- Success: `200` with `{ "ok": true, "handler": "onSave", "data": {...},
"redirect": "...", "flash": { "type": "success", "message": "Saved" } }`
  (every field except `ok`/`handler` is optional). Failures answer
  `{ "ok": false, "error": "..." }`.

Handlers are extension hooks, so no adapter fork is needed:

```go
adapter.Hooks.RegisterAction("todos", "onSave", func(ctx laravelgo.ActionContext) (laravelgo.ActionResult, error) {
    // ctx.Resource is the resource schema, ctx.ID the record id,
    // ctx.Data the posted payload, ctx.Request the HTTP request.
    if err := doSomething(ctx.ID, ctx.Data); err != nil {
        return laravelgo.ActionResult{}, err // -> 500
    }
    return laravelgo.ActionResult{
        Data:     map[string]any{"checked": true}, // returned to the UI
        Flash:    &laravelgo.ActionFlash{Type: "success", Message: "Saved"},
        Redirect: "/admin/todos", // optional SPA navigation
    }, nil
})

// Fallback for every resource (an exact registration wins over the wildcard).
adapter.Hooks.RegisterAction("*", "onCheckDevice", checkDevice)
```

On the UI side the button reads the October attributes (see
[Widgets → Button actions](/widgets#button-actions-october-onxxx)):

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

`data-request-update` currently reloads the page props (Inertia partial
reload); mapping the value to named partials, and `data-request-success` /
`data-request-error` JS snippets, are not implemented. The action URL is
derived from the current edit page (`/admin/todos/7/edit` ->
`/admin/todos/7/actions/onSave`); `data-request-url` overrides it explicitly.
The preview page renders the form read-only, so action buttons have no URL
there and stay disabled.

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

## Navigation layout + branding

`AppLayout` accepts recursive `navigation`, optional `navigationConfig`, and
optional `branding`. `ResourceIndex`, `ResourceForm`, and `Builder` forward
the same shared props. Every new field is optional; the defaults stay
`sidebar` / `left` / `classic` with the existing `title` + `icon` contract.
The recursive renderer and responsive drawer are additive but do change
markup for nested items and add a mobile navigation trigger.

```tsx
import { AppLayout } from "@quaestor/ui";
import type { NavigationGroup } from "@quaestor/spec";

const navigation: NavigationGroup[] = [
  {
    label: "Operations",
    icon: "folder",
    order: 10,
    items: [
      {
        resource: "sheds",
        label: "Sheds",
        url: "/admin/shed",
        icon: "check-square", // Lucide icon name
        order: 10,
        permission: "farm.sheds.view",
        children: [
          {
            resource: "shed-archive",
            label: "Archived sheds",
            url: "/admin/shed/archive",
            iconUrl: "/images/archive.svg", // custom image icon
            children: [{ resource: "shed-2025", label: "2025", url: "/admin/shed/archive/2025" }],
          },
        ],
      },
      { resource: "tags", label: "Tags", url: "/admin/tag", iconUrl: "/images/tag.svg" },
    ],
  },
];

<AppLayout
  title="Farm"
  navigation={navigation}
  currentUrl="/admin/shed/archive/2025"
  permissions={["farm.sheds.view"]}
  navigationConfig={{
    layout: "sidebar", // "sidebar" (default) | "top"
    side: "left", // "left" (default) | "right"; sidebar placement
    style: "modern", // "classic" (default) | "modern" | "compact"
    tree: true, // render recursive children; default true
    collapsible: true, // expand/collapse branches; default true
  }}
  branding={{
    title: "Farm Admin", // overrides `title`
    logoUrl: "/images/logo.svg",
    logoAlt: "Farm Admin",
    href: "/admin",
    icon: "sprout", // Lucide fallback when no logoUrl
  }}
>
  {/* page content */}
</AppLayout>;
```

### Layouts and placement

- `layout: "sidebar"` renders a desktop sidebar + responsive drawer.
- `layout: "top"` renders a sticky horizontal header + nested Popover
  navigation + responsive drawer.
- `side: "right"` moves the sidebar to the right (and the mobile drawer to
  the right); `side: "left"` is the default.
- `sidebar` uses `--quaestor-sidebar-width`, defaulting to `16rem`.
- `style: "classic"` keeps the default preset; `modern` and `compact` are
  opt-in presets that add density/surface changes.
- `style: "modern"` adds surfaces, branding, active accent, hover/focus
  styling and spacing. `style: "compact"` reduces row + group density.

### Command palette

Ctrl/Cmd+K opens a command palette over the navigation tree: type to filter,
Enter or click to go to a page. A search trigger in the header (with the
platform shortcut hint) opens it too, and the shortcut is ignored while an
input, textarea or rich-text/code editor is focused so those keep Ctrl/Cmd+K.
It lists only entries the current user may see (it consumes the same
permission-filtered navigation as the sidebar), so it needs no extra
configuration. Navigation uses the same split as the
sidebar links (Inertia `router.visit` for internal URLs,
`window.location.assign` otherwise); `AppLayout` does not expose a routing
override. Labels come from the `palette.*` translation keys and can be
overridden with `translations` like any other UI text:

```tsx
<AppLayout
  // ...
  translations={{
    "palette.title": "Jump to",
    "palette.description": "Search every page you can access",
    "palette.placeholder": "Search pages…",
    "palette.noResults": "No matching page.",
  }}
>
  {/* page content */}
</AppLayout>
```

The same overrides work from a backend through `Adapter.Translations` (see
[Localization](#localization)). `CommandPalette` itself accepts
`onNavigate(url)` for tests or custom routers, but it is an internal
component and `AppLayout` does not forward that prop.

### Tree semantics

Every `NavigationItem` can contain `children`; recursive permission checks
apply at every level. `order` sorts siblings in adapters that sort navigation;
you can also pre-sort. `aria-current="page"` marks the exact current page. Active matching
additionally includes a `/` child-page boundary (`/admin/todosX` and
`/admin/todos-old/1` are not active when `/admin/todos` is the target), and
`/admin/todos/1`, `/admin/todos/1/edit`, query strings, hashes, and trailing
slashes count when appropriate. Active ancestors are marked + expanded when
`currentUrl` enters a permitted descendant; permission-only re-renders never
reopen explicitly collapsed branches. Expansion + user choices persist in
browser `localStorage`. Invalid runtime values are safe; malformed links fall
back to `/`, and `branding.title=""` uses the next title fallback.
`tree: false` hides descendants; `collapsible: false` renders permitted
descendants expanded without chevrons. Unknown icons, empty `children`, empty
navigation, invalid images, and cycles are rendered safely.

`icon` uses a Lucide icon name. `iconUrl` uses an image URL and takes
precedence; `NavigationGroup` supports the same icons. Custom React icon
components are not injected through backend schemas; no arbitrary HTML or SVG
is embedded. Group `label`, per-resource `navigation.group`, `navigation.order`,
`navigation.hidden`, and item `permission` keep their existing meanings.
Permission checks require the named permission only when permissions are known;
items without `permission` remain visible. A denied parent is kept only as a
non-link branch when a permitted descendant survives; the parent's permission
never grants its children access.

The adapter supplies `currentUrl` for active matching. Hosts that build nested
navigation themselves should also supply `permissions` (the Go adapter's
optional `Permissions` provider) so child permissions can be enforced in the UI.

The Go reference adapter builds flat navigation from `admin/resources/*.yaml`
by default. Hosts can inject a full recursive tree with `Adapter.Navigation`
(static) or `Adapter.NavigationFunc` (per request); recursive `children`, item
`iconUrl` and group icons are rendered then, and permission filtering is
applied at every level.

Keyboard navigation uses native links + buttons, `aria-current="page"`,
`aria-expanded`, `aria-controls`, focus-visible styling, responsive drawer,
`prefers-reduced-motion`, `forced-colors`, and coarse-pointer targets. This
is navigation, not `role="menu"`.

## Theming the panel

The base design tokens live in `packages/ui/src/styles/globals.css`
(shadcn/ui variables: `--background`, `--foreground`, `--primary`, `--border`,
`--radius`, ...). Override them in your app stylesheet to match your brand -
every component reads from the same tokens.
