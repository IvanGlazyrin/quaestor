package laravelgo

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The adapter serves only a narrow subset of packages/ui/dist (entry JS,
// stylesheet, static assets such as fonts): the same set embedded by
// scripts/sync-ui-assets.mjs. admin-install must not fill ui/dist with the
// library build or sourcemaps (R28), or the embedded binary grows again (R20).

func writeFixture(t *testing.T, dir, rel string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("fixture "+rel), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestAdminInstallCopiesOnlyServedUIAssets(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "ui-dist")
	served := []string{
		"quaestor-ui.js",
		"style.css",
		"fonts/geist-latin-wght-normal.woff2",
		"chunks/extra.js", // future static assets are served too
	}
	unserved := []string{
		"quaestor-ui.js.map",
		"style.css.map",
		"lib/index.js",
		"lib/index.d.ts",
		"lib/index.js.map",
		"lib/components/ui/accordion.d.ts",
	}
	for _, rel := range append(append([]string{}, served...), unserved...) {
		writeFixture(t, source, rel)
	}

	uiDist := filepath.Join(root, "ui", "dist")
	res, err := AdminInstall(filepath.Join(root, "resources"), uiDist, source)
	if err != nil {
		t.Fatalf("AdminInstall: %v", err)
	}
	if res.UIAssetDir != uiDist {
		t.Errorf("UIAssetDir = %q, want %q", res.UIAssetDir, uiDist)
	}

	for _, rel := range served {
		if !fileExists(filepath.Join(uiDist, filepath.FromSlash(rel))) {
			t.Errorf("served asset was not copied: %s", rel)
		}
	}
	for _, rel := range unserved {
		if fileExists(filepath.Join(uiDist, filepath.FromSlash(rel))) {
			t.Errorf("unserved asset must not be copied: %s", rel)
		}
	}
}

// ui-dist is a managed directory: leftovers from an older install (which
// copied the whole build) must not survive a re-install, but served files
// already there are kept and the directory itself is never removed.
func TestAdminInstallPrunesStaleUnservedUIAssets(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "ui-dist")
	writeFixture(t, source, "quaestor-ui.js")
	writeFixture(t, source, "fonts/geist-latin-wght-normal.woff2")

	uiDist := filepath.Join(root, "ui", "dist")
	stale := []string{
		"lib/index.js",
		"lib/chunks/button.js",
		"style.css.map",
	}
	for _, rel := range stale {
		writeFixture(t, uiDist, rel)
	}
	writeFixture(t, uiDist, "extra-static.txt") // served by rule -> must survive

	if _, err := AdminInstall(filepath.Join(root, "resources"), uiDist, source); err != nil {
		t.Fatalf("AdminInstall: %v", err)
	}

	if _, err := os.Stat(uiDist); err != nil {
		t.Errorf("destination directory was removed: %v", err)
	}
	for _, rel := range stale {
		if fileExists(filepath.Join(uiDist, filepath.FromSlash(rel))) {
			t.Errorf("stale unserved asset survived re-install: %s", rel)
		}
	}
	for _, rel := range []string{"quaestor-ui.js", "fonts/geist-latin-wght-normal.woff2", "extra-static.txt"} {
		if !fileExists(filepath.Join(uiDist, filepath.FromSlash(rel))) {
			t.Errorf("served asset missing after install: %s", rel)
		}
	}
}

func TestAdminInstallWithoutUISourceCopiesNothing(t *testing.T) {
	root := t.TempDir()
	uiDist := filepath.Join(root, "ui", "dist")
	writeFixture(t, uiDist, "style.css")

	res, err := AdminInstall(filepath.Join(root, "resources"), uiDist, "")
	if err != nil {
		t.Fatalf("AdminInstall: %v", err)
	}
	if res.UIAssetDir != uiDist {
		t.Errorf("UIAssetDir = %q, want %q", res.UIAssetDir, uiDist)
	}
	if _, err := os.Stat(filepath.Join(uiDist, "style.css")); err != nil {
		t.Errorf("existing asset was disturbed without -ui-source: %v", err)
	}
}

func TestIsServedUIAsset(t *testing.T) {
	cases := []struct {
		rel  string
		want bool
	}{
		{"quaestor-ui.js", true},
		{"style.css", true},
		{"fonts/geist-latin-wght-normal.woff2", true},
		{"chunks/extra.js", true},
		{"library/index.js", true}, // only the top-level lib/ build is excluded
		{"lib", true},              // a file named lib is not the library directory
		{"a.map.js", true},         // only sourcemap suffixes are excluded
		{"lib/index.js", false},
		{filepath.Join("lib", "index.d.ts"), false},
		{"nested/lib/index.js", true},
		{"quaestor-ui.js.map", false},
		{"fonts/geist.woff2.map", false},
	}
	for _, c := range cases {
		if got := isServedUIAsset(c.rel); got != c.want {
			t.Errorf("isServedUIAsset(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
}

// The served-set rule exists twice: isServedUIAsset here and isEmbedded in
// scripts/sync-ui-assets.mjs. This ties the Go rule to the tree that is
// actually embedded: every embedded file must pass the rule (nothing embedded
// is unserved), and the shapes the embed must keep out are rejected. A drift
// between the two rules then fails here instead of shipping a stale or bloated
// ui/dist.
func TestEmbeddedUIAssetsAllPassServedRule(t *testing.T) {
	sub, err := UIAssetsFS()
	if err != nil {
		t.Fatalf("UIAssetsFS: %v", err)
	}
	embedded := 0
	err = fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		embedded++
		if !isServedUIAsset(path) {
			t.Errorf("embedded asset is rejected by isServedUIAsset: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded assets: %v", err)
	}
	if embedded == 0 {
		t.Fatal("no embedded UI assets; ui/dist is empty")
	}
	for _, rel := range []string{"lib/index.js", "lib/components/ui/accordion.d.ts", "quaestor-ui.js.map", "lib/index.js.map"} {
		if isServedUIAsset(rel) {
			t.Errorf("isServedUIAsset(%q) = true, want false (never served)", rel)
		}
	}
}

func TestAdminInstallWithoutUIDistDir(t *testing.T) {
	root := t.TempDir()
	res, err := AdminInstall(filepath.Join(root, "resources"), "", filepath.Join(root, "ui-dist"))
	if err != nil {
		t.Fatalf("AdminInstall: %v", err)
	}
	if res.UIAssetDir != "" {
		t.Errorf("UIAssetDir = %q, want empty", res.UIAssetDir)
	}
	if _, err := os.Stat(filepath.Join(root, "ui-dist")); !os.IsNotExist(err) {
		t.Errorf("ui source dir must not be touched when no ui-dist target is given: %v", err)
	}
}
