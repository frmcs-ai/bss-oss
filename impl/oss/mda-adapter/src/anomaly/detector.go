// Package anomaly is the WS2 Tier A detector: a per-series seasonal
// baseline + robust z-score over Prometheus range samples, with a
// deadband (raise fast, ease slow — same shape as the AMF governor's
// state machine, but this package only *observes*; it never actuates).
// The detector is pure state-in/event-out so it is table-testable
// without Prometheus or the MnS layer.
package anomaly

import (
	"math"
	"sort"
	"sync"
	"time"
)

// DetectorConfig tunes the Tier A model.
type DetectorConfig struct {
	// SeasonLength is the number of sample buckets in one season
	// (season duration = SeasonLength × sample interval). Baselines
	// are kept per phase bucket so a daily/periodic shape is not
	// itself an anomaly.
	SeasonLength int `yaml:"seasonLength" json:"seasonLength"`
	// ZThreshold is the robust z magnitude that counts as a breach.
	ZThreshold float64 `yaml:"zThreshold" json:"zThreshold"`
	// MinBreaches is the consecutive-breach count that raises
	// (raise fast).
	MinBreaches int `yaml:"minBreaches" json:"minBreaches"`
	// ClearWindows is the consecutive in-band count that clears
	// (ease slow).
	ClearWindows int `yaml:"clearWindows" json:"clearWindows"`
	// MaxSeasons bounds per-bucket history depth.
	MaxSeasons int `yaml:"maxSeasons" json:"maxSeasons"`
}

func (c DetectorConfig) withDefaults() DetectorConfig {
	if c.SeasonLength <= 0 {
		c.SeasonLength = 40 // 10 min season at the 15 s design interval
	}
	if c.ZThreshold <= 0 {
		c.ZThreshold = 4
	}
	if c.MinBreaches <= 0 {
		c.MinBreaches = 2
	}
	if c.ClearWindows <= 0 {
		c.ClearWindows = 5
	}
	if c.MaxSeasons <= 0 {
		c.MaxSeasons = 16
	}
	return c
}

// EventKind is what the detector decided.
type EventKind string

// The two decisions.
const (
	Raised  EventKind = "RAISED"
	Cleared EventKind = "CLEARED"
)

// Event is one raise/clear decision for one series.
type Event struct {
	Series string    `json:"series"`
	Kind   EventKind `json:"kind"`
	Z      float64   `json:"z"`
	Value  float64   `json:"value"`
	Time   time.Time `json:"time"`
}

// SeriesState is the read-side snapshot of one series.
type SeriesState struct {
	Series    string    `json:"series"`
	Samples   int       `json:"samples"`
	Warm      bool      `json:"warm"`
	Baseline  float64   `json:"baseline"` // robust location (median) at the last phase
	Spread    float64   `json:"spread"`   // robust scale (1.4826×MAD)
	LastValue float64   `json:"lastValue"`
	LastZ     float64   `json:"lastZ"`
	Anomalous bool      `json:"anomalous"`
	Breaches  int       `json:"breaches"`
	OKRun     int       `json:"okRun"`
	LastSeen  time.Time `json:"lastSeen"`
}

type seriesState struct {
	buckets   [][]float64 // per-phase history, bounded by MaxSeasons
	n         int         // samples observed → phase = n % SeasonLength
	breaches  int
	okRun     int
	active    bool
	lastV     float64
	lastZ     float64
	lastMed   float64
	lastScale float64
	lastSeen  time.Time
}

// Detector holds per-series state. Safe for one writer + concurrent
// snapshot readers.
type Detector struct {
	cfg DetectorConfig

	mu    sync.RWMutex
	state map[string]*seriesState
}

// NewDetector builds a detector with defaulted config.
func NewDetector(cfg DetectorConfig) *Detector {
	return &Detector{cfg: cfg.withDefaults(), state: map[string]*seriesState{}}
}

// Config returns the effective (defaulted) config.
func (d *Detector) Config() DetectorConfig { return d.cfg }

// Observe feeds one sample of one series and returns a Raised or
// Cleared event when the deadband flips, nil otherwise. A series
// raises at most once per excursion: RAISED, then nothing until
// CLEARED.
func (d *Detector) Observe(series string, t time.Time, v float64) *Event {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, ok := d.state[series]
	if !ok {
		s = &seriesState{buckets: make([][]float64, d.cfg.SeasonLength)}
		d.state[series] = s
	}
	phase := s.n % d.cfg.SeasonLength
	med, scale, haveBase := s.baseline(phase)
	warm := s.n >= d.cfg.SeasonLength && haveBase

	z := 0.0
	if warm {
		z = robustZ(v, med, scale, d.cfg.ZThreshold)
	}
	breach := warm && math.Abs(z) >= d.cfg.ZThreshold

	var ev *Event
	if !s.active {
		if breach {
			s.breaches++
			if s.breaches >= d.cfg.MinBreaches {
				s.active = true
				s.okRun = 0
				ev = &Event{Series: series, Kind: Raised, Z: z, Value: v, Time: t}
			}
		} else {
			s.breaches = 0
		}
	} else {
		if breach {
			s.okRun = 0
		} else {
			s.okRun++
			if s.okRun >= d.cfg.ClearWindows {
				s.active = false
				s.breaches = 0
				ev = &Event{Series: series, Kind: Cleared, Z: z, Value: v, Time: t}
			}
		}
	}

	// Only in-band samples feed the baseline, so an excursion cannot
	// poison the very statistics that flagged it. Warmup samples
	// always feed it (breach is false while cold).
	if !breach {
		s.push(phase, v, d.cfg.MaxSeasons)
	}
	s.n++
	s.lastV, s.lastZ, s.lastMed, s.lastScale, s.lastSeen = v, z, med, scale, t
	return ev
}

// Snapshot returns the read-side state of every series, sorted by name.
func (d *Detector) Snapshot() []SeriesState {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]SeriesState, 0, len(d.state))
	for name, s := range d.state {
		out = append(out, SeriesState{
			Series: name, Samples: s.n, Warm: s.n >= d.cfg.SeasonLength,
			Baseline: s.lastMed, Spread: s.lastScale,
			LastValue: s.lastV, LastZ: s.lastZ,
			Anomalous: s.active, Breaches: s.breaches, OKRun: s.okRun,
			LastSeen: s.lastSeen,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Series < out[j].Series })
	return out
}

// baseline yields the robust location/scale for a phase bucket,
// falling back to all-history while the bucket is thin. Scale is
// 1.4826×MAD (the normal-consistency constant for the median absolute
// deviation); when MAD degenerates to 0 — which happens whenever more
// than half the history equals the median, not only for constant
// series — it falls back to 1.2533×mean-absolute-deviation (√(π/2),
// the consistency constant for the mean deviation). Scale 0 therefore
// means a genuinely constant baseline.
func (s *seriesState) baseline(phase int) (med, scale float64, ok bool) {
	src := s.buckets[phase]
	if len(src) < 3 {
		src = nil
		for _, b := range s.buckets {
			src = append(src, b...)
		}
	}
	if len(src) < 3 {
		return 0, 0, false
	}
	med = median(src)
	dev := make([]float64, len(src))
	sum := 0.0
	for i, x := range src {
		dev[i] = math.Abs(x - med)
		sum += dev[i]
	}
	if mad := median(dev); mad > 0 {
		return med, 1.4826 * mad, true
	}
	return med, 1.2533 * sum / float64(len(src)), true
}

func (s *seriesState) push(phase int, v float64, maxSeasons int) {
	b := append(s.buckets[phase], v)
	if len(b) > maxSeasons {
		b = b[len(b)-maxSeasons:]
	}
	s.buckets[phase] = b
}

// robustZ is (v − median) / scale. A zero-spread baseline is
// legitimate (e.g. a failure counter that is flat 0): any deviation
// from it is clipped to ±2×threshold — enough to breach and to rank
// as the CRITICAL class, without manufacturing infinities.
func robustZ(v, med, scale, thr float64) float64 {
	if scale == 0 {
		switch {
		case v == med:
			return 0
		case v > med:
			return 2 * thr
		default:
			return -2 * thr
		}
	}
	return (v - med) / scale
}

func median(xs []float64) float64 {
	cp := append([]float64(nil), xs...)
	sort.Float64s(cp)
	n := len(cp)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2
}
