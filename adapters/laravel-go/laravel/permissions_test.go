package quaestor_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"go.laravel.com/auth"

	quaestor "github.com/IvanGlazyrin/quaestor/adapters/laravel-go/laravel"
)

// posts.view and posts.manage are required by testdata/resources/posts.yaml,
// so every request below passes the adapter's permission guard.

func TestGuestsAreDeniedOutsideDev(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.Perms = nil })
	seedPosts(t, client)

	client.Get("/admin/posts").AssertForbidden()
}

func TestAuthenticatedUsersAreAllowedWithoutAPolicy(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.Perms = nil })
	seedPosts(t, client)

	client.ActingAs(&testUser{ID: 7}).Get("/admin/posts").AssertOK()
}

func TestAuthorizeDecidesPerKey(t *testing.T) {
	denied := newApp(t, func(o *quaestor.Options) {
		o.Perms = nil
		o.Authorize = func(context.Context, string) error { return auth.Deny("not yours") }
	})
	seedPosts(t, denied)
	denied.ActingAs(&testUser{ID: 7}).Get("/admin/posts").AssertForbidden()

	granted := newApp(t, func(o *quaestor.Options) {
		o.Perms = nil
		o.Authorize = func(_ context.Context, key string) error {
			if key == "posts.view" {
				return nil
			}
			return auth.Deny("no")
		}
	})
	seedPosts(t, granted)
	granted.Get("/admin/posts").AssertOK()
}

func TestAuthorizeFailureOtherThanADenialIsDenied(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) {
		o.Perms = nil
		o.Authorize = func(context.Context, string) error { return errors.New("policy database is down") }
	})
	seedPosts(t, client)

	client.ActingAs(&testUser{ID: 7}).Get("/admin/posts").AssertForbidden()
}

func TestPermsSeesTheAuthenticatedUser(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) {
		o.Perms = func(r *http.Request, _ string) bool {
			user := auth.User[testUser](r.Context())
			return user != nil && user.ID == 42
		}
	})
	seedPosts(t, client)

	client.ActingAs(&testUser{ID: 42}).Get("/admin/posts").AssertOK()
	client.ActingAs(&testUser{ID: 7}).Get("/admin/posts").AssertForbidden()
}

// The dev default allows guests too; outside dev the same guest is denied.
// Perms is cleared so this exercises the package's own fallback, not allowAll.
func TestDevEnvironmentAllowsGuestsAndProductionDeniesThem(t *testing.T) {
	local := newApp(t, func(o *quaestor.Options) {
		o.Env = "local"
		o.Perms = nil
	})
	seedPosts(t, local)
	local.Get("/admin/posts").AssertOK()

	production := newApp(t, func(o *quaestor.Options) {
		o.Env = "production"
		o.Perms = nil
	})
	seedPosts(t, production)
	production.Get("/admin/posts").AssertForbidden()
}
