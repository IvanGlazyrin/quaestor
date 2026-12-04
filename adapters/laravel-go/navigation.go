package laravelgo

import "net/http"

// Navigation + shared Inertia props (SOLID: separated).

func (a *Adapter) navigation(r *http.Request) []NavigationGroup {
	return a.Loader.Navigation(a.baseURL(), func(perm string) bool { return a.can(r, perm) })
}

func (a *Adapter) sharedProps(w http.ResponseWriter, r *http.Request) map[string]any {
	props := map[string]any{"navigation": a.navigation(r)}
	if flash := takeFlash(w, r); flash != nil {
		props["flash"] = flash
	}
	return props
}
