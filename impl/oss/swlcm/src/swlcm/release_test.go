package swlcm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func validManifest() ReleaseManifest {
	return ReleaseManifest{SchemaVersion: ReleaseManifestSchema, ID: "gnb-2026.08.1", Version: "2026.08.1", Product: "mmt-gnb",
		CreatedAt: "2026-08-29T00:00:00Z", CreatedBy: "release-engineer",
		Artifacts: []Artifact{{Name: "du", Role: "du", Kind: "oci", URI: "oci://registry.example/mmt/du@" + testDigest,
			Digest: testDigest, Signature: SignatureRef{Kind: "cosign-bundle", URI: "oci://registry.example/mmt/du.sig", SHA256: testDigest},
			SBOM:         EvidenceRef{URI: "https://evidence.example/du.spdx.json", SHA256: testDigest},
			Provenance:   EvidenceRef{URI: "https://evidence.example/du.intoto.json", SHA256: testDigest},
			ConfigSchema: "mmt.du-config.v1", StateSchema: "mmt.du-state.v1", SourceCommit: "0123456789abcdef", PatchSetSHA256: testDigest}},
		Specs: []SpecEvidence{{Document: "TS 38.401", Version: "19.0.0", RepoPath: "specs/3gpp/ts_38.401.pdf", SHA256: testDigest}}}
}

func validPlan() DeploymentPlan {
	return DeploymentPlan{SchemaVersion: DeploymentPlanSchema, ManifestID: "gnb-2026.08.1", ExecutorID: "smo-east",
		Targets:  []Target{{Kind: "gnb", DomainID: "smo-east", IDs: []string{"12347"}}},
		Window:   MaintenanceWindow{NotBefore: "2026-08-29T18:00:00Z", NotAfter: "2026-08-29T20:00:00Z"},
		Rollout:  RolloutPolicy{CanaryCount: 1, WaveSize: 1, MaxParallel: 1, AutoPromote: false},
		Gates:    GatePolicy{RequirePreflight: true, RequireSnapshot: true, Interfaces: []string{"F1", "E1", "NG", "O1"}, RequireOneUE: true, SoakSeconds: 300, MaxErrorRate: 0.01, MaxActiveFaults: 0},
		Rollback: RollbackPolicy{OnGateFailure: true, RestoreSnapshot: true, DeadlineSeconds: 600}, ChangeRef: "CHG-123", CreatedBy: "operator", CreatedAt: "2026-08-29T00:00:00Z"}
}

func newTestRepo(t *testing.T) *FileRepository {
	t.Helper()
	directory := t.TempDir()
	repo, err := NewFileRepository(filepath.Join(directory, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestManifestRequiresImmutableSignedArtifactsAndLocalSpecs(t *testing.T) {
	manifest := validManifest()
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	manifest.Artifacts[0].URI = "oci://registry.example/mmt/du:latest"
	if err := manifest.Validate(); err == nil {
		t.Fatal("mutable OCI tag accepted")
	}
	manifest = validManifest()
	manifest.Specs[0].RepoPath = "https://standards.example/38.401.pdf"
	if err := manifest.Validate(); err == nil {
		t.Fatal("non-local spec evidence accepted")
	}
}

func TestRepositoryPersistsAndManifestsAreImmutable(t *testing.T) {
	repo := newTestRepo(t)
	manifest := validManifest()
	if err := repo.PutManifest(manifest); err != nil {
		t.Fatal(err)
	}
	if err := repo.PutManifest(manifest); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate manifest error = %v", err)
	}
	reloaded, err := NewFileRepository(repo.path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.Manifest(manifest.ID)
	if err != nil || got.Artifacts[0].Digest != testDigest {
		t.Fatalf("persistent manifest = %+v err=%v", got, err)
	}
}

func TestPlanRejectsImplicitSafetyPolicy(t *testing.T) {
	plan := validPlan()
	plan.Rollout.WaveSize = 0
	if err := plan.Validate(); err == nil {
		t.Fatal("plan with omitted wave size accepted")
	}
	plan = validPlan()
	plan.Gates.RequireSnapshot = false
	if err := plan.Validate(); err == nil {
		t.Fatal("plan without snapshot gate accepted")
	}
	plan = validPlan()
	plan.Rollback.OnGateFailure = false
	if err := plan.Validate(); err == nil {
		t.Fatal("plan without fail-safe rollback accepted")
	}
}

type fakeExecutor struct{ dispatches int }

func (f *fakeExecutor) ID() string { return "smo-east" }
func (f *fakeExecutor) Validate(_ ReleaseManifest, plan DeploymentPlan) error {
	for _, target := range plan.Targets {
		if target.Kind != "gnb" {
			return errors.New("wrong target")
		}
	}
	return nil
}
func (f *fakeExecutor) Dispatch(_ context.Context, _ DispatchRequest) (ExecutorStatus, error) {
	f.dispatches++
	return ExecutorStatus{SchemaVersion: ExecutionSchema, ExternalRef: "smo-run-1", State: "VALIDATING", Events: []ExecutionEvent{}}, nil
}
func (f *fakeExecutor) Status(_ context.Context, ref string) (ExecutorStatus, error) {
	return ExecutorStatus{SchemaVersion: ExecutionSchema, ExternalRef: ref, State: "COMPLETED", Events: []ExecutionEvent{{At: time.Now().UTC().Format(time.RFC3339), State: "COMPLETED", Message: "one-UE gate passed"}}}, nil
}
func (f *fakeExecutor) Control(_ context.Context, ref, action string) (ExecutorStatus, error) {
	return ExecutorStatus{SchemaVersion: ExecutionSchema, ExternalRef: ref, State: strings.ToUpper(action), Events: []ExecutionEvent{}}, nil
}
func (f *fakeExecutor) Inventory(_ context.Context) ([]SoftwareInventoryItem, error) {
	return []SoftwareInventoryItem{{Kind: "gnb", DomainID: "smo-east", ID: "12347", DesiredManifestID: "gnb-2026.08.1", ObservedManifestID: "gnb-2026.08.1", Health: "HEALTHY", Drift: false, LastObservedAt: "2026-08-29T00:00:00Z", Components: []InstalledComponent{{Role: "du", Version: "2026.08.1", Digest: testDigest}}}}, nil
}

func TestOrchestratorRequiresApprovalAndUsesRegisteredExecutor(t *testing.T) {
	repo := newTestRepo(t)
	if err := repo.PutManifest(validManifest()); err != nil {
		t.Fatal(err)
	}
	plan, err := repo.CreatePlan(validPlan())
	if err != nil {
		t.Fatal(err)
	}
	executor := &fakeExecutor{}
	registry, _ := NewExecutorRegistry(executor)
	orchestrator, _ := NewOrchestrator(repo, registry)
	if _, err := orchestrator.Execute(context.Background(), plan.ID); err == nil {
		t.Fatal("unapproved plan executed")
	}
	if _, err := repo.ApprovePlan(plan.ID, Approval{ApprovedBy: "approver", Reason: "maintenance approved"}); err != nil {
		t.Fatal(err)
	}
	execution, err := orchestrator.Execute(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if executor.dispatches != 1 || execution.ExternalRef != "smo-run-1" {
		t.Fatalf("dispatch=%d execution=%+v", executor.dispatches, execution)
	}
	completed, err := orchestrator.Refresh(context.Background(), execution.ID)
	if err != nil || completed.State != "COMPLETED" {
		t.Fatalf("refresh=%+v err=%v", completed, err)
	}
}

func TestFourEyesApprovalRejectsPlanCreator(t *testing.T) {
	repo := newTestRepo(t)
	if err := repo.PutManifest(validManifest()); err != nil {
		t.Fatal(err)
	}
	plan, err := repo.CreatePlan(validPlan())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ApprovePlan(plan.ID, Approval{ApprovedBy: plan.CreatedBy, Reason: "self approval"}); err == nil {
		t.Fatal("plan creator was allowed to self-approve")
	}
}

func TestServerRequiresServiceCredentialAndOperatorIdentity(t *testing.T) {
	repo := newTestRepo(t)
	executor := &fakeExecutor{}
	registry, _ := NewExecutorRegistry(executor)
	orchestrator, _ := NewOrchestrator(repo, registry)
	server, err := NewServer(Config{APIToken: strings.Repeat("t", 32), MaxBodyBytes: 1 << 20}, repo, orchestrator, registry)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/lcm/releases", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d", response.Code)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/lcm/releases", nil)
	request.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 32))
	response = httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing operator status=%d", response.Code)
	}
}

func TestRepositoryStateIsPrivateFile(t *testing.T) {
	repo := newTestRepo(t)
	info, err := os.Stat(repo.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("state mode=%#o want 0600", info.Mode().Perm())
	}
	var decoded map[string]any
	body, _ := os.ReadFile(repo.path)
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
}
