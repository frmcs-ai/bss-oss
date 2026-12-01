package k8s

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeAPI returns an httptest server standing in for the K8s apps/v1 API.
func fakeAPI(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	c, err := New(Config{APIServer: ts.URL, Token: "test-token", InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestListDeployments(t *testing.T) {
	var gotPath, gotAuth, gotQuery string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotQuery = r.URL.Query().Get("labelSelector")
		_ = json.NewEncoder(w).Encode(workloadList{Items: []Workload{
			mkWorkload("amf", "5gc", 3, 3, 3, 3),
		}})
	})

	wls, err := c.List(context.Background(), "5gc", "Deployment", "mmt.studio/nf")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/apis/apps/v1/namespaces/5gc/deployments" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer test-token" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotQuery != "mmt.studio/nf" {
		t.Fatalf("labelSelector = %q", gotQuery)
	}
	if len(wls) != 1 || wls[0].Metadata.Name != "amf" || wls[0].DesiredReplicas() != 3 {
		t.Fatalf("wls = %+v", wls)
	}
	if wls[0].Image() != "amf:v1" {
		t.Fatalf("image = %q", wls[0].Image())
	}
}

func TestListStatefulSetsPath(t *testing.T) {
	var gotPath string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(workloadList{})
	})
	if _, err := c.List(context.Background(), "5gc", "StatefulSet", ""); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/apis/apps/v1/namespaces/5gc/statefulsets" {
		t.Fatalf("path = %q", gotPath)
	}
}

func TestScaleSendsMergePatch(t *testing.T) {
	var gotMethod, gotPath, gotCT, gotBody string
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	})

	if err := c.Scale(context.Background(), "5gc", "Deployment", "amf", 5); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPatch {
		t.Fatalf("method = %q", gotMethod)
	}
	if gotPath != "/apis/apps/v1/namespaces/5gc/deployments/amf/scale" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotCT != "application/merge-patch+json" {
		t.Fatalf("content-type = %q", gotCT)
	}
	if strings.TrimSpace(gotBody) != `{"spec":{"replicas":5}}` {
		t.Fatalf("body = %q", gotBody)
	}
}

func TestGetNotFoundIsAPIError(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	_, err := c.Get(context.Background(), "5gc", "Deployment", "nope")
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("want *APIError, got %T: %v", err, err)
	}
	if apiErr.Status != http.StatusNotFound {
		t.Fatalf("status = %d", apiErr.Status)
	}
}

func TestUnsupportedKind(t *testing.T) {
	c, _ := New(Config{APIServer: "http://x", Token: "t"})
	if _, err := c.List(context.Background(), "ns", "DaemonSet", ""); err == nil {
		t.Fatal("want error for unsupported kind")
	}
}

func mkWorkload(name, ns string, desired, ready, updated, avail int32) Workload {
	var w Workload
	w.Metadata.Name = name
	w.Metadata.Namespace = ns
	w.Metadata.Generation = 7
	w.Metadata.Labels = map[string]string{"app": "amf", "mmt.studio/nf": ""}
	r := desired
	w.Spec.Replicas = &r
	w.Spec.Template.Spec.Containers = []struct {
		Image string `json:"image"`
	}{{Image: name + ":v1"}}
	w.Status.ReadyReplicas = ready
	w.Status.UpdatedReplicas = updated
	w.Status.AvailableReplicas = avail
	return w
}
