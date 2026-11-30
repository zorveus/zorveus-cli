package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"github.com/zorveus/zorveus-cli/internal/api"
	"github.com/zorveus/zorveus-cli/internal/auth"
)

func TestMCPUsesItsProjectDirectoryWithoutInheritingCallerLogin(t *testing.T) {
	var requests atomic.Int32
	backend := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		_, _ = writer.Write([]byte(`{"user":{"user_id":"user_a","email":"user@example.test"},"session":{"authenticated":true,"expires_at":"2099-01-01T00:00:00Z"}}`))
	}))
	defer backend.Close()
	connected, _ := filepath.EvalSymlinks(t.TempDir())
	other := t.TempDir()
	login := auth.Login{APIOrigin: backend.URL, ClientID: api.ClientID, Organization: "org_a", AccessToken: "saved-access", ExpiresAt: time.Now().Add(time.Hour)}
	selected := auth.LoginReference{APIOrigin: login.APIOrigin, Organization: login.Organization}
	keyring.MockInit()
	store := auth.CredentialStore{Directory: t.TempDir()}
	if err := store.Write(auth.SavedLogins{Version: 1, Logins: []auth.Login{login}, Default: selected, Directories: map[string]auth.LoginReference{connected: selected}}); err != nil {
		t.Fatal(err)
	}
	service := &auth.Service{API: api.NewClient(), Store: store, Directory: connected, Now: time.Now,
		Lock: func(context.Context) (func(), error) { return func() {}, nil }}
	newSession := connect(t, Options{Directory: other, Auth: service})
	requireError(t, call(t, newSession, "zorveus_whoami", map[string]any{}), "organization_required")
	if requests.Load() != 0 || service.Directory != connected {
		t.Fatal("server inherited the caller's directory or changed its service")
	}
	connectedSession := connect(t, Options{Directory: connected, Auth: service})
	if result := call(t, connectedSession, "zorveus_whoami", map[string]any{}); result.IsError || requests.Load() != 1 {
		t.Fatalf("connected MCP directory lost its login: %+v", result)
	}
}
