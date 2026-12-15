package laravelgo

import (
	"net/http"
	"net/http/httptest"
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
		{"no origin or referer passes for non-browser clients", http.MethodPost, "", "", host, http.StatusNoContent},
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
