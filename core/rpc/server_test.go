package rpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"restore/core/rpc"
)

func TestPingAndEOF(t *testing.T) {
	srv := rpc.NewServer(nil)
	srv.Handle("core.ping", func(ctx context.Context, params json.RawMessage) (any, error) {
		return map[string]any{"version": rpc.Version}, nil
	})
	in := strings.NewReader(`{"id":1,"method":"core.ping"}` + "\n")
	var out bytes.Buffer
	if err := srv.Serve(in, &out); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	line := strings.TrimSpace(out.String())
	if strings.Count(line, "\n") > 0 {
		t.Fatalf("expected one line, got %q", out.String())
	}
	var resp rpc.Response
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK {
		t.Fatalf("not ok: %+v", resp)
	}
}

func TestSerialOrder(t *testing.T) {
	s := rpc.NewSerial(20 * time.Millisecond)
	order := make(chan int, 2)
	go func() {
		_ = s.Do(context.Background(), func() error {
			order <- 1
			time.Sleep(30 * time.Millisecond)
			return nil
		})
	}()
	time.Sleep(5 * time.Millisecond)
	_ = s.Do(context.Background(), func() error {
		order <- 2
		return nil
	})
	if <-order != 1 || <-order != 2 {
		t.Fatal("not serialized")
	}
}
