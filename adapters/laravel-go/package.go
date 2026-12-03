package laravelgo

import "net/http"

// Handler returns a ready-to-mount http.Handler with all admin routes
// registered (universal CRUD + upload + embedded assets + dev-only Builder).
// Mount it in a Laravel-for-Go app via route.Handle(...).
func (a *Adapter) Handler() http.Handler {
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return mux
}

// ---- Phase 4 packaging (local; nothing published to a registry) ----

// AdminInstallResult reports what `admin:install` created.
type AdminInstallResult struct {
	ResourceDir string `json:"resourceDir"`
	UIAssetDir  string `json:"uiAssetDir"`
	ExampleFile string `json:"exampleFile,omitempty"`
}

// (AdminInstall moved to package-level func in install.go; no middle-man method)
