package catalog

import "testing"

// Pricing is keyed by model id and maintained by hand; a renamed or removed
// model must fail here rather than silently quote nothing.
func TestPricingIdsExist(t *testing.T) {
	if err := loadPrices(); err != nil {
		t.Fatal(err)
	}
	for id, p := range prices.Models {
		if _, err := Find(id); err != nil {
			t.Errorf("pricing for unknown model %q", id)
		}
		if len(p.Variants) == 0 {
			t.Errorf("%s: no price variants", id)
		}
		for _, v := range p.Variants {
			if v.Credits <= 0 {
				t.Errorf("%s: variant %q costs %v credits", id, v.Label, v.Credits)
			}
		}
	}
	if CreditUSD() <= 0 {
		t.Error("credit_usd missing")
	}
}
