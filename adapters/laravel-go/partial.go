package laravelgo

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PartialContext is the data handed to a partial template and to a custom
// PartialRenderer. It carries the October-style context a partial usually
// needs: the current record values, the field schema and the resource.
type PartialContext struct {
	// Path is the raw `path` from the field schema (e.g. $/acme/_body.htm).
	Path string
	// FieldName is the field key inside the form.
	FieldName string
	// Field is the field schema being rendered.
	Field FieldSchema
	// Record is the current record values; nil on create pages.
	Record map[string]any
	// Resource is the resource owning the form.
	Resource *Resource
	// Mode is the page being rendered: "create", "edit" or "preview".
	Mode string
}

// PartialRenderer renders a `partial` field. path is the raw schema path and
// ctx carries the record, field and resource. Returning an error is handled
// like a built-in render error: shown in the field in local/development and
// logged with a placeholder in production.
//
// The returned HTML is injected into the page as-is (FieldSchema.Html ends up
// in innerHTML): the hook must escape untrusted data itself. Quaestor does not
// sanitize the markup because the YAML author and the consumer code are
// trusted, like October's server-rendered PHP partials. Only the built-in
// renderer escapes, and only ordinary Go values: a template.HTML value inside
// the record is emitted verbatim.
type PartialRenderer func(path string, ctx PartialContext) (template.HTML, error)

// maxPartialBytes caps how much of a partial file is read: partials are small
// snippets, and an unbounded read of a misconfigured path is a needless risk.
const maxPartialBytes = 1 << 20

// phpOpenTag matches a PHP open tag (<?php, <?= or the short <? form) while
// leaving XML declarations (<?xml) alone.
var phpOpenTag = regexp.MustCompile(`(?i)<\?(?:php\b|=|\s)`)

// partialExtensions are the October partial file types the built-in renderer
// reads. A custom PartialRenderer can render anything.
var partialExtensions = map[string]bool{".htm": true, ".html": true, ".php": true}

// ResolvePartialPath resolves an October partial path to a file inside
// Adapter.ResourceDir. October symbols are accepted: $/ (plugins root), @/
// (current plugin) and ~/ (app root) all resolve against the adapter's single
// resource root, and a path without a symbol is relative to it as well.
//
// Leading slashes are stripped before resolution, so "/x.htm" and "//x.htm"
// are relative to ResourceDir too - never to the filesystem root or a UNC
// share. Drive-letter and UNC paths that carry a volume (C:\..., \\server\...)
// are rejected, as are `..` traversal and links that leave ResourceDir. On
// Windows os.Root refuses any reparse-point traversal, even a junction that
// stays inside the root - a conservative refusal, not an escape. The returned
// path is lexical; the renderer opens it through an os.Root, which enforces
// the containment again on the real file.
func (a *Adapter) ResolvePartialPath(path string) (string, error) {
	root := strings.TrimSpace(a.ResourceDir)
	if root == "" {
		return "", fmt.Errorf("partial %q: Adapter.ResourceDir is not configured", path)
	}
	rel := strings.TrimSpace(path)
	for _, symbol := range []string{"$/", "@/", "~/"} {
		if strings.HasPrefix(rel, symbol) {
			rel = rel[len(symbol):]
			break
		}
	}
	// Leading slashes are deliberately stripped (documented above): the path
	// is always relative to ResourceDir.
	rel = strings.TrimLeft(rel, "/")
	rel = filepath.FromSlash(rel)
	if rel == "" || rel == "." {
		return "", fmt.Errorf("partial %q: empty path", path)
	}
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("partial %q: absolute paths are not allowed", path)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("partial %q: resolve Adapter.ResourceDir: %w", path, err)
	}
	target := filepath.Join(rootAbs, rel)
	if !pathWithin(rootAbs, target) {
		return "", fmt.Errorf("partial %q: path escapes Adapter.ResourceDir", path)
	}
	// The lexical check above cannot see through a link inside the root.
	// os.Root refuses to leave rootAbs through a symlink or junction (also on
	// Windows), so probe the real target through one. A missing target is not
	// an escape: the renderer reports the open error with the same path.
	rootHandle, err := os.OpenRoot(rootAbs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return target, nil
		}
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	defer rootHandle.Close()
	if _, err := rootHandle.Stat(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	return target, nil
}

// pathWithin reports whether target is root or below it.
func pathWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// renderPartial renders one partial: the custom hook when registered, the
// built-in Go-template renderer otherwise.
func (a *Adapter) renderPartial(path string, ctx PartialContext) (template.HTML, error) {
	if a.PartialRenderer != nil {
		return a.PartialRenderer(path, ctx)
	}
	return a.renderPartialFile(path, ctx)
}

// renderPartialFile reads a partial file and renders it as a Go html/template.
// Only Go template actions are executed - October/Twig tags and PHP never are.
func (a *Adapter) renderPartialFile(path string, ctx PartialContext) (template.HTML, error) {
	target, err := a.ResolvePartialPath(path)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(target))
	if !partialExtensions[ext] {
		return "", fmt.Errorf("partial %q: unsupported file type %q (supported: .htm, .html, .php)", path, ext)
	}
	rootDir, err := filepath.Abs(strings.TrimSpace(a.ResourceDir))
	if err != nil {
		return "", fmt.Errorf("partial %q: resolve Adapter.ResourceDir: %w", path, err)
	}
	rel, err := filepath.Rel(rootDir, target)
	if err != nil {
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	// Open through os.Root and read from the opened handle: containment, the
	// regular-file/size checks and the read all see the same file, so a link
	// swapped in between a stat and a read cannot leak content from outside
	// the root, and a FIFO or device cannot slip past the size check.
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	defer root.Close()
	file, err := root.Open(rel)
	if err != nil {
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("partial %q: %s is a directory", path, target)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("partial %q: %s is not a regular file", path, target)
	}
	if info.Size() > maxPartialBytes {
		return "", fmt.Errorf("partial %q: file is too large (%d bytes, limit %d)", path, info.Size(), maxPartialBytes)
	}
	content, err := io.ReadAll(io.LimitReader(file, maxPartialBytes+1))
	if err != nil {
		return "", fmt.Errorf("partial %q: %w", path, err)
	}
	if len(content) > maxPartialBytes {
		return "", fmt.Errorf("partial %q: file is too large (limit %d)", path, maxPartialBytes)
	}
	if phpOpenTag.Match(content) {
		return "", fmt.Errorf("partial %q: PHP is not executed; register Adapter.PartialRenderer to render it", path)
	}
	tmpl, err := template.New(filepath.Base(target)).Parse(string(content))
	if err != nil {
		return "", fmt.Errorf("partial %q: parse: %w", path, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("partial %q: execute: %w", path, err)
	}
	return template.HTML(buf.String()), nil
}

// prepareFormPartials renders every `partial` field of a resource form (and
// its tabs, secondary tabs and nested repeater forms) into FieldSchema.Html
// before the resource is sent to the UI. The form maps are cloned first: the
// adapter's cached resource, or a page form shared with it, is never mutated.
func (a *Adapter) prepareFormPartials(res *Resource, record map[string]any, mode string) {
	if res == nil || res.Form == nil {
		return
	}
	form := *res.Form
	form.Fields = cloneMap(res.Form.Fields)
	form.Tabs = cloneTabMap(res.Form.Tabs)
	form.SecondaryTabs = cloneTabMap(res.Form.SecondaryTabs)
	res.Form = &form

	a.renderFieldPartials(form.Fields, res, record, mode)
	for _, tab := range form.Tabs {
		a.renderFieldPartials(tab, res, record, mode)
	}
	for _, tab := range form.SecondaryTabs {
		a.renderFieldPartials(tab, res, record, mode)
	}
}

// renderFieldPartials renders the partial fields of one field map in place and
// recurses into nested (repeater/nestedform) forms.
func (a *Adapter) renderFieldPartials(fields map[string]FieldSchema, res *Resource, record map[string]any, mode string) {
	for name, field := range fields {
		changed := false
		if field.Type == "partial" && strings.TrimSpace(field.Path) != "" {
			ctx := PartialContext{
				Path: field.Path, FieldName: name, Field: field,
				Record: record, Resource: res, Mode: mode,
			}
			html, err := a.renderPartial(field.Path, ctx)
			if err != nil {
				a.logger().Error("partial render failed",
					"resource", res.Resource, "field", name, "path", field.Path, "error", err)
				if a.devMode() {
					field.Html = `<div class="qs-partial-error">` + template.HTMLEscapeString(err.Error()) + `</div>`
				} else {
					field.Html = template.HTMLEscapeString("Partial: " + field.Path)
				}
			} else {
				field.Html = string(html)
			}
			changed = true
		}
		if len(field.Form) > 0 {
			nested := cloneMap(field.Form)
			a.renderFieldPartials(nested, res, record, mode)
			field.Form = nested
			changed = true
		}
		if changed {
			fields[name] = field
		}
	}
}
