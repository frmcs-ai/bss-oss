package reconciler

import (
	"context"
	"testing"
	"time"

	gen "github.com/makemytechnology/mmt-studio-core/codecs/gen/sbi/nudr_datarepository"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/south"
)

type fakeReader struct {
	am    map[string]gen.AccessAndMobilitySubscriptionData
	sel   map[string]gen.SmfSelectionSubscriptionData
	amErr map[string]error
}

func (f *fakeReader) GetAmData(_ context.Context, supi, _ string) (gen.AccessAndMobilitySubscriptionData, error) {
	if err, ok := f.amErr[supi]; ok {
		return gen.AccessAndMobilitySubscriptionData{}, err
	}
	am, ok := f.am[supi]
	if !ok {
		return gen.AccessAndMobilitySubscriptionData{}, south.ErrNotFound
	}
	return am, nil
}

func (f *fakeReader) GetSmfSelData(_ context.Context, supi, _ string) (gen.SmfSelectionSubscriptionData, error) {
	sel, ok := f.sel[supi]
	if !ok {
		return gen.SmfSelectionSubscriptionData{}, south.ErrNotFound
	}
	return sel, nil
}

func profile(supi string) mapping.SubscriberProfile {
	return mapping.SubscriberProfile{
		Supi:          supi,
		ServingPlmn:   "00101",
		DefaultSlices: []mapping.Slice{{Sst: 1, Sd: "010203"}},
		Sessions: []mapping.Session{
			{Slice: mapping.Slice{Sst: 1, Sd: "010203"}, Dnn: "internet", FiveQi: 9, ArpPriority: 8},
		},
	}
}

func storeWith(t *testing.T, profiles ...mapping.SubscriberProfile) *north.Store {
	t.Helper()
	st := north.NewStore()
	for _, p := range profiles {
		st.Create("", north.Record{Profile: p, ProvRef: "SO-1"})
	}
	return st
}

func newReconciler(st *north.Store, rd Reader) *Reconciler {
	return New(Config{Interval: time.Minute}, st, rd, events.New("", "provisioning-gateway", time.Second, nil))
}

func TestSweepCleanWhenActualMatchesExpected(t *testing.T) {
	p := profile("imsi-001010000000001")
	rd := &fakeReader{
		am:  map[string]gen.AccessAndMobilitySubscriptionData{p.Supi: mapping.ToAmData(p)},
		sel: map[string]gen.SmfSelectionSubscriptionData{p.Supi: mapping.ToSmfSelData(p)},
	}
	drifts := newReconciler(storeWith(t, p), rd).SweepOnce(context.Background())
	if len(drifts) != 0 {
		t.Fatalf("expected clean sweep, got %+v", drifts)
	}
}

func TestSweepDetectsMissing(t *testing.T) {
	p := profile("imsi-001010000000001")
	drifts := newReconciler(storeWith(t, p), &fakeReader{}).SweepOnce(context.Background())
	if len(drifts) != 2 {
		t.Fatalf("expected am+smf-sel missing, got %+v", drifts)
	}
	for _, d := range drifts {
		if d.Kind != "missing" || d.ProvRef != "SO-1" {
			t.Fatalf("bad drift: %+v", d)
		}
	}
}

func TestSweepDetectsDivergence(t *testing.T) {
	p := profile("imsi-001010000000001")
	tampered := mapping.ToAmData(p)
	// Tamper: different default slice set.
	sd := "ffffff"
	(*tampered.Nssai.DefaultSingleNssais)[0].Sd = &sd

	rd := &fakeReader{
		am:  map[string]gen.AccessAndMobilitySubscriptionData{p.Supi: tampered},
		sel: map[string]gen.SmfSelectionSubscriptionData{p.Supi: mapping.ToSmfSelData(p)},
	}
	drifts := newReconciler(storeWith(t, p), rd).SweepOnce(context.Background())
	if len(drifts) != 1 || drifts[0].Dataset != "am-data" || drifts[0].Kind != "diverged" {
		t.Fatalf("expected single am-data divergence, got %+v", drifts)
	}
}

func TestSweepSkipsUnreadableRecords(t *testing.T) {
	p1 := profile("imsi-001010000000001")
	p2 := profile("imsi-001010000000002")
	rd := &fakeReader{
		amErr: map[string]error{p1.Supi: context.DeadlineExceeded},
		am:    map[string]gen.AccessAndMobilitySubscriptionData{p2.Supi: mapping.ToAmData(p2)},
		sel:   map[string]gen.SmfSelectionSubscriptionData{p2.Supi: mapping.ToSmfSelData(p2)},
	}
	drifts := newReconciler(storeWith(t, p1, p2), rd).SweepOnce(context.Background())
	// p1 skipped on read error (no false drift); p2 clean.
	if len(drifts) != 0 {
		t.Fatalf("read errors must not produce drift, got %+v", drifts)
	}
}
