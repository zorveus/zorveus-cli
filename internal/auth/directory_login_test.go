package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
	"github.com/zorveus/zorveus-cli/internal/problem"
)

func TestUnconnectedDirectoryDoesNotUseOnlyLoginOrLegacyDefault(t *testing.T) {
	login := activeLogin("http://localhost:8000", "org_local")
	service := accountService(t, login)
	connected := service.Directory
	service.Directory = filepath.Join(connected, "new-project")
	if err := os.Mkdir(service.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	saved, _ := service.Store.Read()
	saved.Default = reference(login)
	if err := service.Store.Write(saved); err != nil {
		t.Fatal(err)
	}
	if _, err := service.loadLogin(context.Background(), LoginTarget{}); problem.Safe(err).Code != "organization_required" {
		t.Fatalf("child directory inherited a parent or global login: %v", err)
	}
	called := false
	service.ChooseOrganization = func(_ context.Context, choices []LoginReference) (LoginReference, error) {
		called = true
		if len(choices) != 1 || choices[0] != reference(login) {
			t.Fatal("the only saved login was not offered")
		}
		return LoginReference{}, nil
	}
	if _, err := service.loadLogin(context.Background(), LoginTarget{}); !errors.Is(err, ErrNoLogin) || !called {
		t.Fatalf("connect-new selection did not request sign-in: %v", err)
	}
	saved, _ = service.Store.Read()
	if len(saved.Directories) != 1 || saved.Directories[connected] != reference(login) {
		t.Fatal("choosing a new login changed another directory")
	}
}

func TestDirectoryChoiceUsesCanonicalPathAndLogoutRemovesOnlyItsReferences(t *testing.T) {
	a := activeLogin("https://api.example.test", "org_a")
	b := activeLogin(a.APIOrigin, "org_b")
	service := accountService(t, a, b)
	ctx := context.Background()
	first := service.Directory
	if err := service.SetDirectoryLogin(ctx, reference(a)); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(first, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	service.Directory = alias
	if login, err := service.loadLogin(ctx, LoginTarget{}); err != nil || login.Organization != a.Organization {
		t.Fatalf("symlink lost the directory choice: %v", err)
	}
	second, _ := filepath.EvalSymlinks(t.TempDir())
	service.Directory = second
	if err := service.SetDirectoryLogin(ctx, reference(b)); err != nil {
		t.Fatal(err)
	}
	third, _ := filepath.EvalSymlinks(t.TempDir())
	service.Directory = third
	if err := service.SetDirectoryLogin(ctx, reference(a)); err != nil {
		t.Fatal(err)
	}
	if err := service.deleteLogin(a); err != nil {
		t.Fatal(err)
	}
	saved, _ := service.Store.Read()
	if len(saved.Logins) != 1 || saved.Logins[0].Organization != b.Organization || len(saved.Directories) != 1 || saved.Directories[second] != reference(b) {
		t.Fatal("logout left stale references or removed another login's directory choice")
	}
}

func TestChoosingSavedLoginWithMissingCredentialsKeepsItsEnvironmentForRepair(t *testing.T) {
	local := activeLogin("http://localhost:8000", "org_local")
	service := accountService(t, local)
	service.Directory = t.TempDir()
	if err := keyring.Delete(credentialService, loginAccount(reference(local))); err != nil {
		t.Fatal(err)
	}
	service.ChooseOrganization = func(context.Context, []LoginReference) (LoginReference, error) {
		return reference(local), nil
	}
	canceled := problem.New("login_canceled", "Canceled.", 3)
	service.RequestLogin = func(_ context.Context, options LoginOptions) (LoginSummary, error) {
		if options.APIOrigin != local.APIOrigin {
			t.Fatalf("repair switched away from the chosen local environment: %s", options.APIOrigin)
		}
		return LoginSummary{}, canceled
	}
	err := service.UseLogin(context.Background(), LoginTarget{}, nil, func(Login) error {
		t.Fatal("operation ran without credentials")
		return nil
	})
	if err != canceled {
		t.Fatalf("repair did not offer sign-in: %v", err)
	}
}
