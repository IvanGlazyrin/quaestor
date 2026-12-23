package quaestor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"
)

// flashCookie is the one-time cookie the Quaestor adapter reads to fill the
// page's flash prop. The adapter keeps it unexported in its own module; the
// name and value format (URL-escaped JSON object of string values) are pinned
// by TestSessionStatusReachesThePageAsFlash, which fails if either side
// changes.
const flashCookie = "quaestor_flash"

// flashBridge carries Laravel session flash data into Quaestor pages. The
// adapter renders its own Inertia pages, so Laravel's Inertia flash (which
// inertia.Middleware would send as the page's flash field) never reaches
// them; this middleware reads the configured session keys and hands them to
// the adapter's cookie before it renders.
type flashBridge struct {
	keys []string
}

// flashCarry is the flash cookie value to put on a response that does not
// render the page (a redirect or an Inertia version conflict), so the message
// survives to the page that does.
type flashCarry struct {
	value string
}

type flashCarryKey struct{}

// Handle moves the configured session values into the adapter's flash cookie
// on the request, then runs the admin handler.
func (m flashBridge) Handle(r *web.Request, next web.Next) *web.Response {
	if !r.HasSession() {
		return next(r)
	}

	values := map[string]string{}
	for _, key := range m.keys {
		value, ok := r.Session().Value[string](key)
		if !ok || value == "" {
			continue
		}
		values[key] = value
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
	carry := &flashCarry{value: value}
	req := withFlashCookie(r.Request, value)
	req = req.WithContext(context.WithValue(req.Context(), flashCarryKey{}, carry))

	return next(r.WithHTTP(req))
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

// statusWriter records the status written by the mounted handler and carries
// a pending flash cookie onto responses that do not render the page.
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
	carry, _ := w.request.Context().Value(flashCarryKey{}).(*flashCarry)
	if carry != nil && carry.value != "" && (status >= 300 && status < 400 || status == http.StatusConflict) {
		http.SetCookie(w.ResponseWriter, &http.Cookie{
			Name:     flashCookie,
			Value:    carry.value,
			Path:     "/",
			HttpOnly: true,
			Secure:   isSecure(w.request),
			SameSite: http.SameSiteLaxMode,
		})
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
// one cookie, so the Cookie header is rebuilt).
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
	clone.AddCookie(&http.Cookie{Name: flashCookie, Value: value})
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
