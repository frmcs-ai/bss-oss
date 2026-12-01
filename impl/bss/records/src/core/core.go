// Package core consolidates the pure-registry BSS slots — party
// (TMF632), account (TMF666), customer-bill (TMF678) — into one
// process on their standard base paths. Phase-1 consolidation: three
// slots, one binary; a slot graduates to its own service the moment it
// grows behaviour beyond CRUD (the registry package is the seam).
package core

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/registry"
)

// Router mounts all three registries.
func Router(emitter *events.Emitter) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	mounts := []struct {
		base string
		def  registry.Def
	}{
		{"/tmf-api/party/v4", registry.Def{Name: "individual", IDPrefix: "party", Required: []string{"givenName", "familyName"}}},
		{"/tmf-api/accountManagement/v4", registry.Def{Name: "billingAccount", IDPrefix: "acct", Required: []string{"name", "relatedParty"}}},
		{"/tmf-api/customerBillManagement/v4", registry.Def{Name: "customerBill", IDPrefix: "bill", Required: []string{"billingAccount"}}},
	}
	for _, m := range mounts {
		reg := registry.New(m.def, m.base, emitter)
		r.Route(m.base, reg.Mount)
	}
	return r
}
