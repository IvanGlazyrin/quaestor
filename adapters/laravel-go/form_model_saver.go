package laravelgo

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// NO_SAVE_DATA marks a value that should not be persisted (October FormField::NO_SAVE_DATA).
const NO_SAVE_DATA = "__quaestor_no_save_data__"

// SaveMode selects create vs update.
type SaveMode string

const (
	SaveCreate SaveMode = "create"
	SaveUpdate SaveMode = "update"
)

// TransactionalRepository can wrap work in a DB transaction.
type TransactionalRepository interface {
	InTransaction(ctx context.Context, fn func(Repository) error) error
}

// SaveForm implements an October-style FormModelSaver subset.
func SaveForm(ctx context.Context, repo Repository, hooks *Hooks, res *Resource, data map[string]any, mode SaveMode, id string) (any, error) {
	if hooks == nil {
		hooks = NewHooks()
	}
	saveData := cloneMap(data)
	var savedID any = id
	var savedClean map[string]any

	work := func(tx Repository) error {
		hooks.RunFormBeforeSave(res, saveData)
		if mode == SaveCreate {
			runFormSaveHooks(hooks.beforeCreateHooks, res, saveData)
		} else {
			runFormSaveHooks(hooks.beforeUpdateHooks, res, saveData)
		}

		// `clean` is computed once; `savedClean` snapshots it before persistence/hooks
		// so afterSave sees pristine data (mirrors original recompute semantics).
		clean, relData := splitRelationData(res, NormalizeSaveData(filterSaveDataForMode(res, saveData, mode)))
		savedClean = cloneMap(clean)
		if tx != nil {
			if mode == SaveCreate {
				newID, err := tx.Create(ctx, res, clean)
				if err != nil {
					return err
				}
				savedID = newID
			} else {
				if err := tx.Update(ctx, res, id, clean); err != nil {
					return err
				}
			}
		}

		// The parent row exists by now, so relation ids can be bound in the same transaction.
		if err := saveRelations(ctx, tx, res, savedID, relData); err != nil {
			return err
		}
		runFormAfterHooks(hooks.afterSaveRelationsHooks, res, savedID, clean)
		return nil
	}

	var err error
	if tr, ok := repo.(TransactionalRepository); ok {
		err = tr.InTransaction(ctx, work)
	} else {
		err = work(repo)
	}
	if err != nil {
		return nil, err
	}

	runFormAfterHooks(hooks.afterSaveHooks, res, savedID, savedClean)
	if mode == SaveCreate {
		runFormAfterHooks(hooks.afterCreateHooks, res, savedID, savedClean)
	} else {
		runFormAfterHooks(hooks.afterUpdateHooks, res, savedID, savedClean)
	}
	return savedID, nil
}

// splitRelationData removes RelationManager keys from column data.
func splitRelationData(res *Resource, in map[string]any) (map[string]any, map[string]any) {
	fields := FlattenFields(res.Form)
	clean := map[string]any{}
	rel := map[string]any{}
	for k, v := range in {
		if f, ok := fields[k]; ok && f.RelationManager != nil {
			rel[k] = v
			continue
		}
		clean[k] = v
	}
	return clean, rel
}

// saveRelations syncs declared relations after the parent record exists.
func saveRelations(ctx context.Context, repo Repository, res *Resource, ownerID any, relData map[string]any) error {
	rr, ok := repo.(RelationRepository)
	if !ok || len(relData) == 0 {
		return nil
	}
	fields := FlattenFields(res.Form)
	for name, raw := range relData {
		field, ok := fields[name]
		if !ok || field.RelationManager == nil {
			continue
		}
		m := field.RelationManager
		rc := RelationContext{Manager: m, Owner: res, OwnerID: toString(ownerID)}
		if rc.Related == nil && len(field.Form) > 0 {
			// repeater/nestedform fields declare the child columns in the nested schema.
			rc.Related = &Resource{Resource: m.Resource, Table: m.RelatedTable, Form: &FormSchema{Fields: field.Form}}
		}
		switch m.Kind {
		case "belongsToMany", "morphToMany":
			ids, pivot, err := parseRelationItems(raw)
			if err != nil {
				return err
			}
			if err := rr.Sync(ctx, rc, ids, pivot); err != nil {
				return err
			}
		case "hasMany", "morphMany":
			if err := saveRelationChildren(ctx, rr, rc, raw); err != nil {
				return err
			}
		case "belongsTo":
			if id := relationID(raw); id != "" {
				if err := rr.Attach(ctx, rc, id, nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// relationID reads a single related id from "2" or {id: "2"}.
func relationID(raw any) string {
	if v, ok := raw.(map[string]any); ok {
		return toString(v["id"])
	}
	return toString(raw)
}

// parseRelationItems accepts ["2", {id: 1, amount: 9}] -> ids + pivot by id.
// As a convenience for Go and JSON/form clients it also accepts a []string
// and a scalar id ("2", 2, 2.0) as a single-element list. Any other shape is
// an error: silently treating it as an empty list would make Sync detach
// every currently attached pivot row.
func parseRelationItems(raw any) ([]string, map[string]map[string]any, error) {
	pivot := map[string]map[string]any{}
	switch v := raw.(type) {
	case []any:
		ids := []string{}
		for _, item := range v {
			switch item := item.(type) {
			case map[string]any:
				id := toString(item["id"])
				if id == "" {
					continue
				}
				ids = append(ids, id)
				p := map[string]any{}
				for k, val := range item {
					if k != "id" {
						p[k] = val
					}
				}
				pivot[id] = p
			default:
				ids = append(ids, toString(item))
			}
		}
		return ids, pivot, nil
	case []string:
		return append([]string{}, v...), pivot, nil
	case string:
		if v == "" {
			return nil, nil, fmt.Errorf("relation: empty related id")
		}
		return []string{v}, pivot, nil
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return []string{toString(v)}, pivot, nil
	default:
		return nil, nil, fmt.Errorf("relation: unsupported pivot payload type %T", raw)
	}
}

func saveRelationChildren(ctx context.Context, rr RelationRepository, rc RelationContext, raw any) error {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	for _, item := range items {
		values, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if id := toString(values["id"]); id != "" {
			if err := rr.UpdateRelated(ctx, rc, id, values); err != nil {
				return err
			}
			continue
		}
		if _, err := rr.CreateRelated(ctx, rc, values); err != nil {
			return err
		}
	}
	return nil
}

// DeleteForm wraps delete + formAfterDelete.
func DeleteForm(ctx context.Context, repo Repository, hooks *Hooks, res *Resource, id string) error {
	if hooks == nil {
		hooks = NewHooks()
	}
	if repo != nil {
		if err := repo.Delete(ctx, res, id); err != nil {
			return err
		}
	}
	for _, fn := range merged(hooks.afterDeleteHooks, res.Resource) {
		fn(res, id)
	}
	return nil
}

// NormalizeSaveData removes October `_` purge keys + NO_SAVE_DATA + unsafe form-only keys.
func NormalizeSaveData(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		if strings.HasPrefix(k, "_") {
			continue
		}
		if v == NO_SAVE_DATA {
			continue
		}
		if k == "NO_SAVE_DATA" {
			continue
		}
		out[k] = v
	}
	return out
}

func filterSaveDataForMode(res *Resource, in map[string]any, mode SaveMode) map[string]any {
	fields := FlattenFields(res.Form)
	keys := make([]string, 0, len(in))
	for key := range in {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	// Process suffixed keys first; explicit canonical keys win.
	sort.SliceStable(keys, func(i, j int) bool {
		_, si := splitFieldSuffix(keys[i])
		_, sj := splitFieldSuffix(keys[j])
		return si != "" && sj == ""
	})
	out := map[string]any{}
	for _, key := range keys {
		value := in[key]
		canonical, suffix := splitFieldSuffix(key)
		field, ok := fields[canonical]
		// key-level @create/@update suffixes interact with per-mode field visibility
		if mode == SaveCreate && suffix == "@update" {
			continue
		}
		if mode == SaveUpdate && suffix == "@create" {
			continue
		}
		if !fieldVisibleForMode(field, mode) {
			continue
		}
		if ok && !isDataField(field) {
			continue
		}
		out[canonical] = value
	}
	return out
}

func runFormSaveHooks(hooks map[string][]FormSaveFn, res *Resource, data map[string]any) {
	for _, fn := range merged(hooks, res.Resource) {
		fn(res, data)
	}
}

func runFormAfterHooks(hooks map[string][]FormAfterSaveFn, res *Resource, id any, data map[string]any) {
	for _, fn := range merged(hooks, res.Resource) {
		fn(res, id, data)
	}
}
