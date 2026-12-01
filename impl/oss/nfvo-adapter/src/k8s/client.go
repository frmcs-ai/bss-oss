// Package k8s is a dependency-light Kubernetes REST client. It talks to
// the API server directly over stdlib net/http with an in-cluster
// bearer token — deliberately NOT client-go, so the module stays
// offline-buildable and matches the impl/oss idiom (chi + prometheus +
// stdlib + impl/common only). Only the JSON fields this adapter reads
// are modelled.
package k8s

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultAPIServer = "https://kubernetes.default.svc"
	defaultTokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token" //nolint:gosec // path, not a secret
	defaultCAFile    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)

// Config for the in-cluster REST client. Every field is overridable so
// tests can point at an httptest.Server.
type Config struct {
	APIServer          string
	TokenFile          string
	CAFile             string
	InsecureSkipVerify bool
	// Token, when set, is used verbatim and TokenFile is ignored (tests).
	Token  string
	Logger *slog.Logger
}

// Client is a minimal apps/v1 workload client.
type Client struct {
	apiServer string
	token     string
	http      *http.Client
	logger    *slog.Logger
}

// Workload is the shape we read from a Deployment or StatefulSet. The
// same struct serves both kinds; StatefulSet exposes readyReplicas and
// currentReplicas rather than updated/availableReplicas, so callers read
// whichever the kind populated.
type Workload struct {
	Metadata struct {
		Name       string            `json:"name"`
		Namespace  string            `json:"namespace"`
		Labels     map[string]string `json:"labels"`
		Generation int64             `json:"generation"`
	} `json:"metadata"`
	Spec struct {
		Replicas *int32 `json:"replicas"`
		Template struct {
			Spec struct {
				Containers []struct {
					Image string `json:"image"`
				} `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
	Status struct {
		ReadyReplicas     int32 `json:"readyReplicas"`
		UpdatedReplicas   int32 `json:"updatedReplicas"`
		AvailableReplicas int32 `json:"availableReplicas"`
		CurrentReplicas   int32 `json:"currentReplicas"`
	} `json:"status"`
}

type workloadList struct {
	Items []Workload `json:"items"`
}

// Image returns the first container image, or "".
func (w Workload) Image() string {
	if len(w.Spec.Template.Spec.Containers) > 0 {
		return w.Spec.Template.Spec.Containers[0].Image
	}
	return ""
}

// DesiredReplicas returns spec.replicas (defaulting to 1 when nil, per
// the apps/v1 default).
func (w Workload) DesiredReplicas() int32 {
	if w.Spec.Replicas == nil {
		return 1
	}
	return *w.Spec.Replicas
}

// New builds a client from in-cluster config, applying defaults. It reads
// the token and CA from disk when their files are present; a missing
// token file is tolerated (the caller decides whether that is fatal).
func New(cfg Config) (*Client, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.APIServer == "" {
		cfg.APIServer = defaultAPIServer
	}
	if cfg.TokenFile == "" {
		cfg.TokenFile = defaultTokenFile
	}
	if cfg.CAFile == "" {
		cfg.CAFile = defaultCAFile
	}

	token := cfg.Token
	if token == "" {
		if b, err := os.ReadFile(cfg.TokenFile); err == nil {
			token = strings.TrimSpace(string(b))
		} else {
			logger.Warn("k8s: service-account token unreadable — API calls will be unauthenticated",
				"tokenFile", cfg.TokenFile, "err", err)
		}
	}

	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12} //nolint:gosec // InsecureSkipVerify is opt-in below
	if cfg.InsecureSkipVerify {
		tlsCfg.InsecureSkipVerify = true
	} else if ca, err := os.ReadFile(cfg.CAFile); err == nil {
		pool := x509.NewCertPool()
		if pool.AppendCertsFromPEM(ca) {
			tlsCfg.RootCAs = pool
		}
	}

	return &Client{
		apiServer: strings.TrimRight(cfg.APIServer, "/"),
		token:     token,
		http: &http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{TLSClientConfig: tlsCfg},
		},
		logger: logger,
	}, nil
}

// resource is the apps/v1 subpath for a kind: "deployments" or "statefulsets".
func resourceFor(kind string) (string, error) {
	switch kind {
	case "Deployment":
		return "deployments", nil
	case "StatefulSet":
		return "statefulsets", nil
	default:
		return "", fmt.Errorf("unsupported kind %q", kind)
	}
}

// List returns the workloads of the given kind in a namespace matching
// the optional label selector.
func (c *Client) List(ctx context.Context, namespace, kind, labelSelector string) ([]Workload, error) {
	res, err := resourceFor(kind)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/apis/apps/v1/namespaces/%s/%s", c.apiServer, url.PathEscape(namespace), res)
	if labelSelector != "" {
		u += "?labelSelector=" + url.QueryEscape(labelSelector)
	}
	var list workloadList
	if err := c.do(ctx, http.MethodGet, u, "", nil, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// Get returns a single workload.
func (c *Client) Get(ctx context.Context, namespace, kind, name string) (*Workload, error) {
	res, err := resourceFor(kind)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/apis/apps/v1/namespaces/%s/%s/%s",
		c.apiServer, url.PathEscape(namespace), res, url.PathEscape(name))
	var w Workload
	if err := c.do(ctx, http.MethodGet, u, "", nil, &w); err != nil {
		return nil, err
	}
	return &w, nil
}

// Scale patches spec.replicas on the workload's scale subresource with a
// JSON merge patch.
func (c *Client) Scale(ctx context.Context, namespace, kind, name string, replicas int) error {
	res, err := resourceFor(kind)
	if err != nil {
		return err
	}
	u := fmt.Sprintf("%s/apis/apps/v1/namespaces/%s/%s/%s/scale",
		c.apiServer, url.PathEscape(namespace), res, url.PathEscape(name))
	body := []byte(fmt.Sprintf(`{"spec":{"replicas":%d}}`, replicas))
	return c.do(ctx, http.MethodPatch, u, "application/merge-patch+json", body, nil)
}

// APIError carries the HTTP status of a non-2xx API response.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("k8s API status %d: %s", e.Status, e.Body)
}

func (c *Client) do(ctx context.Context, method, u, contentType string, body []byte, out interface{}) error {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}
