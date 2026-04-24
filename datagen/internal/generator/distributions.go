package generator

import (
	"math"
	"math/rand"
)

type weighted[T any] struct {
	val    T
	weight float64
}

// weightedPick does a linear-scan weighted choice. Fine for the small static
// tables in pools.go (<=20 entries). For the hot-path txn generation we use
// pre-computed CDFs in pools.go instead.
func weightedPick[T any](r *rand.Rand, items []weighted[T]) T {
	total := 0.0
	for _, it := range items {
		total += it.weight
	}
	u := r.Float64() * total
	acc := 0.0
	for _, it := range items {
		acc += it.weight
		if u < acc {
			return it.val
		}
	}
	return items[len(items)-1].val
}

// Amount follows a log-normal: mean ~Rs 420, median ~Rs 180, heavy right tail
// so p99 lands in the Rs 20k–80k range (rent, tuition, travel bookings).
// About 0.5% of draws are boosted into the Rs 1L–2L range for fraud/promo flair.
func sampleAmount(r *rand.Rand) float64 {
	mu, sigma := 5.2, 1.15
	x := math.Exp(mu + sigma*normFloat(r))
	if r.Float64() < 0.005 {
		x *= 50 + r.Float64()*150
	}
	if x < 1 {
		x = 1 + r.Float64()*10
	}
	// UPI is paisa-accurate.
	return math.Round(x*100) / 100
}

// normFloat is a Box-Muller draw from N(0,1). math/rand.NormFloat64 would do,
// but keeping it explicit so we can seed-per-goroutine without sharing state.
func normFloat(r *rand.Rand) float64 {
	u1 := r.Float64()
	u2 := r.Float64()
	if u1 < 1e-12 {
		u1 = 1e-12
	}
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

// DiurnalMultiplier returns a value in [0.15, 1.0] given an IST clock time,
// shaped like real UPI traffic: two soft peaks (noon and 8 PM), 2–4 AM floor.
func DiurnalMultiplier(hourIST float64) float64 {
	g1 := math.Exp(-math.Pow(hourIST-12.5, 2) / 10.0)
	g2 := math.Exp(-math.Pow(hourIST-20.0, 2) / 6.0)
	m := math.Max(g1, 0.9*g2)
	const nightFloor = 0.15
	if m < nightFloor {
		m = nightFloor
	}
	if m > 1.0 {
		m = 1.0
	}
	return m
}

var statusWeights = []weighted[string]{
	{"SUCCESS", 970},
	{"FAILED", 20},
	{"PENDING", 10},
}

var failureReasonWeights = []weighted[string]{
	{"INSUFFICIENT_FUNDS", 40},
	{"TIMEOUT", 20},
	{"INVALID_VPA", 10},
	{"BANK_UNREACHABLE", 10},
	{"DAILY_LIMIT_EXCEEDED", 8},
	{"RISK_DECLINED", 7},
	{"DUPLICATE_TXN", 5},
}

// AppShare mirrors public UPI app-wise volume share (PhonePe-dominant).
var appWeights = []weighted[string]{
	{"PhonePe", 46},
	{"GPay", 34},
	{"Paytm", 8},
	{"BHIM", 2},
	{"CRED", 4},
	{"AmazonPay", 3},
	{"WhatsAppPay", 2},
	{"Navi", 1},
}
