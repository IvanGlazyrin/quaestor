// Package laravelgo is the reference backend adapter for Quaestor on a Go
// ("Laravel Go") stack. It reads declarative YAML resources, builds safe
// whitelisted SQL, validates input, applies extension hooks, enforces string
// permissions, embeds the prebuilt React UI, and emits Inertia responses.
package laravelgo

// Resource mirrors @quaestor/spec ResourceSchema.
type Resource struct {
	Resource    string      `yaml:"resource" json:"resource"`
	Table       string      `yaml:"table" json:"table"`
	Label       string      `yaml:"label" json:"label"`
	Icon        string      `yaml:"icon,omitempty" json:"icon,omitempty"`
	Permissions Permissions `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	List        *ListSchema `yaml:"list,omitempty" json:"list,omitempty"`
	Form        *FormSchema `yaml:"form,omitempty" json:"form,omitempty"`
	Navigation  *Navigation `yaml:"navigation,omitempty" json:"navigation,omitempty"`

	Name                string          `yaml:"name,omitempty" json:"name,omitempty"`
	ModelClass          string          `yaml:"modelClass,omitempty" json:"modelClass,omitempty"`
	Create              *FormPage       `yaml:"create,omitempty" json:"create,omitempty"`
	Update              *FormPage       `yaml:"update,omitempty" json:"update,omitempty"`
	Preview             *FormPage       `yaml:"preview,omitempty" json:"preview,omitempty"`
	DefaultRedirect     string          `yaml:"defaultRedirect,omitempty" json:"defaultRedirect,omitempty"`
	CustomMessages      *CustomMessages `yaml:"customMessages,omitempty" json:"customMessages,omitempty"`
	Design              *FormDesign     `yaml:"design,omitempty" json:"design,omitempty"`
	RequiredPermissions []string        `yaml:"requiredPermissions,omitempty" json:"requiredPermissions,omitempty"`
}

type Permissions struct {
	View        string `yaml:"view,omitempty" json:"view,omitempty"`
	Manage      string `yaml:"manage,omitempty" json:"manage,omitempty"`
	ModelView   string `yaml:"modelView,omitempty" json:"modelView,omitempty"`
	ModelCreate string `yaml:"modelCreate,omitempty" json:"modelCreate,omitempty"`
	ModelUpdate string `yaml:"modelUpdate,omitempty" json:"modelUpdate,omitempty"`
	ModelDelete string `yaml:"modelDelete,omitempty" json:"modelDelete,omitempty"`
}

type Navigation struct {
	Group  string `yaml:"group,omitempty" json:"group,omitempty"`
	Order  int    `yaml:"order,omitempty" json:"order,omitempty"`
	Hidden bool   `yaml:"hidden,omitempty" json:"hidden,omitempty"`
	URL    string `yaml:"url,omitempty" json:"url,omitempty"`
}

type ListSchema struct {
	DefaultSort      *Sort    `yaml:"defaultSort,omitempty" json:"defaultSort,omitempty"`
	PerPage          int      `yaml:"perPage,omitempty" json:"perPage,omitempty"`
	RecordsPerPage   int      `yaml:"recordsPerPage,omitempty" json:"recordsPerPage,omitempty"`
	PerPageOptions   []int    `yaml:"perPageOptions,omitempty" json:"perPageOptions,omitempty"`
	Searchable       []string `yaml:"searchable,omitempty" json:"searchable,omitempty"`
	Columns          []Column `yaml:"columns,omitempty" json:"columns,omitempty"`
	Filters          []Filter `yaml:"filters,omitempty" json:"filters,omitempty"`
	BulkActions      []string `yaml:"bulkActions,omitempty" json:"bulkActions,omitempty"`
	NoRecordsMessage string   `yaml:"noRecordsMessage,omitempty" json:"noRecordsMessage,omitempty"`
	RecordURL        string   `yaml:"recordUrl,omitempty" json:"recordUrl,omitempty"`
	RecordOnClick    string   `yaml:"recordOnClick,omitempty" json:"recordOnClick,omitempty"`
	ShowCheckboxes   *bool    `yaml:"showCheckboxes,omitempty" json:"showCheckboxes,omitempty"`
	ShowSorting      *bool    `yaml:"showSorting,omitempty" json:"showSorting,omitempty"`
	ShowSetup        *bool    `yaml:"showSetup,omitempty" json:"showSetup,omitempty"`
	ShowPageNumbers  *bool    `yaml:"showPageNumbers,omitempty" json:"showPageNumbers,omitempty"`
	Importable       bool     `yaml:"importable,omitempty" json:"importable,omitempty"`
	Exportable       bool     `yaml:"exportable,omitempty" json:"exportable,omitempty"`
	Toolbar          any      `yaml:"toolbar,omitempty" json:"toolbar,omitempty"`
	Filter           any      `yaml:"filter,omitempty" json:"filter,omitempty"`
	ModelClass       string   `yaml:"modelClass,omitempty" json:"modelClass,omitempty"`
	Name             string   `yaml:"name,omitempty" json:"name,omitempty"`
	Title            string   `yaml:"title,omitempty" json:"title,omitempty"`
	Context          string   `yaml:"context,omitempty" json:"context,omitempty"`
	// Reorder enables record reordering (up/down controls + the reorder
	// endpoint); ReorderColumn names the sort column (default sort_order).
	Reorder       bool   `yaml:"reorder,omitempty" json:"reorder,omitempty"`
	ReorderColumn string `yaml:"reorderColumn,omitempty" json:"reorderColumn,omitempty"`
}

type Sort struct {
	Field     string `yaml:"field" json:"field"`
	Dir       string `yaml:"dir" json:"dir"` // asc|desc
	Column    string `yaml:"column,omitempty" json:"column,omitempty"`
	Direction string `yaml:"direction,omitempty" json:"direction,omitempty"`
}

type Column struct {
	Name       string   `yaml:"name" json:"name"`
	Label      string   `yaml:"label,omitempty" json:"label,omitempty"`
	Type       string   `yaml:"type,omitempty" json:"type,omitempty"`
	Sortable   bool     `yaml:"sortable,omitempty" json:"sortable,omitempty"`
	Searchable bool     `yaml:"searchable,omitempty" json:"searchable,omitempty"`
	Renderer   string   `yaml:"renderer,omitempty" json:"renderer,omitempty"`
	Relation   string   `yaml:"relation,omitempty" json:"relation,omitempty"`
	Invisible  bool     `yaml:"invisible,omitempty" json:"invisible,omitempty"`
	CssClass   string   `yaml:"cssClass,omitempty" json:"cssClass,omitempty"`
	Width      string   `yaml:"width,omitempty" json:"width,omitempty"`
	Format     string   `yaml:"format,omitempty" json:"format,omitempty"`
	ValueFrom  string   `yaml:"valueFrom,omitempty" json:"valueFrom,omitempty"`
	Select     string   `yaml:"select,omitempty" json:"select,omitempty"`
	Clickable  bool     `yaml:"clickable,omitempty" json:"clickable,omitempty"`
	Conditions any      `yaml:"conditions,omitempty" json:"conditions,omitempty"`
	Scope      string   `yaml:"scope,omitempty" json:"scope,omitempty"`
	OrderBy    string   `yaml:"orderBy,omitempty" json:"orderBy,omitempty"`
	Order      string   `yaml:"order,omitempty" json:"order,omitempty"`
	NameFrom   string   `yaml:"nameFrom,omitempty" json:"nameFrom,omitempty"`
	Path       string   `yaml:"path,omitempty" json:"path,omitempty"`
	Currency   string   `yaml:"currency,omitempty" json:"currency,omitempty"`
	Options    []Option `yaml:"options,omitempty" json:"options,omitempty"`
}

type Filter struct {
	Name        string   `yaml:"name" json:"name"`
	Label       string   `yaml:"label,omitempty" json:"label,omitempty"`
	Type        string   `yaml:"type" json:"type"`
	Model       string   `yaml:"model,omitempty" json:"model,omitempty"`
	ModelClass  string   `yaml:"modelClass,omitempty" json:"modelClass,omitempty"`
	LabelField  string   `yaml:"labelField,omitempty" json:"labelField,omitempty"`
	ValueField  string   `yaml:"valueField,omitempty" json:"valueField,omitempty"`
	NameFrom    string   `yaml:"nameFrom,omitempty" json:"nameFrom,omitempty"`
	Options     []Option `yaml:"options,omitempty" json:"options,omitempty"`
	Scope       string   `yaml:"scope,omitempty" json:"scope,omitempty"`
	Default     any      `yaml:"default,omitempty" json:"default,omitempty"`
	Conditions  any      `yaml:"conditions,omitempty" json:"conditions,omitempty"`
	Order       string   `yaml:"order,omitempty" json:"order,omitempty"`
	OrderBy     string   `yaml:"orderBy,omitempty" json:"orderBy,omitempty"`
	EmptyOption string   `yaml:"emptyOption,omitempty" json:"emptyOption,omitempty"`
	// Filters nests filters when Type is "group".
	Filters []Filter `yaml:"filters,omitempty" json:"filters,omitempty"`
}

// Option accepts either a scalar or {value,label}. Custom UnmarshalYAML.
type Option struct {
	Value any    `yaml:"value" json:"value"`
	Label string `yaml:"label" json:"label"`
}

func (o *Option) UnmarshalYAML(unmarshal func(any) error) error {
	var scalar any
	if err := unmarshal(&scalar); err == nil {
		switch v := scalar.(type) {
		case string:
			o.Value = v
			o.Label = v
			return nil
		case int, int64, float64:
			o.Value = v
			o.Label = sprint(v)
			return nil
		}
	}
	type raw Option
	var r raw
	if err := unmarshal(&r); err != nil {
		return err
	}
	*o = Option(r)
	if o.Label == "" {
		o.Label = sprint(o.Value)
	}
	return nil
}

type FormSchema struct {
	Fields        map[string]FieldSchema            `yaml:"fields,omitempty" json:"fields,omitempty"`
	Tabs          map[string]map[string]FieldSchema `yaml:"tabs,omitempty" json:"tabs,omitempty"`
	SecondaryTabs map[string]map[string]FieldSchema `yaml:"secondaryTabs,omitempty" json:"secondaryTabs,omitempty"`
}

type FieldSchema struct {
	// Name is the column/field key; required for relation pivot fields
	// (e.g. `amount` in belongsToMany pivots), where the map key carries no meaning.
	Name        string `yaml:"name,omitempty" json:"name,omitempty"`
	Label       string `yaml:"label,omitempty" json:"label,omitempty"`
	Type        string `yaml:"type" json:"type"`
	Span        string `yaml:"span,omitempty" json:"span,omitempty"` // left|right|full
	Rules       string `yaml:"rules,omitempty" json:"rules,omitempty"`
	Default     any    `yaml:"default,omitempty" json:"default,omitempty"`
	Readonly    bool   `yaml:"readonly,omitempty" json:"readonly,omitempty"`
	Disabled    bool   `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	Hidden      bool   `yaml:"hidden,omitempty" json:"hidden,omitempty"`
	Placeholder string `yaml:"placeholder,omitempty" json:"placeholder,omitempty"`

	// Section layout: a `section` field with Collapsible groups the fields that
	// follow it; Collapsed starts the group closed. The UI also accepts the same
	// flags under `props` (isCollapsibleSection/sectionStartsCollapsed).
	Collapsible bool   `yaml:"collapsible,omitempty" json:"collapsible,omitempty"`
	Collapsed   bool   `yaml:"collapsed,omitempty" json:"collapsed,omitempty"`
	Hint        string `yaml:"hint,omitempty" json:"hint,omitempty"`

	DependsOn any      `yaml:"dependsOn,omitempty" json:"dependsOn,omitempty"`
	Trigger   *Trigger `yaml:"trigger,omitempty" json:"trigger,omitempty"`

	// October CMS aliases + `@update/@create/@tab/@vendor/@...` field suffixes.
	ReadOnly       bool           `yaml:"readOnly,omitempty" json:"readOnly,omitempty"`
	Required       bool           `yaml:"required,omitempty" json:"required,omitempty"`
	HiddenOnCreate bool           `yaml:"hiddenOnCreate,omitempty" json:"hiddenOnCreate,omitempty"`
	HiddenOnUpdate bool           `yaml:"hiddenOnUpdate,omitempty" json:"hiddenOnUpdate,omitempty"`
	CreateOnly     bool           `yaml:"createOnly,omitempty" json:"createOnly,omitempty"`
	UpdateOnly     bool           `yaml:"updateOnly,omitempty" json:"updateOnly,omitempty"`
	Tab            string         `yaml:"tab,omitempty" json:"tab,omitempty"`
	TabSuffix      bool           `yaml:"tabSuffix,omitempty" json:"tabSuffix,omitempty"`
	Vendor         bool           `yaml:"vendor,omitempty" json:"vendor,omitempty"`
	CustomSuffix   string         `yaml:"customSuffix,omitempty" json:"customSuffix,omitempty"`
	CommentAbove   string         `yaml:"commentAbove,omitempty" json:"commentAbove,omitempty"`
	CssClass       string         `yaml:"cssClass,omitempty" json:"cssClass,omitempty"`
	Path           string         `yaml:"path,omitempty" json:"path,omitempty"`
	Prompt         string         `yaml:"prompt,omitempty" json:"prompt,omitempty"`
	NameFrom       string         `yaml:"nameFrom,omitempty" json:"nameFrom,omitempty"`
	EmptyOption    string         `yaml:"emptyOption,omitempty" json:"emptyOption,omitempty"`
	OrderBy        string         `yaml:"orderBy,omitempty" json:"orderBy,omitempty"`
	Scope          string         `yaml:"scope,omitempty" json:"scope,omitempty"`
	Format         string         `yaml:"format,omitempty" json:"format,omitempty"`
	Size           any            `yaml:"size,omitempty" json:"size,omitempty"`
	Language       string         `yaml:"language,omitempty" json:"language,omitempty"`
	ModelClass     string         `yaml:"modelClass,omitempty" json:"modelClass,omitempty"`
	Attributes     map[string]any `yaml:"attributes,omitempty" json:"attributes,omitempty"`
	Html           string         `yaml:"html,omitempty" json:"html,omitempty"`

	Options       []Option `yaml:"options,omitempty" json:"options,omitempty"`
	OptionsSource string   `yaml:"optionsSource,omitempty" json:"optionsSource,omitempty"`

	Relation   string `yaml:"relation,omitempty" json:"relation,omitempty"`
	Model      string `yaml:"model,omitempty" json:"model,omitempty"`
	LabelField string `yaml:"labelField,omitempty" json:"labelField,omitempty"`
	ValueField string `yaml:"valueField,omitempty" json:"valueField,omitempty"`
	Multiple   bool   `yaml:"multiple,omitempty" json:"multiple,omitempty"`

	// repeater nested form
	Form     map[string]FieldSchema `yaml:"form,omitempty" json:"form,omitempty"`
	MinItems int                    `yaml:"minItems,omitempty" json:"minItems,omitempty"`
	MaxItems int                    `yaml:"maxItems,omitempty" json:"maxItems,omitempty"`

	Min  *float64 `yaml:"min,omitempty" json:"min,omitempty"`
	Max  *float64 `yaml:"max,omitempty" json:"max,omitempty"`
	Step *float64 `yaml:"step,omitempty" json:"step,omitempty"`

	Mode      string `yaml:"mode,omitempty" json:"mode,omitempty"`
	Accept    string `yaml:"accept,omitempty" json:"accept,omitempty"`
	MaxSize   int    `yaml:"maxSize,omitempty" json:"maxSize,omitempty"`
	Disk      string `yaml:"disk,omitempty" json:"disk,omitempty"`
	UploadURL string `yaml:"uploadUrl,omitempty" json:"uploadUrl,omitempty"`

	Widget string         `yaml:"widget,omitempty" json:"widget,omitempty"`
	Props  map[string]any `yaml:"props,omitempty" json:"props,omitempty"`

	RelationManager *RelationManager `yaml:"relationManager,omitempty" json:"relationManager,omitempty"`
}

type Trigger struct {
	Action    string `yaml:"action,omitempty" json:"action,omitempty"`
	Field     string `yaml:"field" json:"field"`
	Condition string `yaml:"condition" json:"condition"`
}

type RelationManager struct {
	Kind     string `yaml:"kind" json:"kind"`
	Resource string `yaml:"resource,omitempty" json:"resource,omitempty"`
	Model    string `yaml:"model,omitempty" json:"model,omitempty"`

	// Declarative SQL metadata (no Go models needed).
	RelatedTable    string        `yaml:"relatedTable,omitempty" json:"relatedTable,omitempty"`
	LabelField      string        `yaml:"labelField,omitempty" json:"labelField,omitempty"`
	ValueField      string        `yaml:"valueField,omitempty" json:"valueField,omitempty"`
	ForeignKey      string        `yaml:"foreignKey,omitempty" json:"foreignKey,omitempty"`
	PivotTable      string        `yaml:"pivotTable,omitempty" json:"pivotTable,omitempty"`
	PivotForeignKey string        `yaml:"pivotForeignKey,omitempty" json:"pivotForeignKey,omitempty"`
	PivotRelatedKey string        `yaml:"pivotRelatedKey,omitempty" json:"pivotRelatedKey,omitempty"`
	PivotFields     []FieldSchema `yaml:"pivotFields,omitempty" json:"pivotFields,omitempty"`
	MorphName       string        `yaml:"morphName,omitempty" json:"morphName,omitempty"`
	Columns         []Column      `yaml:"columns,omitempty" json:"columns,omitempty"`

	// Pointers so an explicit `false` survives JSON (`omitempty` on bool drops it,
	// and the UI treats a missing flag as allowed).
	AllowCreate *bool `yaml:"allowCreate,omitempty" json:"allowCreate,omitempty"`
	AllowDetach *bool `yaml:"allowDetach,omitempty" json:"allowDetach,omitempty"`
}

// NavigationItem / NavigationGroup for the built nav tree (matches contract).
type NavigationItem struct {
	Resource   string           `json:"resource"`
	Label      string           `json:"label"`
	Icon       string           `json:"icon,omitempty"`
	IconURL    string           `json:"iconUrl,omitempty"`
	URL        string           `json:"url"`
	Permission string           `json:"permission,omitempty"`
	Order      int              `json:"order,omitempty"`
	Children   []NavigationItem `json:"children,omitempty"`
}

type NavigationGroup struct {
	Label   string           `json:"label"`
	Items   []NavigationItem `json:"items"`
	Order   int              `json:"order,omitempty"`
	Icon    string           `json:"icon,omitempty"`
	IconURL string           `json:"iconUrl,omitempty"`
}

// NavigationConfig controls recursive navigation placement + visual preset.
type NavigationConfig struct {
	Layout      string `json:"layout,omitempty"`
	Side        string `json:"side,omitempty"`
	Style       string `json:"style,omitempty"`
	Tree        *bool  `json:"tree,omitempty"`
	Collapsible *bool  `json:"collapsible,omitempty"`
}

// NavigationBranding customizes app title + logo shown by navigation layouts.
type NavigationBranding struct {
	Title   string `json:"title,omitempty"`
	LogoURL string `json:"logoUrl,omitempty"`
	LogoAlt string `json:"logoAlt,omitempty"`
	Href    string `json:"href,omitempty"`
	Icon    string `json:"icon,omitempty"`
}

func sprint(v any) string {
	switch x := v.(type) {
	case string:
		return x
	default:
		return jsonString(v)
	}
}

// FormPage per-page overrides (October create/update/preview).
type FormPage struct {
	Title          string          `yaml:"title,omitempty" json:"title,omitempty"`
	Redirect       string          `yaml:"redirect,omitempty" json:"redirect,omitempty"`
	RedirectClose  string          `yaml:"redirectClose,omitempty" json:"redirectClose,omitempty"`
	Form           *FormSchema     `yaml:"form,omitempty" json:"form,omitempty"`
	CustomMessages *CustomMessages `yaml:"customMessages,omitempty" json:"customMessages,omitempty"`
	Design         *FormDesign     `yaml:"design,omitempty" json:"design,omitempty"`
}

// CustomMessages (October `customMessages`).
type CustomMessages struct {
	NotFound    string `yaml:"notFound,omitempty" json:"notFound,omitempty"`
	FlashSave   string `yaml:"flashSave,omitempty" json:"flashSave,omitempty"`
	FlashCreate string `yaml:"flashCreate,omitempty" json:"flashCreate,omitempty"`
	FlashUpdate string `yaml:"flashUpdate,omitempty" json:"flashUpdate,omitempty"`
	FlashDelete string `yaml:"flashDelete,omitempty" json:"flashDelete,omitempty"`
}

// FormDesign (October `design`).
type FormDesign struct {
	DisplayMode    string `yaml:"displayMode,omitempty" json:"displayMode,omitempty"`
	HorizontalMode bool   `yaml:"horizontalMode,omitempty" json:"horizontalMode,omitempty"`
	SurveyMode     bool   `yaml:"surveyMode,omitempty" json:"surveyMode,omitempty"`
	Size           any    `yaml:"size,omitempty" json:"size,omitempty"`
	SidebarSize    int    `yaml:"sidebarSize,omitempty" json:"sidebarSize,omitempty"`
	SecondaryLabel string `yaml:"secondaryLabel,omitempty" json:"secondaryLabel,omitempty"`
	ChangeMonitor  bool   `yaml:"changeMonitor,omitempty" json:"changeMonitor,omitempty"`
}
