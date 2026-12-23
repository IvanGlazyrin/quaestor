package quaestor

import (
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/auth"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

// permissionChecker bridges the adapter's string permission keys to the host
// application. Precedence:
//
//  1. Options.Perms: the application decides, with the request at hand.
//  2. Options.Authorize: policies decide, with the request context (and so the
//     authenticated user) at hand.
//  3. local/development: allow everything, matching the adapter's own default
//     outside production.
//  4. Otherwise: allow authenticated users only. This is a real check, but a
//     weak one: wire Perms or Authorize for per-key authorization.
func permissionChecker(opts Options, dev bool) laravelgo.PermissionChecker {
	return func(r *http.Request, key string) bool {
		switch {
		case opts.Perms != nil:
			return opts.Perms(r, key)
		case opts.Authorize != nil:
			err := opts.Authorize(r.Context(), key)
			if err == nil {
				return true
			}
			var denial *auth.Denial
			if errors.As(err, &denial) {
				return false
			}
			slog.Default().Error("quaestor: permission check failed", "permission", key, "error", err)
			return false
		case dev:
			return true
		default:
			// auth.ID reads the guard without knowing the user type and
			// returns "" for guests and for routes without authentication.
			return auth.ID(r.Context()) != ""
		}
	}
}
