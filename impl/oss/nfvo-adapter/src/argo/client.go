// Package argo is a dependency-light Argo CD API client. Like src/k8s it
// speaks stdlib net/http against the Argo CD REST API (no Argo SDK) and
// reads only the fields this adapter needs (status.sync.status,
// status.health.status). Every operation degrades gracefully: when Argo
// is disabled or unreachable the caller substitutes "Unknown" rather
// than failing the whole NF listing.
package argo

import (
	"bytes"
	"context"
	"crypto/tls"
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

// Config for the Argo CD client.
type Config struct {
	Enabled            bool
	APIServer          string
	TokenFile          string
	InsecureSkipVerify bool
	// Token, when set, overrides TokenFile (tests / env injection).
	Token  string
	Logger *slog.Logger
}

// Client talks to the Argo CD Application API.
type Client struct {
	enabled   bool
	apiServer string
	token     string
	http      *http.Client
	logger    *slog.Logger
}

// Application is the subset of an Argo CD Application we read.
type Application struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Status struct {
		Sync struct {
			Status   string `json:"status"`
			Revision string `json:"revision"`
		} `json:"sync"`
		Health struct {
			Status string `json:"status"`
		} `json:"health"`
	} `json:"status"`
}

// New builds a client, applying the token from env/file when configured.
func New(cfg Config) *Client {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	token := cfg.Token
	if token == "" && cfg.TokenFile != "" {
		if b, err := os.ReadFile(cfg.TokenFile); err == nil {
			token = strings.TrimSpace(string(b))
		} else {
			logger.Warn("argo: token file unreadable — API calls will be unauthenticated",
				"tokenFile", cfg.TokenFile, "err", err)
		}
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("ARGOCD_TOKEN"))
	}

	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12} //nolint:gosec // opt-in below
	if cfg.InsecureSkipVerify {
		tlsCfg.InsecureSkipVerify = true
	}

	return &Client{
		enabled:   cfg.Enabled,
		apiServer: strings.TrimRight(cfg.APIServer, "/"),
		token:     token,
		http: &http.Client{
			Timeout:   8 * time.Second,
			Transport: &http.Transport{TLSClientConfig: tlsCfg},
		},
		logger: logger,
	}
}

// Enabled reports whether Argo integration is turned on.
func (c *Client) Enabled() bool { return c != nil && c.enabled }

// APIError carries the HTTP status of a non-2xx Argo response.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("argo API status %d: %s", e.Status, e.Body)
}

// GetApplication reads an Application by name.
func (c *Client) GetApplication(ctx context.Context, name string) (*Application, error) {
	u := fmt.Sprintf("%s/api/v1/applications/%s", c.apiServer, url.PathEscape(name))
	var app Application
	if err := c.do(ctx, http.MethodGet, u, nil, &app); err != nil {
		return nil, err
	}
	return &app, nil
}

// Sync triggers a sync of the named Application (POST .../sync with {}).
func (c *Client) Sync(ctx context.Context, name string) error {
	u := fmt.Sprintf("%s/api/v1/applications/%s/sync", c.apiServer, url.PathEscape(name))
	return c.do(ctx, http.MethodPost, u, []byte(`{}`), nil)
}

// Rollback rolls the named Application back to a revision (deployment
// history id). A zero id posts {"id":0}, letting Argo default.
func (c *Client) Rollback(ctx context.Context, name string, revision int) error {
	u := fmt.Sprintf("%s/api/v1/applications/%s/rollback", c.apiServer, url.PathEscape(name))
	body := []byte(fmt.Sprintf(`{"id":%d}`, revision))
	return c.do(ctx, http.MethodPost, u, body, nil)
}

func (c *Client) do(ctx context.Context, method, u string, body []byte, out interface{}) error {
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
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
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
