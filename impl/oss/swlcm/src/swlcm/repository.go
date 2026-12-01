package swlcm

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type Repository interface {
	PutManifest(ReleaseManifest) error
	Manifest(string) (ReleaseManifest, error)
	Manifests() []ReleaseManifest
	CreatePlan(DeploymentPlan) (DeploymentPlan, error)
	Plan(string) (DeploymentPlan, error)
	Plans() []DeploymentPlan
	ApprovePlan(string, Approval) (DeploymentPlan, error)
	CreateExecution(DeploymentPlan) (DeploymentExecution, error)
	UpdateExecution(DeploymentExecution) error
	Execution(string) (DeploymentExecution, error)
	ActiveExecutionForPlan(string) (DeploymentExecution, bool)
	Executions() []DeploymentExecution
}

type repositoryState struct {
	SchemaVersion string                         `json:"schemaVersion"`
	Manifests     map[string]ReleaseManifest     `json:"manifests"`
	Plans         map[string]DeploymentPlan      `json:"plans"`
	Executions    map[string]DeploymentExecution `json:"executions"`
}

// FileRepository is the durable single-writer repository used by SwLCM.  Each
// transaction writes, fsyncs, and atomically renames a complete state snapshot.
// The deployment chart mounts the containing directory on persistent storage.
// Repository is an interface boundary so an HA PostgreSQL implementation can
// replace this store without changing the domain or HTTP contracts.
type FileRepository struct {
	mu   sync.RWMutex
	path string
	now  func() time.Time
	data repositoryState
}

func NewFileRepository(path string) (*FileRepository, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("SWLCM state file must be an absolute path")
	}
	directory := filepath.Dir(path)
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("SWLCM state directory must be an existing non-symbolic-link directory")
	}
	repo := &FileRepository{path: path, now: time.Now, data: repositoryState{
		SchemaVersion: "mmt.swlcm-repository/v1",
		Manifests:     map[string]ReleaseManifest{}, Plans: map[string]DeploymentPlan{},
		Executions: map[string]DeploymentExecution{},
	}}
	if err := repo.load(); err != nil {
		return nil, err
	}
	return repo, nil
}

func (r *FileRepository) load() error {
	info, err := os.Lstat(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return r.persistLocked()
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("SWLCM state file must be a regular non-symbolic-link file")
	}
	body, err := os.ReadFile(r.path)
	if err != nil {
		return err
	}
	var state repositoryState
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&state); err != nil {
		return fmt.Errorf("decode SWLCM state: %w", err)
	}
	if state.SchemaVersion != "mmt.swlcm-repository/v1" || state.Manifests == nil || state.Plans == nil || state.Executions == nil {
		return errors.New("SWLCM state has an unsupported or incomplete schema")
	}
	r.data = state
	return nil
}

func (r *FileRepository) persistLocked() error {
	body, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	directory := filepath.Dir(r.path)
	temporary, err := os.CreateTemp(directory, ".swlcm-state-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(body); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, r.path)
}

func (r *FileRepository) PutManifest(manifest ReleaseManifest) error {
	if err := manifest.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.data.Manifests[manifest.ID]; exists {
		return fmt.Errorf("%w: release manifest %s is immutable and already exists", ErrConflict, manifest.ID)
	}
	r.data.Manifests[manifest.ID] = manifest
	if err := r.persistLocked(); err != nil {
		delete(r.data.Manifests, manifest.ID)
		return err
	}
	return nil
}

func (r *FileRepository) Manifest(id string) (ReleaseManifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	value, ok := r.data.Manifests[id]
	if !ok {
		return ReleaseManifest{}, ErrNotFound
	}
	return value, nil
}

func (r *FileRepository) Manifests() []ReleaseManifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]ReleaseManifest, 0, len(r.data.Manifests))
	for _, item := range r.data.Manifests {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return items
}

func (r *FileRepository) CreatePlan(plan DeploymentPlan) (DeploymentPlan, error) {
	if plan.ID == "" {
		plan.ID = newID("plan")
	}
	if plan.CreatedAt == "" {
		plan.CreatedAt = r.now().UTC().Format(time.RFC3339)
	}
	if err := plan.Validate(); err != nil {
		return DeploymentPlan{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.data.Manifests[plan.ManifestID]; !ok {
		return DeploymentPlan{}, fmt.Errorf("%w: release manifest %s", ErrNotFound, plan.ManifestID)
	}
	if _, ok := r.data.Plans[plan.ID]; ok {
		return DeploymentPlan{}, fmt.Errorf("%w: deployment plan %s", ErrConflict, plan.ID)
	}
	for _, existing := range r.data.Plans {
		if existing.Approval == nil {
			continue
		}
		if overlaps(plan.TargetKeys(), existing.TargetKeys()) {
			for _, execution := range r.data.Executions {
				if execution.PlanID == existing.ID && !terminalExecution(execution.State) {
					return DeploymentPlan{}, fmt.Errorf("%w: target has an active deployment execution", ErrConflict)
				}
			}
		}
	}
	r.data.Plans[plan.ID] = plan
	if err := r.persistLocked(); err != nil {
		delete(r.data.Plans, plan.ID)
		return DeploymentPlan{}, err
	}
	return plan, nil
}

func overlaps(a, b []string) bool {
	set := map[string]bool{}
	for _, value := range a {
		set[value] = true
	}
	for _, value := range b {
		if set[value] {
			return true
		}
	}
	return false
}

func (r *FileRepository) Plan(id string) (DeploymentPlan, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	value, ok := r.data.Plans[id]
	if !ok {
		return DeploymentPlan{}, ErrNotFound
	}
	return value, nil
}

func (r *FileRepository) Plans() []DeploymentPlan {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]DeploymentPlan, 0, len(r.data.Plans))
	for _, item := range r.data.Plans {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return items
}

func (r *FileRepository) ApprovePlan(id string, approval Approval) (DeploymentPlan, error) {
	if stringsTrim(approval.ApprovedBy) == "" || stringsTrim(approval.Reason) == "" {
		return DeploymentPlan{}, errors.New("approvedBy and reason are required")
	}
	if approval.ApprovedAt == "" {
		approval.ApprovedAt = r.now().UTC().Format(time.RFC3339)
	}
	if _, err := time.Parse(time.RFC3339, approval.ApprovedAt); err != nil {
		return DeploymentPlan{}, errors.New("approvedAt must be RFC3339")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	plan, ok := r.data.Plans[id]
	if !ok {
		return DeploymentPlan{}, ErrNotFound
	}
	if plan.Approval != nil {
		return DeploymentPlan{}, fmt.Errorf("%w: plan is already approved and immutable", ErrConflict)
	}
	if plan.CreatedBy == approval.ApprovedBy {
		return DeploymentPlan{}, errors.New("four-eyes approval requires an operator other than the plan creator")
	}
	plan.Approval = &approval
	r.data.Plans[id] = plan
	if err := r.persistLocked(); err != nil {
		return DeploymentPlan{}, err
	}
	return plan, nil
}

func stringsTrim(value string) string {
	for len(value) > 0 && (value[0] == ' ' || value[0] == '\t' || value[0] == '\r' || value[0] == '\n') {
		value = value[1:]
	}
	for len(value) > 0 {
		last := value[len(value)-1]
		if last != ' ' && last != '\t' && last != '\r' && last != '\n' {
			break
		}
		value = value[:len(value)-1]
	}
	return value
}

func (r *FileRepository) CreateExecution(plan DeploymentPlan) (DeploymentExecution, error) {
	now := r.now().UTC().Format(time.RFC3339)
	execution := DeploymentExecution{SchemaVersion: ExecutionSchema, ID: newID("exec"), PlanID: plan.ID,
		ManifestID: plan.ManifestID, ExecutorID: plan.ExecutorID, State: "DISPATCHING", CreatedAt: now, UpdatedAt: now,
		Events: []ExecutionEvent{{At: now, State: "DISPATCHING", Message: "approved plan accepted for dispatch"}}}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, current := range r.data.Executions {
		if current.PlanID == plan.ID && !terminalExecution(current.State) {
			return DeploymentExecution{}, fmt.Errorf("%w: plan already has an active execution", ErrConflict)
		}
	}
	r.data.Executions[execution.ID] = execution
	if err := r.persistLocked(); err != nil {
		return DeploymentExecution{}, err
	}
	return execution, nil
}

func (r *FileRepository) UpdateExecution(execution DeploymentExecution) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.data.Executions[execution.ID]; !ok {
		return ErrNotFound
	}
	execution.UpdatedAt = r.now().UTC().Format(time.RFC3339)
	r.data.Executions[execution.ID] = execution
	return r.persistLocked()
}

func (r *FileRepository) Execution(id string) (DeploymentExecution, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	value, ok := r.data.Executions[id]
	if !ok {
		return DeploymentExecution{}, ErrNotFound
	}
	value.Events = append([]ExecutionEvent{}, value.Events...)
	return value, nil
}

func (r *FileRepository) ActiveExecutionForPlan(planID string) (DeploymentExecution, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, execution := range r.data.Executions {
		if execution.PlanID == planID && !terminalExecution(execution.State) {
			execution.Events = append([]ExecutionEvent{}, execution.Events...)
			return execution, true
		}
	}
	return DeploymentExecution{}, false
}

func (r *FileRepository) Executions() []DeploymentExecution {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]DeploymentExecution, 0, len(r.data.Executions))
	for _, item := range r.data.Executions {
		item.Events = append([]ExecutionEvent{}, item.Events...)
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return items
}

func newID(prefix string) string {
	var value [12]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return prefix + "-" + hex.EncodeToString(value[:])
}
