package swlcm

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

type DispatchRequest struct {
	SchemaVersion string          `json:"schemaVersion"`
	ExecutionID   string          `json:"executionId"`
	Manifest      ReleaseManifest `json:"manifest"`
	Plan          DeploymentPlan  `json:"plan"`
}

type ExecutorStatus struct {
	SchemaVersion string           `json:"schemaVersion"`
	ExternalRef   string           `json:"externalRef"`
	State         string           `json:"state"`
	Events        []ExecutionEvent `json:"events"`
}

type Executor interface {
	ID() string
	Validate(ReleaseManifest, DeploymentPlan) error
	Dispatch(context.Context, DispatchRequest) (ExecutorStatus, error)
	Status(context.Context, string) (ExecutorStatus, error)
	Control(context.Context, string, string) (ExecutorStatus, error)
	Inventory(context.Context) ([]SoftwareInventoryItem, error)
}

type ExecutorRegistry struct{ executors map[string]Executor }

func NewExecutorRegistry(executors ...Executor) (*ExecutorRegistry, error) {
	registry := &ExecutorRegistry{executors: map[string]Executor{}}
	for _, executor := range executors {
		if executor == nil || !idPattern.MatchString(executor.ID()) {
			return nil, errors.New("executor has an invalid identity")
		}
		if _, exists := registry.executors[executor.ID()]; exists {
			return nil, fmt.Errorf("duplicate executor %q", executor.ID())
		}
		registry.executors[executor.ID()] = executor
	}
	if len(registry.executors) == 0 {
		return nil, errors.New("at least one release executor must be configured")
	}
	return registry, nil
}

func (r *ExecutorRegistry) Get(id string) (Executor, bool) {
	value, ok := r.executors[id]
	return value, ok
}
func (r *ExecutorRegistry) IDs() []string {
	ids := make([]string, 0, len(r.executors))
	for id := range r.executors {
		ids = append(ids, id)
	}
	sortStrings(ids)
	return ids
}

func (r *ExecutorRegistry) Inventory(ctx context.Context) ([]SoftwareInventoryItem, error) {
	type result struct {
		id    string
		items []SoftwareInventoryItem
		err   error
	}
	results := make(chan result, len(r.executors))
	var group sync.WaitGroup
	for id, executor := range r.executors {
		group.Add(1)
		go func(id string, executor Executor) {
			defer group.Done()
			items, err := executor.Inventory(ctx)
			results <- result{id: id, items: items, err: err}
		}(id, executor)
	}
	group.Wait()
	close(results)
	items := []SoftwareInventoryItem{}
	failures := []error{}
	for result := range results {
		if result.err != nil {
			failures = append(failures, fmt.Errorf("executor %s: %w", result.id, result.err))
			continue
		}
		items = append(items, result.items...)
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].DomainID != items[j].DomainID {
			return items[i].DomainID < items[j].DomainID
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

type RemoteExecutorConfig struct {
	ExecutorID        string
	BaseURL           string
	BearerTokenFile   string
	CAFile            string
	ClientCertFile    string
	ClientKeyFile     string
	Timeout           time.Duration
	ResponseMaxBytes  int64
	TargetKind        string
	AllowLoopbackHTTP bool // tests and a same-host development deployment only
}

// RemoteExecutor uses the same narrow, versioned contract for an SMO release
// coordinator or a GitOps reconciler. TLS trust and authentication are explicit;
// redirects, environment proxying, and insecure certificate bypasses are absent.
type RemoteExecutor struct {
	config RemoteExecutorConfig
	base   *url.URL
	token  string
	http   *http.Client
}

func NewRemoteExecutor(config RemoteExecutorConfig) (*RemoteExecutor, error) {
	if !idPattern.MatchString(config.ExecutorID) || (config.TargetKind != "gnb" && config.TargetKind != "application") {
		return nil, errors.New("remote executor id and target kind are required")
	}
	parsed, err := url.Parse(config.BaseURL)
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("executor base URL must be absolute and contain no query or fragment")
	}
	if parsed.Scheme != "https" {
		host, _, splitErr := net.SplitHostPort(parsed.Host)
		if splitErr != nil {
			host = parsed.Hostname()
		}
		if !config.AllowLoopbackHTTP || parsed.Scheme != "http" || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			return nil, errors.New("executor URL must use HTTPS (HTTP is allowed only on an explicit numeric loopback address)")
		}
	}
	if config.Timeout <= 0 || config.ResponseMaxBytes <= 0 {
		return nil, errors.New("executor timeout and response bound must be positive")
	}
	token, err := readSecret(config.BearerTokenFile)
	if err != nil {
		return nil, fmt.Errorf("executor bearer token: %w", err)
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13}
	if config.CAFile != "" || config.ClientCertFile != "" || config.ClientKeyFile != "" {
		return nil, errors.New("custom CA and mTLS files are reserved until certificate-pool pinning is configured; use platform trust plus bearer authentication")
	}
	transport := &http.Transport{Proxy: nil, TLSClientConfig: tlsConfig, DisableCompression: true}
	return &RemoteExecutor{config: config, base: parsed, token: token, http: &http.Client{
		Timeout: config.Timeout, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("executor redirects are not allowed") },
	}}, nil
}

func (e *RemoteExecutor) ID() string { return e.config.ExecutorID }

func (e *RemoteExecutor) Validate(manifest ReleaseManifest, plan DeploymentPlan) error {
	if err := manifest.Validate(); err != nil {
		return err
	}
	if err := plan.Validate(); err != nil {
		return err
	}
	for _, target := range plan.Targets {
		if target.Kind != e.config.TargetKind {
			return fmt.Errorf("executor %s accepts only %s targets", e.ID(), e.config.TargetKind)
		}
	}
	return nil
}

func (e *RemoteExecutor) Dispatch(ctx context.Context, request DispatchRequest) (ExecutorStatus, error) {
	return e.call(ctx, http.MethodPost, "executions", request)
}

func (e *RemoteExecutor) Status(ctx context.Context, externalRef string) (ExecutorStatus, error) {
	if !idPattern.MatchString(externalRef) {
		return ExecutorStatus{}, errors.New("invalid external execution reference")
	}
	return e.call(ctx, http.MethodGet, path.Join("executions", externalRef), nil)
}

func (e *RemoteExecutor) Control(ctx context.Context, externalRef, action string) (ExecutorStatus, error) {
	if !idPattern.MatchString(externalRef) {
		return ExecutorStatus{}, errors.New("invalid external execution reference")
	}
	switch action {
	case "pause", "resume", "promote", "rollback", "abort":
	default:
		return ExecutorStatus{}, errors.New("unsupported execution action")
	}
	return e.call(ctx, http.MethodPost, path.Join("executions", externalRef, action), struct{}{})
}

func (e *RemoteExecutor) Inventory(ctx context.Context) ([]SoftwareInventoryItem, error) {
	endpoint := *e.base
	endpoint.Path = path.Join(endpoint.Path, "/api/v1/software-releases/inventory")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+e.token)
	response, err := e.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, e.config.ResponseMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > e.config.ResponseMaxBytes {
		return nil, errors.New("executor inventory exceeded configured bound")
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, fmt.Errorf("executor inventory returned HTTP %d", response.StatusCode)
	}
	var document struct {
		SchemaVersion string                  `json:"schemaVersion"`
		Items         []SoftwareInventoryItem `json:"items"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	if document.SchemaVersion != InventorySchema || document.Items == nil {
		return nil, errors.New("executor inventory schema is incomplete or unsupported")
	}
	for index, item := range document.Items {
		if err := item.Validate(); err != nil {
			return nil, fmt.Errorf("executor inventory item %d: %w", index, err)
		}
	}
	return document.Items, nil
}

func (e *RemoteExecutor) call(ctx context.Context, method, suffix string, payload any) (ExecutorStatus, error) {
	endpoint := *e.base
	endpoint.Path = path.Join(endpoint.Path, "/api/v1/software-releases", suffix)
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return ExecutorStatus{}, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return ExecutorStatus{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+e.token)
	if dispatch, ok := payload.(DispatchRequest); ok {
		request.Header.Set("Idempotency-Key", dispatch.ExecutionID)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := e.http.Do(request)
	if err != nil {
		return ExecutorStatus{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, e.config.ResponseMaxBytes+1))
	if err != nil {
		return ExecutorStatus{}, err
	}
	if int64(len(raw)) > e.config.ResponseMaxBytes {
		return ExecutorStatus{}, errors.New("executor response exceeded configured bound")
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return ExecutorStatus{}, fmt.Errorf("executor returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var status ExecutorStatus
	if err := decoder.Decode(&status); err != nil {
		return ExecutorStatus{}, fmt.Errorf("decode executor response: %w", err)
	}
	if status.SchemaVersion != ExecutionSchema || !idPattern.MatchString(status.ExternalRef) || !validExecutionState(status.State) || status.Events == nil {
		return ExecutorStatus{}, errors.New("executor returned an incomplete or unsupported status document")
	}
	return status, nil
}

func validExecutionState(state string) bool {
	switch state {
	case "DISPATCHING", "DISPATCH_UNKNOWN", "VALIDATING", "STAGING", "CANARY", "SOAKING", "PROGRESSING", "PAUSED", "COMPLETED", "ROLLING_BACK", "ROLLED_BACK", "FAILED", "ABORTED":
		return true
	default:
		return false
	}
}

func readSecret(filePath string) (string, error) {
	if !filepathIsAbs(filePath) {
		return "", errors.New("token file path must be absolute")
	}
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("token file must be a regular non-symbolic-link file")
	}
	body, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(body))
	if len(token) < 32 || strings.ContainsAny(token, " \t\r\n") {
		return "", errors.New("token must contain at least 32 non-whitespace characters")
	}
	return token, nil
}

func filepathIsAbs(value string) bool {
	return strings.HasPrefix(value, "/") || (len(value) > 2 && value[1] == ':' && (value[2] == '\\' || value[2] == '/'))
}

type Orchestrator struct {
	repo      Repository
	executors *ExecutorRegistry
	mu        sync.Mutex
}

func NewOrchestrator(repo Repository, executors *ExecutorRegistry) (*Orchestrator, error) {
	if repo == nil || executors == nil {
		return nil, errors.New("repository and executor registry are required")
	}
	return &Orchestrator{repo: repo, executors: executors}, nil
}

func (o *Orchestrator) Execute(ctx context.Context, planID string) (DeploymentExecution, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	plan, err := o.repo.Plan(planID)
	if err != nil {
		return DeploymentExecution{}, err
	}
	if plan.Approval == nil {
		return DeploymentExecution{}, errors.New("deployment plan requires approval before execution")
	}
	manifest, err := o.repo.Manifest(plan.ManifestID)
	if err != nil {
		return DeploymentExecution{}, err
	}
	executor, ok := o.executors.Get(plan.ExecutorID)
	if !ok {
		return DeploymentExecution{}, errors.New("deployment plan executor is not configured")
	}
	if err := executor.Validate(manifest, plan); err != nil {
		return DeploymentExecution{}, fmt.Errorf("executor preflight: %w", err)
	}
	execution, exists := o.repo.ActiveExecutionForPlan(plan.ID)
	if exists && execution.ExternalRef != "" {
		return DeploymentExecution{}, fmt.Errorf("%w: plan already has an active execution", ErrConflict)
	}
	if !exists {
		execution, err = o.repo.CreateExecution(plan)
		if err != nil {
			return DeploymentExecution{}, err
		}
	}
	status, dispatchErr := executor.Dispatch(ctx, DispatchRequest{SchemaVersion: ExecutionSchema, ExecutionID: execution.ID, Manifest: manifest, Plan: plan})
	if dispatchErr != nil {
		execution.State = "DISPATCH_UNKNOWN"
		execution.Events = append(execution.Events, ExecutionEvent{At: time.Now().UTC().Format(time.RFC3339), State: "DISPATCH_UNKNOWN", Message: "dispatch outcome unknown; retry uses the same idempotency key: " + dispatchErr.Error()})
		_ = o.repo.UpdateExecution(execution)
		return execution, dispatchErr
	}
	mergeStatus(&execution, status)
	if err := o.repo.UpdateExecution(execution); err != nil {
		return DeploymentExecution{}, err
	}
	return execution, nil
}

func (o *Orchestrator) Refresh(ctx context.Context, id string) (DeploymentExecution, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.refreshLocked(ctx, id)
}

func (o *Orchestrator) refreshLocked(ctx context.Context, id string) (DeploymentExecution, error) {
	execution, err := o.repo.Execution(id)
	if err != nil {
		return DeploymentExecution{}, err
	}
	if terminalExecution(execution.State) || execution.ExternalRef == "" {
		return execution, nil
	}
	executor, ok := o.executors.Get(execution.ExecutorID)
	if !ok {
		return DeploymentExecution{}, errors.New("execution executor is not configured")
	}
	status, err := executor.Status(ctx, execution.ExternalRef)
	if err != nil {
		return execution, err
	}
	mergeStatus(&execution, status)
	if err := o.repo.UpdateExecution(execution); err != nil {
		return DeploymentExecution{}, err
	}
	return execution, nil
}

func (o *Orchestrator) List(ctx context.Context) ([]DeploymentExecution, error) {
	current := o.repo.Executions()
	type result struct {
		execution DeploymentExecution
		err       error
	}
	results := make(chan result, len(current))
	var group sync.WaitGroup
	for _, execution := range current {
		group.Add(1)
		go func(execution DeploymentExecution) {
			defer group.Done()
			if terminalExecution(execution.State) || execution.ExternalRef == "" {
				results <- result{execution: execution}
				return
			}
			refreshed, err := o.Refresh(ctx, execution.ID)
			results <- result{execution: refreshed, err: err}
		}(execution)
	}
	group.Wait()
	close(results)
	items := make([]DeploymentExecution, 0, len(current))
	failures := []error{}
	for result := range results {
		if result.err != nil {
			failures = append(failures, fmt.Errorf("execution %s: %w", result.execution.ID, result.err))
			continue
		}
		items = append(items, result.execution)
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return items, nil
}

func (o *Orchestrator) Control(ctx context.Context, id, action string) (DeploymentExecution, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	execution, err := o.repo.Execution(id)
	if err != nil {
		return DeploymentExecution{}, err
	}
	if terminalExecution(execution.State) || execution.ExternalRef == "" {
		return DeploymentExecution{}, ErrConflict
	}
	executor, ok := o.executors.Get(execution.ExecutorID)
	if !ok {
		return DeploymentExecution{}, errors.New("execution executor is not configured")
	}
	status, err := executor.Control(ctx, execution.ExternalRef, action)
	if err != nil {
		return execution, err
	}
	mergeStatus(&execution, status)
	if err := o.repo.UpdateExecution(execution); err != nil {
		return DeploymentExecution{}, err
	}
	return execution, nil
}

func mergeStatus(execution *DeploymentExecution, status ExecutorStatus) {
	execution.ExternalRef = status.ExternalRef
	execution.State = status.State
	if status.Events != nil {
		seen := map[string]bool{}
		for _, event := range execution.Events {
			seen[event.At+"\x00"+event.State+"\x00"+event.Target+"\x00"+event.Message] = true
		}
		for _, event := range status.Events {
			key := event.At + "\x00" + event.State + "\x00" + event.Target + "\x00" + event.Message
			if !seen[key] {
				execution.Events = append(execution.Events, event)
				seen[key] = true
			}
		}
	}
}
