package laravelgo

import (
	"net/http"
	"strings"
	"testing"
)

// TestValidateRequiresPermissionCheckerOutsideDev pins the fail-closed rule:
// without a PermissionChecker the adapter allows every request, so outside
// local/development that must be a configuration error. Dev stays compatible.
func TestValidateRequiresPermissionCheckerOutsideDev(t *testing.T) {
	loader := NewSchemaLoader(t.TempDir(), false)
	allow := func(*http.Request, string) bool { return true }

	cases := []struct {
		name    string
		env     string
		perms   PermissionChecker
		wantErr bool
	}{
		{"local without perms is allowed", "local", nil, false},
		{"development without perms is allowed", "development", nil, false},
		{"production without perms fails closed", "production", nil, true},
		{"unset env without perms fails closed", "", nil, true},
		{"production with perms is allowed", "production", allow, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Adapter{Loader: loader, Repo: &fakeRepo{}, Env: tc.env, Perms: tc.perms}
			err := a.Validate()
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("Validate() = nil, want an error about the missing PermissionChecker")
			}
			if !strings.Contains(err.Error(), "Perms") {
				t.Fatalf("error should name Perms: %v", err)
			}
		})
	}
}

// TestRegisterRoutesPanicsWithoutPermsInProduction checks the error surfaces at
// registration time instead of silently serving an open admin panel.
func TestRegisterRoutesPanicsWithoutPermsInProduction(t *testing.T) {
	a := &Adapter{
		Loader: NewSchemaLoader(t.TempDir(), false),
		Repo:   &fakeRepo{},
		Env:    "production",
	}
	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("RegisterRoutes without Perms in production must panic")
		}
		if !strings.Contains(rec.(string), "Perms") {
			t.Fatalf("panic message should name Perms: %v", rec)
		}
	}()
	a.RegisterRoutes(http.NewServeMux())
}
