# Configurable navigation, branding, icons, and refreshed defaults

Date: 2026-12-10
Status: draft for review
Scope: Quaestor `@quaestor/spec`, `@quaestor/ui`, Go reference adapter; PHP/Adonis later

## Problem

`AppLayout` currently renders a fixed left sidebar containing flat permission-filtered groups. `NavigationItem` already has a `icon?: string`, `order`, `permission`, and `url`, but icons render only as Lucide names. `NavigationGroup` cannot contain children, and there is no layout switching, branding logo, alternate navigation styles, responsive navigation trigger, or mobile drawer. The current active check uses `currentUrl.startsWith(item.url)`, which can mark `/admin/todosX` active for `/admin/todos`.

## Goal

Provide an opt-in, backwards-compatible navigation system with:

- recursive tree navigation (`children` at any depth; optional collapsible branches);
- layout modes `sidebar` or `top`;
- sidebar placement `left` or `right`;
- style presets `modern`, `classic`, `compact`;
- tree/flat mode; collapsible tree mode;
- branding: title, logo image URL, alt text, home href, optional Lucide logo icon fallback;
- per-item icons: existing `icon` Lucide name or `iconUrl` image; per-group icons where applicable;
- preserve `permission`, `hidden`, `order`, `label`, `url`, `resource`;
- responsive drawer for sidebar and top layouts on small screens;
- accurate active state + active ancestor state; current page uses `aria-current="page"`, expanded branches use `aria-expanded`; permissions filter every descendant;
- nicer but shadcn-compatible defaults: spacing, typography, focus, hover, active accent, subtle surface/shadow, group hierarchy, truncation, transitions; `prefers-reduced-motion`, forced-colors, keyboard-visible focus; `modern` default only for explicitly configured `navigationConfig`, existing apps unchanged unless opted in;
- configurable through `AppLayout` props and shared Inertia props.

## Non-goals

- Rebuilding every shadcn component or replacing shadcn.
- Runtime registration of arbitrary React icon components from backend adapters. `iconUrl` covers custom icons; `AppLayout` may accept a renderer injection in a later iteration.
- Application menu semantics (`role="menu"`, arrow-key command menus). This is site navigation; native links remain Tab-navigable; collapsible buttons use native Enter/Space.
- Builder UI for editing global navigation. Per-resource Builder already handles `navigation.group`, `navigation.order`, permissions and resource `icon`; global layout editing comes later.
- Implementing the same wiring in PHP/Adonis in the first iteration. Contract fields are additive and optional.
- Theming arbitrary colors per node. Use `navigationConfig.style` presets + existing CSS variables.

## Public contract

In `spec/inertia-contract.ts`:

```ts
export type NavigationLayoutMode = "sidebar" | "top";
export type NavigationSide = "left" | "right";
export type NavigationStyle = "modern" | "classic" | "compact";

export interface NavigationBranding {
  /** App title; falls back to AppLayout.title, then Quaestor. */
  title?: string;
  /** Logo image URL. */
  logoUrl?: string;
  /** Logo alt; empty when logo is decorative beside title. */
  logoAlt?: string;
  /** Brand href; defaults to `/`. */
  href?: string;
  /** Lucide icon name used when logoUrl is not set. */
  icon?: string;
}

export interface NavigationConfig {
  /** `sidebar` (default) or horizontal `top`. */
  layout?: NavigationLayoutMode;
  /** Sidebar placement; default left. */
  side?: NavigationSide;
  /** Visual preset; default classic for backwards compatibility. */
  style?: NavigationStyle;
  /** Render children; default true when children exist. */
  tree?: boolean;
  /** Branch expand/collapse; default true in tree mode. */
  collapsible?: boolean;
}

// recursive item; existing fields retained
export interface NavigationItem {
  resource: string;
  label: string;
  icon?: string;       // Lucide icon name
  iconUrl?: string;    // custom image icon
  url: string;
  permission?: string;
  order?: number;
  hidden?: boolean;    // if contract adds; already Go has hidden source
  children?: NavigationItem[];
}

export interface NavigationGroup {
  label: string;
  items: NavigationItem[];
  order?: number;
  icon?: string;
  iconUrl?: string;
}

export interface SharedProps {
  // ...
  navigationConfig?: NavigationConfig;
  branding?: NavigationBranding;
}
```

`AppLayoutProps` adds `navigationConfig?`, `branding?`; `navigation` remains `NavigationGroup[]`. `title` remains. `sidebarFooter` remains. No existing field changes.

The v1 contract intentionally omits `widthRem`; KISS. A `style` preset already controls density; custom width uses existing CSS variable `--quaestor-sidebar-width`.

## Rendering architecture

`AppLayout` chooses `navigationConfig?.layout ?? "sidebar"`, `side ?? "left"`, `style ?? "classic"`, `tree ?? true`, `collapsible ?? true`. A `data-navigation-layout`, `data-navigation-side`, `data-navigation-style`, `data-navigation-tree` on root lets CSS scope.

Shared pure helpers (tested independently):

```ts
function canSee(item, perms): boolean
function filterNavigation(items, perms, query?): NavigationItem[] // permission filtering recursively
function isCurrent(url, currentUrl): boolean // exact path + `/` boundary
function hasActiveDescendant(item, currentUrl): boolean
function splitNavigation(...): ...
```

One `NavigationTree` component renders recursive items. It receives `depth`, `currentUrl`, `expanded`, `onToggle`, `compact`, `showIcons`. Leaf = `<Link href={item.url} aria-current={current ? "page" : undefined}>`. Branch = `<button type="button" aria-expanded={expanded} aria-controls={id}>` + link, or a `Collapsible`. Branch can also link when `item.url` exists; clicking label navigates, clicking chevron toggles. Use stable IDs from sanitized path / React `useId`, not label alone.

**Sidebar layout:** persistent `<aside>` on desktop; `Sheet` mobile trigger in header; header logo + title; scrollable nav; footer; left/right. Nested levels rendered with `ul/li`, depth styling, connector accent, not headings alone. Groups render `SidebarGroupLabel`-equivalent heading; in `tree` mode, top-level groups can also be collapsible. In flat mode only one level renders; if `tree=false`, nested `children` are flattened? Prefer hide children (clear semantic) and document. Flatten recursive descendants with no indentation? Choose **hide children when tree=false**, explicitly.

**Top layout:** horizontal header with brand; top-level items/groups. `children` in `tree` mode render as expandable inline/dropdown. Use shadcn `DropdownMenu` only if accessible links + submenus are straightforward; otherwise implement a simple `Popover` with recursive `NavigationTree`. Recommended: `Popover` + nested `NavigationTree`, not `role=menu`, because navigation links stay links. Top groups render group heading + popover trigger; top-level leaves render direct links. Same items, no duplicated schemas. Mobile uses Sheet with recursive tree.

**Branding component:** 
```tsx
<Link href={branding.href ?? "/"} className="brand">
  {branding.logoUrl ? <img src={...} alt={logoAlt ?? ""} /> : icon...}
  <span>{branding.title ?? title}</span>
</Link>
```
If `logoAlt` describes logo and title also shown, alt can be empty. Do not inject arbitrary HTML/SVG. Existing `withBase`? Inertia `Link`. `img src` passes URL.

**Icons:** `ItemIcon` chooses `iconUrl` `<img alt="" aria-hidden="true">`; else Lucide `icons[PascalCase(icon)]`; fallback `CircleDot`/`Dot`. Currently fallback returns null; use fallback only when icon name provided and unknown? Keep null for no icon. `aria-hidden`. RegisterBuiltin `icons` dynamic already.

## Backend wiring

Go `NavigationItem` adds `IconURL`, `Children`. `NavigationGroup` adds `Icon`, `IconURL`. `sharedProps` emits `navigationConfig`, `branding`. `Adapter` adds `NavigationConfig`, `Branding`. Navigation building should sort `order` recursively and filter `hidden`; existing `Loader.Navigation` filters permissions at top-level. Move recursive permission filtering responsibility to UI but backend should pre-filter too when `Perms` known.

Resource `navigation` per-resource currently `group`, `order`, `hidden`, `url`, plus top-level `icon`. Add optional per-resource `navigation.icon`, `navigation.iconUrl`, `navigation.children`, `navigation.parent`, `navigation.tree` only if needed to build tree. **V1** does not add per-resource hierarchy keys; apps can construct nested `NavigationGroup[]`. Builder global layout not included.

PHP/Adonis are not changed; additive contract does not break them.

## Styling

Keep shadcn tokens. Scope style presets under `[data-navigation-style="..."]`.

- **classic** preserves current output unless `navigationConfig` is supplied; `tree`, `layout`, `side`, branding can still be selected.
- **modern** (opt-in): sidebar `w-64`, softer border `--border`, `bg-sidebar`, active item with accent bar + `bg-accent`, icon accent, hover translate none (avoid layout shift), group label refinement, header brand with rounded logo, content cards unchanged; subtle `shadow-sm`, `rounded-lg`, transitions `background-color`, `color`, `box-shadow`, `transform`; active uses `aria-current`, not color only.
- **compact** reduces row height `h-7`, `py`, `gap`, font size, group spacing; icons remain `size-4`; no text loss.
- `side=right`: border-left vs border-right, sheet slides from right.
- `top`: `sticky top-0 z-40`, `h-14` or `h-16`, horizontal gap, border-bottom, content `pt` unaffected; brand + nav + theme actions; group popover; same active styles.

All custom styling uses CSS variables; no hardcoded dark colors. Focus `focus-visible`. `@media (prefers-reduced-motion: reduce)`. `@media (forced-colors: active)`. Truncation does not remove accessible name. Group + item labels remain readable. Touch targets remain at least 44px on coarse pointers.

## State

- `expandedBranches` local `Set<string>`, initialized from `hasActiveDescendant` + saved localStorage when `collapsible`. Key `quaestor-navigation-expanded:<app title>`. SSR-safe; no reads during render. `currentUrl` changes auto-expand active ancestors but does not override user's explicit collapse unless active descendant is newly entered.
- mobile `mobileOpen` local; close on navigation; native focus restoration via Sheet.
- no global store.

## Error handling

- `navigation=[]` keeps current empty message.
- `navigation=undefined` renders no items, not crash.
- `children=[]` renders leaf.
- `children` cycles are defensively cut by tracking visited IDs; duplicate URLs can render but keys must include path/index.
- invalid `icon`, `iconUrl`, `logoUrl`, `href` render no icon/fallback or plain href; no throw.
- unknown layout/side/style values fall back to defaults.
- permissions unknown behavior preserved: `permissions.size===0` means show; otherwise required `permission` must be in `permissions`. Filter recursively but preserve a permitted branch if a permitted descendant exists. Policy choice: permission on a parent requires parent permission; child permissions still checked independently. Document.
- `hidden=true` filtered if contract supports.
- `currentUrl` empty => no active items.

## Tests

Unit:
1. recursive tree renders arbitrary depth; branch `aria-expanded`; chevron toggles; leaf navigation; flat mode hides children.
2. permission filtering retains permitted descendants correctly; `"*"` not implicitly granted (preserve current behavior).
3. active exact + nested matching does not false-positive `/admin/todosX`; active ancestor styling + `aria-current`.
4. layout `sidebar/top`; `side left/right`; `style` `classic/modern/compact`; fallback invalid values.
5. `tree` + `collapsible`.
6. branding title fallback; `title` + `logoUrl` + `logoAlt` + `href`; Lucide fallback; `iconUrl`.
7. per-item + per-group icons; no icon = unchanged.
8. responsive trigger + Sheet rendered; mobile close.
9. no navigation; empty label; duplicate labels; invalid `iconUrl`.
10. AppLayout passthrough from Inertia pages.
11. Go contract emits `navigationConfig`, `branding`, recursive `children`, icons; existing tests unchanged.
12. JSON Schema accepts additive fields if per-resource additions are implemented.

Integration: render a representative 3-level tree in sidebar/top + left/right + modern/compact + custom logo; run existing Form/List tests; `npm test`, typecheck, build; `go test`, `go vet`; docs page + examples. Browser check if attached; otherwise report not visually verified. Rebuild embedded `adapters/laravel-go/ui/dist`; sync.

## Documentation

Add `docs-site/customization.md` section + `docs-site/configuration.md` `navigationConfig` + `branding`; add examples for recursive tree, top, right sidebar, logo, Lucide/custom icons, permissions, styles. Keep contract fields documented as optional.

## Release compatibility

Additive optional fields; existing flat navigation + `title` + `icon` unchanged. Existing default rendering should remain unless `navigationConfig` or `branding` is provided. No change to October `navigation.group/order` semantics. No new dependency if existing `Sheet`, `Popover`, `Collapsible`, `ScrollArea`, `lucide-react`, shadcn are reused. No raw HTML injection.

## Review checklist

- [x] no placeholders; scope bounded; additive contract
- [x] tree / layout / side / style / branding / icons are explicit
- [x] accessibility + responsive + active + permissions + errors
- [x] Go + UI + docs + tests + embedded assets
- [x] PHP/Adonis explicitly deferred
