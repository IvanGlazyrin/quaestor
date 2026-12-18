package laravelgo

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// Inertia protocol (subset) for Go. See inertiajs.com.
type InertiaPage struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props"`
	URL       string         `json:"url"`
	Version   string         `json:"version"`
}

const inertiaVersion = "1"

// ContractVersion is the shared-props contract version spoken by this adapter.
// It MUST equal CONTRACT_VERSION in spec/inertia-contract.ts (and the Rust/PHP
// adapters when they implement it): the UI refuses to boot when the Inertia
// shared prop `contractVersion` is missing or different.
const ContractVersion = 1

// IsInertia reports whether the request is an Inertia XHR.
func IsInertia(r *http.Request) bool {
	return r.Header.Get("X-Inertia") == "true" || r.Header.Get("X-Requested-With") == "XMLHttpRequest"
}

// render writes an Inertia JSON response or an HTML shell for first load.
func render(w http.ResponseWriter, r *http.Request, component string, props map[string]any, assetURL string) {
	page := InertiaPage{
		Component: component,
		Props:     props,
		URL:       r.URL.RequestURI(),
		Version:   inertiaVersion,
	}

	if IsInertia(r) {
		// note: app inertia.Middleware + my own version; don't 409-loop. Always serve.
		w.Header().Set("X-Inertia", "true")
		w.Header().Set("X-Inertia-Version", inertiaVersion)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(page)
		return
	}

	// Initial full-page load: HTML shell mounting the embedded UI bundle.
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pageJSON, _ := json.Marshal(page)
	_, _ = w.Write([]byte(htmlShell(string(pageJSON), assetURL)))
}

func htmlShell(pageJSON, assetURL string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="UTF-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1.0">`)
	b.WriteString(`<title>Quaestor</title>`)
	if assetURL != "" {
		b.WriteString(`<link rel="stylesheet" href="` + strings.TrimRight(assetURL, "/") + `/style.css">`)
	}
	b.WriteString(`</head><body><div id="app" data-page="` + escapeAttr(pageJSON) + `"></div>`)
	if assetURL != "" {
		b.WriteString(`<script type="module" src="` + strings.TrimRight(assetURL, "/") + `/quaestor-ui.js"></script>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

func escapeAttr(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"\"", "&quot;",
		"<", "&lt;",
		">", "&gt;",
	)
	return replacer.Replace(s)
}

// Flash cookie name.
const flashCookie = "quaestor_flash"

// Redirect issues a 303 See Other (Inertia-friendly) redirect. Any flash
// cookie queued on w is marked Secure first when the request is HTTPS.
func Redirect(w http.ResponseWriter, r *http.Request, url string) {
	secureFlashCookies(w, r)
	w.Header().Set("Location", url)
	w.WriteHeader(http.StatusSeeOther)
}

// isHTTPS reports whether the request reached the app over TLS, either
// directly or through a TLS-terminating proxy.
func isHTTPS(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// secureFlashCookies upgrades queued flash Set-Cookie headers with Secure on
// HTTPS. SetFlash cannot do it itself because it does not receive the request,
// and every flash is written just before a Redirect.
func secureFlashCookies(w http.ResponseWriter, r *http.Request) {
	if !isHTTPS(r) {
		return
	}
	header := w.Header()
	cookies := header.Values("Set-Cookie")
	for i, c := range cookies {
		if strings.HasPrefix(c, flashCookie+"=") && !strings.Contains(strings.ToLower(c), "; secure") {
			cookies[i] = c + "; Secure"
		}
	}
	if len(cookies) > 0 {
		header["Set-Cookie"] = cookies
	}
}

// SetFlash stores a one-time flash message in a cookie consumed next request.
func SetFlash(w http.ResponseWriter, kind, message string) {
	val, _ := json.Marshal(map[string]string{kind: message})
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: url.QueryEscape(string(val)), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// takeFlash reads + clears the flash cookie; returns props.flash map.
func takeFlash(w http.ResponseWriter, r *http.Request) map[string]any {
	c, err := r.Cookie(flashCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: "", Path: "/", MaxAge: -1, Secure: isHTTPS(r)})
	var m map[string]string
	raw, _ := url.QueryUnescape(c.Value)
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
