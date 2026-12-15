package laravelgo

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func flashCookieFrom(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == flashCookie {
			return c
		}
	}
	t.Fatalf("flash cookie missing; Set-Cookie = %v", w.Header().Values("Set-Cookie"))
	return nil
}

func TestFlashCookieSecureOnHTTPS(t *testing.T) {
	r := httptest.NewRequest("GET", "https://example.com/admin/todos", nil)
	w := httptest.NewRecorder()
	SetFlash(w, "success", "saved")
	Redirect(w, r, "/admin/todos")

	c := flashCookieFrom(t, w)
	if !c.Secure {
		t.Fatalf("flash cookie not Secure on HTTPS: %+v", c)
	}
	if !c.HttpOnly || c.Path != "/" || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("flash cookie attributes = %+v", c)
	}
}

func TestFlashCookieNotSecureOnHTTP(t *testing.T) {
	r := httptest.NewRequest("GET", "http://example.com/admin/todos", nil)
	w := httptest.NewRecorder()
	SetFlash(w, "success", "saved")
	Redirect(w, r, "/admin/todos")

	if c := flashCookieFrom(t, w); c.Secure {
		t.Fatalf("flash cookie must not be Secure on HTTP: %+v", c)
	}
}

func TestFlashCookieSecureBehindTLSProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "http://example.com/admin/todos", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	SetFlash(w, "success", "saved")
	Redirect(w, r, "/admin/todos")

	if c := flashCookieFrom(t, w); !c.Secure {
		t.Fatalf("flash cookie not Secure behind TLS proxy: %+v", c)
	}
}

func TestTakeFlashRoundTrip(t *testing.T) {
	setW := httptest.NewRecorder()
	SetFlash(setW, "success", "saved")
	cookie := flashCookieFrom(t, setW)

	r := httptest.NewRequest("GET", "https://example.com/admin/todos", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	flash := takeFlash(w, r)
	if flash["success"] != "saved" {
		t.Fatalf("flash = %#v", flash)
	}
	cleared := flashCookieFrom(t, w)
	if cleared.MaxAge >= 0 {
		t.Fatalf("flash cookie not cleared: %+v", cleared)
	}
	if !cleared.Secure {
		t.Fatalf("clearing cookie should be Secure on HTTPS: %+v", cleared)
	}
}
