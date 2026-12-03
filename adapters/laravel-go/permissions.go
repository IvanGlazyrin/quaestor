package laravelgo

import "net/http"

// PermissionChecker reports whether the current user holds a string permission key.
type PermissionChecker func(r *http.Request, key string) bool

// RequirePermission middleware enforces a string permission key.
// Empty key => allowed. checker nil => allowed (app didn't wire auth).
func RequirePermission(key string, checker PermissionChecker, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key == "" || checker == nil || checker(r, key) {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "forbidden", http.StatusForbidden)
	})
}
