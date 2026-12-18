package laravelgo

import (
	"embed"
	"io/fs"
	"net/http"
)

// UIAssets embeds the prebuilt React UI bundle, copied from packages/ui/dist
// into ui/dist by scripts/sync-ui-assets.mjs (bundle JS, stylesheet and static
// assets only). Served under /_quaestor/assets (Adapter.AssetURL).
//
//go:embed all:ui/dist
var uiDist embed.FS

// UIAssetsFS returns a filesystem rooted at the embedded dist directory.
func UIAssetsFS() (fs.FS, error) {
	return fs.Sub(uiDist, "ui/dist")
}

// UIAssetsHandler serves the embedded UI static assets.
func UIAssetsHandler() http.Handler {
	sub, err := UIAssetsFS()
	if err != nil {
		return http.NotFoundHandler()
	}
	return http.FileServer(http.FS(sub))
}
