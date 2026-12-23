package quaestor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"
)

// Flash cookies. The adapter reads quaestor_flash (its own module keeps the
// name unexported; the value format is URL-escaped JSON of string values).
// flashOwnerCookie is the bridge's own: it binds a carried flash to the
// session that produced it, because the adapter cannot tell whose cookie it
// reads.
const (
	flashCookie      = "quaestor_flash"
	flashOwnerCookie = "quaestor_flash_owner"
)

// flashBridge carries Laravel session flash data into Quaestor pages. The
// adapter renders its own Inertia pages, so Laravel's Inertia flash (which
// inertia.Middleware would send as the page's flash field) never reaches
// them; this middleware reads the configured session keys and hands them to
// the adapter's cookie before it renders.
type flashBridge struct {
	keys []string
}

// flashCarry is what a response must do with the one-time flash cookie:
//
//   - value: re-set it (with owner) when the response does not render the
//     page (a redirect, a JSON answer, an Inertia version conflict), so the
//     message survives to the page that does;
//   - drop: the cookie belongs to another session: expire it instead of
//     showing it.
type flashCarry struct {
	value string
	owner string
	drop  bool
}

type flashCarryKey struct{}

// Handle moves the configured session values into the adapter's flash cookie
// on the request, then runs the admin handler.
func (m flashBridge) Handle(r *web.Request, next web.Next) *web.Response {
	if !r.HasSession() {
		return next(r)
	}

	// A flash carried from another session is neither shown nor kept: the
	// adapter would read any quaestor_flash cookie, so strip it from this
	// request and expire it on the response.
	if foreignFlash(r) {
		req := withFlashCookie(r.Request, "")
		return next(r.WithHTTP(withFlashCarry(req, &flashCarry{drop: true})))
	}

	values := map[string]string{}
	for _, key := range m.keys {
		value, ok := r.Session().Value[string](key)
		if !ok || value == "" {
			continue
		}
		values[flashPropKey(key)] = value
		r.Session().Forget(key)
	}
	if len(values) == 0 {
		return next(r)
	}

	// An adapter flash queued on a redirect wins over the session value of the
	// same name; both are shown.
	for key, value := range flashFromRequest(r.Request) {
		if _, taken := values[key]; !taken {
			values[key] = value
		}
	}

	encoded, _ := json.Marshal(values)
	value := url.QueryEscape(string(encoded))
	carry := &flashCarry{value: value, owner: flashOwner(r.Session().ID())}
	req := withFlashCookie(r.Request, value)

	return next(r.WithHTTP(withFlashCarry(req, carry)))
}

// foreignFlash reports whether the request's carried flash cookie belongs to
// another session. A flash without an owner cookie was set by the adapter
// itself (SetFlash on a mutation) and is not judged here.
func foreignFlash(r *web.Request) bool {
	cookie, err := r.Request.Cookie(flashCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	owner, err := r.Request.Cookie(flashOwnerCookie)
	if err != nil || owner.Value == "" {
		return false
	}
	return owner.Value != flashOwner(r.Session().ID())
}

// flashOwner is the opaque token of the session that owns a carried flash.
// Hashing keeps the session ID itself out of another cookie.
func flashOwner(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(sum[:16])
}

// flashPropKey maps a Laravel session key to the flash key the UI reads:
// Laravel shares "status" after a redirect, while the UI's layout shows
// success/error/info/warning.
func flashPropKey(key string) string {
	if key == "status" {
		return "success"
	}
	return key
}

func withFlashCarry(req *http.Request, carry *flashCarry) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), flashCarryKey{}, carry))
}

// flashStatus wraps the mounted handler to see the status it writes. A
// standard http.Handler streams its response after the middleware chain has
// returned, so the *web.Response the middleware sees keeps its default 200
// even for a redirect; the writer is where the real status appears.
func flashStatus(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if carry, _ := r.Context().Value(flashCarryKey{}).(*flashCarry); carry != nil {
			w = &statusWriter{ResponseWriter: w, request: r}
		}
		next.ServeHTTP(w, r)
	})
}

// statusWriter settles the pending flash cookie when the mounted handler
// writes its response.
type statusWriter struct {
	http.ResponseWriter
	request *http.Request
	status  int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	if carry, _ := w.request.Context().Value(flashCarryKey{}).(*flashCarry); carry != nil {
		switch {
		case carry.drop:
			expireCookie(w.ResponseWriter, w.request, flashCookie)
			expireCookie(w.ResponseWriter, w.request, flashOwnerCookie)
		case carry.value != "" && flashConsumed(w.ResponseWriter):
			// The page rendered and read the flash: nothing to carry, and
			// the owner token has done its job.
			expireCookie(w.ResponseWriter, w.request, flashOwnerCookie)
		case carry.value != "":
			setCookie(w.ResponseWriter, w.request, flashCookie, carry.value)
			if carry.owner != "" {
				setCookie(w.ResponseWriter, w.request, flashOwnerCookie, carry.owner)
			}
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// flashConsumed reports whether the adapter already read the flash cookie:
// its takeFlash clears it with an expiring Set-Cookie (Max-Age < 0).
func flashConsumed(w http.ResponseWriter) bool {
	for _, line := range w.Header().Values("Set-Cookie") {
		cookie, err := http.ParseSetCookie(line)
		if err == nil && cookie.Name == flashCookie && cookie.MaxAge < 0 {
			return true
		}
	}
	return false
}

func setCookie(w http.ResponseWriter, r *http.Request, name, value string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true,
		Secure: isSecure(r), SameSite: http.SameSiteLaxMode,
	})
}

func expireCookie(w http.ResponseWriter, r *http.Request, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: isSecure(r), SameSite: http.SameSiteLaxMode,
	})
}

// isSecure reports whether the request reached the application over HTTPS,
// directly or through a TLS-terminating proxy.
func isSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// flashFromRequest decodes a flash cookie already sent with the request.
func flashFromRequest(r *http.Request) map[string]string {
	cookie, err := r.Cookie(flashCookie)
	if err != nil || cookie.Value == "" {
		return nil
	}
	raw, err := url.QueryUnescape(cookie.Value)
	if err != nil {
		return nil
	}
	var values map[string]string
	if json.Unmarshal([]byte(raw), &values) != nil {
		return nil
	}
	return values
}

// withFlashCookie returns a copy of r carrying value as its flash cookie,
// replacing any flash cookie it already had (http.Request has no way to remove
// one cookie, so the Cookie header is rebuilt). An empty value removes it.
func withFlashCookie(r *http.Request, value string) *http.Request {
	clone := r.Clone(r.Context())
	clone.Header = r.Header.Clone()
	var kept []string
	for _, line := range clone.Header.Values("Cookie") {
		for _, part := range strings.Split(line, ";") {
			part = strings.TrimSpace(part)
			if part == "" || strings.HasPrefix(part, flashCookie+"=") {
				continue
			}
			kept = append(kept, part)
		}
	}
	clone.Header.Del("Cookie")
	if len(kept) > 0 {
		clone.Header.Set("Cookie", strings.Join(kept, "; "))
	}
	if value != "" {
		clone.AddCookie(&http.Cookie{Name: flashCookie, Value: value})
	}
	return clone
}

// flashKeys returns the session keys to bridge: Options.FlashKeys when set
// (an empty slice disables the bridge), otherwise "status".
func flashKeys(opts Options) []string {
	if opts.FlashKeys != nil {
		return opts.FlashKeys
	}
	return []string{"status"}
}
