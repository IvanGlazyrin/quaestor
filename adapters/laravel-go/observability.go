package laravelgo

import (
	"errors"
	"log/slog"
	"net/http"
)

// logger returns the adapter's logger or the process default.
func (a *Adapter) logger() *slog.Logger {
	if a.Logger != nil {
		return a.Logger
	}
	return slog.Default()
}

// Validate reports configuration that would otherwise fail silently: a
// missing schema loader (every admin route 404s), repository (lists come
// back empty) or - outside local/development - a missing PermissionChecker
// (every permission check would pass). RegisterRoutes calls it and panics
// with the returned message.
func (a *Adapter) Validate() error {
	var problems []error
	if a.Loader == nil {
		problems = append(problems, errors.New(`Adapter.Loader is nil: set it with NewSchemaLoader("admin/resources", devMode)`))
	}
	if a.Repo == nil {
		problems = append(problems, errors.New("Adapter.Repo is nil: set it with NewSQLRepository(db, dialect) or a custom Repository"))
	}
	if a.Perms == nil && !a.devMode() {
		problems = append(problems, errors.New(`Adapter.Perms is nil outside local/development: every permission check would pass; wire a PermissionChecker or set Env=local for development`))
	}
	return errors.Join(problems...)
}

// fail logs the underlying error and answers the request with status. In
// local/development the error text is appended to the response so the
// developer sees it immediately; in production the body stays generic, so SQL,
// table names and filesystem paths never leak to the client.
func (a *Adapter) fail(w http.ResponseWriter, r *http.Request, status int, msg string, err error) {
	attrs := []any{"error", err, "status", status, "method", r.Method, "path", r.URL.Path}
	if res := r.PathValue("resource"); res != "" {
		attrs = append(attrs, "resource", res)
	}
	if status >= http.StatusInternalServerError {
		a.logger().Error(msg, attrs...)
	} else {
		a.logger().Warn(msg, attrs...)
	}
	body := msg
	if a.devMode() && err != nil {
		body += ": " + err.Error()
	}
	http.Error(w, body, status)
}

// warnUnknownHookTargets reports hook targets that are not loaded resources
// (typically a misspelled `resource:` name). Dev mode only, once per target.
func (a *Adapter) warnUnknownHookTargets() {
	if !a.devMode() || a.Loader == nil || a.Hooks == nil {
		return
	}
	loaded := map[string]bool{}
	for _, res := range a.Loader.Resources() {
		loaded[res.Resource] = true
	}
	for _, name := range a.Hooks.Targets() {
		if loaded[name] {
			continue
		}
		if !a.Hooks.markWarned(name) {
			continue
		}
		a.logger().Warn("hook registered for unknown resource",
			"resource", name,
			"hint", "check the YAML `resource:` name for a typo")
	}
}
