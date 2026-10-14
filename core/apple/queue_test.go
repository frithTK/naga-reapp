package apple

import (
	"context"
	"testing"
	"time"

	rerr "restore/core/errors"
	"restore/core/rpc"
)

func TestCancelledQueueDoesNotPretendLoginSucceeded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Client{StoreQ: rpc.NewSerial(0), Bin: "must-not-execute"}
	start, err := c.loginAttempt(ctx, "synthetic@example.invalid", "synthetic-password", "")
	if start != nil || err == nil {
		t.Fatalf("login unexpectedly succeeded: %v", start)
	}
	if e, ok := err.(*rerr.E); !ok || e.Code != rerr.Cancelled {
		t.Fatalf("wrong error: %v", err)
	}
	res := c.storeRun(ctx, false, time.Second, "auth", "info")
	if res.Code == 0 || res.Err == nil {
		t.Fatal("cancelled store operation looks successful")
	}
}

func TestQueuedCancellationPreservesDomainError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Client{StoreQ: rpc.NewSerial(0), Bin: "must-not-execute"}
	for name, call := range map[string]func() error{
		"status":   func() error { _, err := c.Status(ctx); return err },
		"logout":   func() error { return c.Logout(ctx) },
		"probe":    func() error { _, err := c.Probe(ctx); return err },
		"lookup":   func() error { _, err := c.Lookup(ctx, "synthetic", "name"); return err },
		"versions": func() error { _, err := c.Versions(ctx, 1); return err },
		"license":  func() error { return c.ClaimLicense(ctx, 1, "com.naga.synthetic", true, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			if e, ok := err.(*rerr.E); !ok || e.Code != rerr.Cancelled {
				t.Fatalf("lost cancellation: %v", err)
			}
		})
	}
}
