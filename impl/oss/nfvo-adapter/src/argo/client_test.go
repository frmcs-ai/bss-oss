package argo

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeArgo(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return New(Config{Enabled: true, APIServer: ts.URL, Token: "argo-token"})
}

func TestGetApplication(t *testing.T) {
	var gotPath, gotAuth string
	c := fakeArgo(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var app Application
		app.Metadata.Name = "amf"
		app.Status.Sync.Status = "Synced"
		app.Status.Health.Status = "Healthy"
		_ = json.NewEncoder(w).Encode(app)
	})
	app, err := c.GetApplication(context.Background(), "amf")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v1/applications/amf" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer argo-token" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if app.Status.Sync.Status != "Synced" || app.Status.Health.Status != "Healthy" {
		t.Fatalf("app = %+v", app)
	}
}

func TestSyncPostsEmptyBody(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	c := fakeArgo(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = strings.TrimSpace(string(b))
		w.WriteHeader(http.StatusOK)
	})
	if err := c.Sync(context.Background(), "amf"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/v1/applications/amf/sync" {
		t.Fatalf("method=%q path=%q", gotMethod, gotPath)
	}
	if gotBody != `{}` {
		t.Fatalf("body = %q", gotBody)
	}
}

func TestRollbackPostsRevision(t *testing.T) {
	var gotPath, gotBody string
	c := fakeArgo(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = strings.TrimSpace(string(b))
		w.WriteHeader(http.StatusOK)
	})
	if err := c.Rollback(context.Background(), "amf", 12); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v1/applications/amf/rollback" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotBody != `{"id":12}` {
		t.Fatalf("body = %q", gotBody)
	}
}

func TestEnabledFlag(t *testing.T) {
	if New(Config{Enabled: false}).Enabled() {
		t.Fatal("disabled client reports enabled")
	}
	if !New(Config{Enabled: true}).Enabled() {
		t.Fatal("enabled client reports disabled")
	}
}

func TestArgoErrorStatus(t *testing.T) {
	c := fakeArgo(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	err := c.Sync(context.Background(), "amf")
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("want *APIError, got %T", err)
	}
	if apiErr.Status != http.StatusForbidden {
		t.Fatalf("status = %d", apiErr.Status)
	}
}
