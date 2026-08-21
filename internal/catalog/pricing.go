package catalog

// pricing.go — what a model costs, in credits.
//
// kie.ai publishes a rate card on the website but not in llms.txt, so pricing
// lives in its own hand-maintained file: regenerating catalog.json from the
// docs must never wipe it. Credits are the authoritative number - the account
// is debited in credits - and USD is derived from them, not stored per row.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed pricing.json
var pricingJSON []byte

// Variant is one row of the rate card: a resolution, duration or quality tier
// with its own price.
type Variant struct {
	Label   string  `json:"label"`
	Credits float64 `json:"credits"`
}

// Pricing is a model's rate card. Unit says what Credits are charged per:
// "second" of output, "video"/"image" generated, or "upscale".
type Pricing struct {
	Unit     string    `json:"unit"`
	Note     string    `json:"note,omitempty"`
	Variants []Variant `json:"variants"`
}

type priceFile struct {
	Source    string              `json:"source"`
	Updated   string              `json:"updated"`
	CreditUSD float64             `json:"credit_usd"`
	Note      string              `json:"note"`
	Models    map[string]*Pricing `json:"models"`
}

var (
	priceOnce sync.Once
	prices    priceFile
	priceErr  error
)

func loadPrices() error {
	priceOnce.Do(func() {
		if err := json.Unmarshal(pricingJSON, &prices); err != nil {
			priceErr = fmt.Errorf("embedded pricing is unreadable: %w", err)
		}
	})
	return priceErr
}

// CreditUSD is what one credit costs in USD.
func CreditUSD() float64 {
	if loadPrices() != nil {
		return 0
	}
	return prices.CreditUSD
}

// PricingSource is the page the rate card was transcribed from, and the date
// it was last checked.
func PricingSource() (url, updated string) {
	_ = loadPrices()
	return prices.Source, prices.Updated
}

// PricingFor returns the rate card for a model, or nil when it has not been
// transcribed yet. A missing entry means unknown, never free.
func PricingFor(id string) *Pricing {
	if loadPrices() != nil {
		return nil
	}
	return prices.Models[id]
}

// Price is the model's rate card, or nil when unknown.
func (m *Model) Price() *Pricing { return PricingFor(m.Id) }

// Range is the cheapest and dearest variant.
func (p *Pricing) Range() (lo, hi float64) {
	if p == nil || len(p.Variants) == 0 {
		return 0, 0
	}
	lo, hi = p.Variants[0].Credits, p.Variants[0].Credits
	for _, v := range p.Variants[1:] {
		if v.Credits < lo {
			lo = v.Credits
		}
		if v.Credits > hi {
			hi = v.Credits
		}
	}
	return lo, hi
}

// Max is the dearest variant, which is what an estimate should quote when the
// caller has not said which tier they want: overshooting a budget check is
// recoverable, undershooting it is a surprise bill.
func (p *Pricing) Max() float64 {
	_, hi := p.Range()
	return hi
}

// Suffix marks the billing unit in a compact table: "16/s" reads differently
// from "16" and the difference is the whole cost.
func (p *Pricing) Suffix() string {
	if p == nil {
		return ""
	}
	switch p.Unit {
	case "second":
		return "/s"
	case "image":
		return "/img"
	default:
		return ""
	}
}

// Short renders the rate card as one cell: "16/s", "4.5-20/s", "55-220".
func (p *Pricing) Short() string {
	if p == nil || len(p.Variants) == 0 {
		return ""
	}
	lo, hi := p.Range()
	if lo == hi {
		return Credits(lo) + p.Suffix()
	}
	return Credits(lo) + "-" + Credits(hi) + p.Suffix()
}

// USD converts credits at the published rate.
func USD(credits float64) float64 { return credits * CreditUSD() }

// Credits trims the trailing ".0" that a float prints for whole numbers, so a
// column of prices lines up the way a rate card does.
func Credits(c float64) string {
	s := fmt.Sprintf("%.2f", c)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
