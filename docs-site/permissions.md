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

With `Perms == nil` everything is allowed (useful for local development).
Every resource route is wrapped:

- `RequireView` - read routes (list, edit, preview).
- `RequireManage` - create, store, update, delete, bulk delete and all
  relation mutations.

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

`view`/`manage` gate the routes; the `model*` keys are carried into the props
for finer-grained UI checks. The form and list pages receive `canView` /
`canManage`, and the UI hides actions accordingly.

## Uploads

`POST /admin/upload` and `GET /_quaestor/uploads/{file}` are authorized by:

1. `UploadPermission`, when configured - checked for every request;
2. otherwise `?resource=<name>` requires that resource's `manage` permission;
3. otherwise, if a `Perms` checker is configured, access is **denied**
   (fail closed);
4. with no checker at all, access is open.

Set `UploadPermission` if your uploads are not tied to a resource:

```go
adapter.UploadPermission = "uploads.manage"
```

## Builder

The Builder (and its API) is registered only when `Env` is `local` or
`development`. There is no permission key that can expose it in production.

## UI helpers

- `canManage` / `canView` props hide create, edit and delete actions.
- Permission keys are also passed to the layout for menu filtering
  (`permissions` prop).
