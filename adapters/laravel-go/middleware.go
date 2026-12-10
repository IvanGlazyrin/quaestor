package laravelgo

import "net/http"

// Permission middleware (SOLID: separated from routing/CRUD).

// RequireView enforces permissions.view for a resource.
func (a *Adapter) RequireView(next http.Handler) http.Handler {
	return a.requirePermission(func(res *Resource) string { return res.Permissions.View }, next)
}

// RequireManage enforces permissions.manage for a resource.
func (a *Adapter) RequireManage(next http.Handler) http.Handler {
	return a.requirePermission(func(res *Resource) string { return res.Permissions.Manage }, next)
}

// RequireModel enforces an October-style model* permission in addition to the
// controller-level view/manage guard. action is one of view|create|update|delete.
func (a *Adapter) RequireModel(action string, next http.Handler) http.Handler {
	return a.requirePermission(func(res *Resource) string { return modelPermission(res, action) }, next)
}

func modelPermission(res *Resource, action string) string {
	if res == nil {
		return ""
	}
	switch action {
	case "view":
		return res.Permissions.ModelView
	case "create":
		return res.Permissions.ModelCreate
	case "update":
		return res.Permissions.ModelUpdate
	case "delete":
		return res.Permissions.ModelDelete
	default:
		// Unknown action must never silently disable the check.
		return "\x00invalid-permission-action"
	}
}

// requirePermission is the shared guard (DRY).
func (a *Adapter) requirePermission(key func(res *Resource) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.Loader == nil {
			http.NotFound(w, r)
			return
		}
		res, ok := a.Loader.Get(r.PathValue("resource"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		for _, required := range res.RequiredPermissions {
			if !a.can(r, required) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		if !a.can(r, key(res)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// resource resolves + applies hooks, 404 on unknown.
func (a *Adapter) resource(w http.ResponseWriter, r *http.Request) (*Resource, bool) {
	if a.Loader == nil {
		http.NotFound(w, r)
		return nil, false
	}
	res, ok := a.Loader.Get(r.PathValue("resource"))
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	return a.hooks().apply(res), true
}
