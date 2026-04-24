// Package rate computes the target messages-per-second at any given moment,
// given a configured mode (diurnal / peak-sustained / constant), peak TPS,
// and jitter. It intentionally doesn't do any pacing — it just tells the
// workers "this many msgs/sec right now". Workers pace themselves against
// this via a 10ms tick loop.
package rate

import (
	"math/rand"
	"sync"
	"time"

	"github.com/acceldata-demo/upi-datagen/internal/generator"
)

type Mode string

const (
	ModeDiurnal       Mode = "diurnal"        // two humps + night floor, avg ~40% of peak
	ModePeakSustained Mode = "peak-sustained" // pin at peakTPS with jitter
	ModeConstant      Mode = "constant"       // pin at avgTPS with jitter
)

type Controller struct {
	mode      Mode
	peakTPS   float64
	avgTPS    float64
	jitterPct float64

	mu     sync.Mutex
	r      *rand.Rand
	istLoc *time.Location
}

func New(mode Mode, peakTPS, avgTPS, jitterPct float64, seed int64) *Controller {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+30*60)
	}
	return &Controller{
		mode:      mode,
		peakTPS:   peakTPS,
		avgTPS:    avgTPS,
		jitterPct: jitterPct,
		r:         rand.New(rand.NewSource(seed)),
		istLoc:    loc,
	}
}

// Current returns the target TPS for "right now". Callers should divide by
// the worker count to get per-worker pacing.
func (c *Controller) Current(now time.Time) float64 {
	var base float64
	switch c.mode {
	case ModePeakSustained:
		base = c.peakTPS
	case ModeConstant:
		base = c.avgTPS
	default: // diurnal
		h := float64(now.In(c.istLoc).Hour()) + float64(now.In(c.istLoc).Minute())/60.0
		base = c.peakTPS * generator.DiurnalMultiplier(h)
	}
	c.mu.Lock()
	j := 1.0 + (c.r.Float64()*2-1)*c.jitterPct/100.0
	c.mu.Unlock()
	return base * j
}
