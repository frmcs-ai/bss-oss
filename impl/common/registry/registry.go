// Package registry is the generic TMF record registry behind the BSS
// record-keeping slots (party, account, customer-bill, …): CRUD with
// required-field validation, per-entity events, and href rendering.
// Slots with real behaviour graduate to their own packages; pure
// registries don't deserve bespoke code.
package registry

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Def describes one entity kind.
type Def struct {
	Name     string   // path segment + event prefix, e.g. "individual"
	IDPrefix string   // e.g. "party"
	Required []string // top-level fields that must be present and non-empty
}

// Registry serves one entity kind.
type Registry struct {
	def     Def
	base    string
	emitter *events.Emitter

	mu      sync.RWMutex
	records map[string]map[string]interface{}
}

// New builds a registry for one entity kind under base.
func New(def Def, base string, emitter *events.Emitter) *Registry {
	return &Registry{def: def, base: strings.TrimRight(base, "/"), emitter: emitter,
		records: map[string]map[string]interface{}{}}
}

// Mount registers the CRUD routes on r.
func (g *Registry) Mount(r chi.Router) {
	r.Post("/"+g.def.Name, g.create)
	r.Get("/"+g.def.Name, g.list)
	r.Get("/"+g.def.Name+"/{id}", g.get)
	r.Patch("/"+g.def.Name+"/{id}", g.patch)
	r.Delete("/"+g.def.Name+"/{id}", g.delete)
}

type tmfError struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

func (g *Registry) create(w http.ResponseWriter, r *http.Request) {
	var in map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{"400", "malformed " + g.def.Name})
		return
	}
	for _, f := range g.def.Required {
		if v, ok := in[f]; !ok || v == "" {
			writeJSON(w, http.StatusBadRequest, tmfError{"400", f + " required"})
			return
		}
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := g.def.IDPrefix + "-" + hex.EncodeToString(b)
	in["id"] = id
	in["href"] = g.base + "/" + g.def.Name + "/" + id
	now := time.Now().UTC().Format(time.RFC3339)
	in["created"], in["lastUpdate"] = now, now
	g.mu.Lock()
	g.records[id] = in
	g.mu.Unlock()
	g.emitter.Emit(r.Context(), eventName(g.def.Name)+"CreateEvent", in)
	writeJSON(w, http.StatusCreated, in)
}

func (g *Registry) list(w http.ResponseWriter, r *http.Request) {
	// Exact-match filtering on any top-level string field.
	q := r.URL.Query()
	g.mu.RLock()
	out := []map[string]interface{}{}
	for _, rec := range g.records {
		match := true
		for k, vs := range q {
			if s, ok := rec[k].(string); !ok || len(vs) == 0 || s != vs[0] {
				match = false
				break
			}
		}
		if match {
			out = append(out, rec)
		}
	}
	g.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

func (g *Registry) get(w http.ResponseWriter, r *http.Request) {
	g.mu.RLock()
	rec, ok := g.records[chi.URLParam(r, "id")]
	g.mu.RUnlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, tmfError{"404", g.def.Name + " not found"})
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

// patch is JSON merge-patch on top-level fields (id/href immutable).
func (g *Registry) patch(w http.ResponseWriter, r *http.Request) {
	var in map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{"400", "malformed patch"})
		return
	}
	id := chi.URLParam(r, "id")
	g.mu.Lock()
	rec, ok := g.records[id]
	if ok {
		for k, v := range in {
			if k == "id" || k == "href" || k == "created" {
				continue
			}
			rec[k] = v
		}
		rec["lastUpdate"] = time.Now().UTC().Format(time.RFC3339)
	}
	g.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, tmfError{"404", g.def.Name + " not found"})
		return
	}
	g.emitter.Emit(r.Context(), eventName(g.def.Name)+"AttributeValueChangeEvent", rec)
	writeJSON(w, http.StatusOK, rec)
}

func (g *Registry) delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	g.mu.Lock()
	_, ok := g.records[id]
	delete(g.records, id)
	g.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, tmfError{"404", g.def.Name + " not found"})
		return
	}
	g.emitter.Emit(r.Context(), eventName(g.def.Name)+"DeleteEvent", map[string]string{"id": id})
	w.WriteHeader(http.StatusNoContent)
}

func eventName(entity string) string {
	return strings.ToUpper(entity[:1]) + entity[1:]
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
