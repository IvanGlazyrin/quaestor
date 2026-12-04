package laravelgo

import (
	"io"
	"os"
	"path/filepath"
)

// AdminInstall scaffolds a local install: creates resourceDir, fills uiDistDir
// from uiSource (built packages/ui/dist) if provided, writes an example YAML.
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
			if err := copyDir(uiSource, uiDistDir); err != nil {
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

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return err
			}
			if err := copyDir(s, d); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(s, d); err != nil {
			return err
		}
	}
	return nil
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
