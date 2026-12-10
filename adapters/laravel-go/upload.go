package laravelgo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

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
func (a *Adapter) Upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !a.authorizeUpload(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	max := a.MaxUploadBytes
	if max <= 0 {
		max = 16 << 20 // 16 MB
	}
	r.Body = http.MaxBytesReader(w, r.Body, max)
	if err := r.ParseMultipartForm(max); err != nil {
		http.Error(w, "invalid upload", http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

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
	if _, err := io.Copy(out, file); err != nil {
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
