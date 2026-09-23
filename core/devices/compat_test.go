package devices

import "testing"

func TestCompatGate(t *testing.T) {
	if err := compatGate("99.0", "27.0"); err == nil {
		t.Fatal("expected INCOMPATIBLE_OS")
	}
	if err := compatGate("12.0", "27.0"); err != nil {
		t.Fatal(err)
	}
	if err := compatGate("", "27.0"); err != nil {
		t.Fatal(err)
	}
	if err := compatGate("17.6", "17.5.1"); err == nil {
		t.Fatal("17.6 must not fit 17.5.1")
	}
}
