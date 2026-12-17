---
title: Permissions and auth
keywords: admin permissions, string permissions, Bouncer, authorization middleware
description: Permission checks in Quaestor - the Perms checker,
  RequireView/RequireManage, resource keys, uploads and Builder gating.
---


# Permissions & auth

Quaestor does not own authentication: the host application authenticates the
request and Quaestor asks a permission checker about string keys.

## The permission checker

```go
adapter := &laravelgo.Adapter{
    Perms: func(r *http.Request, key string) bool {
        user := currentUser(r)
        return user != nil && user.Can(key)
    },
}
```

With `Perms == nil` everything is allowed - valid only for local development:
outside `Env: local` / `development` the adapter's `Validate()` returns an
error and `RegisterRoutes` panics, because every permission check would
silently pass. Every resource route is wrapped:

- `RequireView` - read routes (list, preview, export).
- `RequireManage` - create, edit, store, update, delete, bulk delete, import
  and every relation route (including the `GET` that lists attached and
  available records).

## Resource permission keys

```yaml
permissions:
  view: todos.todos.view
  manage: todos.todos.manage
  modelView: todos.todos.view
  modelCreate: todos.todos.create
  modelUpdate: todos.todos.update
  modelDelete: todos.todos.delete
```

`view`/`manage` gate the routes, and the `model*` keys are enforced on top of
them: index/preview need `view` + `modelView`, create/store need `manage` +
`modelCreate`, edit/update need `manage` + `modelUpdate`, delete needs
`manage` + `modelDelete`. A top-level `requiredPermissions` list is checked on
every route as well. The index receives `canView`, `canManage`, `canCreate`,
`canUpdate` and `canDelete` props (forms receive the relevant subset), and the
UI hides actions accordingly.

## Uploads

Upload writes (`POST /admin/upload`) are authorized by:

1. `UploadPermission`, when configured - checked for every request;
2. otherwise `?resource=<name>` requires that resource's `manage` permission;
3. otherwise, if a `Perms` checker is configured, access is **denied**
   (fail closed);
4. with no checker at all, access is open.

Upload reads (`GET /_quaestor/uploads/{file}`) use the randomized file name as
a capability: they are open by default, while `UploadPermission` or
`?resource=<name>` enforce permissions when supplied (an unknown resource is
forbidden).

Set `UploadPermission` if your uploads are not tied to a resource, or if
stored files must not be readable by URL alone:

```go
adapter.UploadPermission = "uploads.manage"
```

## CSRF

Cookie-authenticated deployments must keep CSRF protection on the admin
routes. The UI sends `X-Requested-With` and, when the `XSRF-TOKEN` cookie is
present, an `X-XSRF-TOKEN` header on raw `fetch` mutations; the Go adapter
enforces a same-origin guard on state-changing requests by default (opt out
with `DisableSameOrigin`). See
[Uploads & security](/uploads#csrf-and-cross-origin-writes).

## Builder

The Builder (and its API) is registered only when `Env` is `local` or
`development`. There is no permission key that can expose it in production.

## UI helpers

- `canView` / `canCreate` / `canUpdate` / `canDelete` (and `canManage`) props
  hide the matching actions in lists and forms.
- Permission keys are also passed to the layout for menu filtering
  (`permissions` prop).

Expose the granted keys (optional, enables recursive menu filtering and
per-item checks):

```go
adapter.Permissions = func(r *http.Request) []string {
    return grantedPermissions(r)
}
```

Standalone middleware is available for custom routes:

```go
mux.Handle("GET /admin/reports", laravelgo.RequirePermission("reports.view", checker, reportsHandler))
```
