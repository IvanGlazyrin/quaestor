package laravelgo

// Extension hooks (Phase 2): modules can append fields/columns to a resource's
// schema before it is sent to the frontend.

// ExtendFormFn mutates a resource's form schema.
type ExtendFormFn func(form *FormSchema)

// ExtendListFn mutates a resource's list schema.

// FormSaveFn is called around persistence; `data` is mutable save values.
type FormSaveFn func(res *Resource, data map[string]any)
type ExtendListFn func(list *ListSchema)

// Hooks holds registered extensions keyed by resource name (or "*" for all).
type Hooks struct {
	formHooks map[string][]ExtendFormFn
	listHooks map[string][]ExtendListFn
	saveHooks map[string][]FormSaveFn
}

func NewHooks() *Hooks {
	return &Hooks{formHooks: map[string][]ExtendFormFn{}, listHooks: map[string][]ExtendListFn{}, saveHooks: map[string][]FormSaveFn{}}
}

// ExtendForm registers a form-schema extension for a resource ("*" = all).
func (h *Hooks) ExtendForm(resource string, fn ExtendFormFn) {
	h.formHooks[resource] = append(h.formHooks[resource], fn)
}

// ExtendList registers a list-schema extension for a resource ("*" = all).
func (h *Hooks) ExtendList(resource string, fn ExtendListFn) {
	h.listHooks[resource] = append(h.listHooks[resource], fn)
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
		f.Fields = cloneFieldMap(res.Form.Fields)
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

	for _, fn := range append(append([]ExtendFormFn{}, h.formHooks["*"]...), h.formHooks[res.Resource]...) {
		fn(clone.Form)
	}
	for _, fn := range append(append([]ExtendListFn{}, h.listHooks["*"]...), h.listHooks[res.Resource]...) {
		fn(clone.List)
	}
	return &clone
}

func cloneFieldMap(in map[string]FieldSchema) map[string]FieldSchema {
	out := map[string]FieldSchema{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneTabMap(in map[string]map[string]FieldSchema) map[string]map[string]FieldSchema {
	out := map[string]map[string]FieldSchema{}
	for k, v := range in {
		out[k] = cloneFieldMap(v)
	}
	return out
}


// FormBeforeSave registers a hook called before persistence; can mutate `data`
// (equivalent of October `formBeforeSave` + `formSetSaveValue`).
func (h *Hooks) FormBeforeSave(resource string, fn FormSaveFn) {
	if h.saveHooks == nil { h.saveHooks = map[string][]FormSaveFn{} }
	h.saveHooks[resource] = append(h.saveHooks[resource], fn)
}

// RunFormBeforeSave invokes formBeforeSave hooks.
func (h *Hooks) RunFormBeforeSave(res *Resource, data map[string]any) {
	for _, fn := range append(append([]FormSaveFn{}, h.saveHooks["*"]...), h.saveHooks[res.Resource]...) {
		fn(res, data)
	}
}

// AddTabFields adds fields to a tab (October `addTabFields`).
func (h *Hooks) AddTabFields(resource, tab string, fields map[string]FieldSchema) {
	h.ExtendForm(resource, func(form *FormSchema) {
		if form.Tabs == nil { form.Tabs = map[string]map[string]FieldSchema{} }
		if form.Tabs[tab] == nil { form.Tabs[tab] = map[string]FieldSchema{} }
		for k, v := range fields { form.Tabs[tab][k] = v }
	})
}

// AddSecondaryTabFields adds fields to a secondary tab.
func (h *Hooks) AddSecondaryTabFields(resource, tab string, fields map[string]FieldSchema) {
	h.ExtendForm(resource, func(form *FormSchema) {
		if form.SecondaryTabs == nil { form.SecondaryTabs = map[string]map[string]FieldSchema{} }
		if form.SecondaryTabs[tab] == nil { form.SecondaryTabs[tab] = map[string]FieldSchema{} }
		for k, v := range fields { form.SecondaryTabs[tab][k] = v }
	})
}

// RemoveField removes a field from any area (October `removeField`).
func (h *Hooks) RemoveField(resource, name string) {
	h.ExtendForm(resource, func(form *FormSchema) {
		delete(form.Fields, name)
		for _, tab := range form.Tabs { delete(tab, name) }
		for _, tab := range form.SecondaryTabs { delete(tab, name) }
	})
}
