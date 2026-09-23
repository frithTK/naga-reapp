package env_test

import (
	"testing"

	"restore/core/env"
)

func TestCountryFromStoreFront(t *testing.T) {
	if got := env.CountryFromStoreFront("143480-2,34"); got != "TR" {
		t.Fatalf("got %s", got)
	}
	if got := env.CountryFromStoreFront("143441"); got != "US" {
		t.Fatalf("got %s", got)
	}
	if got := env.CountryFromStoreFront("143469"); got != "RU" {
		t.Fatalf("got %s", got)
	}
	if got := env.CountryFromStoreFront("999999"); got != "" {
		t.Fatalf("unknown should be empty, got %s", got)
	}
}
