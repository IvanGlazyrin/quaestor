package quaestor_test

import (
	"testing"

	quaestor "github.com/IvanGlazyrin/quaestor/adapters/laravel-go/laravel"
)

func TestSessionStatusReachesThePageAsFlash(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)

	// /flash puts "Saved!" in the session and redirects into the admin.
	client.Get("/flash").AssertOK().AssertSee("Saved!")
	// The bridge consumed it, so it does not appear again.
	client.Get("/admin/posts").AssertOK().AssertDontSee("Saved!")
}

func TestFlashKeysCanBeDisabled(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.FlashKeys = []string{} })
	seedPosts(t, client)

	client.Get("/flash").AssertOK().AssertDontSee("Saved!")
}
