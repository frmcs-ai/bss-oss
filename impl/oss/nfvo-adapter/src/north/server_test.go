package north

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/argo"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/k8s"
)

// --- fakes -----------------------------------------------------------

// fakeK8s implements K8sClient against in-memory workloads.
type fakeK8s struct {
	deployments  map[string][]k8s.Workload // ns -> workloads
	statefulsets map[string][]k8s.Workload
	scaleCalls   []string // "ns/kind/name=replicas"
	failList     bool
}

func (f *fakeK8s) pool(kind string) map[string][]k8s.Workload {
	if kind == "StatefulSet" {
		return f.statefulsets
	}
	return f.deployments
}

func (f *fakeK8s) List(_ context.Context, ns, kind, _ string) ([]k8s.Workload, error) {
	if f.failList {
		return nil, &k8s.APIError{Status: http.StatusForbidden, Body: "denied"}
	}
	return f.pool(kind)[ns], nil
}

func (f *fakeK8s) Get(_ context.Context, ns, kind, name string) (*k8s.Workload, error) {
	for i := range f.pool(kind)[ns] {
		if f.pool(kind)[ns][i].Metadata.Name == name {
			w := f.pool(kind)[ns][i]
			return &w, nil
		}
	}
	return nil, &k8s.APIError{Status: http.StatusNotFound, Body: "not found"}
}

func (f *fakeK8s) Scale(_ context.Context, ns, kind, name string, replicas int) error {
	f.scaleCalls = append(f.scaleCalls, ns+"/"+kind+"/"+name+"="+itoa(replicas))
	return nil
}

// fakeArgo implements ArgoClient.
type fakeArgo struct {
	enabled  bool
	apps     map[string]*argo.Application
	unreach  bool
	syncs    []string
	rollacks []string
}

func (f *fakeArgo) Enabled() bool { return f.enabled }

func (f *fakeArgo) GetApplication(_ context.Context, name string) (*argo.Application, error) {
	if f.unreach {
		return nil, &argo.APIError{Status: http.StatusBadGateway, Body: "unreachable"}
	}
	if a, ok := f.apps[name]; ok {
		return a, nil
	}
	return nil, &argo.APIError{Status: http.StatusNotFound, Body: "no app"}
}

func (f *fakeArgo) Sync(_ context.Context, name string) error {
	f.syncs = append(f.syncs, name)
	return nil
}

func (f *fakeArgo) Rollback(_ context.Context, name string, rev int) error {
	f.rollacks = append(f.rollacks, name+"="+itoa(rev))
	return nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func mkWL(name string, desired, ready, updated, avail int32, labels map[string]string) k8s.Workload {
	var w k8s.Workload
	w.Metadata.Name = name
	w.Metadata.Generation = 4
	w.Metadata.Labels = labels
	r := desired
	w.Spec.Replicas = &r
	w.Spec.Template.Spec.Containers = []struct {
		Image string `json:"image"`
	}{{Image: name + ":v2"}}
	w.Status.ReadyReplicas = ready
	w.Status.UpdatedReplicas = updated
	w.Status.AvailableReplicas = avail
	return w
}

func newTest(t *testing.T, kube *fakeK8s, ar *fakeArgo) *httptest.Server {
	t.Helper()
	em := events.New("", "nfvo-adapter", time.Second, nil)
	srv := NewServer(Config{
		Namespaces:      []string{"5gc"},
		NFLabelSelector: "mmt.studio/nf",
		NFTypeLabel:     "app",
	}, kube, ar, em)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

const base = "/nfvo/v1"

// --- tests -----------------------------------------------------------

func TestListComposesNFs(t *testing.T) {
	kube := &fakeK8s{
		deployments: map[string][]k8s.Workload{"5gc": {
			mkWL("amf", 3, 3, 3, 3, map[string]string{"app": "amf", "argocd.argoproj.io/instance": "amf-app"}),
		}},
		statefulsets: map[string][]k8s.Workload{"5gc": {
			mkWL("udr", 2, 1, 2, 1, map[string]string{"app": "udr"}),
		}},
	}
	ar := &fakeArgo{enabled: true, apps: map[string]*argo.Application{
		"amf-app": mkApp("Synced", "Healthy"),
		"udr":     mkApp("OutOfSync", "Progressing"),
	}}
	ts := newTest(t, kube, ar)

	resp, err := http.Get(ts.URL + base + "/nfs")
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		NFs []NF `json:"nfs"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()

	if len(out.NFs) != 2 {
		t.Fatalf("want 2 NFs, got %d: %+v", len(out.NFs), out.NFs)
	}
	// Sorted by id: "5gc/amf" then "5gc/udr".
	amf := out.NFs[0]
	if amf.ID != "5gc/amf" || amf.Kind != "Deployment" || amf.Desired != 3 || amf.Ready != 3 {
		t.Fatalf("amf wrong: %+v", amf)
	}
	if amf.NFType != "amf" || amf.Image != "amf:v2" || amf.Generation != 4 {
		t.Fatalf("amf meta wrong: %+v", amf)
	}
	if amf.ArgoApp != "amf-app" || amf.SyncStatus != "Synced" || amf.HealthStatus != "Healthy" {
		t.Fatalf("amf argo wrong: %+v", amf)
	}
	udr := out.NFs[1]
	if udr.Kind != "StatefulSet" || udr.ArgoApp != "udr" || udr.SyncStatus != "OutOfSync" || udr.HealthStatus != "Progressing" {
		t.Fatalf("udr wrong: %+v", udr)
	}
}

func TestListArgoUnreachableDegrades(t *testing.T) {
	kube := &fakeK8s{deployments: map[string][]k8s.Workload{"5gc": {
		mkWL("smf", 1, 1, 1, 1, map[string]string{"app": "smf"}),
	}}}
	ar := &fakeArgo{enabled: true, unreach: true}
	ts := newTest(t, kube, ar)

	resp, err := http.Get(ts.URL + base + "/nfs")
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		NFs []NF `json:"nfs"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(out.NFs) != 1 {
		t.Fatalf("status=%d nfs=%d (must not crash)", resp.StatusCode, len(out.NFs))
	}
	if out.NFs[0].SyncStatus != "Unknown" || out.NFs[0].HealthStatus != "Unknown" {
		t.Fatalf("want Unknown/Unknown on unreachable argo, got %+v", out.NFs[0])
	}
}

func TestListArgoDisabledIsUnknown(t *testing.T) {
	kube := &fakeK8s{deployments: map[string][]k8s.Workload{"5gc": {
		mkWL("smf", 1, 1, 1, 1, map[string]string{"app": "smf"}),
	}}}
	ts := newTest(t, kube, &fakeArgo{enabled: false})
	resp, _ := http.Get(ts.URL + base + "/nfs")
	var out struct {
		NFs []NF `json:"nfs"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out.NFs[0].SyncStatus != "Unknown" {
		t.Fatalf("disabled argo must be Unknown: %+v", out.NFs[0])
	}
}

func TestGetNFSingle(t *testing.T) {
	kube := &fakeK8s{statefulsets: map[string][]k8s.Workload{"5gc": {
		mkWL("udm", 2, 2, 2, 2, map[string]string{"app": "udm"}),
	}}}
	ts := newTest(t, kube, &fakeArgo{enabled: false})

	resp, _ := http.Get(ts.URL + base + "/nfs/5gc/udm")
	var nf NF
	_ = json.NewDecoder(resp.Body).Decode(&nf)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || nf.Name != "udm" || nf.Kind != "StatefulSet" {
		t.Fatalf("get single wrong: %d %+v", resp.StatusCode, nf)
	}
}

func TestGetNFNotFound(t *testing.T) {
	ts := newTest(t, &fakeK8s{}, &fakeArgo{})
	resp, _ := http.Get(ts.URL + base + "/nfs/5gc/ghost")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

func TestScaleNF(t *testing.T) {
	kube := &fakeK8s{deployments: map[string][]k8s.Workload{"5gc": {
		mkWL("amf", 3, 3, 3, 3, map[string]string{"app": "amf"}),
	}}}
	ts := newTest(t, kube, &fakeArgo{})

	resp, err := http.Post(ts.URL+base+"/nfs/5gc/amf/scale", "application/json",
		bytes.NewReader([]byte(`{"replicas":5,"reason":"peak load"}`)))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("scale resp: %d %s", resp.StatusCode, body)
	}
	if len(kube.scaleCalls) != 1 || kube.scaleCalls[0] != "5gc/Deployment/amf=5" {
		t.Fatalf("scale calls = %v", kube.scaleCalls)
	}
}

func TestScaleNFRejectsNegative(t *testing.T) {
	kube := &fakeK8s{deployments: map[string][]k8s.Workload{"5gc": {
		mkWL("amf", 3, 3, 3, 3, map[string]string{"app": "amf"}),
	}}}
	ts := newTest(t, kube, &fakeArgo{})
	resp, _ := http.Post(ts.URL+base+"/nfs/5gc/amf/scale", "application/json",
		bytes.NewReader([]byte(`{"replicas":-1}`)))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestScaleNFUnknownWorkload(t *testing.T) {
	ts := newTest(t, &fakeK8s{}, &fakeArgo{})
	resp, _ := http.Post(ts.URL+base+"/nfs/5gc/ghost/scale", "application/json",
		bytes.NewReader([]byte(`{"replicas":2}`)))
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

func TestSyncApp(t *testing.T) {
	ar := &fakeArgo{enabled: true}
	ts := newTest(t, &fakeK8s{}, ar)
	resp, _ := http.Post(ts.URL+base+"/apps/amf-app/sync", "application/json",
		bytes.NewReader([]byte(`{"reason":"redeploy"}`)))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sync status = %d", resp.StatusCode)
	}
	if len(ar.syncs) != 1 || ar.syncs[0] != "amf-app" {
		t.Fatalf("syncs = %v", ar.syncs)
	}
}

func TestSyncAppDisabled(t *testing.T) {
	ts := newTest(t, &fakeK8s{}, &fakeArgo{enabled: false})
	resp, _ := http.Post(ts.URL+base+"/apps/amf-app/sync", "application/json",
		bytes.NewReader([]byte(`{}`)))
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
}

func TestRollbackApp(t *testing.T) {
	ar := &fakeArgo{enabled: true}
	ts := newTest(t, &fakeK8s{}, ar)
	resp, _ := http.Post(ts.URL+base+"/apps/amf-app/rollback", "application/json",
		bytes.NewReader([]byte(`{"revision":9,"reason":"bad rollout"}`)))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rollback status = %d", resp.StatusCode)
	}
	if len(ar.rollacks) != 1 || ar.rollacks[0] != "amf-app=9" {
		t.Fatalf("rollbacks = %v", ar.rollacks)
	}
}

func TestListPropagatesK8sError(t *testing.T) {
	ts := newTest(t, &fakeK8s{failList: true}, &fakeArgo{})
	resp, _ := http.Get(ts.URL + base + "/nfs")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (propagated)", resp.StatusCode)
	}
}

func mkApp(sync, health string) *argo.Application {
	var a argo.Application
	a.Status.Sync.Status = sync
	a.Status.Health.Status = health
	return &a
}
