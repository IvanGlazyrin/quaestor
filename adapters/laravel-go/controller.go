package laravelgo

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Adapter wires SchemaLoader + Repository + hooks + permissions + embedded UI.
type Adapter struct {
	Loader           *SchemaLoader
	Repo             Repository
	Hooks            *Hooks
	Perms            PermissionChecker
	Dialect          Dialect
	AssetURL         string // base URL serving embedded UI (default "/_quaestor/assets")
	BaseURL          string // default "/admin"
	InertiaVersion   string // Inertia asset version (default "1", see DefaultInertiaVersion)
	UploadDir        string
	UploadURL        string // base URL serving uploaded files (default "/_quaestor/uploads")
	UploadPermission string // optional permission key checked on POST /admin/upload
	MaxUploadBytes   int64
	Env              string // local|development|production; Builder only in local/development
	// DisableSameOrigin turns off the default same-origin CSRF guard on
	// state-changing routes. Only for non-browser clients that cannot send
	// Origin/Referer; the browser admin UI works with the guard on.
	DisableSameOrigin bool
	// Logger receives operational errors; slog.Default() when nil.
	Logger           *slog.Logger
	NavigationConfig *NavigationConfig
	Branding         *NavigationBranding
	// Navigation optionally supplies a curated navigation tree. When set, the
	// loader-built tree is not used. Permissions are still enforced recursively.
	Navigation []NavigationGroup
	// NavigationFunc builds the tree per request (takes precedence over Navigation).
	NavigationFunc func(*http.Request) []NavigationGroup
	// Locale/Translations are forwarded to the UI i18n layer.
	Locale       string
	Translations map[string]string
	// Permissions optionally exposes the granted permission keys to the UI so it
	// can enforce per-item (especially recursive child) visibility.
	Permissions func(*http.Request) []string

	// Phase 3 Builder
	Introspector Introspector // DB introspection; nil disables Database tab data
	ResourceDir  string       // where YAML resources are written (default admin/resources)

	// PartialRenderer overrides how `partial` form fields are rendered. When
	// nil, partial files under ResourceDir are rendered as Go html/templates
	// (see PartialContext and partial.go).
	PartialRenderer PartialRenderer
}

func (a *Adapter) baseURL() string {
	if a.BaseURL == "" {
		return "/admin"
	}
	return strings.TrimRight(a.BaseURL, "/")
}

func (a *Adapter) assetURL() string {
	if a.AssetURL == "" {
		return "/_quaestor/assets"
	}
	return strings.TrimRight(a.AssetURL, "/")
}

func (a *Adapter) uploadURL() string {
	if a.UploadURL == "" {
		return "/_quaestor/uploads"
	}
	return strings.TrimRight(a.UploadURL, "/")
}

func (a *Adapter) can(r *http.Request, key string) bool {
	if key == "" {
		return true
	}
	if a.Perms == nil {
		return true
	}
	return a.Perms(r, key)
}

// localized picks the Russian or English label for the configured Locale.
func (a *Adapter) localized(ru, en string) string {
	if strings.HasPrefix(strings.ToLower(a.Locale), "en") {
		return en
	}
	return ru
}

func (a *Adapter) hooks() *Hooks {
	if a.Hooks == nil {
		return NewHooks()
	}
	return a.Hooks
}

func (a *Adapter) devMode() bool {
	return a.Env == "local" || a.Env == "development"
}

// handleMutation registers a state-changing route behind the same-origin CSRF
// guard unless DisableSameOrigin is set. Read-only routes are registered with
// mux.Handle directly and are never touched by the guard.
func (a *Adapter) handleMutation(mux *http.ServeMux, pattern string, h http.Handler) {
	mux.Handle(pattern, a.sameOrigin(h))
}

// RegisterRoutes wires the universal CRUD controller onto a ServeMux.
// It panics when the Adapter is unusable (nil Loader or Repo): a route table
// built on a misconfigured adapter silently 404s or returns empty lists.
func (a *Adapter) RegisterRoutes(mux *http.ServeMux) {
	if err := a.Validate(); err != nil {
		a.logger().Error("invalid adapter configuration", "error", err)
		panic("laravelgo: " + err.Error())
	}
	// The SQL repository decodes JSON columns of related rows (preloads) when
	// it can resolve their resource schema: give it this adapter's loader.
	if sr, ok := a.Repo.(*SQLRepository); ok && sr != nil && sr.Schemas == nil {
		sr.Schemas = a.Loader
	}
	a.warnUnknownHookTargets()
	base := a.baseURL()

	// GET requests go through the Inertia version guard before the handler:
	// a stale client must receive its 409 before props are built, because
	// sharedProps consumes the one-time flash cookie. Mutations are unaffected
	// (versioning only applies to GET, see versionMismatch).
	page := func(pattern string, h http.Handler) {
		mux.Handle(pattern, a.withInertiaVersionGuard(h))
	}

	// /admin has no dashboard of its own: land on the first resource.
	page("GET "+base, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.Loader != nil {
			for _, res := range a.Loader.Resources() {
				http.Redirect(w, r, base+"/"+res.Resource, http.StatusFound)
				return
			}
		}
		http.NotFound(w, r)
	}))

	page("GET "+base+"/{resource}", a.RequireView(a.RequireModel("view", http.HandlerFunc(a.ResourceIndex))))
	page("GET "+base+"/{resource}/create", a.RequireManage(a.RequireModel("create", http.HandlerFunc(a.ResourceCreate))))
	page("GET "+base+"/{resource}/{id}/edit", a.RequireManage(a.RequireModel("update", http.HandlerFunc(a.ResourceEdit))))
	page("GET "+base+"/{resource}/{id}/preview", a.RequireView(a.RequireModel("view", http.HandlerFunc(a.ResourcePreview))))
	a.handleMutation(mux, "POST "+base+"/{resource}", a.RequireManage(a.RequireModel("create", http.HandlerFunc(a.ResourceStore))))
	a.handleMutation(mux, "PUT "+base+"/{resource}/{id}", a.RequireManage(a.RequireModel("update", http.HandlerFunc(a.ResourceUpdate))))
	a.handleMutation(mux, "PATCH "+base+"/{resource}/{id}", a.RequireManage(a.RequireModel("update", http.HandlerFunc(a.ResourceUpdate))))
	a.handleMutation(mux, "DELETE "+base+"/{resource}/{id}", a.RequireManage(a.RequireModel("delete", http.HandlerFunc(a.ResourceDestroy))))
	a.handleMutation(mux, "POST "+base+"/{resource}/bulk-delete", a.RequireManage(a.RequireModel("delete", http.HandlerFunc(a.ResourceBulkDelete))))
	// Reorder is a 2-segment POST ({resource}/reorder), so it cannot shadow the
	// 3-segment relation store or the 4-segment action routes; the literal
	// "reorder" wins over any {id} pattern of the same length.
	a.handleMutation(mux, "POST "+base+"/{resource}/reorder", a.RequireManage(a.RequireModel("update", http.HandlerFunc(a.ResourceReorder))))
	page("GET "+base+"/{resource}/export", a.RequireView(a.RequireModel("view", http.HandlerFunc(a.ResourceExport))))
	a.handleMutation(mux, "POST "+base+"/{resource}/import", a.RequireManage(a.RequireModel("create", http.HandlerFunc(a.ResourceImport))))
	a.handleMutation(mux, "POST "+base+"/upload", http.HandlerFunc(a.Upload))
	page("GET "+base+"/{resource}/{id}/{relation}", a.RequireManage(http.HandlerFunc(a.RelationIndex)))
	a.handleMutation(mux, "POST "+base+"/{resource}/{id}/{relation}", a.RequireManage(a.RequireModel("create", http.HandlerFunc(a.RelationStore))))
	a.handleMutation(mux, "PUT "+base+"/{resource}/{id}/{relation}/{relatedId}", a.RequireManage(a.RequireModel("update", http.HandlerFunc(a.RelationUpdate))))
	a.handleMutation(mux, "DELETE "+base+"/{resource}/{id}/{relation}/{relatedId}", a.RequireManage(a.RequireModel("delete", http.HandlerFunc(a.RelationDestroy))))
	// October-style record actions (`onXxx`): {id}/actions/{handler} is 4
	// segments, so it cannot shadow the relation routes above (GET/POST on
	// {id}/{relation}, PUT/DELETE on {id}/{relation}/{relatedId}). The model
	// permission is per action (Hooks.RegisterActionPermission, default
	// modelUpdate), so it is checked in the handler, not by RequireModel.
	a.handleMutation(mux, "POST "+base+"/{resource}/{id}/actions/{handler}", a.RequireManage(http.HandlerFunc(a.ResourceAction)))
	// Only register the local serve route for path-based URLs; an absolute
	// UploadURL (CDN/domain) is served elsewhere and would panic ServeMux.
	if up := a.uploadURL(); strings.HasPrefix(up, "/") {
		page("GET "+up+"/{file}", http.HandlerFunc(a.ServeUpload))
	}

	// Static embedded UI assets. Only a local path is served here: an
	// absolute AssetURL (CDN) is served elsewhere, and a ServeMux pattern
	// built from it panics with an unclean path.
	if assetBase := a.assetURL(); strings.HasPrefix(assetBase, "/") {
		page("GET "+assetBase+"/", http.StripPrefix(assetBase+"/", UIAssetsHandler()))
	}

	// Builder: only in local/development. Guardrail.
	if a.devMode() {
		page("GET "+base+"/builder", http.HandlerFunc(a.Builder))
		a.RegisterBuilderRoutes(mux)
	}
}

// ResourceIndex -> ResourceIndex page.
func (a *Adapter) ResourceIndex(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	q := ParseListQuery(r, res)

	props := a.sharedProps(w, r)
	records := []map[string]any{} // JSON `[]`, never `null`, when empty
	var total int
	if a.Repo != nil {
		var err error
		records, total, err = a.Repo.List(r.Context(), res, q)
		if err != nil {
			a.fail(w, r, http.StatusInternalServerError, "list error", err)
			return
		}
		if records == nil {
			records = []map[string]any{} // JSON `[]`, never `null`
		}
	}
	perPage := q.PerPage
	lastPage := 1
	if perPage > 0 {
		lastPage = (total + perPage - 1) / perPage
		if lastPage < 1 {
			lastPage = 1
		}
	}
	from := 0
	to := 0
	if total > 0 {
		from = (q.Page-1)*perPage + 1
		to = from + len(records) - 1
	}
	base := a.baseURL() + "/" + res.Resource
	mergeProps(props, map[string]any{
		"resource": res,
		"records": map[string]any{
			"data": records, "total": total, "perPage": perPage,
			"currentPage": q.Page, "lastPage": lastPage, "from": from, "to": to,
		},
		"query": map[string]any{
			"page": q.Page, "perPage": perPage, "sort": q.Sort, "dir": q.Dir,
			"search": q.Search, "filters": q.Filters,
		},
		"baseUrl":         base,
		"relationOptions": a.loadFilterRelationOptions(r.Context(), res),
		"canManage":       a.can(r, res.Permissions.Manage),
		"canView":         a.can(r, res.Permissions.View) && a.can(r, res.Permissions.ModelView),
		"canCreate":       a.can(r, res.Permissions.Manage) && a.can(r, res.Permissions.ModelCreate),
		"canUpdate":       a.can(r, res.Permissions.Manage) && a.can(r, res.Permissions.ModelUpdate),
		"canDelete":       a.can(r, res.Permissions.Manage) && a.can(r, res.Permissions.ModelDelete),
		"breadcrumbs":     []map[string]any{{"label": res.Label, "url": base}},
	})
	a.render(w, r, "ResourceIndex", props)
}

// ResourceCreate -> ResourceForm (mode=create).
func (a *Adapter) ResourceCreate(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	props := a.sharedProps(w, r)
	base := a.baseURL() + "/" + res.Resource
	a.prepareFormPartials(res, nil, "create")
	mergeProps(props, map[string]any{
		"resource": res, "mode": "create", "record": nil,
		"submitUrl": base, "method": "post", "baseUrl": base,
		"relationOptions": a.loadRelationOptions(r.Context(), res),
		"canManage":       a.can(r, res.Permissions.Manage),
		"canCreate":       true,
		"canUpdate":       false,
		"breadcrumbs":     []map[string]any{{"label": res.Label, "url": base}, {"label": a.localized("Создание", "Create")}},
	})
	a.render(w, r, "ResourceForm", props)
}

// ResourceEdit -> ResourceForm (mode=edit).
func (a *Adapter) ResourceEdit(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var record map[string]any
	if a.Repo != nil {
		var err error
		record, err = a.Repo.Find(r.Context(), res, id)
		if err != nil {
			if isRecordNotFound(err) {
				http.NotFound(w, r)
				return
			}
			a.fail(w, r, http.StatusInternalServerError, "find error", err)
			return
		}
	}
	props := a.sharedProps(w, r)
	base := a.baseURL() + "/" + res.Resource
	a.prepareFormPartials(res, record, "edit")
	mergeProps(props, map[string]any{
		"resource": res, "mode": "edit", "record": record,
		"submitUrl": base + "/" + id, "method": "put", "baseUrl": base,
		"relationOptions":  a.loadRelationOptions(r.Context(), res),
		"relationManagers": a.loadRelationManagers(r, res, id),
		"canManage":        a.can(r, res.Permissions.Manage),
		"canCreate":        false,
		"canUpdate":        true,
		"breadcrumbs":      []map[string]any{{"label": res.Label, "url": base}, {"label": a.localized("Редактирование", "Edit")}},
	})
	a.render(w, r, "ResourceForm", props)
}

// ResourcePreview -> ResourceForm (mode=preview, read-only).
func (a *Adapter) ResourcePreview(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var record map[string]any
	if a.Repo != nil {
		var err error
		record, err = a.Repo.Find(r.Context(), res, id)
		if err != nil {
			if isRecordNotFound(err) {
				http.NotFound(w, r)
				return
			}
			a.fail(w, r, http.StatusInternalServerError, "find error", err)
			return
		}
	}
	previewRes := *res
	if res.Preview != nil && res.Preview.Form != nil {
		previewRes.Form = res.Preview.Form
	}
	props := a.sharedProps(w, r)
	base := a.baseURL() + "/" + res.Resource
	a.prepareFormPartials(&previewRes, record, "preview")
	mergeProps(props, map[string]any{
		"resource": &previewRes, "mode": "preview", "record": record,
		"submitUrl": "", "method": "post", "baseUrl": base,
		"relationOptions":  a.loadRelationOptions(r.Context(), res),
		"relationManagers": a.loadRelationManagers(r, res, id),
		"canManage":        false,
		"canCreate":        false,
		"canUpdate":        false,
		"breadcrumbs":      []map[string]any{{"label": res.Label, "url": base}, {"label": a.localized("Просмотр", "Preview")}},
	})
	a.render(w, r, "ResourceForm", props)
}

// isRecordNotFound reports a missing row from a repository Find: the
// repository sentinel (which wraps sql.ErrNoRows) or the raw sentinel that
// SQLRepository.Find returns.
func isRecordNotFound(err error) bool {
	return errors.Is(err, ErrRecordNotFound) || errors.Is(err, sql.ErrNoRows)
}

// ResourceStore POST -> create + flash + redirect.
func (a *Adapter) ResourceStore(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	data := readBody(r)
	errs, err := a.validateFormWithHooks(r.Context(), res, data, SaveCreate, "")
	if err != nil {
		a.fail(w, r, http.StatusInternalServerError, "validation error", err)
		return
	}
	if len(errs) > 0 {
		a.respondValidationErrors(w, r, errs)
		return
	}
	savedID, err := SaveForm(r.Context(), a.Repo, a.hooks(), res, data, SaveCreate, "")
	if err != nil {
		a.fail(w, r, http.StatusInternalServerError, "create error", err)
		return
	}
	base := a.baseURL() + "/" + res.Resource
	SetFlash(w, "success", a.flashText(res, "flashCreate", res.Label+": создано.", res.Label+": created."))
	Redirect(w, r, a.redirectURL(res, res.Create, savedID, data, r, "redirect", base))
}

// ResourceUpdate PUT/PATCH -> update + flash + redirect.
func (a *Adapter) ResourceUpdate(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	data := readBody(r)
	errs, err := a.validateFormWithHooks(r.Context(), res, data, SaveUpdate, id)
	if err != nil {
		a.fail(w, r, http.StatusInternalServerError, "validation error", err)
		return
	}
	if len(errs) > 0 {
		a.respondValidationErrors(w, r, errs)
		return
	}
	savedID, err := SaveForm(r.Context(), a.Repo, a.hooks(), res, data, SaveUpdate, id)
	if err != nil {
		if errors.Is(err, ErrRecordNotFound) {
			a.fail(w, r, http.StatusNotFound, "not found", err)
			return
		}
		a.fail(w, r, http.StatusInternalServerError, "update error", err)
		return
	}
	base := a.baseURL() + "/" + res.Resource
	SetFlash(w, "success", a.flashText(res, "flashUpdate", res.Label+": сохранено.", res.Label+": saved."))
	Redirect(w, r, a.redirectURL(res, res.Update, savedID, data, r, "redirect", base))
}

// ResourceDestroy DELETE -> delete + flash + redirect.
func (a *Adapter) ResourceDestroy(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if err := DeleteForm(r.Context(), a.Repo, a.hooks(), res, id); err != nil {
		a.fail(w, r, http.StatusInternalServerError, "delete error", err)
		return
	}
	base := a.baseURL() + "/" + res.Resource
	SetFlash(w, "success", a.flashText(res, "flashDelete", res.Label+": удалено.", res.Label+": deleted."))
	Redirect(w, r, base)
}

// ResourceBulkDelete POST ids[] -> bulk delete + flash + redirect.
func (a *Adapter) ResourceBulkDelete(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	body := readBody(r)
	var ids []string
	switch v := body["ids"].(type) {
	case []any:
		for _, x := range v {
			ids = append(ids, toString(x))
		}
	case []string:
		ids = v
	case string:
		ids = strings.Split(v, ",")
	}
	if a.Repo != nil && len(ids) > 0 {
		if err := a.Repo.BulkDelete(r.Context(), res, ids); err != nil {
			a.fail(w, r, http.StatusInternalServerError, "bulk delete error", err)
			return
		}
	}
	base := a.baseURL() + "/" + res.Resource
	SetFlash(w, "success", a.flashText(res, "flashDelete", "Удалено выбранное.", "Selected records deleted."))
	Redirect(w, r, base)
}

// Builder renders the dev-only Builder page.
func (a *Adapter) Builder(w http.ResponseWriter, r *http.Request) {
	if !a.devMode() {
		http.NotFound(w, r)
		return
	}
	props := a.sharedProps(w, r)
	var tables []TableInfo
	if a.Introspector != nil {
		if t, err := a.Introspector.Tables(r.Context()); err == nil {
			tables = t
		}
	}
	mergeProps(props, map[string]any{
		"environment":    a.Env,
		"baseUrl":        a.baseURL(),
		"resources":      a.Loader.Resources(),
		"navigation":     a.navigation(r),
		"tables":         tables,
		"permissionKeys": []any{},
		"pendingChanges": []any{},
		"tab":            r.URL.Query().Get("tab"),
	})
	a.render(w, r, "Builder", props)
}

// validateFormWithHooks runs the schema rules (including the database-backed
// unique/exists when the repository can check values), then the FormValidate
// hooks, merging their messages into the standard field -> errors map that
// feeds the 422 response. currentID is the record being updated, excluded from
// unique checks. A failing database check or a panicking hook comes back as an
// error (500), never as a silently accepted value or a crash.
func (a *Adapter) validateFormWithHooks(ctx context.Context, res *Resource, data map[string]any, mode SaveMode, currentID string) (map[string][]string, error) {
	var checker ValueChecker
	if c, ok := a.Repo.(ValueChecker); ok {
		checker = c
	}
	var current any
	if currentID != "" {
		current = currentID
	}
	errs, err := ValidateFormWithChecker(ctx, res.Form, data, mode, current, checker)
	if err != nil {
		return nil, err
	}
	hookErrs, err := a.hooks().RunFormValidation(res, data, string(mode))
	if err != nil {
		return nil, err
	}
	for field, msgs := range hookErrs {
		errs[field] = append(errs[field], msgs...)
	}
	return errs, nil
}

func (a *Adapter) respondValidationErrors(w http.ResponseWriter, r *http.Request, errs map[string][]string) {
	// The body shape depends on X-Inertia (flat first messages for Inertia,
	// per-field lists for everyone else): shared caches must vary on it.
	addVary(w, "X-Inertia")
	if IsInertia(r) {
		// Inertia expects 422 + {errors} OR 303 redirect with errors in session.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		flat := map[string]string{}
		for k, v := range errs {
			if len(v) > 0 {
				flat[k] = v[0]
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": flat})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": errs})
}

func (a *Adapter) fetchRelationOptions(ctx context.Context, model, labelField, valueField string) ([]Option, bool) {
	if a.Repo == nil || model == "" {
		return nil, false
	}
	if labelField == "" {
		labelField = "name"
	}
	if valueField == "" {
		valueField = "id"
	}
	opts, err := a.Repo.RelationOptions(ctx, model, labelField, valueField, "", 50)
	if err != nil {
		return nil, false
	}
	return opts, true
}

func (a *Adapter) loadRelationOptions(ctx context.Context, res *Resource) map[string][]Option {
	out := map[string][]Option{}
	if a.Repo == nil {
		return out
	}
	for name, field := range FlattenFields(res.Form) {
		if field.Type != "relation" {
			continue
		}
		model := field.Model
		if model == "" {
			model = field.Relation
		}
		if opts, ok := a.fetchRelationOptions(ctx, model, field.LabelField, field.ValueField); ok {
			out[name] = opts
		}
	}
	return out
}

func (a *Adapter) loadFilterRelationOptions(ctx context.Context, res *Resource) map[string][]Option {
	out := map[string][]Option{}
	if a.Repo == nil || res.List == nil {
		return out
	}
	walkFilters(res.List.Filters, func(f Filter) {
		if f.Type != "relation" || f.Model == "" {
			return
		}
		if opts, ok := a.fetchRelationOptions(ctx, f.Model, f.LabelField, f.ValueField); ok {
			out[f.Name] = opts
		}
	})
	return out
}

// loadRelationManagers preloads RelationManager data (attached + available)
// for every relation field of a saved record. Errors degrade to an empty
// {attached, available} entry so the form page still renders.
func (a *Adapter) loadRelationManagers(r *http.Request, res *Resource, ownerID string) map[string]any {
	out := map[string]any{}
	rr, ok := a.Repo.(RelationRepository)
	if !ok || ownerID == "" {
		return out
	}
	for name, f := range FlattenFields(res.Form) {
		if f.RelationManager == nil {
			continue
		}
		rc := RelationContext{Manager: f.RelationManager, Owner: res, OwnerID: ownerID}
		if f.RelationManager.Resource != "" && a.Loader != nil {
			rc.Related, _ = a.Loader.Get(f.RelationManager.Resource)
		}
		data, err := a.relationData(r, rr, rc)
		if err != nil {
			data = map[string]any{"attached": []any{}, "available": []any{}}
		}
		out[name] = data
	}
	return out
}

func mergeProps(dst, src map[string]any) {
	for k, v := range src {
		dst[k] = v
	}
}

// maxBodyBytes caps how much of a request body is read (8 MiB).
const maxBodyBytes = 8 << 20

var (
	// errBodyTooLarge reports a request body over maxBodyBytes (HTTP 413).
	errBodyTooLarge = errors.New("request body too large")
	// errInvalidJSON reports a JSON body that does not decode into an object
	// (HTTP 400 on the action endpoint).
	errInvalidJSON = errors.New("invalid JSON body")
)

// readBody decodes the request body best-effort for the CRUD routes: a
// malformed body degrades to whatever was parsed (an empty map on total
// failure), preserving the lenient October behavior.
func readBody(r *http.Request) map[string]any {
	data, _ := readBodyData(r)
	if data == nil {
		return map[string]any{}
	}
	return data
}

// readBodyData reads the body exactly once and decodes it by Content-Type:
// JSON into an object, or a url-encoded form (body fields merged with the
// query string, like http.Request.ParseForm). The old readBody drained the
// body before ParseForm, so form fields of a POST were lost.
func readBodyData(r *http.Request) (map[string]any, error) {
	ct := r.Header.Get("Content-Type")
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyBytes {
		return nil, errBodyTooLarge
	}
	switch {
	case strings.Contains(ct, "application/json"):
		return decodeJSONBody(body)
	case strings.Contains(ct, "application/x-www-form-urlencoded"):
		return formBody(r, body)
	case looksLikeJSON(body):
		// Clients that post JSON without a Content-Type (the old fallback).
		return decodeJSONBody(body)
	default:
		// Unsupported type (multipart handled by its own routes): keep the
		// query fields, like ParseForm did.
		return formBody(r, nil)
	}
}

func looksLikeJSON(body []byte) bool {
	return len(bytes.TrimSpace(body)) > 0 && bytes.TrimSpace(body)[0] == '{'
}

// decodeJSONBody decodes a JSON object. An empty body is an empty object; any
// other non-object (array, scalar, malformed) is an error instead of silently {}
// (the action endpoint answers 400 for it).
func decodeJSONBody(body []byte) (map[string]any, error) {
	out := map[string]any{}
	if len(bytes.TrimSpace(body)) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidJSON, err)
	}
	if out == nil { // literal null
		out = map[string]any{}
	}
	return out, nil
}

// formBody decodes url-encoded body fields and merges the query string into
// them (body values first, query values appended - ParseForm's order).
// Repeated keys become []any. A malformed escape keeps the parsed pairs and
// returns the error.
func formBody(r *http.Request, body []byte) (map[string]any, error) {
	values := r.URL.Query()
	bodyValues, err := url.ParseQuery(string(body))
	for k, v := range bodyValues {
		values[k] = append(values[k], v...)
	}
	out := map[string]any{}
	for k, v := range values {
		if len(v) == 1 {
			out[k] = v[0]
			continue
		}
		arr := make([]any, len(v))
		for i, x := range v {
			arr[i] = x
		}
		out[k] = arr
	}
	if err != nil {
		return out, fmt.Errorf("invalid form body: %w", err)
	}
	return out, nil
}

// flashText resolves an October `customMessages` override or the locale-aware
// default text (Russian for the default/ru locale, English for en).
func (a *Adapter) flashText(res *Resource, key, ru, en string) string {
	return a.message(res, key, a.localized(ru, en))
}

// message returns a customMessage or default (October `customMessages`).
func (a *Adapter) message(res *Resource, key, def string) string {
	if res.CustomMessages != nil {
		switch key {
		case "notFound":
			if res.CustomMessages.NotFound != "" {
				return res.CustomMessages.NotFound
			}
		case "flashCreate":
			if res.CustomMessages.FlashCreate != "" {
				return res.CustomMessages.FlashCreate
			}
		case "flashUpdate":
			if res.CustomMessages.FlashUpdate != "" {
				return res.CustomMessages.FlashUpdate
			}
		case "flashDelete":
			if res.CustomMessages.FlashDelete != "" {
				return res.CustomMessages.FlashDelete
			}
		}
	}
	return def
}

// redirectURL resolves October `redirect`/`redirectClose`/`defaultRedirect` + `close`.
// `close` post var selects redirectClose (save-and-close). The saved record id
// fills `:id`, and relative targets resolve against BaseURL (not the current
// request path), matching the UI.
func (a *Adapter) redirectURL(res *Resource, page *FormPage, id any, data map[string]any, r *http.Request, field, fallback string) string {
	closeReq := false
	if v, ok := data["close"]; ok {
		closeReq = toString(v) == "1" || toString(v) == "true"
	} else if r != nil {
		closeReq = r.URL.Query().Get("close") == "1" || r.URL.Query().Get("close") == "true"
	}
	target := ""
	if closeReq && page != nil && page.RedirectClose != "" {
		target = page.RedirectClose
	}
	if target == "" && page != nil && field == "redirect" && page.Redirect != "" {
		target = page.Redirect
	}
	if target == "" {
		target = res.DefaultRedirect
	}
	if target == "" {
		return fallback
	}
	return a.resolveAdminURL(target, id)
}

// idPlaceholder matches October's `:id` token: `:id` followed by a non-word
// character or the end of the string, mirroring the UI's /:id\b/g.
var idPlaceholder = regexp.MustCompile(`:id\b`)

// resolveAdminURL substitutes `:id` with the saved record id and makes a
// relative target absolute from BaseURL. Absolute paths and full URLs pass
// through unchanged.
func (a *Adapter) resolveAdminURL(target string, id any) string {
	if idPlaceholder.MatchString(target) {
		target = substituteID(target, toString(id))
	}
	if target == "" {
		return a.baseURL()
	}
	if strings.HasPrefix(target, "/") {
		return target
	}
	if u, err := url.Parse(target); err == nil && u.Scheme != "" && u.Host != "" {
		return target
	}
	return a.baseURL() + "/" + strings.TrimLeft(target, "/")
}

// substituteID replaces `:id` in each part of a URL target with the value
// escaped for that part: url.PathEscape in the path and fragment (where `+` and
// space are literal), url.QueryEscape in the query (where `+` means space and
// `&`/`=` separate parameters). The template is split before substitution, so
// an id containing `?` or `#` cannot restructure the target.
func substituteID(target, value string) string {
	beforeFragment, fragment, hasFragment := strings.Cut(target, "#")
	pathPart, query, hasQuery := strings.Cut(beforeFragment, "?")
	pathPart = idPlaceholder.ReplaceAllStringFunc(pathPart, func(string) string { return url.PathEscape(value) })
	if hasQuery {
		query = idPlaceholder.ReplaceAllStringFunc(query, func(string) string { return url.QueryEscape(value) })
		pathPart += "?" + query
	}
	if hasFragment {
		fragment = idPlaceholder.ReplaceAllStringFunc(fragment, func(string) string { return url.PathEscape(value) })
		pathPart += "#" + fragment
	}
	return pathPart
}
