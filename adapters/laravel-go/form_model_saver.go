package laravelgo

import (
	"context"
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
		clean := NormalizeSaveData(filterSaveDataForMode(res, saveData, mode))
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
