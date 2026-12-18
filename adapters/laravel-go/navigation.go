package laravelgo

import "net/http"

// Navigation + shared Inertia props (SOLID: separated).

func (a *Adapter) navigation(r *http.Request) []NavigationGroup {
	var groups []NavigationGroup
	switch {
	case a.NavigationFunc != nil:
		groups = a.NavigationFunc(r)
	case a.Navigation != nil:
		groups = a.Navigation
	default:
		if a.Loader == nil {
			return []NavigationGroup{}
		}
		return a.Loader.Navigation(a.baseURL(), func(perm string) bool { return a.can(r, perm) })
	}
	groups = cloneNavigation(groups)
	can := func(perm string) bool { return a.can(r, perm) }
	for i := range groups {
		groups[i].Items = filterNavigationItems(groups[i].Items, can)
		sortNavigation(groups[i].Items)
	}
	out := groups[:0]
	for _, g := range groups {
		if len(g.Items) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// cloneNavigation deep-copies a caller-supplied tree: filtering/sorting must
// never mutate the adapter's static Navigation value.
func cloneNavigation(groups []NavigationGroup) []NavigationGroup {
	if groups == nil {
		return nil
	}
	out := make([]NavigationGroup, len(groups))
	for i, g := range groups {
		out[i] = g
		out[i].Items = cloneNavigationItems(g.Items)
	}
	return out
}

func cloneNavigationItems(items []NavigationItem) []NavigationItem {
	if items == nil {
		return nil
	}
	out := make([]NavigationItem, len(items))
	for i, item := range items {
		out[i] = item
		out[i].Children = cloneNavigationItems(item.Children)
	}
	return out
}

func (a *Adapter) sharedProps(w http.ResponseWriter, r *http.Request) map[string]any {
	currentURL := r.URL.RequestURI()
	if currentURL == "" {
		currentURL = r.URL.Path
	}
	props := map[string]any{
		"contractVersion": ContractVersion,
		"navigation":      a.navigation(r),
		"currentUrl":      currentURL,
		"adminUrl":        a.baseURL(),
		"uploadUrl":       a.baseURL() + "/upload",
	}
	if a.NavigationConfig != nil {
		props["navigationConfig"] = a.NavigationConfig
	}
	if a.Branding != nil {
		props["branding"] = a.Branding
	}
	if a.Locale != "" {
		props["locale"] = a.Locale
	}
	if len(a.Translations) > 0 {
		props["translations"] = a.Translations
	}
	if a.Permissions != nil {
		if granted := a.Permissions(r); granted != nil {
			props["permissions"] = granted
		}
	}
	if flash := takeFlash(w, r); flash != nil {
		props["flash"] = flash
	}
	return props
}
