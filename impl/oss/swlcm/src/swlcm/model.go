// Package swlcm owns the BSS/OSS software-release authority.  It deliberately
// models a release as an immutable, signed compatibility set.  Execution is
// delegated to a registered domain executor (SMO for RAN, GitOps for cloud).
// No request surface accepts shell commands, host paths, or ad-hoc images.
package swlcm

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	ReleaseManifestSchema = "mmt.release-manifest/v1"
	DeploymentPlanSchema  = "mmt.deployment-plan/v1"
	ExecutionSchema       = "mmt.deployment-execution/v1"
	InventorySchema       = "mmt.software-inventory/v1"
)

var (
	idPattern       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
	operatorPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._@+-]{0,254}$`)
	digestPattern   = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	gnbIDPattern    = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
)

type EvidenceRef struct {
	URI    string `json:"uri"`
	SHA256 string `json:"sha256"`
}

type SignatureRef struct {
	Kind   string `json:"kind"` // cosign-bundle or cms-detached
	URI    string `json:"uri"`
	SHA256 string `json:"sha256"`
}

type SpecEvidence struct {
	Document string `json:"document"`
	Version  string `json:"version"`
	RepoPath string `json:"repoPath"`
	SHA256   string `json:"sha256"`
}

type Artifact struct {
	Name           string       `json:"name"`
	Role           string       `json:"role"` // cu-cp, cu-up, du, l1, ric, smo, oss
	Kind           string       `json:"kind"` // oci or archive
	URI            string       `json:"uri"`
	Digest         string       `json:"digest"`
	Signature      SignatureRef `json:"signature"`
	SBOM           EvidenceRef  `json:"sbom"`
	Provenance     EvidenceRef  `json:"provenance"`
	ConfigSchema   string       `json:"configSchema"`
	StateSchema    string       `json:"stateSchema"`
	SourceCommit   string       `json:"sourceCommit"`
	PatchSetSHA256 string       `json:"patchSetSHA256"`
}

type ReleaseManifest struct {
	SchemaVersion string         `json:"schemaVersion"`
	ID            string         `json:"id"`
	Version       string         `json:"version"`
	Product       string         `json:"product"`
	CreatedAt     string         `json:"createdAt"`
	CreatedBy     string         `json:"createdBy"`
	Artifacts     []Artifact     `json:"artifacts"`
	Specs         []SpecEvidence `json:"specs"`
	Notes         string         `json:"notes,omitempty"`
}

func (m ReleaseManifest) Validate() error {
	if m.SchemaVersion != ReleaseManifestSchema {
		return fmt.Errorf("schemaVersion must be %q", ReleaseManifestSchema)
	}
	if !idPattern.MatchString(m.ID) || !idPattern.MatchString(m.Version) || !idPattern.MatchString(m.Product) {
		return errors.New("id, version and product must be canonical identifiers")
	}
	if strings.TrimSpace(m.CreatedBy) == "" {
		return errors.New("createdBy is required")
	}
	if _, err := time.Parse(time.RFC3339, m.CreatedAt); err != nil {
		return errors.New("createdAt must be RFC3339")
	}
	if len(m.Artifacts) == 0 || len(m.Specs) == 0 {
		return errors.New("artifacts and local specification evidence are required")
	}
	seen := map[string]bool{}
	for i, artifact := range m.Artifacts {
		if err := artifact.Validate(); err != nil {
			return fmt.Errorf("artifacts[%d]: %w", i, err)
		}
		if seen[artifact.Name] {
			return fmt.Errorf("duplicate artifact name %q", artifact.Name)
		}
		seen[artifact.Name] = true
	}
	for i, spec := range m.Specs {
		if strings.TrimSpace(spec.Document) == "" || strings.TrimSpace(spec.Version) == "" ||
			!strings.HasPrefix(spec.RepoPath, "specs/") || path.Clean(spec.RepoPath) != spec.RepoPath ||
			strings.Contains(spec.RepoPath, "\\") || !digestPattern.MatchString(spec.SHA256) {
			return fmt.Errorf("specs[%d] must identify a checked-in specs/ path and pinned SHA-256", i)
		}
	}
	return nil
}

func (a Artifact) Validate() error {
	if !idPattern.MatchString(a.Name) || !idPattern.MatchString(a.Role) {
		return errors.New("name and role must be canonical identifiers")
	}
	if a.Kind != "oci" && a.Kind != "archive" {
		return errors.New("kind must be oci or archive")
	}
	if !digestPattern.MatchString(a.Digest) {
		return errors.New("digest must be sha256 followed by 64 lowercase hex characters")
	}
	parsed, err := url.Parse(a.URI)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("uri must be an absolute artifact URI")
	}
	if a.Kind == "oci" {
		if parsed.Scheme != "oci" || !strings.HasSuffix(a.URI, "@"+a.Digest) {
			return errors.New("oci artifact URI must use oci:// and end in its immutable digest")
		}
	} else if parsed.Scheme != "https" && parsed.Scheme != "s3" {
		return errors.New("archive artifact URI must use https:// or s3://")
	}
	if a.Signature.Kind != "cosign-bundle" && a.Signature.Kind != "cms-detached" {
		return errors.New("signature kind must be cosign-bundle or cms-detached")
	}
	if err := validateEvidence(a.Signature.URI, a.Signature.SHA256); err != nil {
		return fmt.Errorf("signature: %w", err)
	}
	if err := validateEvidence(a.SBOM.URI, a.SBOM.SHA256); err != nil {
		return fmt.Errorf("sbom: %w", err)
	}
	if err := validateEvidence(a.Provenance.URI, a.Provenance.SHA256); err != nil {
		return fmt.Errorf("provenance: %w", err)
	}
	if !idPattern.MatchString(a.ConfigSchema) || !idPattern.MatchString(a.StateSchema) ||
		strings.TrimSpace(a.SourceCommit) == "" || !digestPattern.MatchString(a.PatchSetSHA256) {
		return errors.New("config/state schema, source commit and patch-set digest are required")
	}
	return nil
}

func validateEvidence(rawURI, digest string) error {
	parsed, err := url.Parse(rawURI)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Scheme != "https" && parsed.Scheme != "s3" && parsed.Scheme != "oci") {
		return errors.New("URI must use https://, s3:// or oci://")
	}
	if !digestPattern.MatchString(digest) {
		return errors.New("SHA256 must be pinned")
	}
	return nil
}

type Target struct {
	Kind     string   `json:"kind"` // gnb or application
	DomainID string   `json:"domainId"`
	IDs      []string `json:"ids"`
}

type MaintenanceWindow struct {
	NotBefore string `json:"notBefore"`
	NotAfter  string `json:"notAfter"`
}

type RolloutPolicy struct {
	CanaryCount int  `json:"canaryCount"`
	WaveSize    int  `json:"waveSize"`
	MaxParallel int  `json:"maxParallel"`
	AutoPromote bool `json:"autoPromote"`
}

type GatePolicy struct {
	RequirePreflight bool     `json:"requirePreflight"`
	RequireSnapshot  bool     `json:"requireSnapshot"`
	Interfaces       []string `json:"interfaces"`
	RequireOneUE     bool     `json:"requireOneUE"`
	SoakSeconds      int      `json:"soakSeconds"`
	MaxErrorRate     float64  `json:"maxErrorRate"`
	MaxActiveFaults  int      `json:"maxActiveFaults"`
}

type RollbackPolicy struct {
	OnGateFailure   bool `json:"onGateFailure"`
	RestoreSnapshot bool `json:"restoreSnapshot"`
	DeadlineSeconds int  `json:"deadlineSeconds"`
}

type Approval struct {
	ApprovedBy string `json:"approvedBy"`
	ApprovedAt string `json:"approvedAt"`
	Reason     string `json:"reason"`
}

type DeploymentPlan struct {
	SchemaVersion string            `json:"schemaVersion"`
	ID            string            `json:"id"`
	ManifestID    string            `json:"manifestId"`
	ExecutorID    string            `json:"executorId"`
	Targets       []Target          `json:"targets"`
	Window        MaintenanceWindow `json:"window"`
	Rollout       RolloutPolicy     `json:"rollout"`
	Gates         GatePolicy        `json:"gates"`
	Rollback      RollbackPolicy    `json:"rollback"`
	ChangeRef     string            `json:"changeRef"`
	CreatedBy     string            `json:"createdBy"`
	CreatedAt     string            `json:"createdAt"`
	Approval      *Approval         `json:"approval,omitempty"`
}

func (p DeploymentPlan) Validate() error {
	if p.SchemaVersion != DeploymentPlanSchema || !idPattern.MatchString(p.ID) ||
		!idPattern.MatchString(p.ManifestID) || !idPattern.MatchString(p.ExecutorID) {
		return errors.New("invalid deployment-plan identity or schema")
	}
	if strings.TrimSpace(p.CreatedBy) == "" || strings.TrimSpace(p.ChangeRef) == "" {
		return errors.New("createdBy and changeRef are required")
	}
	created, err := time.Parse(time.RFC3339, p.CreatedAt)
	if err != nil || created.IsZero() {
		return errors.New("createdAt must be RFC3339")
	}
	start, err := time.Parse(time.RFC3339, p.Window.NotBefore)
	if err != nil {
		return errors.New("window.notBefore must be RFC3339")
	}
	end, err := time.Parse(time.RFC3339, p.Window.NotAfter)
	if err != nil || !end.After(start) {
		return errors.New("window.notAfter must be RFC3339 and later than notBefore")
	}
	if len(p.Targets) == 0 {
		return errors.New("at least one explicit target is required")
	}
	for i, target := range p.Targets {
		if err := target.Validate(); err != nil {
			return fmt.Errorf("targets[%d]: %w", i, err)
		}
	}
	if p.Rollout.CanaryCount <= 0 || p.Rollout.WaveSize <= 0 || p.Rollout.MaxParallel <= 0 {
		return errors.New("canaryCount, waveSize and maxParallel must be positive")
	}
	if !p.Gates.RequirePreflight || !p.Gates.RequireSnapshot || len(p.Gates.Interfaces) == 0 ||
		p.Gates.SoakSeconds <= 0 || p.Gates.MaxErrorRate < 0 || p.Gates.MaxErrorRate > 1 || p.Gates.MaxActiveFaults < 0 {
		return errors.New("preflight, snapshot, interface gates, positive soak and valid fault/error thresholds are required")
	}
	if !p.Rollback.OnGateFailure || p.Rollback.DeadlineSeconds <= 0 {
		return errors.New("rollback on gate failure and a positive deadline are required")
	}
	return nil
}

func (t Target) Validate() error {
	if (t.Kind != "gnb" && t.Kind != "application") || !idPattern.MatchString(t.DomainID) || len(t.IDs) == 0 {
		return errors.New("kind, domainId and explicit ids are required")
	}
	seen := map[string]bool{}
	for _, id := range t.IDs {
		valid := idPattern.MatchString(id)
		if t.Kind == "gnb" {
			valid = gnbIDPattern.MatchString(id)
		}
		if !valid || seen[id] {
			return errors.New("target ids must be unique canonical identifiers")
		}
		seen[id] = true
	}
	return nil
}

func (p DeploymentPlan) TargetKeys() []string {
	keys := []string{}
	for _, target := range p.Targets {
		for _, id := range target.IDs {
			keys = append(keys, target.Kind+":"+target.DomainID+":"+id)
		}
	}
	sort.Strings(keys)
	return keys
}

type ExecutionEvent struct {
	At      string `json:"at"`
	State   string `json:"state"`
	Target  string `json:"target,omitempty"`
	Message string `json:"message"`
}

type DeploymentExecution struct {
	SchemaVersion string           `json:"schemaVersion"`
	ID            string           `json:"id"`
	PlanID        string           `json:"planId"`
	ManifestID    string           `json:"manifestId"`
	ExecutorID    string           `json:"executorId"`
	ExternalRef   string           `json:"externalRef,omitempty"`
	State         string           `json:"state"`
	CreatedAt     string           `json:"createdAt"`
	UpdatedAt     string           `json:"updatedAt"`
	Events        []ExecutionEvent `json:"events"`
}

type InstalledComponent struct {
	Role    string `json:"role"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

type SoftwareInventoryItem struct {
	Kind               string               `json:"kind"`
	DomainID           string               `json:"domainId"`
	ID                 string               `json:"id"`
	DesiredManifestID  string               `json:"desiredManifestId"`
	ObservedManifestID string               `json:"observedManifestId"`
	Health             string               `json:"health"`
	Drift              bool                 `json:"drift"`
	LastObservedAt     string               `json:"lastObservedAt"`
	Components         []InstalledComponent `json:"components"`
}

func (item SoftwareInventoryItem) Validate() error {
	if err := (Target{Kind: item.Kind, DomainID: item.DomainID, IDs: []string{item.ID}}).Validate(); err != nil {
		return err
	}
	if item.DesiredManifestID != "" && !idPattern.MatchString(item.DesiredManifestID) {
		return errors.New("invalid desired manifest identity")
	}
	if item.ObservedManifestID != "" && !idPattern.MatchString(item.ObservedManifestID) {
		return errors.New("invalid observed manifest identity")
	}
	if item.Health != "HEALTHY" && item.Health != "DEGRADED" && item.Health != "UNKNOWN" {
		return errors.New("unsupported inventory health")
	}
	if _, err := time.Parse(time.RFC3339, item.LastObservedAt); err != nil {
		return errors.New("lastObservedAt must be RFC3339")
	}
	if item.Components == nil {
		return errors.New("components must be present")
	}
	for _, component := range item.Components {
		if !idPattern.MatchString(component.Role) || !idPattern.MatchString(component.Version) || !digestPattern.MatchString(component.Digest) {
			return errors.New("installed component is incomplete or unpinned")
		}
	}
	if item.Drift != (item.DesiredManifestID != item.ObservedManifestID) {
		return errors.New("drift must equal the desired/observed manifest difference")
	}
	return nil
}

func terminalExecution(state string) bool {
	return state == "COMPLETED" || state == "ROLLED_BACK" || state == "FAILED" || state == "ABORTED"
}
