package laravelgo

// Extension hooks (Phase 2): modules can append fields/columns to a resource's
// schema before it is sent to the frontend.

// ExtendFormFn mutates a resource's form schema.
type ExtendFormFn func(form *FormSchema)

// ExtendListFn mutates a resource's list schema.
type ExtendListFn func(list *ListSchema)

// Hooks holds registered extensions keyed by resource name (or "*" for all).
type Hooks struct {
	formHooks map[string][]ExtendFormFn
	listHooks map[string][]ExtendListFn
}

func NewHooks() *Hooks {
	return &Hooks{formHooks: map[string][]ExtendFormFn{}, listHooks: map[string][]ExtendListFn{}}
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
