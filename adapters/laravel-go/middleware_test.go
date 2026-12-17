package laravelgo

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireSameOrigin(t *testing.T) {
	const host = "admin.example.com"
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RequireSameOrigin(next)

	cases := []struct {
		name    string
		method  string
		origin  string
		referer string
		host    string
		want    int
	}{
		{"safe method passes without headers", http.MethodGet, "", "", host, http.StatusNoContent},
		{"safe method ignores a foreign origin", http.MethodGet, "https://evil.example.com", "", host, http.StatusNoContent},
		{"same origin passes", http.MethodPost, "https://" + host, "", host, http.StatusNoContent},
		{"same origin with port passes", http.MethodPost, "https://" + host + ":8443", "", host + ":8443", http.StatusNoContent},
		{"host comparison is case-insensitive", http.MethodPost, "https://ADMIN.example.com", "", host, http.StatusNoContent},
		{"cross origin is rejected", http.MethodPost, "https://evil.example.com", "", host, http.StatusForbidden},
		{"sibling subdomain is rejected", http.MethodPost, "https://other.example.com", "", host, http.StatusForbidden},
		{"opaque origin is rejected", http.MethodPost, "null", "", host, http.StatusForbidden},
		{"origin wins over referer", http.MethodPost, "https://evil.example.com", "https://" + host + "/x", host, http.StatusForbidden},
		{"referer fallback passes same origin", http.MethodPut, "", "https://" + host + "/admin/todos/1", host, http.StatusNoContent},
		{"referer fallback rejects cross origin", http.MethodDelete, "", "https://evil.example.com/x", host, http.StatusForbidden},
		{"no origin or referer is rejected", http.MethodPost, "", "", host, http.StatusForbidden},
		{"no origin or referer is rejected for patch", http.MethodPatch, "", "", host, http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://"+tc.host+"/admin/todos", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s %s: got %d, want %d (body %q)", tc.method, tc.origin, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestRequireSameOriginDoesNotRunNextOnRejection(t *testing.T) {
	called := false
	handler := RequireSameOrigin(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	req := httptest.NewRequest(http.MethodPost, "http://admin.example.com/admin/todos", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("got status %d, next called %v; want 403 and false", rec.Code, called)
	}
}

// sameOriginRequest builds a request the way the browser admin UI sends it:
// state-changing requests carry an Origin header matching the request host.
func sameOriginRequest(method, target string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, target, body)
	r.Header.Set("Origin", "http://"+r.Host)
	return r
}

// TestSameOriginGuardWiredByDefault checks RegisterRoutes puts mutations behind
// RequireSameOrigin: no header or a foreign Origin is rejected before the
// controller runs, a same-origin request passes. GET stays open.
func TestSameOriginGuardWiredByDefault(t *testing.T) {
	repo := &fakeRepo{}
	_, mux := newTestAdapter(t, repo, nil)

	// Reads never require Origin.
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/todos", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET without Origin = %d, want 200", w.Code)
	}

	post := func(origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/admin/todos", strings.NewReader(`{"serial":"SN-1"}`))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	if w := post(""); w.Code != http.StatusForbidden {
		t.Fatalf("mutation without Origin = %d, want 403 (body %s)", w.Code, w.Body.String())
	}
	if repo.created != nil {
		t.Fatal("rejected mutation must not reach the controller")
	}
	if w := post("https://evil.example.com"); w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin mutation = %d, want 403", w.Code)
	}
	if repo.created != nil {
		t.Fatal("cross-origin mutation must not reach the controller")
	}
	if w := post("http://example.com"); w.Code != http.StatusSeeOther {
		t.Fatalf("same-origin mutation = %d, want 303 (body %s)", w.Code, w.Body.String())
	}
	if repo.created == nil {
		t.Fatal("same-origin mutation was not handled")
	}
}

// TestSameOriginGuardCanBeDisabled pins the explicit opt-out for non-browser
// clients that cannot send Origin/Referer.
func TestSameOriginGuardCanBeDisabled(t *testing.T) {
	repo := &fakeRepo{}
	adapter, _ := newTestAdapter(t, repo, nil)
	adapter.DisableSameOrigin = true
	mux := http.NewServeMux()
	adapter.RegisterRoutes(mux)

	r := httptest.NewRequest(http.MethodPost, "/admin/todos", strings.NewReader(`{"serial":"SN-1"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("opt-out mutation = %d, want 303 (body %s)", w.Code, w.Body.String())
	}
}
