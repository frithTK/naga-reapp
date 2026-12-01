package apple

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/rpc"
)

func authRetryTool(t *testing.T, emptyAttempts int, final string) (string, string) {
	t.Helper()
	count := filepath.Join(t.TempDir(), "attempts")
	bin := downloadTool(t, fmt.Sprintf(`#!/bin/sh
set -eu
naga_attempt_file=%q
naga_attempt=0
if [ -f "$naga_attempt_file" ]; then
  read -r naga_attempt < "$naga_attempt_file"
fi
naga_attempt=$((naga_attempt + 1))
printf '%%s\n' "$naga_attempt" > "$naga_attempt_file"
echo 'SAP session established'
echo 'sending auth request'
if [ "$naga_attempt" -le %d ]; then
  echo 'Error: login failed' >&2
  echo 'unexpected response: empty response (HTTP 204 No Content)' >&2
  echo 'password=synthetic-private-password' >&2
  exit 1
fi
%s
`, count, emptyAttempts, final))
	return bin, count
}

func TestLoginRetriesOnlyEmptyAuthenticationResponses(t *testing.T) {
	for _, tc := range []struct {
		name, final, code, state string
		empty, attempts          int
	}{
		{"recovers to 2fa", "echo 'login rejected' >&2; exit 1", "", "needs_2fa", 2, 3},
		{"recovers to success", `echo '{"email":"synthetic@example.invalid"}'`, "", "logged_in", 1, 2},
		{"bounded retries", "exit 0", rerr.AppleAuthUnavailable, "", 10, 3},
		{"2fa is not retried", "echo 'login rejected' >&2; exit 1", "", "needs_2fa", 0, 1},
		{"unknown error is not retried", "echo 'unknown response' >&2; exit 1", rerr.AppleServiceChanged, "", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin, count := authRetryTool(t, tc.empty, tc.final)
			var logs bytes.Buffer
			var stages []string
			c := New(bin, "", slog.New(slog.NewTextHandler(&logs, nil)), rpc.NewSerial(0), func(event string, params any) {
				if event == "auth.stage" {
					stages = append(stages, params.(map[string]any)["stage"].(string))
				}
			}, env.Paths{})
			start, err := c.loginWithRetries(context.Background(), "synthetic@example.invalid", "synthetic-private-password", "", []time.Duration{0, 0})
			if tc.code != "" {
				if e, ok := err.(*rerr.E); !ok || e.Code != tc.code {
					t.Fatalf("want %s, got %v", tc.code, err)
				}
			} else if err != nil || start.State != tc.state {
				t.Fatalf("want %s, got %v, %v", tc.state, start, err)
			}
			data, err := os.ReadFile(count)
			if err != nil || strings.TrimSpace(string(data)) != fmt.Sprint(tc.attempts) {
				t.Fatalf("wrong attempt count: %q, %v", data, err)
			}
			if !strings.Contains(strings.Join(stages, ","), "sap_done,authenticate") {
				t.Fatal("auth stages from stdout were lost")
			}
			if strings.Contains(logs.String(), "synthetic-private-password") || strings.Contains(logs.String(), "synthetic@example.invalid") {
				t.Fatal("authentication log contains credentials")
			}
			if tc.code != "" && !strings.Contains(logs.String(), tc.code) {
				t.Fatal("authentication failure classification missing from log")
			}
		})
	}
}

func TestLoginCancellationInterruptsRetryDelay(t *testing.T) {
	bin, count := authRetryTool(t, 10, "exit 0")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c := New(bin, "", nil, rpc.NewSerial(0), func(event string, params any) {
		if event == "auth.stage" && params.(map[string]any)["stage"] == "retry" {
			cancel()
		}
	}, env.Paths{})
	_, err := c.loginWithRetries(ctx, "synthetic@example.invalid", "synthetic", "", []time.Duration{time.Hour})
	if e, ok := err.(*rerr.E); !ok || e.Code != rerr.Cancelled {
		t.Fatalf("cancellation lost: %v", err)
	}
	data, _ := os.ReadFile(count)
	if strings.TrimSpace(string(data)) != "1" {
		t.Fatal("cancelled login retried")
	}
}
