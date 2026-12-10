package laravelgo

import "net/http"

// Navigation + shared Inertia props (SOLID: separated).

func (a *Adapter) navigation(r *http.Request) []NavigationGroup {
	return a.Loader.Navigation(a.baseURL(), func(perm string) bool { return a.can(r, perm) })
}

func (a *Adapter) sharedProps(w http.ResponseWriter, r *http.Request) map[string]any {
	currentURL := r.URL.RequestURI()
	if currentURL == "" {
		currentURL = r.URL.Path
	}
	props := map[string]any{
		"navigation": a.navigation(r),
		"currentUrl": currentURL,
	}
	if a.NavigationConfig != nil {
		props["navigationConfig"] = a.NavigationConfig
	}
	if a.Branding != nil {
		props["branding"] = a.Branding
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
