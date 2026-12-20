package laravelgo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// flashSuccess decodes the success flash message queued on a mutation response.
func flashSuccess(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	c := flashCookieFrom(t, w)
	raw, err := url.QueryUnescape(c.Value)
	if err != nil {
		t.Fatalf("unescape flash cookie: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("flash json %q: %v", raw, err)
	}
	return m["success"]
}

// mutate performs a same-origin mutation and returns its success flash text.
func mutate(t *testing.T, mux *http.ServeMux, method, target, body string) string {
	t.Helper()
	r := sameOriginRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("%s %s = %d, want 303; body=%s", method, target, w.Code, w.Body.String())
	}
	return flashSuccess(t, w)
}

// TestFlashDefaultsFollowLocale pins the built-in flash text: Russian for the
// default/ru locale (the UI default), English for en, never a mix.
func TestFlashDefaultsFollowLocale(t *testing.T) {
	cases := []struct {
		locale  string
		created string
		saved   string
		deleted string
		bulk    string
	}{
		{"", "Todos: создано.", "Todos: сохранено.", "Todos: удалено.", "Удалено выбранное."},
		{"ru", "Todos: создано.", "Todos: сохранено.", "Todos: удалено.", "Удалено выбранное."},
		{"en", "Todos: created.", "Todos: saved.", "Todos: deleted.", "Selected records deleted."},
	}
	for _, tc := range cases {
		t.Run("locale="+tc.locale, func(t *testing.T) {
			adapter, mux := newTestAdapter(t, &fakeRepo{}, nil)
			adapter.Locale = tc.locale

			if got := mutate(t, mux, "POST", "/admin/todos", `{"serial":"SN-1"}`); got != tc.created {
				t.Errorf("create flash = %q, want %q", got, tc.created)
			}
			if got := mutate(t, mux, "PUT", "/admin/todos/1", `{"serial":"SN-2"}`); got != tc.saved {
				t.Errorf("update flash = %q, want %q", got, tc.saved)
			}
			if got := mutate(t, mux, "DELETE", "/admin/todos/1", ""); got != tc.deleted {
				t.Errorf("delete flash = %q, want %q", got, tc.deleted)
			}
			if got := mutate(t, mux, "POST", "/admin/todos/bulk-delete", `{"ids":[1,2]}`); got != tc.bulk {
				t.Errorf("bulk delete flash = %q, want %q", got, tc.bulk)
			}
		})
	}
}

// TestFlashCustomMessagesOverrideDefaults: October `customMessages` wins over
// the built-in text for every flash, including bulk delete (which reuses the
// delete message because the contract has no bulk-specific key).
func TestFlashCustomMessagesOverrideDefaults(t *testing.T) {
	yaml := `
resource: posts
table: posts
label: Posts
customMessages:
  flashCreate: Custom created.
  flashUpdate: Custom saved.
  flashDelete: Custom deleted.
form:
  fields:
    title: { type: text }
`
	adapter, mux := newAdapterFromYAML(t, "posts.yaml", yaml, &fakeRepo{}, nil)
	adapter.Locale = "en"

	if got := mutate(t, mux, "POST", "/admin/posts", `{"title":"A"}`); got != "Custom created." {
		t.Errorf("create flash = %q, want custom message", got)
	}
	if got := mutate(t, mux, "PUT", "/admin/posts/1", `{"title":"B"}`); got != "Custom saved." {
		t.Errorf("update flash = %q, want custom message", got)
	}
	if got := mutate(t, mux, "DELETE", "/admin/posts/1", ""); got != "Custom deleted." {
		t.Errorf("delete flash = %q, want custom message", got)
	}
	if got := mutate(t, mux, "POST", "/admin/posts/bulk-delete", `{"ids":[1,2]}`); got != "Custom deleted." {
		t.Errorf("bulk delete flash = %q, want custom delete message", got)
	}
}

// TestFlashCustomMessagesFallBackPerKey: a partial customMessages block only
// overrides the key it sets; the rest keep the locale default.
func TestFlashCustomMessagesFallBackPerKey(t *testing.T) {
	yaml := `
resource: notes
table: notes
label: Notes
customMessages:
  flashCreate: Note stored.
form:
  fields:
    title: { type: text }
`
	adapter, mux := newAdapterFromYAML(t, "notes.yaml", yaml, &fakeRepo{}, nil)
	adapter.Locale = "en"

	if got := mutate(t, mux, "POST", "/admin/notes", `{"title":"A"}`); got != "Note stored." {
		t.Errorf("create flash = %q, want custom message", got)
	}
	if got := mutate(t, mux, "PUT", "/admin/notes/1", `{"title":"B"}`); got != "Notes: saved." {
		t.Errorf("update flash = %q, want locale default", got)
	}
	if got := mutate(t, mux, "DELETE", "/admin/notes/1", ""); got != "Notes: deleted." {
		t.Errorf("delete flash = %q, want locale default", got)
	}
}
