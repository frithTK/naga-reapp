package devices

import (
	"context"
	"testing"
	"time"

	rerr "restore/core/errors"
	"restore/core/rpc"
)

func TestCancelledDeviceQueueReturnsDomainError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Client{Queue: rpc.NewSerial(0), Bin: "must-not-execute"}
	res := c.run(ctx, []string{"list"}, time.Second)
	err := deviceErr(res)
	if res.Code == 0 || err == nil {
		t.Fatal("cancelled device operation looks successful")
	}
	if e, ok := err.(*rerr.E); !ok || e.Code != rerr.Cancelled {
		t.Fatalf("wrong error: %v", err)
	}
}
