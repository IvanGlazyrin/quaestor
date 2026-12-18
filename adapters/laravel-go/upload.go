package laravelgo

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// uploadMultipartSlack is extra body budget on top of a field's maxSize so the
// multipart envelope (boundary, part headers) does not trip the size cap before
// the exact per-file size check runs.
const uploadMultipartSlack = 64 << 10

func (a *Adapter) uploadDir() string {
	if a.UploadDir != "" {
		return a.UploadDir
	}
	return filepath.Join(os.TempDir(), "quaestor-uploads")
}

// authorizeUpload enforces permissions for upload/serve endpoints:
//   - Adapter.UploadPermission, when set, is always required;
//   - otherwise ?resource=<name> requires that resource's manage permission;
//   - otherwise, when a permission checker is configured, access is denied
//     (fail closed) rather than silently open.
//
// With no PermissionChecker (Perms == nil) there is nothing to enforce.
func (a *Adapter) authorizeUpload(r *http.Request) bool {
	if a.UploadPermission != "" {
		return a.can(r, a.UploadPermission)
	}
	if resName := r.URL.Query().Get("resource"); resName != "" && a.Loader != nil {
		if res, ok := a.Loader.Get(resName); ok {
			return a.can(r, res.Permissions.Manage)
		}
	}
	return a.Perms == nil
}

// Upload handles POST /admin/upload (single file "file"). Stores on disk,
// returns {url, path}. Framework-agnostic; no storage driver assumptions.
//
// When the request names a schema field (?resource=<name>&field=<field>) and
// the field resolves, its `accept` and `maxSize` are enforced server-side
// (415/413). This is input validation, not a security boundary: a client that
// omits `field` skips the field checks, and the hard size limit in every case
// is MaxUploadBytes.
func (a *Adapter) Upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !a.authorizeUpload(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	field, fieldRequested := a.uploadField(r)
	if fieldRequested && field == nil {
		http.Error(w, "unknown upload field", http.StatusBadRequest)
		return
	}
	fieldMax := fieldMaxBytes(field)

	max := a.MaxUploadBytes
	if max <= 0 {
		max = 16 << 20 // 16 MB
	}
	// Read no more than the smallest applicable cap. The field cap never
	// raises the global one; the slack only covers the multipart envelope.
	limit := max
	fieldLimited := false
	if fieldMax > 0 && fieldMax < max-uploadMultipartSlack {
		limit = fieldMax + uploadMultipartSlack
		fieldLimited = true
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(max); err != nil {
		var tooLarge *http.MaxBytesError
		if fieldLimited && errors.As(err, &tooLarge) {
			http.Error(w, "file exceeds field maxSize", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid upload", http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	if fieldMax > 0 && header.Size > fieldMax {
		http.Error(w, "file exceeds field maxSize", http.StatusRequestEntityTooLarge)
		return
	}
	src := io.Reader(file)
	if field != nil && strings.TrimSpace(field.Accept) != "" {
		br := bufio.NewReader(file)
		head, _ := br.Peek(512)
		if !acceptMatches(field.Accept, header.Filename, http.DetectContentType(head)) {
			http.Error(w, "file type not allowed", http.StatusUnsupportedMediaType)
			return
		}
		src = br
	}

	dir := a.uploadDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}

	safeName := safeFileName(header.Filename)
	name := randomHex(8) + "-" + safeName
	dst := filepath.Join(dir, name)
	out, err := os.Create(dst)
	if err != nil {
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}

	urlPath := a.uploadURL() + "/" + name
	w.Header().Set("Content-Type", "application/json")
	// Never leak the absolute server path; `path` is the stored file name.
	_ = json.NewEncoder(w).Encode(map[string]any{
		"url":  urlPath,
		"path": name,
		"name": name,
		"size": header.Size,
		"disk": r.FormValue("disk"),
	})
}

// uploadField resolves the schema field named by ?field= inside ?resource=.
// requested reports that a field name was sent; a nil field with requested
// true means it could not be resolved and the caller must fail closed.
//
// The admin UI sends ?field= for top-level form fields; nested paths (repeater
// rows, pivot fields) are not resolvable, so they keep the global limits. The
// field-level accept/maxSize checks apply only when a field is actually
// passed (see Upload).
func (a *Adapter) uploadField(r *http.Request) (field *FieldSchema, requested bool) {
	name := r.URL.Query().Get("field")
	if name == "" {
		return nil, false
	}
	resName := r.URL.Query().Get("resource")
	if resName == "" || a.Loader == nil {
		return nil, true
	}
	res, ok := a.Loader.Get(resName)
	if !ok {
		return nil, true
	}
	return findUploadField(res, name), true
}

// findUploadField looks a field up by name in the resource form layouts and
// per-page form overrides.
func findUploadField(res *Resource, name string) *FieldSchema {
	forms := make([]*FormSchema, 0, 4)
	if res.Form != nil {
		forms = append(forms, res.Form)
	}
	for _, page := range []*FormPage{res.Create, res.Update, res.Preview} {
		if page != nil && page.Form != nil {
			forms = append(forms, page.Form)
		}
	}
	for _, form := range forms {
		if f := formField(form, name); f != nil {
			return f
		}
	}
	return nil
}

func formField(form *FormSchema, name string) *FieldSchema {
	if f, ok := form.Fields[name]; ok {
		return &f
	}
	if f := tabField(form.Tabs, name); f != nil {
		return f
	}
	return tabField(form.SecondaryTabs, name)
}

// tabField scans tabs in sorted order so a duplicated field name resolves
// deterministically.
func tabField(tabs map[string]map[string]FieldSchema, name string) *FieldSchema {
	keys := make([]string, 0, len(tabs))
	for k := range tabs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if f, ok := tabs[k][name]; ok {
			return &f
		}
	}
	return nil
}

// fieldMaxBytes converts a field's maxSize to bytes. maxSize is expressed in
// kilobytes, matching the UI check (file.size / 1024 > schema.maxSize).
func fieldMaxBytes(f *FieldSchema) int64 {
	if f == nil || f.MaxSize <= 0 {
		return 0
	}
	kb := int64(f.MaxSize)
	const maxInt64 = int64(^uint64(0) >> 1)
	if kb > maxInt64/1024 {
		return maxInt64
	}
	return kb * 1024
}

// acceptMatches reports whether a file satisfies an HTML input[accept] list:
// ".pdf" and "pdf" tokens match the file name extension, while "image/*" and
// "application/pdf" tokens match the sniffed content type. The client-declared
// Content-Type is never trusted.
func acceptMatches(accept, filename, sniffed string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	actual := strings.ToLower(strings.TrimSpace(strings.SplitN(sniffed, ";", 2)[0]))
	for _, raw := range strings.Split(accept, ",") {
		token := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case token == "":
			continue
		case strings.HasPrefix(token, "."):
			if ext == token {
				return true
			}
		case strings.Contains(token, "/"):
			if mimeTypeMatches(token, actual) {
				return true
			}
		default:
			if ext == "."+token {
				return true
			}
		}
	}
	return false
}

func mimeTypeMatches(pattern, actual string) bool {
	if pattern == actual {
		return true
	}
	if strings.HasSuffix(pattern, "/*") {
		return strings.HasPrefix(actual, strings.TrimSuffix(pattern, "*"))
	}
	return false
}

func safeFileName(name string) string {
	name = filepath.Base(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	s := b.String()
	if s == "" {
		s = "file"
	}
	return s
}

func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// inlineSafeContentType reports whether a content type may be rendered inline
// in the admin origin. Active types (HTML/SVG/XML/JS) must download instead.
func inlineSafeContentType(ctype string) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(ctype, ";", 2)[0]))
	switch ct {
	case "image/svg+xml", "text/html", "application/xhtml+xml", "text/xml", "application/xml",
		"application/javascript", "text/javascript":
		return false
	}
	return strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "audio/") ||
		strings.HasPrefix(ct, "video/") || ct == "application/pdf" || ct == "text/plain"
}

// authorizeServe guards reading uploaded files. Stored names are unguessable
// capabilities, so reads are public by default (like October's public uploads);
// set UploadPermission or pass ?resource=<name> to enforce permissions.
func (a *Adapter) authorizeServe(r *http.Request) bool {
	if a.UploadPermission != "" {
		return a.can(r, a.UploadPermission)
	}
	if resName := r.URL.Query().Get("resource"); resName != "" {
		if a.Loader == nil {
			return a.Perms == nil
		}
		res, ok := a.Loader.Get(resName)
		if !ok {
			return false
		}
		return a.can(r, res.Permissions.Manage)
	}
	return true
}

// ServeUpload serves uploaded files from uploadDir under GET {base}/_uploads/{file}.
func (a *Adapter) ServeUpload(w http.ResponseWriter, r *http.Request) {
	if !a.authorizeServe(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	raw := r.PathValue("file")
	if raw == "" || strings.ContainsAny(raw, "/\\") || raw == "." || raw == ".." {
		http.NotFound(w, r)
		return
	}
	name := filepath.Base(raw)
	dirAbs, err := filepath.Abs(a.uploadDir())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(dirAbs, name)
	rel, err := filepath.Rel(dirAbs, target)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	// Stored XSS defense: no sniffing, sandbox inline content, force download
	// for active types (HTML/SVG/XML/JS) that could execute in the admin origin.
	ctype := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Content-Type", ctype)
	if !inlineSafeContentType(ctype) {
		w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
	}
	http.ServeFile(w, r, target)
}
