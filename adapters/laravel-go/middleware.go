package laravelgo

import (
	"net/http"
	"net/url"
	"strings"
)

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
			a.logger().Error("Adapter.Loader is nil: cannot resolve resource", "path", r.URL.Path)
			http.Error(w, "adapter misconfigured: Loader is nil", http.StatusInternalServerError)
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
		a.logger().Error("Adapter.Loader is nil: cannot resolve resource", "path", r.URL.Path)
		http.Error(w, "adapter misconfigured: Loader is nil", http.StatusInternalServerError)
		return nil, false
	}
	res, ok := a.Loader.Get(r.PathValue("resource"))
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	a.warnUnknownHookTargets()
	return a.hooks().apply(res), true
}

// RequireSameOrigin is the default same-origin CSRF guard for state-changing
// admin routes. It rejects state-changing requests whose Origin (or, when
// Origin is absent, Referer) is missing or names a different host than the
// request. Browsers send Origin on every non-GET request, so a mutation with
// neither header is rejected as well; non-browser clients either send the
// header or opt out via Adapter.DisableSameOrigin.
//
// It complements - it does not replace - CSRF tokens or SameSite cookies:
//
//	handler := laravelgo.RequireSameOrigin(mux)
//
// Behind a reverse proxy that rewrites Host, preserve the public host (or wrap
// only the routes that see it), otherwise legitimate requests are rejected.
func RequireSameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isSafeMethod(r.Method) {
			source := strings.TrimSpace(r.Header.Get("Origin"))
			if source == "" {
				source = strings.TrimSpace(r.Header.Get("Referer"))
			}
			if source == "" {
				http.Error(w, "same-origin check failed: missing Origin/Referer header", http.StatusForbidden)
				return
			}
			u, err := url.Parse(source)
			// "null" (sandboxed/opaque origin) parses with an empty host: reject.
			if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
				http.Error(w, "cross-origin request rejected", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin wraps a mutating handler with RequireSameOrigin unless the
// adapter opted out for non-browser clients.
func (a *Adapter) sameOrigin(next http.Handler) http.Handler {
	if a.DisableSameOrigin {
		return next
	}
	return RequireSameOrigin(next)
}

// isSafeMethod reports whether the method is defined as safe (read-only) by RFC 9110.
func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
