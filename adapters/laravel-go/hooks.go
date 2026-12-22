package laravelgo

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Extension hooks (Phase 2): modules can append fields/columns to a resource's
// schema before it is sent to the frontend.

// ExtendFormFn mutates a resource's form schema.
type ExtendFormFn func(form *FormSchema)

// ExtendListFn mutates a resource's list schema.

// FormSaveFn is called around persistence; `data` is mutable save values.
type FormSaveFn func(res *Resource, data map[string]any)
type ExtendListFn func(list *ListSchema)

// FormAfterSaveFn is called after persistence.
type FormAfterSaveFn func(res *Resource, id any, data map[string]any)

// FormAfterDeleteFn is called after deletion.
type FormAfterDeleteFn func(res *Resource, id any)

// FormValidateFn validates submitted form data after the schema rules run.
// mode is SaveCreate or SaveUpdate ("create"/"update"). Returned messages are
// merged into the standard field -> messages 422 response, mirroring October
// custom `Rule` classes.
type FormValidateFn func(res *Resource, data map[string]any, mode string) map[string][]string

// Hooks holds registered extensions keyed by resource name (or "*" for all).
type Hooks struct {
	formHooks               map[string][]ExtendFormFn
	listHooks               map[string][]ExtendListFn
	saveHooks               map[string][]FormSaveFn
	beforeCreateHooks       map[string][]FormSaveFn
	beforeUpdateHooks       map[string][]FormSaveFn
	afterSaveHooks          map[string][]FormAfterSaveFn
	afterCreateHooks        map[string][]FormAfterSaveFn
	afterUpdateHooks        map[string][]FormAfterSaveFn
	afterDeleteHooks        map[string][]FormAfterDeleteFn
	afterSaveRelationsHooks map[string][]FormAfterSaveFn
	formValidationHooks     map[string][]FormValidateFn
	actionHooks             map[string]map[string]ActionFn
	actionPermissions       map[string]map[string]string

	warned sync.Map // resource names already reported as unknown
}

// Targets returns every explicit resource name hooks are registered for
// ("*" wildcard excluded), sorted.
func (h *Hooks) Targets() []string {
	seen := map[string]struct{}{}
	addTargets(seen, h.formHooks)
	addTargets(seen, h.listHooks)
	addTargets(seen, h.saveHooks)
	addTargets(seen, h.beforeCreateHooks)
	addTargets(seen, h.beforeUpdateHooks)
	addTargets(seen, h.afterSaveHooks)
	addTargets(seen, h.afterCreateHooks)
	addTargets(seen, h.afterUpdateHooks)
	addTargets(seen, h.afterDeleteHooks)
	addTargets(seen, h.afterSaveRelationsHooks)
	addTargets(seen, h.formValidationHooks)
	for name := range h.actionHooks {
		seen[name] = struct{}{}
	}
	for name := range h.actionPermissions {
		seen[name] = struct{}{}
	}
	delete(seen, "*")
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func addTargets[T any](seen map[string]struct{}, hooks map[string][]T) {
	for name := range hooks {
		seen[name] = struct{}{}
	}
}

// markWarned records that the unknown target was reported; it returns false
// when it had already been reported.
func (h *Hooks) markWarned(resource string) bool {
	_, loaded := h.warned.LoadOrStore(resource, struct{}{})
	return !loaded
}

// register appends fn to the resource-keyed slice in m, lazily initializing m.
func register[T any](m *map[string][]T, resource string, fn T) {
	if *m == nil {
		*m = map[string][]T{}
	}
	(*m)[resource] = append((*m)[resource], fn)
}

// merged returns wildcard ("*") hooks followed by resource-specific hooks.
func merged[T any](m map[string][]T, resource string) []T {
	return append(append([]T{}, m["*"]...), m[resource]...)
}

// cloneMap returns a shallow copy of in.
func cloneMap[V any](in map[string]V) map[string]V {
	out := make(map[string]V, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func NewHooks() *Hooks {
	return &Hooks{
		formHooks: map[string][]ExtendFormFn{}, listHooks: map[string][]ExtendListFn{}, saveHooks: map[string][]FormSaveFn{},
		beforeCreateHooks: map[string][]FormSaveFn{}, beforeUpdateHooks: map[string][]FormSaveFn{},
		afterSaveHooks: map[string][]FormAfterSaveFn{}, afterCreateHooks: map[string][]FormAfterSaveFn{},
		afterUpdateHooks: map[string][]FormAfterSaveFn{}, afterDeleteHooks: map[string][]FormAfterDeleteFn{},
		afterSaveRelationsHooks: map[string][]FormAfterSaveFn{},
		formValidationHooks:     map[string][]FormValidateFn{},
		actionHooks:             map[string]map[string]ActionFn{},
		actionPermissions:       map[string]map[string]string{},
	}
}

// ExtendForm registers a form-schema extension for a resource ("*" = all).
func (h *Hooks) ExtendForm(resource string, fn ExtendFormFn) { register(&h.formHooks, resource, fn) }

// ExtendList registers a list-schema extension for a resource ("*" = all).
func (h *Hooks) ExtendList(resource string, fn ExtendListFn) { register(&h.listHooks, resource, fn) }

// RegisterAction registers an action handler (October `onXxx`) for a resource;
// "*" registers a fallback for every resource. Registering the same
// resource+name again replaces the previous handler.
func (h *Hooks) RegisterAction(resource, name string, fn ActionFn) {
	if h.actionHooks == nil {
		h.actionHooks = map[string]map[string]ActionFn{}
	}
	actions := h.actionHooks[resource]
	if actions == nil {
		actions = map[string]ActionFn{}
		h.actionHooks[resource] = actions
	}
	actions[name] = fn
}

// Action resolves a handler name for a resource: the exact registration wins,
// the "*" fallback answers otherwise.
func (h *Hooks) Action(resource, name string) (ActionFn, bool) {
	if h == nil || name == "" {
		return nil, false
	}
	if fn, ok := h.actionHooks[resource][name]; ok {
		return fn, true
	}
	fn, ok := h.actionHooks["*"][name]
	return fn, ok
}

// RegisterActionPermission overrides the October model permission checked
// before one action handler runs. Without it the handler requires the
// resource's modelUpdate permission (the action route is a mutation of a
// record); a delete-like handler can register modelDelete instead:
//
//	hooks.RegisterActionPermission("todos", "onDelete", "todos.delete")
//
// An empty key means no model permission (only the controller-level manage
// permission stays). "*" registers the fallback for every resource, like
// RegisterAction.
func (h *Hooks) RegisterActionPermission(resource, name, key string) {
	if h.actionPermissions == nil {
		h.actionPermissions = map[string]map[string]string{}
	}
	perms := h.actionPermissions[resource]
	if perms == nil {
		perms = map[string]string{}
		h.actionPermissions[resource] = perms
	}
	perms[name] = key
}

// ActionPermission resolves the permission key registered for a handler: the
// exact resource registration wins, the "*" fallback answers otherwise.
func (h *Hooks) ActionPermission(resource, name string) (string, bool) {
	if h == nil || name == "" {
		return "", false
	}
	if key, ok := h.actionPermissions[resource][name]; ok {
		return key, true
	}
	key, ok := h.actionPermissions["*"][name]
	return key, ok
}

// apply returns a shallow-cloned resource with hooks applied.
func (h *Hooks) apply(res *Resource) *Resource {
	if res == nil {
		return nil
	}
	clone := *res
	// clone form
	if res.Form != nil {
		f := *res.Form
		f.Fields = cloneMap(res.Form.Fields)
		f.Tabs = cloneTabMap(res.Form.Tabs)
		f.SecondaryTabs = cloneTabMap(res.Form.SecondaryTabs)
		clone.Form = &f
	} else {
		clone.Form = &FormSchema{}
	}
	if res.List != nil {
		l := *res.List
		l.Columns = append([]Column{}, res.List.Columns...)
		l.Filters = append([]Filter{}, res.List.Filters...)
		l.Searchable = append([]string{}, res.List.Searchable...)
		clone.List = &l
	} else {
		clone.List = &ListSchema{}
	}

	for _, fn := range merged(h.formHooks, res.Resource) {
		fn(clone.Form)
	}
	for _, fn := range merged(h.listHooks, res.Resource) {
		fn(clone.List)
	}
	return &clone
}

func cloneTabMap(in map[string]map[string]FieldSchema) map[string]map[string]FieldSchema {
	out := map[string]map[string]FieldSchema{}
	for k, v := range in {
		out[k] = cloneMap(v)
	}
	return out
}

// FormBeforeSave registers a hook called before persistence; can mutate `data`
// (equivalent of October `formBeforeSave` + `formSetSaveValue`).
func (h *Hooks) FormBeforeSave(resource string, fn FormSaveFn) { register(&h.saveHooks, resource, fn) }

// RunFormBeforeSave invokes formBeforeSave hooks.
func (h *Hooks) RunFormBeforeSave(res *Resource, data map[string]any) {
	for _, fn := range merged(h.saveHooks, res.Resource) {
		fn(res, data)
	}
}

// FormBeforeCreate registers October `formBeforeCreate`.
func (h *Hooks) FormBeforeCreate(resource string, fn FormSaveFn) {
	register(&h.beforeCreateHooks, resource, fn)
}

// FormBeforeUpdate registers October `formBeforeUpdate`.
func (h *Hooks) FormBeforeUpdate(resource string, fn FormSaveFn) {
	register(&h.beforeUpdateHooks, resource, fn)
}

// FormAfterSave registers October `formAfterSave`.
func (h *Hooks) FormAfterSave(resource string, fn FormAfterSaveFn) {
	register(&h.afterSaveHooks, resource, fn)
}

// FormAfterCreate registers October `formAfterCreate`.
func (h *Hooks) FormAfterCreate(resource string, fn FormAfterSaveFn) {
	register(&h.afterCreateHooks, resource, fn)
}

// FormAfterUpdate registers October `formAfterUpdate`.
func (h *Hooks) FormAfterUpdate(resource string, fn FormAfterSaveFn) {
	register(&h.afterUpdateHooks, resource, fn)
}

// FormAfterDelete registers October `formAfterDelete`.
func (h *Hooks) FormAfterDelete(resource string, fn FormAfterDeleteFn) {
	register(&h.afterDeleteHooks, resource, fn)
}

// FormAfterSaveRelations registers October `backend.form.afterSaveRelations` / `formAfterSaveRelations`.
func (h *Hooks) FormAfterSaveRelations(resource string, fn FormAfterSaveFn) {
	register(&h.afterSaveRelationsHooks, resource, fn)
}

// FormValidate registers a custom validation hook for a resource ("*" = all).
// Hooks run after the schema rules; their messages join the standard 422
// response, mirroring October custom Rule classes (e.g. DeviceUniqueRule).
func (h *Hooks) FormValidate(resource string, fn FormValidateFn) {
	register(&h.formValidationHooks, resource, fn)
}

// RunFormValidation invokes the validation hooks and merges their messages
// into one field -> messages map (wildcard hooks first, then the resource's).
// Blank messages are dropped: a hook returning []string{""} must not fail the
// request with an empty 422 text. A panicking hook is recovered and returned
// as an error so the transport answers 500 (and logs) instead of crashing.
func (h *Hooks) RunFormValidation(res *Resource, data map[string]any, mode string) (errs map[string][]string, err error) {
	errs = map[string][]string{}
	if res == nil {
		return errs, nil
	}
	for _, fn := range merged(h.formValidationHooks, res.Resource) {
		msgs, err := callFormValidation(fn, res, data, mode)
		if err != nil {
			return errs, err
		}
		for field, list := range msgs {
			for _, msg := range list {
				if strings.TrimSpace(msg) == "" {
					continue // an empty message must not fail the request
				}
				errs[field] = append(errs[field], msg)
			}
		}
	}
	return errs, nil
}

// callFormValidation runs one validation hook, converting a panic into an
// error (the hook is third-party code, so its failure must not kill the
// request).
func callFormValidation(fn FormValidateFn, res *Resource, data map[string]any, mode string) (msgs map[string][]string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("form validation hook panicked: %v", rec)
		}
	}()
	return fn(res, data, mode), nil
}

// FormExtendFields registers October `formExtendFields`.
func (h *Hooks) FormExtendFields(resource string, fn ExtendFormFn) { h.ExtendForm(resource, fn) }

// FormExtendFieldsBefore registers October `formExtendFieldsBefore`.
func (h *Hooks) FormExtendFieldsBefore(resource string, fn ExtendFormFn) { h.ExtendForm(resource, fn) }

// AddTabFields adds fields to a tab (October `addTabFields`).
func (h *Hooks) AddTabFields(resource, tab string, fields map[string]FieldSchema) {
	h.ExtendForm(resource, func(form *FormSchema) {
		if form.Tabs == nil {
			form.Tabs = map[string]map[string]FieldSchema{}
		}
		if form.Tabs[tab] == nil {
			form.Tabs[tab] = map[string]FieldSchema{}
		}
		for k, v := range fields {
			form.Tabs[tab][k] = v
		}
	})
}

// AddSecondaryTabFields adds fields to a secondary tab.
func (h *Hooks) AddSecondaryTabFields(resource, tab string, fields map[string]FieldSchema) {
	h.ExtendForm(resource, func(form *FormSchema) {
		if form.SecondaryTabs == nil {
			form.SecondaryTabs = map[string]map[string]FieldSchema{}
		}
		if form.SecondaryTabs[tab] == nil {
			form.SecondaryTabs[tab] = map[string]FieldSchema{}
		}
		for k, v := range fields {
			form.SecondaryTabs[tab][k] = v
		}
	})
}

// RemoveField removes a field from any area (October `removeField`).
func (h *Hooks) RemoveField(resource, name string) {
	h.ExtendForm(resource, func(form *FormSchema) {
		delete(form.Fields, name)
		for _, tab := range form.Tabs {
			delete(tab, name)
		}
		for _, tab := range form.SecondaryTabs {
			delete(tab, name)
		}
	})
}
