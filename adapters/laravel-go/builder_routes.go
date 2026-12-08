package laravelgo

import (
	"encoding/json"
	"net/http"
	"strings"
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
	mux.HandleFunc("POST "+base+"/model", a.builderModel)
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

func (a *Adapter) resolveDialect(d Dialect) Dialect {
	if d != "" {
		return d
	}
	if a.Dialect != "" {
		return a.Dialect
	}
	return DialectPostgres
}

func (a *Adapter) applySQL(w http.ResponseWriter, r *http.Request, sql string) bool {
	if !a.devMode() {
		http.NotFound(w, r)
		return false
	}
	sqlRepo, ok := a.Repo.(*SQLRepository)
	if !ok || sqlRepo.DB == nil {
		http.Error(w, "no SQL repository to apply migration", http.StatusServiceUnavailable)
		return false
	}
	if err := ApplyMigration(r.Context(), sqlRepo.DB, sql); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return false
	}
	return true
}

func (a *Adapter) builderMigration(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Changes []SchemaChange `json:"changes"`
		Dialect Dialect        `json:"dialect"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	sql := GenerateMigration(a.resolveDialect(body.Dialect), body.Changes)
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
	sql := CreateTableSQL(a.resolveDialect(body.Dialect), body.Table)
	if sql == "" {
		http.Error(w, "invalid table name", http.StatusBadRequest)
		return
	}
	applied := false
	if body.Apply {
		if !a.applySQL(w, r, sql) {
			return
		}
		applied = true
	}
	writeJSON(w, http.StatusOK, map[string]any{"sql": sql, "applied": applied})
}

func (a *Adapter) builderApply(w http.ResponseWriter, r *http.Request) {
	// Guardrail: never accept raw SQL from HTTP. The client sends the schema
	// diff; SQL is generated server-side from whitelisted identifiers.
	var body struct {
		Changes []SchemaChange `json:"changes"`
		Dialect Dialect        `json:"dialect"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	sqlStr := GenerateMigration(a.resolveDialect(body.Dialect), body.Changes)
	if strings.TrimSpace(sqlStr) == "" {
		http.Error(w, "no changes to apply", http.StatusBadRequest)
		return
	}
	if !a.applySQL(w, r, sqlStr) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": true, "sql": sqlStr})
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

func (a *Adapter) builderModel(w http.ResponseWriter, r *http.Request) {
	var res Resource
	if !decodeJSON(w, r, &res) {
		return
	}
	if err := ValidateResource(&res); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"model":    GenerateModel(&res),
		"filename": safeResourceFileName(res.Resource) + ".go",
	})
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
