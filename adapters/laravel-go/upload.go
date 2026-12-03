package laravelgo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Upload handles POST /admin/upload (single file "file"). Stores on disk,
// returns {url, path}. Framework-agnostic; no storage driver assumptions.
func (a *Adapter) Upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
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

	dir := a.UploadDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "quaestor-uploads")
	}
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

	urlPath := a.baseURL() + "/_uploads/" + name
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"url":  urlPath,
		"path": dst,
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
