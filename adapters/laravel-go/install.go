package laravelgo

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// AdminInstall scaffolds a local install: creates resourceDir, fills uiDistDir
// from uiSource (built packages/ui/dist) if provided, writes an example YAML.
// Only the UI assets the adapter serves are copied - the same subset embedded
// by scripts/sync-ui-assets.mjs - and uiDistDir is managed: when uiSource is
// given, anything in it that is not served is pruned (R28).
func AdminInstall(resourceDir, uiDistDir, uiSource string) (AdminInstallResult, error) {
	var res AdminInstallResult
	res.ResourceDir = resourceDir

	if err := os.MkdirAll(resourceDir, 0o755); err != nil {
		return res, err
	}

	if uiDistDir != "" {
		res.UIAssetDir = uiDistDir
		if err := os.MkdirAll(uiDistDir, 0o755); err != nil {
			return res, err
		}
		if uiSource != "" {
			if err := copyUIAssets(uiSource, uiDistDir); err != nil {
				return res, err
			}
		}
	}

	// example resource (only if empty)
	examplePath := filepath.Join(resourceDir, "todos.yaml")
	if _, err := os.Stat(examplePath); os.IsNotExist(err) {
		if _, err := WriteResource(resourceDir, exampleResource()); err != nil {
			return res, err
		}
		res.ExampleFile = examplePath
	}
	return res, nil
}

func exampleResource() *Resource {
	return &Resource{
		Resource: "todos",
		Table:    "todos",
		Label:    "Todos",
		Icon:     "check-square",
		List: &ListSchema{
			Searchable: []string{"title"},
			Columns: []Column{
				{Name: "id", Label: "ID", Type: "number", Sortable: true},
				{Name: "title", Label: "Title", Type: "text", Sortable: true},
				{Name: "is_done", Label: "Done", Type: "switch"},
			},
		},
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"title":   {Label: "Title", Type: "text", Span: "left", Rules: "required|max:255"},
			"is_done": {Label: "Done", Type: "switch", Span: "right"},
		}},
	}
}

// isServedUIAsset reports whether a file from packages/ui/dist is served by
// the adapter, mirroring isEmbedded in scripts/sync-ui-assets.mjs: the HTML
// shell serves quaestor-ui.js and style.css, and style.css references the
// fonts. The library build (lib/) and sourcemaps are never served (R20), so
// admin-install must not copy them either (R28). Expressed as exclusions so
// future static assets (images, extra fonts, chunks) are installed
// automatically instead of silently missing.
func isServedUIAsset(rel string) bool {
	posix := filepath.ToSlash(rel)
	return !strings.HasPrefix(posix, "lib/") && !strings.HasSuffix(posix, ".map")
}

// copyUIAssets copies the served subset of a built UI dist directory into dst,
// then prunes dst: it is the managed asset directory, so anything there that
// the adapter does not serve (library build, sourcemaps from an older install)
// is removed (R28). dst itself is kept, and nothing outside it is touched.
func copyUIAssets(src, dst string) error {
	if err := copyServedUIAssets(src, dst); err != nil {
		return err
	}
	return pruneUnservedUIAssets(dst)
}

// copyServedUIAssets copies only files accepted by isServedUIAsset.
func copyServedUIAssets(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if !isServedUIAsset(rel) {
			return nil
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return copyFile(path, target)
	})
}

// pruneUnservedUIAssets removes files under dir that are not served assets.
// Empty directories left behind are ignored by the embed step.
func pruneUnservedUIAssets(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if isServedUIAsset(rel) {
			return nil
		}
		return os.Remove(path)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
