package laravelgo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
)

// pageFrom decodes the Inertia page object written by render.
func pageFrom(t *testing.T, w *httptest.ResponseRecorder) InertiaPage {
	t.Helper()
	var page InertiaPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode page: %v (body %q)", err, w.Body.String())
	}
	return page
}

// propKeys returns the sorted keys of the page props.
func propKeys(page InertiaPage) []string {
	keys := make([]string, 0, len(page.Props))
	for k := range page.Props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestIsInertiaOnlyTrustsXInertiaHeader pins the protocol: an Inertia request
// is identified by X-Inertia: true alone. X-Requested-With: XMLHttpRequest is
// sent by every axios/fetch XHR and must not turn a page route into JSON.
func TestIsInertiaOnlyTrustsXInertiaHeader(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string]string
		want    bool
	}{
		{"x-inertia true", map[string]string{"X-Inertia": "true"}, true},
		{"x-inertia case-insensitive", map[string]string{"X-Inertia": "True"}, true},
		{"x-inertia false", map[string]string{"X-Inertia": "false"}, false},
		{"plain xhr is not inertia", map[string]string{"X-Requested-With": "XMLHttpRequest"}, false},
		{"both headers", map[string]string{"X-Inertia": "true", "X-Requested-With": "XMLHttpRequest"}, true},
		{"no headers", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			if got := IsInertia(r); got != tc.want {
				t.Fatalf("IsInertia = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRenderSetsVaryXInertia: the same URL serves HTML or JSON depending on
// X-Inertia, so every representation must carry Vary: X-Inertia or a shared
// cache can hand a JSON page to the browser (or HTML to an XHR).
func TestRenderSetsVaryXInertia(t *testing.T) {
	for _, inertia := range []bool{false, true} {
		t.Run(map[bool]string{false: "html", true: "json"}[inertia], func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
			if inertia {
				r.Header.Set("X-Inertia", "true")
			}
			w := httptest.NewRecorder()
			render(w, r, "ResourceIndex", map[string]any{"a": 1}, "")

			if got := strings.Join(w.Header().Values("Vary"), ","); !strings.Contains(strings.ToLower(got), "x-inertia") {
				t.Fatalf("Vary = %q, want X-Inertia", got)
			}
		})
	}
}

// TestPartialReloadFiltersProps covers X-Inertia-Partial-Component/Data/
// Except/Reset on an Inertia response.
func TestPartialReloadFiltersProps(t *testing.T) {
	props := map[string]any{"resource": "r", "records": "rec", "query": "q", "navigation": "nav"}
	all := []string{"navigation", "query", "records", "resource"}

	cases := []struct {
		name    string
		headers map[string]string
		want    []string
	}{
		{
			name:    "no partial headers keeps everything",
			headers: map[string]string{},
			want:    all,
		},
		{
			name: "partial data keeps only listed props",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Partial-Data":      "records,query",
			},
			want: []string{"query", "records"},
		},
		{
			name: "partial request for another component is ignored",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "OtherPage",
				"X-Inertia-Partial-Data":      "records",
			},
			want: all,
		},
		{
			name: "partial except drops listed props",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Partial-Except":    "records",
			},
			want: []string{"navigation", "query", "resource"},
		},
		{
			name: "except wins over data",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Partial-Data":      "records,query",
				"X-Inertia-Partial-Except":    "query",
			},
			want: []string{"records"},
		},
		{
			name: "reset wins over except",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Partial-Except":    "records",
				"X-Inertia-Reset":             "records",
			},
			want: all,
		},
		{
			name: "reset is added to data",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Partial-Data":      "query",
				"X-Inertia-Reset":             "records",
			},
			want: []string{"query", "records"},
		},
		{
			name: "reset alone keeps everything",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Reset":             "query",
			},
			want: all,
		},
		{
			name: "empty values are ignored",
			headers: map[string]string{
				"X-Inertia-Partial-Component": "ResourceIndex",
				"X-Inertia-Partial-Data":      " , ",
				"X-Inertia-Partial-Except":    "",
			},
			want: all,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
			r.Header.Set("X-Inertia", "true")
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			render(w, r, "ResourceIndex", props, "")

			if w.Code != http.StatusOK || w.Header().Get("X-Inertia") != "true" {
				t.Fatalf("response = %d X-Inertia=%q", w.Code, w.Header().Get("X-Inertia"))
			}
			if got := propKeys(pageFrom(t, w)); strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("props = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestHTMLResponseIgnoresPartialHeaders: the initial full-page load must embed
// every prop even when partial headers are present (a browser prefetch or a
// stale XHR header must not produce a shell with missing props).
func TestHTMLResponseIgnoresPartialHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
	r.Header.Set("X-Inertia-Partial-Component", "ResourceIndex")
	r.Header.Set("X-Inertia-Partial-Data", "records")
	w := httptest.NewRecorder()
	render(w, r, "ResourceIndex", map[string]any{"resource": "r", "records": "rec"}, "")

	if w.Code != http.StatusOK || w.Header().Get("X-Inertia") != "" {
		t.Fatalf("HTML response = %d X-Inertia=%q", w.Code, w.Header().Get("X-Inertia"))
	}
	for _, key := range []string{"resource", "records"} {
		if !strings.Contains(w.Body.String(), key) {
			t.Fatalf("HTML shell lost prop %q: %s", key, w.Body.String())
		}
	}
}

// TestRedirectExternalForInertia pins the protocol's redirect rules: external
// (other host or scheme) targets of an Inertia request become 409 +
// X-Inertia-Location, so the client performs a full-page visit instead of an
// XHR to a foreign origin. Everything else keeps the 303 Location behavior.
func TestRedirectExternalForInertia(t *testing.T) {
	cases := []struct {
		name       string
		requestURL string
		target     string
		inertia    bool
		wantStatus int
	}{
		{"inertia external host", "https://app.test/admin/todos", "https://other.test/x", true, http.StatusConflict},
		{"inertia protocol-relative is external", "https://app.test/admin/todos", "//other.test/x", true, http.StatusConflict},
		{"inertia scheme change is external", "https://app.test/admin/todos", "http://app.test/x", true, http.StatusConflict},
		{"inertia non-http scheme is external", "https://app.test/admin/todos", "mailto:admin@example.com", true, http.StatusConflict},
		{"inertia relative stays 303", "https://app.test/admin/todos", "/admin/todos", true, http.StatusSeeOther},
		{"inertia same origin absolute stays 303", "https://app.test/admin/todos", "https://app.test/admin/todos", true, http.StatusSeeOther},
		{"inertia same host default port stays 303", "https://app.test/admin/todos", "https://app.test:443/x", true, http.StatusSeeOther},
		{"inertia same host other case stays 303", "https://app.test/admin/todos", "https://APP.test/x", true, http.StatusSeeOther},
		// A scheme without a host is resolved by the browser against its own
		// host: https:///evil.com means https://evil.com/, never this origin.
		{"inertia scheme without host is external", "https://app.test/admin/todos", "https:///evil.com", true, http.StatusConflict},
		{"inertia http scheme without host is external", "http://app.test/admin/todos", "http:///evil.com", true, http.StatusConflict},
		{"plain request keeps 303 for external", "https://app.test/admin/todos", "https://other.test/x", false, http.StatusSeeOther},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.requestURL, nil)
			if tc.inertia {
				r.Header.Set("X-Inertia", "true")
			}
			w := httptest.NewRecorder()
			Redirect(w, r, tc.target)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusConflict {
				if got := w.Header().Get("X-Inertia-Location"); got != tc.target {
					t.Fatalf("X-Inertia-Location = %q, want %q", got, tc.target)
				}
				if got := w.Header().Get("Location"); got != "" {
					t.Fatalf("409 must not carry Location, got %q", got)
				}
			} else if got := w.Header().Get("Location"); got != tc.target {
				t.Fatalf("Location = %q, want %q", got, tc.target)
			}
		})
	}
}

// TestInertiaVersionDefaultAndConfigured pins Adapter.InertiaVersion: empty
// falls back to DefaultInertiaVersion, any value travels in the page object and
// the X-Inertia-Version response header.
func TestInertiaVersionDefaultAndConfigured(t *testing.T) {
	cases := []struct {
		name string
		set  string
		want string
	}{
		{"default", "", DefaultInertiaVersion},
		{"configured", "bundle-42", "bundle-42"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Adapter{InertiaVersion: tc.set}
			r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
			r.Header.Set("X-Inertia", "true")
			w := httptest.NewRecorder()
			a.render(w, r, "ResourceIndex", map[string]any{"a": 1})

			if got := w.Header().Get("X-Inertia-Version"); got != tc.want {
				t.Fatalf("X-Inertia-Version = %q, want %q", got, tc.want)
			}
			if got := pageFrom(t, w).Version; got != tc.want {
				t.Fatalf("page version = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestInertiaVersionMismatchReturns409 pins asset versioning: a stale client
// gets 409 + X-Inertia-Location (full current URL) + the served version, so it
// reloads the page instead of swapping components against old assets.
func TestInertiaVersionMismatchReturns409(t *testing.T) {
	a := &Adapter{InertiaVersion: "bundle-42"}
	const target = "https://app.test/admin/todos?page=2"
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Header.Set("X-Inertia", "true")
	r.Header.Set("X-Inertia-Version", "bundle-41")
	w := httptest.NewRecorder()
	a.render(w, r, "ResourceIndex", map[string]any{"a": 1})

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", w.Code)
	}
	if got := w.Header().Get("X-Inertia-Location"); got != target {
		t.Fatalf("X-Inertia-Location = %q, want %q", got, target)
	}
	if got := w.Header().Get("X-Inertia-Version"); got != "bundle-42" {
		t.Fatalf("X-Inertia-Version = %q, want bundle-42", got)
	}
	if got := w.Header().Get("Location"); got != "" {
		t.Fatalf("409 must not carry Location, got %q", got)
	}
	if got := strings.Join(w.Header().Values("Vary"), ","); !strings.Contains(strings.ToLower(got), "x-inertia") {
		t.Fatalf("Vary = %q, want X-Inertia", got)
	}
	if w.Body.Len() != 0 {
		t.Fatalf("409 body = %q, want empty", w.Body.String())
	}

	// Matching version is served normally.
	r.Header.Set("X-Inertia-Version", "bundle-42")
	w = httptest.NewRecorder()
	a.render(w, r, "ResourceIndex", map[string]any{"a": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("matching version: status = %d, want 200", w.Code)
	}

	// A client that sends no version header is served (older integrations).
	r.Header.Del("X-Inertia-Version")
	w = httptest.NewRecorder()
	a.render(w, r, "ResourceIndex", map[string]any{"a": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("missing version: status = %d, want 200", w.Code)
	}

	// Version conflicts are a GET-visit concern only.
	r = httptest.NewRequest(http.MethodPost, target, nil)
	r.Header.Set("X-Inertia", "true")
	r.Header.Set("X-Inertia-Version", "bundle-41")
	w = httptest.NewRecorder()
	a.render(w, r, "ResourceIndex", map[string]any{"a": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("POST with old version: status = %d, want 200", w.Code)
	}
}

// TestHandlerMountsUnderBasePrefix pins the mounting recipe from the docs: a
// prefix mount that forwards the full path (ServeMux semantics) reaches the
// adapter's routes on subpaths and on the bare base URL, and assets are served
// through their own mount.
func TestHandlerMountsUnderBasePrefix(t *testing.T) {
	a, _ := newTestAdapter(t, &fakeRepo{}, nil)
	h := a.Handler()

	outer := http.NewServeMux()
	outer.Handle("/admin", h)
	outer.Handle("/admin/", h)
	outer.Handle("/_quaestor/assets/", h)

	// Subpath: "/admin/todos" must reach the adapter, not 404 at the outer mux.
	r := httptest.NewRequest(http.MethodGet, "/admin/todos", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	outer.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("X-Inertia") != "true" {
		t.Fatalf("mounted /admin/todos = %d X-Inertia=%q body=%s", w.Code, w.Header().Get("X-Inertia"), w.Body.String())
	}

	// Bare base URL: lands on the first resource.
	r = httptest.NewRequest(http.MethodGet, "/admin", nil)
	w = httptest.NewRecorder()
	outer.ServeHTTP(w, r)
	if w.Code != http.StatusFound || !strings.HasPrefix(w.Header().Get("Location"), "/admin/") {
		t.Fatalf("mounted /admin = %d Location=%q", w.Code, w.Header().Get("Location"))
	}

	// Assets: the default AssetURL is outside BaseURL, so it needs its own mount.
	r = httptest.NewRequest(http.MethodGet, "/_quaestor/assets/quaestor-ui.js", nil)
	w = httptest.NewRecorder()
	outer.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("mounted asset = %d", w.Code)
	}
}

// TestAssetURLUnderBaseURLConflicts documents why the adapter keeps assets
// outside BaseURL by default: on Go's ServeMux the asset subtree overlaps the
// /{resource}/{action} patterns and registration panics. A future change that
// makes an in-base AssetURL safe should flip this test.
func TestAssetURLUnderBaseURLConflicts(t *testing.T) {
	a, _ := newTestAdapter(t, &fakeRepo{}, nil)
	a.AssetURL = "/admin/assets"

	defer func() {
		if recover() == nil {
			t.Fatal("AssetURL under BaseURL registered without a conflict")
		}
	}()
	_ = a.Handler()
}

// TestInertiaVersionConflictKeepsFlash: the asset-version check must run
// before the controller builds props. sharedProps consumes the flash cookie,
// so a 409 written from render (after props) would clear the one-time message
// on the way to the full page visit that follows.
func TestInertiaVersionConflictKeepsFlash(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	a.InertiaVersion = "bundle-42"

	setW := httptest.NewRecorder()
	SetFlash(setW, "success", "saved")
	flash := flashCookieFrom(t, setW)

	stale := httptest.NewRequest(http.MethodGet, "https://app.test/admin/todos", nil)
	stale.Header.Set("X-Inertia", "true")
	stale.Header.Set("X-Inertia-Version", "bundle-41")
	stale.AddCookie(flash)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, stale)

	if w.Code != http.StatusConflict {
		t.Fatalf("stale version status = %d, want 409", w.Code)
	}
	if got := w.Header().Get("X-Inertia-Version"); got != "bundle-42" {
		t.Fatalf("X-Inertia-Version = %q, want bundle-42", got)
	}

	// What the browser's cookie jar keeps after the 409: a clearing cookie
	// (Max-Age=0, parsed as MaxAge < 0) would drop the flash.
	jar := map[string]*http.Cookie{flashCookie: flash}
	for _, c := range w.Result().Cookies() {
		if c.Name != flashCookie {
			continue
		}
		if c.MaxAge < 0 {
			delete(jar, c.Name)
		} else {
			jar[c.Name] = c
		}
	}
	if _, ok := jar[flashCookie]; !ok {
		t.Fatalf("409 cleared the flash cookie; Set-Cookie = %v", w.Header().Values("Set-Cookie"))
	}

	// The full page visit that follows still shows the flash.
	fresh := httptest.NewRequest(http.MethodGet, "https://app.test/admin/todos", nil)
	fresh.Header.Set("X-Inertia", "true")
	fresh.Header.Set("X-Inertia-Version", "bundle-42")
	for _, c := range jar {
		fresh.AddCookie(c)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, fresh)

	if w.Code != http.StatusOK {
		t.Fatalf("fresh version status = %d, want 200", w.Code)
	}
	page := pageFrom(t, w)
	flashProp, _ := page.Props["flash"].(map[string]any)
	if flashProp["success"] != "saved" {
		t.Fatalf("flash prop = %#v, want success=saved", page.Props["flash"])
	}
}

// TestInertiaVersionConflictLocationUsesForwardedOrigin: behind a proxy that
// rewrites Host, X-Inertia-Location must point at the public origin
// (X-Forwarded-Host/Proto), not the internal Host header.
func TestInertiaVersionConflictLocationUsesForwardedOrigin(t *testing.T) {
	cases := []struct {
		name       string
		requestURL string
		headers    map[string]string
		want       string
	}{
		{
			name:       "forwarded host and proto win over internal host",
			requestURL: "http://internal.local/admin/todos?page=2",
			headers:    map[string]string{"X-Forwarded-Host": "app.example.com", "X-Forwarded-Proto": "https"},
			want:       "https://app.example.com/admin/todos?page=2",
		},
		{
			name:       "no forwarded headers keeps request host",
			requestURL: "http://internal.local/admin/todos",
			want:       "http://internal.local/admin/todos",
		},
		{
			name:       "forwarded host list uses the first value",
			requestURL: "http://internal.local/admin/todos",
			headers:    map[string]string{"X-Forwarded-Host": "app.example.com, edge.internal"},
			want:       "http://app.example.com/admin/todos",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Adapter{InertiaVersion: "bundle-42"}
			r := httptest.NewRequest(http.MethodGet, tc.requestURL, nil)
			r.Header.Set("X-Inertia", "true")
			r.Header.Set("X-Inertia-Version", "bundle-41")
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			a.render(w, r, "ResourceIndex", map[string]any{"a": 1})

			if w.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409", w.Code)
			}
			if got := w.Header().Get("X-Inertia-Location"); got != tc.want {
				t.Fatalf("X-Inertia-Location = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestValidationErrorsVaryXInertia: the 422 body shape depends on X-Inertia
// (flat first-message map vs per-field lists), so the response must carry
// Vary: X-Inertia for shared caches.
func TestValidationErrorsVaryXInertia(t *testing.T) {
	a := &Adapter{}
	errs := map[string][]string{"title": {"required", "too long"}}
	for _, inertia := range []bool{false, true} {
		t.Run(map[bool]string{false: "html", true: "inertia"}[inertia], func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/admin/todos", nil)
			if inertia {
				r.Header.Set("X-Inertia", "true")
			}
			w := httptest.NewRecorder()
			a.respondValidationErrors(w, r, errs)

			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", w.Code)
			}
			if got := strings.Join(w.Header().Values("Vary"), ","); !strings.Contains(strings.ToLower(got), "x-inertia") {
				t.Fatalf("Vary = %q, want X-Inertia", got)
			}
			var body struct {
				Errors map[string]any `json:"errors"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if inertia {
				if body.Errors["title"] != "required" {
					t.Fatalf("inertia errors = %#v, want flat first message", body.Errors)
				}
			} else if list, ok := body.Errors["title"].([]any); !ok || len(list) != 2 {
				t.Fatalf("plain errors = %#v, want both messages", body.Errors)
			}
		})
	}
}
