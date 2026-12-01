package anomaly

import (
	"testing"
	"time"
)

// seasonal returns sample i of a deterministic seasonal series with a
// small alternating jitter so the robust spread is non-zero.
func seasonal(i int) float64 {
	shape := []float64{10, 12, 14, 16, 14, 12, 10, 8}
	v := shape[i%len(shape)]
	if i%2 == 0 {
		return v + 0.1
	}
	return v - 0.1
}

func feed(t *testing.T, d *Detector, series string, values []float64) (raised, cleared int, events []Event) {
	t.Helper()
	base := time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)
	for i, v := range values {
		ev := d.Observe(series, base.Add(time.Duration(i)*15*time.Second), v)
		if ev == nil {
			continue
		}
		events = append(events, *ev)
		switch ev.Kind {
		case Raised:
			raised++
		case Cleared:
			cleared++
		}
	}
	return raised, cleared, events
}

func TestDetectorTable(t *testing.T) {
	cfg := DetectorConfig{SeasonLength: 8, ZThreshold: 4, MinBreaches: 2, ClearWindows: 5}
	warm := 48 // six full seasons

	mk := func(n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = seasonal(i)
		}
		return out
	}

	cases := []struct {
		name           string
		values         []float64
		wantRaised     int
		wantCleared    int
		wantFinalState bool // anomalous at end
	}{
		{
			name:   "clean seasonal series never raises",
			values: mk(warm + 40),
		},
		{
			name: "step raises exactly once then clears after recovery",
			values: func() []float64 {
				vs := mk(warm)
				for i := 0; i < 10; i++ { // step +50 for 10 windows
					vs = append(vs, seasonal(warm+i)+50)
				}
				for i := 10; i < 30; i++ { // back to baseline
					vs = append(vs, seasonal(warm+i))
				}
				return vs
			}(),
			wantRaised:  1,
			wantCleared: 1,
		},
		{
			name: "spike shorter than deadband does not raise",
			values: func() []float64 {
				vs := mk(warm)
				vs = append(vs, seasonal(warm)+50) // one breaching window < MinBreaches
				for i := 1; i < 20; i++ {
					vs = append(vs, seasonal(warm+i))
				}
				return vs
			}(),
		},
		{
			name: "sustained step raises once and stays anomalous",
			values: func() []float64 {
				vs := mk(warm)
				for i := 0; i < 25; i++ {
					vs = append(vs, seasonal(warm+i)+50)
				}
				return vs
			}(),
			wantRaised:     1,
			wantFinalState: true,
		},
		{
			name: "brief dip below threshold does not clear early",
			values: func() []float64 {
				vs := mk(warm)
				for i := 0; i < 5; i++ {
					vs = append(vs, seasonal(warm+i)+50)
				}
				// In band for fewer than ClearWindows, then anomalous again.
				for i := 5; i < 8; i++ {
					vs = append(vs, seasonal(warm+i))
				}
				for i := 8; i < 20; i++ {
					vs = append(vs, seasonal(warm+i)+50)
				}
				return vs
			}(),
			wantRaised:     1, // no second raise, no clear
			wantFinalState: true,
		},
		{
			name: "no detection while cold",
			values: func() []float64 {
				vs := make([]float64, 0, 8)
				for i := 0; i < 4; i++ {
					vs = append(vs, seasonal(i))
				}
				for i := 4; i < 8; i++ { // wild values inside the first season
					vs = append(vs, seasonal(i)+1000)
				}
				return vs
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDetector(cfg)
			raised, cleared, events := feed(t, d, "s", tc.values)
			if raised != tc.wantRaised || cleared != tc.wantCleared {
				t.Fatalf("raised=%d cleared=%d, want %d/%d (events: %+v)",
					raised, cleared, tc.wantRaised, tc.wantCleared, events)
			}
			snap := d.Snapshot()
			if len(snap) != 1 {
				t.Fatalf("snapshot: %+v", snap)
			}
			if snap[0].Anomalous != tc.wantFinalState {
				t.Fatalf("final anomalous=%v, want %v", snap[0].Anomalous, tc.wantFinalState)
			}
		})
	}
}

func TestDetectorZeroSpreadBaselineClipsZ(t *testing.T) {
	// A flat-zero failure counter is a legitimate baseline; a jump off
	// it must breach with z clipped at 2× threshold (the CRITICAL class).
	cfg := DetectorConfig{SeasonLength: 4, ZThreshold: 4, MinBreaches: 2, ClearWindows: 2}
	d := NewDetector(cfg)
	vs := make([]float64, 8) // all zero, two seasons
	vs = append(vs, 5, 5)    // step
	raised, _, events := feed(t, d, "flat", vs)
	if raised != 1 {
		t.Fatalf("raised=%d, want 1 (events %+v)", raised, events)
	}
	if events[0].Z != 2*cfg.ZThreshold {
		t.Fatalf("z=%v, want clipped %v", events[0].Z, 2*cfg.ZThreshold)
	}
}

func TestDetectorSeriesAreIndependent(t *testing.T) {
	cfg := DetectorConfig{SeasonLength: 4, ZThreshold: 4, MinBreaches: 2, ClearWindows: 2}
	d := NewDetector(cfg)
	flat := make([]float64, 12)
	spiky := append(append([]float64{}, flat[:8]...), 9, 9, 0, 0)
	rA, cA, _ := feed(t, d, "a", spiky)
	rB, cB, _ := feed(t, d, "b", flat)
	if rA != 1 || cA != 1 {
		t.Fatalf("series a: raised=%d cleared=%d, want 1/1", rA, cA)
	}
	if rB != 0 || cB != 0 {
		t.Fatalf("series b must be untouched: raised=%d cleared=%d", rB, cB)
	}
}
