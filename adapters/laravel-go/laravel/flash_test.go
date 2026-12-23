package quaestor_test

import (
	"testing"

	"go.laravel.com/webtest"

	quaestor "github.com/IvanGlazyrin/quaestor/adapters/laravel-go/laravel"
)

func TestSessionStatusReachesThePageAsFlash(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)

	// /flash puts "Saved!" in the session and redirects into the admin. The
	// page exposes it under the key the UI reads, not the raw session key.
	flash := flashProps(t, client.WithHeader("X-Inertia", "true").Get("/flash").AssertOK())
	if flash["success"] != "Saved!" {
		t.Fatalf("props.flash = %v, want success: Saved!", flash)
	}
	// The bridge consumed it, so it does not appear again.
	if flash := flashProps(t, client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK()); flash != nil {
		t.Fatalf("the flash appeared twice: %v", flash)
	}
}

func TestSessionFlashKeysMapToTheUIProps(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) {
		o.FlashKeys = []string{"status", "error", "warning", "info"}
	})
	seedPosts(t, client)
	client.WithSession(map[string]any{
		"status":  "Saved!",
		"error":   "Boom",
		"warning": "Careful",
		"info":    "FYI",
	})

	flash := flashProps(t, client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK())
	want := map[string]any{"success": "Saved!", "error": "Boom", "warning": "Careful", "info": "FYI"}
	for key, value := range want {
		if flash[key] != value {
			t.Errorf("props.flash[%q] = %v, want %q (flash: %v)", key, flash[key], value, flash)
		}
	}
	if _, ok := flash["status"]; ok {
		t.Errorf("props.flash keeps the raw session key status: %v", flash)
	}
}

func TestFlashKeysCanBeDisabled(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.FlashKeys = []string{} })
	seedPosts(t, client)

	client.Get("/flash").AssertOK().AssertDontSee("Saved!")
}

// A JSON mutation (the upload) renders no page: the one-time flash must
// survive it for the next page instead of being eaten with the session value.
func TestFlashSurvivesAJSONMutation(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)
	client.WithSession(map[string]any{"status": "Saved!"})

	client.WithHeader("Origin", "http://example.com").
		Upload("/admin/upload?resource=posts", nil, webtest.FakeFile("file", "note.txt", 1)).AssertOK()

	flash := flashProps(t, client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK())
	if flash["success"] != "Saved!" {
		t.Fatalf("props.flash after the JSON mutation = %v, want success: Saved!", flash)
	}
}

// A stale Inertia version answers 409 before the page renders: the flash cookie
// must be carried onto that response so the full page visit that follows shows
// the message.
func TestFlashSurvivesAnInertiaVersionConflict(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)
	client.WithSession(map[string]any{"status": "Saved!"})

	client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "stale").
		Get("/admin/posts").AssertConflict()

	flash := flashProps(t, client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK())
	if flash["success"] != "Saved!" {
		t.Fatalf("props.flash after the 409 = %v, want success: Saved!", flash)
	}
}

// The carried flash belongs to the session that produced it: a new session
// (another login in the same browser) must not inherit it.
func TestCarriedFlashDoesNotLeakToAnotherSession(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)
	client.WithSession(map[string]any{"status": "Saved!"})

	// The 409 carries the flash cookie into the next request.
	client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "stale").
		Get("/admin/posts").AssertConflict()

	client.WithSession(map[string]any{})
	if flash := flashProps(t, client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK()); flash != nil {
		t.Fatalf("the new session saw the previous session's flash: %v", flash)
	}
}
