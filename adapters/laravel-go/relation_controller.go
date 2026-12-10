package laravelgo

import "net/http"

// relation resolves the resource + RelationManager named by the URL.
func (a *Adapter) relation(w http.ResponseWriter, r *http.Request) (*Resource, *RelationManager, bool) {
	res, ok := a.resource(w, r)
	if !ok {
		return nil, nil, false
	}
	name := r.PathValue("relation")
	for fname, f := range FlattenFields(res.Form) {
		if fname == name && f.RelationManager != nil {
			return res, f.RelationManager, true
		}
	}
	http.NotFound(w, r)
	return nil, nil, false
}

func (a *Adapter) relationContext(r *http.Request, res *Resource, m *RelationManager) RelationContext {
	rc := RelationContext{Manager: m, Owner: res, OwnerID: r.PathValue("id")}
	if m.Resource != "" && a.Loader != nil {
		rc.Related, _ = a.Loader.Get(m.Resource)
	}
	return rc
}

func (a *Adapter) relationRepo(w http.ResponseWriter) (RelationRepository, bool) {
	rr, ok := a.Repo.(RelationRepository)
	if !ok {
		http.Error(w, "repository does not support relations", http.StatusServiceUnavailable)
		return nil, false
	}
	return rr, true
}

func (a *Adapter) relationData(r *http.Request, rr RelationRepository, rc RelationContext) (map[string]any, error) {
	data := map[string]any{"attached": []any{}, "available": []any{}}
	attached, err := rr.Related(r.Context(), rc)
	if err != nil {
		return nil, err
	}
	if attached != nil {
		data["attached"] = attached
	}
	available, err := rr.Available(r.Context(), rc)
	if err != nil {
		return nil, err
	}
	if available != nil {
		data["available"] = available
	}
	return data, nil
}

// RelationIndex GET -> attached + available.
func (a *Adapter) RelationIndex(w http.ResponseWriter, r *http.Request) {
	res, m, ok := a.relation(w, r)
	if !ok {
		return
	}
	rr, ok := a.relationRepo(w)
	if !ok {
		return
	}
	rc := a.relationContext(r, res, m)
	data, err := a.relationData(r, rr, rc)
	if err != nil {
		http.Error(w, "relation query error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// relationActionAllowed enforces RelationManager flags on the server
// (the UI also hides the controls, but that is not an authorization boundary).
func relationActionAllowed(m *RelationManager, action string) bool {
	if m == nil {
		return true
	}
	switch action {
	case "create":
		return m.AllowCreate == nil || *m.AllowCreate
	case "detach":
		return m.AllowDetach == nil || *m.AllowDetach
	}
	return false
}

// RelationStore POST -> attach (pivot) or create (hasMany).
func (a *Adapter) RelationStore(w http.ResponseWriter, r *http.Request) {
	res, m, ok := a.relation(w, r)
	if !ok {
		return
	}
	rr, ok := a.relationRepo(w)
	if !ok {
		return
	}
	rc := a.relationContext(r, res, m)
	body := readBody(r)
	// Check before any side effect: an attach loop must not run when the
	// create-related action is forbidden.
	if _, hasData := body["data"].(map[string]any); hasData && !relationActionAllowed(m, "create") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if ids, ok := relationIDs(body["attach"]); ok {
		pivot := asMap(body["pivot"])
		for _, id := range ids {
			if err := rr.Attach(r.Context(), rc, id, pivot); err != nil {
				http.Error(w, "attach error", http.StatusBadRequest)
				return
			}
		}
	}
	if data, ok := body["data"].(map[string]any); ok {
		if _, err := rr.CreateRelated(r.Context(), rc, data); err != nil {
			http.Error(w, "create related error", http.StatusBadRequest)
			return
		}
	}
	data, err := a.relationData(r, rr, rc)
	if err != nil {
		http.Error(w, "relation query error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// RelationUpdate PUT -> update pivot data and/or the related record.
func (a *Adapter) RelationUpdate(w http.ResponseWriter, r *http.Request) {
	res, m, ok := a.relation(w, r)
	if !ok {
		return
	}
	rr, ok := a.relationRepo(w)
	if !ok {
		return
	}
	rc := a.relationContext(r, res, m)
	body := readBody(r)
	updated := false
	if pivot, ok := body["pivot"].(map[string]any); ok {
		pr, ok := rr.(PivotRepository)
		if !ok {
			http.Error(w, "update pivot error", http.StatusBadRequest)
			return
		}
		if err := pr.UpdatePivot(r.Context(), rc, r.PathValue("relatedId"), pivot); err != nil {
			http.Error(w, "update pivot error", http.StatusBadRequest)
			return
		}
		updated = true
	}
	if data, ok := body["data"].(map[string]any); ok {
		if err := rr.UpdateRelated(r.Context(), rc, r.PathValue("relatedId"), data); err != nil {
			http.Error(w, "update related error", http.StatusBadRequest)
			return
		}
		updated = true
	}
	if !updated {
		// Backwards-compatible: the request body itself was the related record.
		if err := rr.UpdateRelated(r.Context(), rc, r.PathValue("relatedId"), body); err != nil {
			http.Error(w, "update related error", http.StatusBadRequest)
			return
		}
	}
	data, err := a.relationData(r, rr, rc)
	if err != nil {
		http.Error(w, "relation query error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// RelationDestroy DELETE -> detach (pivot) or delete (hasMany).
func (a *Adapter) RelationDestroy(w http.ResponseWriter, r *http.Request) {
	res, m, ok := a.relation(w, r)
	if !ok {
		return
	}
	rr, ok := a.relationRepo(w)
	if !ok {
		return
	}
	rc := a.relationContext(r, res, m)
	relatedID := r.PathValue("relatedId")
	// allowDetach=false also blocks removing related records: for hasMany the
	// only way to remove a row from this relation manager is deleting it.
	if !relationActionAllowed(m, "detach") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var err error
	if isPivotKind(m.Kind) {
		err = rr.Detach(r.Context(), rc, relatedID)
	} else {
		err = rr.DeleteRelated(r.Context(), rc, relatedID)
	}
	if err != nil {
		http.Error(w, "delete related error", http.StatusBadRequest)
		return
	}
	data, err := a.relationData(r, rr, rc)
	if err != nil {
		http.Error(w, "relation query error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// relationIDs accepts ["1","2"] or a single string.
func relationIDs(v any) ([]string, bool) {
	switch ids := v.(type) {
	case []any:
		out := make([]string, 0, len(ids))
		for _, x := range ids {
			out = append(out, toString(x))
		}
		return out, true
	case string:
		if ids == "" {
			return nil, false
		}
		return []string{ids}, true
	}
	return nil, false
}
