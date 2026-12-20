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

// DefaultInertiaVersion is the asset version served when
// Adapter.InertiaVersion is empty. Change it (or set the field) whenever the
// embedded UI bundle changes in a way that invalidates a loaded page.
const DefaultInertiaVersion = "1"

// ContractVersion is the shared-props contract version spoken by this adapter.
// It MUST equal CONTRACT_VERSION in spec/inertia-contract.ts (and the Rust/PHP
// adapters when they implement it): the UI refuses to boot when the Inertia
// shared prop `contractVersion` is missing or different.
const ContractVersion = 1

// IsInertia reports whether the request is an Inertia request. Only the
// X-Inertia header counts: every axios/fetch XHR also sends
// X-Requested-With: XMLHttpRequest, and treating those as Inertia would turn
// ordinary page GETs into JSON responses.
func IsInertia(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Inertia")), "true")
}

// inertiaVersion returns the configured asset version or the default.
func (a *Adapter) inertiaVersion() string {
	if a.InertiaVersion == "" {
		return DefaultInertiaVersion
	}
	return a.InertiaVersion
}

// render writes the page for this adapter: its configured version and asset
// URL, plus the Inertia protocol headers.
func (a *Adapter) render(w http.ResponseWriter, r *http.Request, component string, props map[string]any) {
	renderPage(w, r, component, props, a.assetURL(), a.inertiaVersion())
}

// render is the adapter-less entry point with the default version, kept for
// low-level tests that exercise the protocol without an Adapter.
func render(w http.ResponseWriter, r *http.Request, component string, props map[string]any, assetURL string) {
	renderPage(w, r, component, props, assetURL, DefaultInertiaVersion)
}

// renderPage writes an Inertia JSON response or an HTML shell for first load.
func renderPage(w http.ResponseWriter, r *http.Request, component string, props map[string]any, assetURL, version string) {
	// The same URL serves HTML or JSON depending on X-Inertia: every
	// representation (and the 409 below) must say so to shared caches.
	addVary(w, "X-Inertia")

	if IsInertia(r) {
		if versionMismatch(r, version) {
			writeInertiaVersionConflict(w, r, version)
			return
		}
		page := InertiaPage{
			Component: component,
			Props:     partialProps(r, component, props),
			URL:       r.URL.RequestURI(),
			Version:   version,
		}
		w.Header().Set("X-Inertia", "true")
		w.Header().Set("X-Inertia-Version", version)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(page)
		return
	}

	// Initial full-page load: HTML shell mounting the embedded UI bundle.
	// Partial headers never apply here: the shell needs every prop.
	page := InertiaPage{
		Component: component,
		Props:     props,
		URL:       r.URL.RequestURI(),
		Version:   version,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pageJSON, _ := json.Marshal(page)
	_, _ = w.Write([]byte(htmlShell(string(pageJSON), assetURL)))
}

// versionMismatch reports an Inertia GET whose client asset version differs
// from the served one. A missing header is treated as "unknown client" and is
// served: only real Inertia clients send it, and older integrations do not.
func versionMismatch(r *http.Request, version string) bool {
	if r.Method != http.MethodGet {
		return false
	}
	client := strings.TrimSpace(r.Header.Get("X-Inertia-Version"))
	return client != "" && client != version
}

// writeInertiaVersionConflict answers a stale Inertia GET: asset versioning
// makes the client do a full page visit to pick up the new bundle instead of
// swapping a stale component. No body is written.
func writeInertiaVersionConflict(w http.ResponseWriter, r *http.Request, version string) {
	addVary(w, "X-Inertia")
	w.Header().Set("X-Inertia-Version", version)
	w.Header().Set("X-Inertia-Location", fullRequestURL(r))
	w.WriteHeader(http.StatusConflict)
}

// withInertiaVersionGuard rejects a stale Inertia GET before the wrapped
// handler runs. The check cannot live only in render: handlers build their
// props first, and sharedProps consumes the one-time flash cookie, so a 409
// written afterwards would silently drop the flash message. Non-Inertia and
// non-GET requests pass through untouched.
func (a *Adapter) withInertiaVersionGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsInertia(r) {
			if version := a.inertiaVersion(); versionMismatch(r, version) {
				writeInertiaVersionConflict(w, r, version)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// partialProps applies the partial-reload headers of the Inertia protocol.
// They are honored only when X-Inertia-Partial-Component names the component
// being rendered: a stale partial request for another page gets the full set.
//
// X-Inertia-Partial-Data narrows the props and X-Inertia-Partial-Except drops
// them (except wins over data, as in the reference adapter).
// X-Inertia-Reset names props whose client merge state must be reset: they are
// always included, so the client receives a fresh value to replace its merged
// state. The reference client folds reset props into Partial-Data as well;
// always including them is the observable equivalent here, where props carry
// no merge metadata.
func partialProps(r *http.Request, component string, props map[string]any) map[string]any {
	if r.Header.Get("X-Inertia-Partial-Component") != component {
		return props
	}
	only := csvHeader(r.Header.Get("X-Inertia-Partial-Data"))
	except := csvHeader(r.Header.Get("X-Inertia-Partial-Except"))
	reset := csvHeader(r.Header.Get("X-Inertia-Reset"))
	if len(only) == 0 && len(except) == 0 && len(reset) == 0 {
		return props
	}

	include := make(map[string]bool, len(only))
	for _, name := range only {
		include[name] = true
	}
	exclude := make(map[string]bool, len(except))
	for _, name := range except {
		exclude[name] = true
	}

	out := make(map[string]any, len(props))
	for name, value := range props {
		if len(include) > 0 && !include[name] {
			continue
		}
		if exclude[name] {
			continue
		}
		out[name] = value
	}
	for _, name := range reset {
		if value, ok := props[name]; ok {
			out[name] = value
		}
	}
	return out
}

// csvHeader parses a comma-separated header, trimming spaces and dropping
// empty entries ("records, query,," -> ["records", "query"]).
func csvHeader(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// addVary appends a field name to Vary without duplicating it.
func addVary(w http.ResponseWriter, field string) {
	for _, value := range w.Header().Values("Vary") {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), field) {
				return
			}
		}
	}
	w.Header().Add("Vary", field)
}

// fullRequestURL reconstructs the absolute URL of the current request for
// X-Inertia-Location.
func fullRequestURL(r *http.Request) string {
	uri := r.URL.RequestURI()
	host := requestHost(r)
	if host == "" {
		return uri
	}
	return requestScheme(r) + "://" + host + uri
}

// requestHost is the host the client used. A reverse proxy that rewrites Host
// reports the public host in X-Forwarded-Host; the first value wins in a
// proxy chain. Like X-Forwarded-Proto (requestScheme), the header is trusted,
// so only a proxy that sets it must be in front of the app.
func requestHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
		if host := strings.TrimSpace(strings.Split(forwarded, ",")[0]); host != "" {
			return host
		}
	}
	return r.Host
}

// requestScheme is the scheme the client used, honoring a TLS-terminating
// proxy via X-Forwarded-Proto.
func requestScheme(r *http.Request) string {
	if isHTTPS(r) {
		return "https"
	}
	if r != nil && r.URL != nil && r.URL.Scheme != "" {
		return strings.ToLower(r.URL.Scheme)
	}
	return "http"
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
//
// For an Inertia request whose target is external (another host, or another
// scheme on the same host) it emits the protocol's 409 Conflict with
// X-Inertia-Location instead: the client then performs a full-page visit
// rather than an XHR to a foreign origin. Same-origin targets keep 303.
func Redirect(w http.ResponseWriter, r *http.Request, target string) {
	secureFlashCookies(w, r)
	addVary(w, "X-Inertia")
	if IsInertia(r) && isExternalURL(r, target) {
		w.Header().Set("X-Inertia-Location", target)
		w.WriteHeader(http.StatusConflict)
		return
	}
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusSeeOther)
}

// isExternalURL reports whether target points outside the request's origin:
// a different host, or a different scheme (including non-HTTP schemes such as
// mailto:). Relative and path-absolute targets are internal.
func isExternalURL(r *http.Request, target string) bool {
	u, err := url.Parse(target)
	if err != nil || (u.Scheme == "" && u.Host == "") {
		return false
	}
	scheme := requestScheme(r)
	if u.Scheme != "" && !strings.EqualFold(u.Scheme, scheme) {
		return true
	}
	if u.Host == "" {
		// A scheme without a host ("https:///evil.com") is resolved by the
		// browser against its own host - never against this origin.
		return true
	}
	return hostPort(u.Host, scheme) != hostPort(r.Host, scheme)
}

// hostPort lowercases a host and drops the scheme's default port so
// example.com:443 and EXAMPLE.com compare equal on HTTPS.
func hostPort(host, scheme string) string {
	h := strings.ToLower(host)
	switch scheme {
	case "http":
		h = strings.TrimSuffix(h, ":80")
	case "https":
		h = strings.TrimSuffix(h, ":443")
	}
	return h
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
