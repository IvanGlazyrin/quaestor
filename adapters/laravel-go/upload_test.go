package laravelgo

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Byte signatures chosen so http.DetectContentType reports the intended type.
const (
	pngBytes  = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	htmlBytes = "<html><body><script>alert(1)</script></body></html>"
	pdfBytes  = "%PDF-1.4\n1 0 obj\n<<>>\nendobj\n"
)

const uploadFieldYAML = `
resource: docs
table: docs
label: Docs
list: { columns: [{ name: id }] }
form:
  fields:
    attachment: { type: fileupload, accept: ".txt,image/*", maxSize: 1 }
    document: { type: fileupload, accept: "application/pdf" }
    loose: { type: fileupload }
  tabs:
    Files:
      tabbed: { type: fileupload, accept: ".csv" }
`

func newUploadAdapter(t *testing.T) (*Adapter, *http.ServeMux) {
	t.Helper()
	adapter, mux := newAdapterFromYAML(t, "docs.yaml", uploadFieldYAML, &fakeRepo{}, nil)
	adapter.UploadDir = t.TempDir()
	return adapter, mux
}

// postUpload sends one multipart file to target, like the admin UI does.
func postUpload(t *testing.T, mux *http.ServeMux, target, filename, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	r := sameOriginRequest(http.MethodPost, target, &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestUploadFieldAcceptAllowsExtension(t *testing.T) {
	_, mux := newUploadAdapter(t)
	if w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "notes.txt", "hello"); w.Code != http.StatusOK {
		t.Fatalf("txt upload = %d %s, want 200", w.Code, w.Body.String())
	}
}

func TestUploadFieldAcceptAllowsSniffedMime(t *testing.T) {
	_, mux := newUploadAdapter(t)
	if w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "pixel.png", pngBytes); w.Code != http.StatusOK {
		t.Fatalf("png upload = %d %s, want 200", w.Code, w.Body.String())
	}
}

func TestUploadFieldAcceptAllowsExactMime(t *testing.T) {
	_, mux := newUploadAdapter(t)
	if w := postUpload(t, mux, "/admin/upload?resource=docs&field=document", "report.pdf", pdfBytes); w.Code != http.StatusOK {
		t.Fatalf("pdf upload = %d %s, want 200", w.Code, w.Body.String())
	}
}

func TestUploadFieldAcceptRejectsDisallowedType(t *testing.T) {
	_, mux := newUploadAdapter(t)
	w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "report.pdf", pdfBytes)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("pdf to .txt,image/* field = %d %s, want 415", w.Code, w.Body.String())
	}
}

func TestUploadFieldAcceptRejectsSpoofedMime(t *testing.T) {
	_, mux := newUploadAdapter(t)
	// The name says .png but the bytes are HTML: MIME tokens match sniffed
	// content, never the client-declared type or the extension.
	w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "evil.png", htmlBytes)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("html posing as png = %d %s, want 415", w.Code, w.Body.String())
	}
}

func TestUploadFieldAcceptTabbedField(t *testing.T) {
	_, mux := newUploadAdapter(t)
	if w := postUpload(t, mux, "/admin/upload?resource=docs&field=tabbed", "data.csv", "a,b"); w.Code != http.StatusOK {
		t.Fatalf("csv upload = %d %s, want 200", w.Code, w.Body.String())
	}
	if w := postUpload(t, mux, "/admin/upload?resource=docs&field=tabbed", "data.json", "{}"); w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("json to .csv field = %d %s, want 415", w.Code, w.Body.String())
	}
}

func TestUploadFieldMaxSizeRejectsOversizedFile(t *testing.T) {
	_, mux := newUploadAdapter(t)
	w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "notes.txt", strings.Repeat("a", 2<<10))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("2 KB to 1 KB field = %d %s, want 413", w.Code, w.Body.String())
	}
}

func TestUploadFieldMaxSizeRejectsLargeBodyEarly(t *testing.T) {
	_, mux := newUploadAdapter(t)
	w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "notes.txt", strings.Repeat("a", 1<<20))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("1 MB to 1 KB field = %d %s, want 413", w.Code, w.Body.String())
	}
}

func TestUploadFieldMaxSizeAllowsExactLimit(t *testing.T) {
	_, mux := newUploadAdapter(t)
	w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "notes.txt", strings.Repeat("a", 1<<10))
	if w.Code != http.StatusOK {
		t.Fatalf("exactly 1 KB = %d %s, want 200", w.Code, w.Body.String())
	}
}

func TestUploadFieldMaxSizeDoesNotRaiseGlobalCap(t *testing.T) {
	adapter, mux := newUploadAdapter(t)
	adapter.MaxUploadBytes = 256
	w := postUpload(t, mux, "/admin/upload?resource=docs&field=attachment", "notes.txt", strings.Repeat("a", 2<<10))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("field maxSize must not raise MaxUploadBytes: got %d %s, want 400", w.Code, w.Body.String())
	}
}

func TestUploadWithoutFieldKeepsCurrentBehavior(t *testing.T) {
	_, mux := newUploadAdapter(t)
	// No field: the resource's accept/maxSize constraints do not apply.
	if w := postUpload(t, mux, "/admin/upload?resource=docs", "report.pdf", strings.Repeat("%PDF-1.4 ", 256)); w.Code != http.StatusOK {
		t.Fatalf("fieldless upload = %d %s, want 200", w.Code, w.Body.String())
	}
}

func TestUploadUnknownFieldRejected(t *testing.T) {
	_, mux := newUploadAdapter(t)
	if w := postUpload(t, mux, "/admin/upload?resource=docs&field=missing", "notes.txt", "hello"); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d %s, want 400", w.Code, w.Body.String())
	}
}

func TestUploadFieldWithoutResourceRejected(t *testing.T) {
	_, mux := newUploadAdapter(t)
	if w := postUpload(t, mux, "/admin/upload?field=attachment", "notes.txt", "hello"); w.Code != http.StatusBadRequest {
		t.Fatalf("field without resource = %d %s, want 400", w.Code, w.Body.String())
	}
}

func TestAcceptMatchesTokens(t *testing.T) {
	cases := []struct {
		accept, filename, sniffed string
		want                      bool
	}{
		{".txt", "A.TXT", "text/plain; charset=utf-8", true},
		{"txt", "a.txt", "text/plain", true},
		{"image/*", "a.bin", "image/png", true},
		{"image/*", "a.png", "text/html", false},
		{"application/pdf", "a.pdf", "application/pdf", true},
		{"application/pdf", "a.pdf", "application/octet-stream", false},
		{".txt, image/*", "a.png", "image/png", true},
		{" .csv , ", "a.csv", "text/plain", true},
		{"", "a.pdf", "application/pdf", false},
	}
	for _, c := range cases {
		if got := acceptMatches(c.accept, c.filename, c.sniffed); got != c.want {
			t.Errorf("acceptMatches(%q, %q, %q) = %v, want %v", c.accept, c.filename, c.sniffed, got, c.want)
		}
	}
}
