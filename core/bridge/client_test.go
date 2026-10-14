//go:build linux

package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The helper is a real child process: pipe blocking, reaping, malformed stdout
// and process death cannot be exercised by a mock io.Reader.
func TestBridgeHelper(t *testing.T) {
	mode := os.Getenv("NAGA_BRIDGE_HELPER")
	if mode == "" {
		return
	}
	if mode == "owner" {
		bin, _ := os.Executable()
		c := New(bin, Options{Args: []string{"-test.run=^TestBridgeHelper$"}, Env: append(os.Environ(), "NAGA_BRIDGE_HELPER=hang")})
		if _, err := c.Start(context.Background()); err != nil {
			os.Exit(4)
		}
		c.mu.Lock()
		pid := c.current.cmd.Process.Pid
		c.mu.Unlock()
		fmt.Fprintln(os.Stdout, pid)
		for {
			time.Sleep(time.Hour)
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	emit := func(value any) { mu.Lock(); defer mu.Unlock(); _ = json.NewEncoder(os.Stdout).Encode(value) }
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var request struct {
			ID     int64          `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil {
			os.Exit(3)
		}
		if request.Method == "bridge.ping" {
			version := ProtocolVersion
			revision := UpstreamRevision
			if mode == "version" {
				version++
			}
			if mode == "revision" {
				revision = "synthetic-private-revision"
			}
			emit(map[string]any{"id": request.ID, "ok": true, "result": Info{version, revision, map[string]bool{"device_probe": true}}})
			continue
		}
		switch request.Method {
		case "bad":
			mu.Lock()
			fmt.Fprintln(os.Stdout, "synthetic-private-native-output")
			mu.Unlock()
		case "oversize":
			mu.Lock()
			fmt.Fprintln(os.Stdout, strings.Repeat("x", maxResponseBytes+1))
			mu.Unlock()
		case "wait":
			// Keep pending until the process is explicitly closed or killed.
		case "error":
			emit(map[string]any{"id": request.ID, "ok": false, "error": map[string]string{"code": "DEVICE_LOCKED", "message": "synthetic-private-error", "raw": "synthetic-private-raw"}})
		case "emit":
			emit(map[string]any{"event": "test.event", "params": map[string]bool{"safe": true}})
			emit(map[string]any{"id": request.ID, "ok": true, "result": map[string]bool{"ok": true}})
		default:
			wg.Add(1)
			go func(id int64, params map[string]any) {
				defer wg.Done()
				if delay, ok := params["delay_ms"].(float64); ok {
					time.Sleep(time.Duration(delay) * time.Millisecond)
				}
				fmt.Fprintln(os.Stderr, "synthetic-private-stderr")
				emit(map[string]any{"id": id, "ok": true, "result": params})
			}(request.ID, request.Params)
		}
	}
	if mode == "hang" {
		for {
			time.Sleep(time.Hour)
		}
	}
	wg.Wait()
	os.Exit(0)
}

func helperClient(t *testing.T, mode string, options Options) *Client {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	options.Args = []string{"-test.run=^TestBridgeHelper$"}
	options.Env = append(os.Environ(), "NAGA_BRIDGE_HELPER="+mode)
	options.HandshakeTimeout = 2 * time.Second
	if options.CloseTimeout == 0 {
		options.CloseTimeout = 100 * time.Millisecond
	}
	c := New(bin, options)
	t.Cleanup(c.Close)
	return c
}

func startHelper(t *testing.T, c *Client) Info {
	t.Helper()
	info, err := c.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func callContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestConcurrentResponsesAndTimeout(t *testing.T) {
	c := helperClient(t, "normal", Options{})
	info := startHelper(t, c)
	info.Capabilities["device_probe"] = false
	if !startHelper(t, c).Capabilities["device_probe"] {
		t.Fatal("caller mutated cached capabilities")
	}
	type answer struct {
		value int
		err   error
	}
	answers := make(chan answer, 2)
	for _, n := range []int{1, 2} {
		go func(n int) {
			var out struct {
				Value int `json:"value"`
			}
			err := c.Call(callContext(t), "echo", map[string]int{"value": n, "delay_ms": (2 - n) * 150}, &out)
			answers <- answer{out.Value, err}
		}(n)
	}
	first, second := <-answers, <-answers
	if first.err != nil || second.err != nil || first.value != 2 || second.value != 1 {
		t.Fatalf("out of order correlation failed: %+v %+v", first, second)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.Call(ctx, "echo", map[string]int{"delay_ms": 100}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	// Late replies must not complete a newer request or poison the session.
	var out map[string]int
	if err := c.Call(callContext(t), "echo", map[string]int{"value": 7, "delay_ms": 150}, &out); err != nil || out["value"] != 7 {
		t.Fatalf("after timeout: %v %+v", err, out)
	}
}

func TestProtocolAndErrorIsolation(t *testing.T) {
	for _, method := range []string{"bad", "oversize", "error"} {
		t.Run(method, func(t *testing.T) {
			c := helperClient(t, "normal", Options{})
			startHelper(t, c)
			err := c.Call(callContext(t), method, nil, nil)
			if err == nil || strings.Contains(err.Error(), "synthetic-private") {
				t.Fatalf("unsafe error: %v", err)
			}
			if method == "error" {
				var e *Error
				if !errors.As(err, &e) || e.Code != "DEVICE_LOCKED" {
					t.Fatalf("wrong domain error: %v", err)
				}
			} else if err != ErrProtocol {
				t.Fatalf("wrong protocol error: %v", err)
			}
		})
	}
	for _, mode := range []string{"version", "revision"} {
		c := helperClient(t, mode, Options{})
		if _, err := c.Start(callContext(t)); err != ErrVersion {
			t.Fatalf("%s mismatch: %v", mode, err)
		}
	}
}

func TestBoundedPendingAndRestart(t *testing.T) {
	c := helperClient(t, "normal", Options{MaxPending: 1})
	startHelper(t, c)
	c.mu.Lock()
	old := c.current
	c.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- c.Call(callContext(t), "wait", nil, nil) }()
	deadline := time.After(time.Second)
	for {
		old.mu.Lock()
		count := len(old.pending)
		old.mu.Unlock()
		if count == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("no pending request")
		case <-time.After(time.Millisecond):
		}
	}
	if err := c.Call(callContext(t), "echo", nil, nil); err != ErrBusy {
		t.Fatalf("bound: %v", err)
	}
	if err := killProcessTree(old.cmd); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != ErrExited {
			t.Fatalf("death: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("pending call survived process death")
	}
	startHelper(t, c)
	c.finish(old, ErrExited) // Old generation's delayed teardown cannot detach new.
	if err := c.Call(callContext(t), "emit", nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-c.Events():
		if event.Generation <= old.generation || event.Name != "test.event" {
			t.Fatalf("wrong generation: %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("event missing")
	}
}

func TestCloseKillsUnresponsiveProcess(t *testing.T) {
	c := helperClient(t, "hang", Options{})
	startHelper(t, c)
	c.mu.Lock()
	child := c.current
	c.mu.Unlock()
	started := time.Now()
	c.Close()
	if time.Since(started) > time.Second {
		t.Fatal("close exceeded deadline")
	}
	select {
	case <-child.processDone:
	default:
		t.Fatal("child not reaped")
	}
	if err := c.Call(context.Background(), "echo", nil, nil); err != ErrClosed {
		t.Fatalf("closed call: %v", err)
	}
}

func TestOldProcessEOFCannotDetachNewSession(t *testing.T) {
	c := helperClient(t, "normal", Options{})
	startHelper(t, c)
	c.mu.Lock()
	old := c.current
	c.current = nil // Simulate replacement before the old reader observes EOF.
	c.mu.Unlock()
	t.Cleanup(func() { c.closeSession(old) })
	startHelper(t, c)
	if err := killProcessTree(old.cmd); err != nil {
		t.Fatal(err)
	}
	select {
	case <-old.done:
	case <-time.After(time.Second):
		t.Fatal("old reader did not observe EOF")
	}
	var result map[string]int
	if err := c.Call(callContext(t), "echo", map[string]int{"value": 9}, &result); err != nil || result["value"] != 9 {
		t.Fatalf("old EOF damaged new session: %v", err)
	}
}

func TestUnexpectedOwnerDeathStopsBridge(t *testing.T) {
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	owner := exec.Command(bin, "-test.run=^TestBridgeHelper$")
	owner.Env = append(os.Environ(), "NAGA_BRIDGE_HELPER=owner")
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Process.Kill(); _ = owner.Wait() }()
	ready := make(chan int, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		pid, _ := strconv.Atoi(strings.TrimSpace(line))
		ready <- pid
	}()
	var pid int
	select {
	case pid = <-ready:
		if pid <= 0 {
			t.Fatal("owner did not start bridge")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("owner startup timed out")
	}
	child, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	defer child.Kill()
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		// Reparented zombies may await PID 1, but cannot execute or hold fds.
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if os.IsNotExist(err) {
			return
		}
		if end := strings.LastIndex(string(data), ")"); end >= 0 {
			fields := strings.Fields(string(data)[end+1:])
			if len(fields) > 0 && (fields[0] == "Z" || fields[0] == "X") {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("bridge remained running after owner SIGKILL")
}
