// Package north assembles the nfvo-adapter REST surface under /nfvo/v1:
// a K8s-native NFVO adapter that exposes NF (network function) lifecycle
// over the Kubernetes apps/v1 API + the Argo CD Application API. It lists
// core NFs (Deployments/StatefulSets carrying the NF label selector),
// correlates each to its Argo CD Application for sync/health, and offers
// scale/sync/rollback operations.
//
// This is NOT a full ETSI SOL 005 NS/VNF LCM implementation; it is the
// "Os-Ma-nfvo"-style lifecycle surface adapted onto GitOps + K8s. Role/
// authz is enforced at the portal BFF layer — the adapter trusts its
// caller.
package north

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/argo"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/k8s"
)

// Config for the server.
type Config struct {
	BasePath          string   // e.g. /nfvo/v1
	Namespaces        []string // core namespaces to scan
	NFLabelSelector   string   // selects NF workloads, e.g. "mmt.studio/nf"
	NFTypeLabel       string   // label carrying the nfType, default "app"
	ArgoInstanceLabel string   // label carrying the Argo app name, default argocd.argoproj.io/instance
	Logger            *slog.Logger
}

// K8sClient is the subset of the K8s client the server uses (interface so
// tests can fake it, though the real client already targets httptest).
type K8sClient interface {
	List(ctx context.Context, namespace, kind, labelSelector string) ([]k8s.Workload, error)
	Get(ctx context.Context, namespace, kind, name string) (*k8s.Workload, error)
	Scale(ctx context.Context, namespace, kind, name string, replicas int) error
}

// ArgoClient is the subset of the Argo client the server uses.
type ArgoClient interface {
	Enabled() bool
	GetApplication(ctx context.Context, name string) (*argo.Application, error)
	Sync(ctx context.Context, name string) error
	Rollback(ctx context.Context, name string, revision int) error
}

// Server serves the NFVO adapter surface.
type Server struct {
	cfg     Config
	kube    K8sClient
	argo    ArgoClient
	emitter *events.Emitter
	logger  *slog.Logger
}

// NF is the composed network-function view returned to the portal. Field
// names are the exact REST contract the portal consumes.
type NF struct {
	ID           string `json:"id"` // "{namespace}/{name}"
	Name         string `json:"name"`
	NFType       string `json:"nfType"`
	Namespace    string `json:"namespace"`
	Kind         string `json:"kind"` // Deployment | StatefulSet
	Desired      int32  `json:"desired"`
	Ready        int32  `json:"ready"`
	Updated      int32  `json:"updated"`
	Available    int32  `json:"available"`
	Image        string `json:"image"`
	ArgoApp      string `json:"argoApp"`
	SyncStatus   string `json:"syncStatus"`   // Synced | OutOfSync | Unknown
	HealthStatus string `json:"healthStatus"` // Healthy | Progressing | Degraded | Missing | Unknown
	Generation   int64  `json:"generation"`
}

const (
	defaultNFTypeLabel       = "app"
	defaultArgoInstanceLabel = "argocd.argoproj.io/instance"
	syncUnknown              = "Unknown"
	healthUnknown            = "Unknown"
)

var workloadKinds = []string{"Deployment", "StatefulSet"}

// NewServer wires the pieces, applying defaults.
func NewServer(cfg Config, kube K8sClient, argoCli ArgoClient, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/nfvo/v1"
	}
	if cfg.NFTypeLabel == "" {
		cfg.NFTypeLabel = defaultNFTypeLabel
	}
	if cfg.ArgoInstanceLabel == "" {
		cfg.ArgoInstanceLabel = defaultArgoInstanceLabel
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, kube: kube, argo: argoCli, emitter: emitter, logger: logger}
}

type apiError struct {
	Error string `json:"error"`
}

// Router builds the chi router mirroring mns-northbound.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Get("/nfs", s.listNFs)
		r.Get("/nfs/{namespace}/{name}", s.getNF)
		r.Post("/nfs/{namespace}/{name}/scale", s.scaleNF)
		r.Post("/apps/{name}/sync", s.syncApp)
		r.Post("/apps/{name}/rollback", s.rollbackApp)
	})
	return r
}

func (s *Server) listNFs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out []NF
	for _, ns := range s.cfg.Namespaces {
		for _, kind := range workloadKinds {
			wls, err := s.kube.List(ctx, ns, kind, s.cfg.NFLabelSelector)
			if err != nil {
				s.logger.Error("list workloads failed", "namespace", ns, "kind", kind, "err", err)
				writeJSON(w, statusForK8s(err), apiError{Error: "list " + kind + " in " + ns + ": " + err.Error()})
				return
			}
			for i := range wls {
				out = append(out, s.compose(ctx, ns, kind, wls[i]))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, map[string][]NF{"nfs": out})
}

func (s *Server) getNF(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ns, name := chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	for _, kind := range workloadKinds {
		wl, err := s.kube.Get(ctx, ns, kind, name)
		if err != nil {
			var apiErr *k8s.APIError
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
				continue // try the other kind
			}
			writeJSON(w, statusForK8s(err), apiError{Error: err.Error()})
			return
		}
		nf := s.compose(ctx, ns, kind, *wl)
		writeJSON(w, http.StatusOK, nf)
		return
	}
	writeJSON(w, http.StatusNotFound, apiError{Error: "NF not found: " + ns + "/" + name})
}

type scaleReq struct {
	Replicas int    `json:"replicas"`
	Reason   string `json:"reason"`
}

func (s *Server) scaleNF(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ns, name := chi.URLParam(r, "namespace"), chi.URLParam(r, "name")
	var req scaleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "malformed body: " + err.Error()})
		return
	}
	if req.Replicas < 0 {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "replicas must be >= 0"})
		return
	}
	// Locate the workload's kind (a scale must target the right resource).
	kind, err := s.resolveKind(ctx, ns, name)
	if err != nil {
		writeJSON(w, statusForK8s(err), apiError{Error: err.Error()})
		return
	}
	if err := s.kube.Scale(ctx, ns, kind, name, req.Replicas); err != nil {
		writeJSON(w, statusForK8s(err), apiError{Error: err.Error()})
		return
	}
	s.emitter.Emit(ctx, "NFScaleEvent", map[string]interface{}{
		"nfId": ns + "/" + name, "kind": kind, "replicas": req.Replicas, "reason": req.Reason,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type syncReq struct {
	Reason string `json:"reason"`
}

func (s *Server) syncApp(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	name := chi.URLParam(r, "name")
	var req syncReq
	_ = json.NewDecoder(r.Body).Decode(&req) // reason optional
	if !s.argo.Enabled() {
		writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "argocd integration disabled"})
		return
	}
	if err := s.argo.Sync(ctx, name); err != nil {
		writeJSON(w, statusForArgo(err), apiError{Error: err.Error()})
		return
	}
	s.emitter.Emit(ctx, "NFSyncEvent", map[string]interface{}{"argoApp": name, "reason": req.Reason})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type rollbackReq struct {
	Revision int    `json:"revision"`
	Reason   string `json:"reason"`
}

func (s *Server) rollbackApp(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	name := chi.URLParam(r, "name")
	var req rollbackReq
	_ = json.NewDecoder(r.Body).Decode(&req) // revision + reason optional
	if !s.argo.Enabled() {
		writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "argocd integration disabled"})
		return
	}
	if err := s.argo.Rollback(ctx, name, req.Revision); err != nil {
		writeJSON(w, statusForArgo(err), apiError{Error: err.Error()})
		return
	}
	s.emitter.Emit(ctx, "NFRollbackEvent", map[string]interface{}{
		"argoApp": name, "revision": req.Revision, "reason": req.Reason,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// resolveKind finds whether name in ns is a Deployment or StatefulSet.
func (s *Server) resolveKind(ctx context.Context, ns, name string) (string, error) {
	for _, kind := range workloadKinds {
		_, err := s.kube.Get(ctx, ns, kind, name)
		if err == nil {
			return kind, nil
		}
		var apiErr *k8s.APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			continue
		}
		return "", err
	}
	return "", &k8s.APIError{Status: http.StatusNotFound, Body: "NF not found: " + ns + "/" + name}
}

// compose builds an NF from a workload, correlating to Argo when enabled.
// readyReplicas is the workload's ready count for Deployments; for
// StatefulSets currentReplicas mirrors it, so we take the max of the two.
func (s *Server) compose(ctx context.Context, ns, kind string, wl k8s.Workload) NF {
	nf := NF{
		ID:           ns + "/" + wl.Metadata.Name,
		Name:         wl.Metadata.Name,
		NFType:       wl.Metadata.Labels[s.cfg.NFTypeLabel],
		Namespace:    ns,
		Kind:         kind,
		Desired:      wl.DesiredReplicas(),
		Ready:        max32(wl.Status.ReadyReplicas, wl.Status.CurrentReplicas),
		Updated:      wl.Status.UpdatedReplicas,
		Available:    wl.Status.AvailableReplicas,
		Image:        wl.Image(),
		Generation:   wl.Metadata.Generation,
		SyncStatus:   syncUnknown,
		HealthStatus: healthUnknown,
	}
	appName := wl.Metadata.Labels[s.cfg.ArgoInstanceLabel]
	if appName == "" {
		appName = wl.Metadata.Name
	}
	nf.ArgoApp = appName

	if s.argo.Enabled() {
		app, err := s.argo.GetApplication(ctx, appName)
		if err != nil {
			// Degrade, never crash: Unknown/Unknown already set.
			s.logger.Debug("argo app lookup failed", "app", appName, "err", err)
		} else {
			if v := app.Status.Sync.Status; v != "" {
				nf.SyncStatus = v
			}
			if v := app.Status.Health.Status; v != "" {
				nf.HealthStatus = v
			}
		}
	}
	return nf
}

func max32(a, b int32) int32 {
	if a >= b {
		return a
	}
	return b
}

func statusForK8s(err error) int {
	var apiErr *k8s.APIError
	if errors.As(err, &apiErr) {
		if apiErr.Status >= 400 {
			return apiErr.Status
		}
	}
	return http.StatusBadGateway
}

func statusForArgo(err error) int {
	var apiErr *argo.APIError
	if errors.As(err, &apiErr) {
		if apiErr.Status >= 400 {
			return apiErr.Status
		}
	}
	return http.StatusBadGateway
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
