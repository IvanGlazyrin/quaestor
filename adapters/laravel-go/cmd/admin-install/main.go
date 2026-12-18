// admin-install (`admin:install`) scaffolds a local Quaestor installation.
// No registry; everything local.
//
// -ui-source is the built packages/ui/dist. Only the assets the adapter
// serves are copied into -ui-dist (entry JS, stylesheet, fonts and other
// static files); the library build (lib/) and sourcemaps are skipped, the
// same subset scripts/sync-ui-assets.mjs embeds (R28). -ui-dist is managed:
// with -ui-source, leftovers there that are not served assets are pruned.
//
// Usage:
//
//	go run github.com/IvanGlazyrin/quaestor/adapters/laravel-go/cmd/admin-install \
//	    -resource-dir admin/resources -ui-dist <pkg>/ui/dist -ui-source packages/ui/dist
package main

import (
	"flag"
	"fmt"
	"os"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

func main() {
	resourceDir := flag.String("resource-dir", "admin/resources", "where YAML resources live")
	uiDist := flag.String("ui-dist", "", "embedded UI dist dir in the adapter package (managed: filled from -ui-source, unserved leftovers pruned)")
	uiSource := flag.String("ui-source", "", "built packages/ui/dist to copy the served assets from")
	flag.Parse()

	res, err := laravelgo.AdminInstall(*resourceDir, *uiDist, *uiSource)
	if err != nil {
		fmt.Fprintln(os.Stderr, "admin:install:", err)
		os.Exit(1)
	}
	fmt.Printf("admin:install complete\n  resourceDir: %s\n  uiAssetDir: %s\n  example: %s\n",
		res.ResourceDir, res.UIAssetDir, res.ExampleFile)
}
