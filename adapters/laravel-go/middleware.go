package laravelgo

import "net/http"

// Permission middleware (SOLID: separated from routing/CRUD).

// RequireView enforces permissions.view for a resource.
func (a *Adapter) RequireView(next http.HandlerFunc) http.Handler {
	return a.requirePermission(func(res *Resource) string { return res.Permissions.View }, next)
}

// RequireManage enforces permissions.manage for a resource.
func (a *Adapter) RequireManage(next http.HandlerFunc) http.Handler {
	return a.requirePermission(func(res *Resource) string { return res.Permissions.Manage }, next)
}

// requirePermission is the shared guard (DRY).
func (a *Adapter) requirePermission(key func(res *Resource) string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, ok := a.Loader.Get(r.PathValue("resource"))
		if !ok {
			http.NotFound(w, r)
			return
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
	res, ok := a.Loader.Get(r.PathValue("resource"))
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	return a.hooks().apply(res), true
}
