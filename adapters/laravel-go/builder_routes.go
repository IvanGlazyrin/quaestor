package laravelgo

import (
	"encoding/json"
	"net/http"
)

// RegisterBuilderRoutes adds Phase-3 Builder API routes. Dev-only; caller
// (RegisterRoutes) gates on devMode. Guardrail: never register in production.
func (a *Adapter) RegisterBuilderRoutes(mux *http.ServeMux) {
	if !a.devMode() {
		return
	}
	base := a.baseURL() + "/builder"

	mux.HandleFunc("GET "+base+"/tables", a.builderTables)
	mux.HandleFunc("POST "+base+"/introspect", a.builderTable)
	mux.HandleFunc("POST "+base+"/diff", a.builderDiff)
	mux.HandleFunc("POST "+base+"/migration", a.builderMigration)
	mux.HandleFunc("POST "+base+"/table", a.builderCreateTable)
	mux.HandleFunc("POST "+base+"/apply", a.builderApply)
	mux.HandleFunc("POST "+base+"/resource", a.builderSaveResource)
	mux.HandleFunc("POST "+base+"/permissions", a.builderPermissions)
}

func (a *Adapter) builderTables(w http.ResponseWriter, r *http.Request) {
	if a.Introspector == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tables": []any{}})
		return
	}
	tables, err := a.Introspector.Tables(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": tables})
}

func (a *Adapter) builderTable(w http.ResponseWriter, r *http.Request) {
	if a.Introspector == nil {
		http.Error(w, "no introspector", http.StatusServiceUnavailable)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	table, err := a.Introspector.Table(r.Context(), body.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, table)
}

func (a *Adapter) builderDiff(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current TableInfo `json:"current"`
		Desired TableInfo `json:"desired"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	changes := DiffSchema(body.Current, body.Desired)
	writeJSON(w, http.StatusOK, map[string]any{"changes": changes})
}

func (a *Adapter) builderMigration(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Changes []SchemaChange `json:"changes"`
		Dialect Dialect        `json:"dialect"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	dialect := body.Dialect
	if dialect == "" {
		dialect = a.Dialect
	}
	if dialect == "" {
		dialect = DialectPostgres
	}
	sql := GenerateMigration(dialect, body.Changes)
	writeJSON(w, http.StatusOK, map[string]any{"sql": sql})
}

func (a *Adapter) builderCreateTable(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Table   TableInfo `json:"table"`
		Dialect Dialect   `json:"dialect"`
		Apply   bool      `json:"apply"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	dialect := body.Dialect
	if dialect == "" {
		dialect = a.Dialect
	}
	if dialect == "" {
		dialect = DialectPostgres
	}
	sql := CreateTableSQL(dialect, body.Table)
	writeJSON(w, http.StatusOK, map[string]any{"sql": sql})
}

func (a *Adapter) builderApply(w http.ResponseWriter, r *http.Request) {
	if !a.devMode() {
		http.NotFound(w, r)
		return
	}
	var body struct {
		SQL string `json:"sql"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	// Applying migrations is destructive + dev-only. Require a SQL repo DB.
	sqlRepo, ok := a.Repo.(*SQLRepository)
	if !ok || sqlRepo.DB == nil {
		http.Error(w, "no SQL repository to apply migration", http.StatusServiceUnavailable)
		return
	}
	if err := ApplyMigration(r.Context(), sqlRepo.DB, body.SQL); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": true})
}

func (a *Adapter) builderSaveResource(w http.ResponseWriter, r *http.Request) {
	if !a.devMode() {
		http.NotFound(w, r)
		return
	}
	var res Resource
	if !decodeJSON(w, r, &res) {
		return
	}
	dir := a.ResourceDir
	if dir == "" {
		dir = "admin/resources"
	}
	path, err := WriteResource(dir, &res)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// reload schema loader so new CRUD is immediately available
	if a.Loader != nil {
		_ = a.Loader.Reload()
	}
	// YAML only; nothing stored in DB.
	writeJSON(w, http.StatusOK, map[string]any{
		"saved": true, "path": path,
		"yamlSourceOfTruth": true,
		"crudUrl":           a.baseURL() + "/" + res.Resource,
	})
}

func (a *Adapter) builderPermissions(w http.ResponseWriter, r *http.Request) {
	var res Resource
	if !decodeJSON(w, r, &res) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissions": PermissionKeys(&res)})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}
