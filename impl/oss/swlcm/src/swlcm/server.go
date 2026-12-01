package swlcm

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	APIToken     string
	MaxBodyBytes int64
	Logger       *slog.Logger
}

type Server struct {
	cfg          Config
	repo         Repository
	orchestrator *Orchestrator
	executors    *ExecutorRegistry
	log          *slog.Logger
	now          func() time.Time
}

func NewServer(cfg Config, repo Repository, orchestrator *Orchestrator, executors *ExecutorRegistry) (*Server, error) {
	if len(cfg.APIToken) < 32 || strings.ContainsAny(cfg.APIToken, " \t\r\n") || cfg.MaxBodyBytes <= 0 {
		return nil, errors.New("API bearer token and positive request-body bound are required")
	}
	if repo == nil || orchestrator == nil || executors == nil {
		return nil, errors.New("server dependencies are required")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Server{cfg: cfg, repo: repo, orchestrator: orchestrator, executors: executors, log: cfg.Logger, now: time.Now}, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("GET /api/lcm/executors", s.authorize(s.listExecutors))
	mux.HandleFunc("GET /api/lcm/inventory", s.authorize(s.getInventory))
	mux.HandleFunc("GET /api/lcm/releases", s.authorize(s.listReleases))
	mux.HandleFunc("POST /api/lcm/releases", s.authorize(s.createRelease))
	mux.HandleFunc("GET /api/lcm/releases/{id}", s.authorize(s.getRelease))
	mux.HandleFunc("GET /api/lcm/plans", s.authorize(s.listPlans))
	mux.HandleFunc("POST /api/lcm/plans", s.authorize(s.createPlan))
	mux.HandleFunc("GET /api/lcm/plans/{id}", s.authorize(s.getPlan))
	mux.HandleFunc("POST /api/lcm/plans/{id}/approve", s.authorize(s.approvePlan))
	mux.HandleFunc("POST /api/lcm/plans/{id}/execute", s.authorize(s.executePlan))
	mux.HandleFunc("GET /api/lcm/executions", s.authorize(s.listExecutions))
	mux.HandleFunc("GET /api/lcm/executions/{id}", s.authorize(s.getExecution))
	mux.HandleFunc("POST /api/lcm/executions/{id}/{action}", s.authorize(s.controlExecution))
	return logRequests(s.log, mux)
}

func (s *Server) authorize(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "
		header := r.Header.Get("Authorization")
		valid := strings.HasPrefix(header, prefix) && len(header) == len(prefix)+len(s.cfg.APIToken) &&
			subtle.ConstantTimeCompare([]byte(header[len(prefix):]), []byte(s.cfg.APIToken)) == 1
		if !valid {
			w.Header().Set("WWW-Authenticate", `Bearer realm="swlcm"`)
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !operatorPattern.MatchString(r.Header.Get("X-Operator-ID")) {
			writeErr(w, http.StatusBadRequest, "X-Operator-ID must be a canonical authenticated operator identifier")
			return
		}
		next(w, r)
	}
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
func (s *Server) listExecutors(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"executors": s.executors.IDs()})
}
func (s *Server) getInventory(w http.ResponseWriter, r *http.Request) {
	items, err := s.executors.Inventory(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"schemaVersion": InventorySchema, "items": items})
}
func (s *Server) listReleases(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"releases": s.repo.Manifests()})
}

func (s *Server) createRelease(w http.ResponseWriter, r *http.Request) {
	var manifest ReleaseManifest
	if !s.decode(w, r, &manifest) {
		return
	}
	manifest.CreatedBy = r.Header.Get("X-Operator-ID")
	manifest.CreatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.repo.PutManifest(manifest); err != nil {
		writeDomainErr(w, err)
		return
	}
	s.log.Info("release manifest registered", "release", manifest.ID, "operator", manifest.CreatedBy)
	writeJSON(w, http.StatusCreated, manifest)
}

func (s *Server) getRelease(w http.ResponseWriter, r *http.Request) {
	manifest, err := s.repo.Manifest(r.PathValue("id"))
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	writeJSON(w, 200, manifest)
}

func (s *Server) listPlans(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"plans": s.repo.Plans()})
}

type createPlanRequest struct {
	SchemaVersion string            `json:"schemaVersion"`
	ManifestID    string            `json:"manifestId"`
	ExecutorID    string            `json:"executorId"`
	Targets       []Target          `json:"targets"`
	Window        MaintenanceWindow `json:"window"`
	Rollout       RolloutPolicy     `json:"rollout"`
	Gates         GatePolicy        `json:"gates"`
	Rollback      RollbackPolicy    `json:"rollback"`
	ChangeRef     string            `json:"changeRef"`
}

func (s *Server) createPlan(w http.ResponseWriter, r *http.Request) {
	var request createPlanRequest
	if !s.decode(w, r, &request) {
		return
	}
	plan := DeploymentPlan{SchemaVersion: request.SchemaVersion, ManifestID: request.ManifestID,
		ID:         newID("plan"),
		ExecutorID: request.ExecutorID, Targets: request.Targets, Window: request.Window, Rollout: request.Rollout,
		Gates: request.Gates, Rollback: request.Rollback, ChangeRef: request.ChangeRef,
		CreatedBy: r.Header.Get("X-Operator-ID"), CreatedAt: s.now().UTC().Format(time.RFC3339)}
	manifest, err := s.repo.Manifest(plan.ManifestID)
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	executor, ok := s.executors.Get(plan.ExecutorID)
	if !ok {
		writeErr(w, http.StatusUnprocessableEntity, "deployment plan executor is not configured")
		return
	}
	if err := executor.Validate(manifest, plan); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "executor preflight: "+err.Error())
		return
	}
	created, err := s.repo.CreatePlan(plan)
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	s.log.Info("deployment plan created", "plan", created.ID, "release", created.ManifestID, "operator", created.CreatedBy)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) getPlan(w http.ResponseWriter, r *http.Request) {
	plan, err := s.repo.Plan(r.PathValue("id"))
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	writeJSON(w, 200, plan)
}

type approvalRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) approvePlan(w http.ResponseWriter, r *http.Request) {
	var request approvalRequest
	if !s.decode(w, r, &request) {
		return
	}
	plan, err := s.repo.ApprovePlan(r.PathValue("id"), Approval{ApprovedBy: r.Header.Get("X-Operator-ID"), Reason: request.Reason})
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	s.log.Info("deployment plan approved", "plan", plan.ID, "operator", plan.Approval.ApprovedBy)
	writeJSON(w, 200, plan)
}

func (s *Server) executePlan(w http.ResponseWriter, r *http.Request) {
	execution, err := s.orchestrator.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	s.log.Info("deployment plan dispatched", "plan", execution.PlanID, "execution", execution.ID, "external", execution.ExternalRef)
	writeJSON(w, http.StatusAccepted, execution)
}

func (s *Server) listExecutions(w http.ResponseWriter, r *http.Request) {
	executions, err := s.orchestrator.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"executions": executions})
}
func (s *Server) getExecution(w http.ResponseWriter, r *http.Request) {
	execution, err := s.orchestrator.Refresh(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	writeJSON(w, 200, execution)
}
func (s *Server) controlExecution(w http.ResponseWriter, r *http.Request) {
	execution, err := s.orchestrator.Control(r.Context(), r.PathValue("id"), r.PathValue("action"))
	if err != nil {
		writeDomainErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, execution)
}

func (s *Server) decode(w http.ResponseWriter, r *http.Request, value any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		writeErr(w, 400, "bad request body: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeErr(w, 400, "request body must contain exactly one JSON value")
		return false
	}
	return true
}

func writeDomainErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrConflict):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeErr(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Debug("http", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
