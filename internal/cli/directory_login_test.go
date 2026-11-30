package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zorveus/zorveus-cli/internal/api"
	"github.com/zorveus/zorveus-cli/internal/auth"
)

func TestNewDirectoryOffersSavedLoginsButDefaultsToNewHostedSignIn(t *testing.T) {
	local := savedOrganization("org_local")
	local.OrganizationName = "Local workspace"
	local.RefreshBlocked = true
	hosted := savedOrganization("org_hosted")
	hosted.APIOrigin, hosted.DashboardOrigin = "https://api.zorveus.com", "https://app.zorveus.com"
	dependencies := organizationDependencies(t, local, hosted)
	saved, _ := dependencies.Auth.Store.Read()
	saved.Default = auth.LoginReference{APIOrigin: local.APIOrigin, Organization: local.Organization}
	if err := dependencies.Auth.Store.Write(saved); err != nil {
		t.Fatal(err)
	}
	dependencies.InputIsTerminal = true
	dependencies.Stdin = strings.NewReader("\n\n\n")
	opened, requests := 0, 0
	dependencies.OpenBrowser = func(_ context.Context, address string) error {
		opened++
		approveLoginOnDashboard(t, address, "app.zorveus.com")
		return nil
	}
	dependencies.Auth.API.HTTP.Transport = requestHandler(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.URL.Scheme+"://"+request.URL.Host != "https://api.zorveus.com" {
			t.Fatalf("new directory used another directory's environment: %s", request.URL.Host)
		}
		writer := httptest.NewRecorder()
		switch request.URL.Path {
		case "/oauth/management/token":
			_ = request.ParseForm()
			if request.Form.Get("grant_type") != "authorization_code" {
				t.Fatal("new directory renewed an existing login")
			}
			_ = json.NewEncoder(writer).Encode(api.Tokens{AccessToken: "new-access", RefreshToken: "new-refresh", TokenType: "Bearer", ExpiresIn: 300, OrgID: "org_new", Scope: defaultLoginScopes})
		case "/me":
			if request.Header.Get("Authorization") != "Bearer new-access" {
				t.Fatal("new directory reused an existing login")
			}
			_, _ = writer.WriteString(`{"user":{"user_id":"user_a","email":"user@example.test"},"session":{"authenticated":true,"expires_at":"2099-01-01T00:00:00Z"},"orgs":[{"org_id":"org_new","org_name":"New workspace"}]}`)
		default:
			t.Fatalf("unexpected request: %s", request.URL.Path)
		}
		return writer.Result(), nil
	})
	var stdout, stderr bytes.Buffer
	if code := Execute(context.Background(), []string{"whoami", "--json"}, &stdout, &stderr, dependencies); code != 0 {
		t.Fatalf("new hosted login failed: %d %s %s", code, &stdout, &stderr)
	}
	for _, label := range []string{"1. Connect a new organization (default)", "Local workspace (org_local)", local.APIOrigin, hosted.APIOrigin} {
		if !strings.Contains(stderr.String(), label) {
			t.Fatalf("picker omitted %q: %s", label, &stderr)
		}
	}
	saved, _ = dependencies.Auth.Store.Read()
	if opened != 1 || len(saved.Logins) != 3 || saved.Directories[dependencies.Auth.Directory].Organization != "org_new" {
		t.Fatal("new login did not preserve saved logins and select this directory")
	}
	dependencies.InputIsTerminal = false
	stdout.Reset()
	stderr.Reset()
	if code := Execute(context.Background(), []string{"whoami", "--non-interactive"}, &stdout, &stderr, dependencies); code != 0 || opened != 1 {
		t.Fatalf("directory did not retain its login: %d %s", code, &stderr)
	}
	before := requests
	dependencies.Auth.Directory = t.TempDir()
	stdout.Reset()
	stderr.Reset()
	if code := Execute(context.Background(), []string{"whoami", "--non-interactive", "--json"}, &stdout, &stderr, dependencies); code != 3 || !strings.Contains(stdout.String(), "organization_required") || requests != before {
		t.Fatalf("another directory inherited a login: %d %s %s", code, &stdout, &stderr)
	}
}

func TestSavedLoginChoiceIsRememberedOnlyForItsDirectory(t *testing.T) {
	local, hosted := savedOrganization("org_local"), savedOrganization("org_hosted")
	hosted.APIOrigin = "https://api.zorveus.com"
	dependencies := organizationDependencies(t, local, hosted)
	dependencies.InputIsTerminal = true
	used := ""
	dependencies.Auth.API.HTTP.Transport = requestHandler(func(request *http.Request) (*http.Response, error) {
		used = strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
		writer := httptest.NewRecorder()
		_, _ = writer.WriteString(`{"user":{"user_id":"user_a","email":"user@example.test"},"session":{"authenticated":true,"expires_at":"2099-01-01T00:00:00Z"}}`)
		return writer.Result(), nil
	})
	first := dependencies.Auth.Directory
	second, _ := filepath.EvalSymlinks(t.TempDir())
	for _, test := range []struct{ directory, input, token string }{
		{first, "2\n", local.AccessToken},
		{second, "3\n", hosted.AccessToken},
		{first, "", local.AccessToken},
		{second, "", hosted.AccessToken},
	} {
		dependencies.Auth.Directory = test.directory
		dependencies.Stdin = strings.NewReader(test.input)
		var stdout, stderr bytes.Buffer
		if code := Execute(context.Background(), []string{"whoami"}, &stdout, &stderr, dependencies); code != 0 || used != test.token {
			t.Fatalf("wrong directory login: %d token=%s %s %s", code, used, &stdout, &stderr)
		}
		if test.input == "" && strings.Contains(stderr.String(), "Choose a login") {
			t.Fatal("connected directory was asked to choose again")
		}
	}
	saved, _ := dependencies.Auth.Store.Read()
	if saved.Directories[first].Organization != local.Organization || saved.Directories[second].Organization != hosted.Organization {
		t.Fatal("one directory's choice replaced another's")
	}
}
