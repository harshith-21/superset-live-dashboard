package generator

import (
	"encoding/json"
	"math/rand"
	"time"

	"github.com/google/uuid"
)

// Txn is the wire-format payload we emit onto the Kafka topic. JSON tags
// follow snake_case because that's what Pinot's ingestion transforms key off
// by default.
type Txn struct {
	TxnID            string   `json:"txn_id"`
	FromVPA          string   `json:"from_vpa"`
	ToVPA            string   `json:"to_vpa"`
	FromBank         string   `json:"from_bank"`
	ToBank           string   `json:"to_bank"`
	Amount           float64  `json:"amount"`
	Currency         string   `json:"currency"`
	Status           string   `json:"status"`
	FailureReason    *string  `json:"failure_reason"`
	Device           string   `json:"device"`
	App              string   `json:"app"`
	City             string   `json:"city"`
	Area             string   `json:"area"`
	Lat              float64  `json:"lat"`
	Lon              float64  `json:"lon"`
	MerchantCategory string   `json:"merchant_category"`
	IsP2P            bool     `json:"is_p2p"`
	TS               int64    `json:"ts"` // epoch ms, matches Pinot schema
}

// Generator is safe for concurrent use only if each caller holds its own
// *rand.Rand. We pass the rand in on Next() to avoid mutex contention.
type Generator struct {
	pools *Pools
}

func New(pools *Pools) *Generator {
	return &Generator{pools: pools}
}

// Next returns a fresh Txn. No pooling/reuse — a Txn is ~200 bytes and Go's
// escape analysis keeps most of it on the stack through the JSON encoder.
func (g *Generator) Next(r *rand.Rand, now time.Time) *Txn {
	fromIdx := g.pools.PickUser(r)
	from := g.pools.Users[fromIdx]

	var toVPA, toBank, city, area, merchantCat string
	var lat, lon float64
	var isP2P bool

	// ~40% of txns are P2P (user → user). Rest are user → merchant. The
	// underlying ratio also falls out of merchantCategoryWeights which caps
	// "P2P" around 42% — we keep the two aligned so the dashboard's P2P
	// share stays self-consistent.
	if r.Float64() < 0.40 {
		toIdx := g.pools.PickUser(r)
		// Avoid self-payment; very cheap retry.
		if toIdx == fromIdx {
			toIdx = (toIdx + 1) % len(g.pools.Users)
		}
		to := g.pools.Users[toIdx]
		toVPA, toBank = to.VPA, to.Bank
		isP2P = true
		merchantCat = "P2P"
		// Use the sender's home city 70% of the time (same-city P2P dominant),
		// else a random popular city for the geo-map variety.
		if r.Float64() < 0.70 {
			city = from.HomeCity
		} else {
			city = weightedPick(r, cityWeights).name
		}
		// Area/lat/lon for P2P: approximate using a random hotspot in that city.
		for _, cw := range cityWeights {
			if cw.val.name == city {
				a := cw.val.areas[r.Intn(len(cw.val.areas))]
				area = a.name
				lat = a.lat + (r.Float64()-0.5)*0.03
				lon = a.lon + (r.Float64()-0.5)*0.03
				break
			}
		}
	} else {
		mIdx := g.pools.PickMerchant(r)
		m := g.pools.Merchants[mIdx]
		toVPA, toBank = m.VPA, m.Bank
		city, area, lat, lon = m.City, m.Area, m.Lat, m.Lon
		merchantCat = m.Category
		isP2P = false
	}

	status := weightedPick(r, statusWeights)
	var failureReason *string
	if status == "FAILED" {
		fr := weightedPick(r, failureReasonWeights)
		failureReason = &fr
	}

	return &Txn{
		TxnID:            uuid.NewString(),
		FromVPA:          from.VPA,
		ToVPA:            toVPA,
		FromBank:         from.Bank,
		ToBank:           toBank,
		Amount:           sampleAmount(r),
		Currency:         "INR",
		Status:           status,
		FailureReason:    failureReason,
		Device:           from.Device,
		App:              weightedPick(r, appWeights),
		City:             city,
		Area:             area,
		Lat:              lat,
		Lon:              lon,
		MerchantCategory: merchantCat,
		IsP2P:            isP2P,
		TS:               now.UnixMilli(),
	}
}

// Marshal returns a JSON-encoded byte slice for Kafka send. We avoid the
// default json.Marshal globally in the hot path to keep the tag lookup cost
// bounded — but for ~30k msgs/sec on modern hardware it's still plenty fast.
func Marshal(t *Txn) ([]byte, error) {
	return json.Marshal(t)
}
