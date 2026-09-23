package devices

import "testing"

func TestMarketingName(t *testing.T) {
	if got := MarketingName("iPhone15,4"); got != "iPhone 15" {
		t.Fatalf("got %s", got)
	}
	if got := MarketingName("iPhone99,1"); got != "iPhone99,1" {
		t.Fatalf("unknown should pass through, got %s", got)
	}
}
