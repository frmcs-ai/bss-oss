// Chain composes the south-side writers into the one Provisioner the
// TMF664 server drives. Ordering is load-bearing, same rule as
// Nudr.Provision's internal ordering: 5GC credentials + connectivity
// land first, the IMS subscription second — an IMS registration
// cannot succeed before its (shared) key set exists, and a failed
// IMS write must not leave the 5GC half missing (the retry PATCH
// converges both, both sides being PUT/upsert-idempotent).
package south

import (
	"context"
	"errors"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

// Chain is the composed provisioner. Hss may be nil (no IMS core in
// this deployment) — an activation carrying an ims characteristic is
// then refused loudly rather than half-applied.
type Chain struct {
	Nudr *Nudr
	Hss  *Hss
}

// Provision implements north.Provisioner.
func (c *Chain) Provision(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	if p.IMS != nil && c.Hss == nil {
		return errors.New("south: profile carries ims but south.hss.url is not configured — refusing a half-activation")
	}
	if err := c.Nudr.Provision(ctx, p, provRef); err != nil {
		return err
	}
	if c.Hss != nil {
		return c.Hss.Provision(ctx, p, provRef)
	}
	return nil
}
