package apple

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/rpc"
)

func TestRecoveryAuthAndPreparationFailuresDoNotRestartDownload(t *testing.T) {
	for _, message := range []string{
		"download recovery session expired", "download recovery device verification required (1008)",
		"download recovery terms acceptance required (3038)", "download recovery helper unavailable",
		"download recovery authorization failed", "recovery delivery identity mismatch",
	} {
		t.Run(message, func(t *testing.T) {
			folder := t.TempDir()
			ledger := filepath.Join(folder, "commands")
			tool := downloadTool(t, "#!/bin/sh\nprintf 'download\\n' >> '"+ledger+"'\necho '"+message+"' >&2\nexit 1\n")
			failed := make(chan string, 1)
			client := New(tool, "x", nil, rpc.NewSerial(0), func(event string, params any) {
				if event == "download.failed" {
					failed <- params.(map[string]any)["error"].(*rerr.E).Code
				}
			}, env.Paths{IPADir: folder})
			if _, err := client.DownloadStart(context.Background(), 42, "123", folder, ""); err != nil {
				t.Fatal(err)
			}
			select {
			case code := <-failed:
				if !stopsDownload(code) {
					t.Fatalf("unsafe retry class %s", code)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("failure was not delivered")
			}
			// The account checks are handled separately by downloadTool.
			data, err := os.ReadFile(ledger)
			if err != nil || strings.Count(string(data), "download\n") != 1 {
				t.Fatalf("unexpected restart: %q %v", data, err)
			}
		})
	}
}

func TestRecoveryProgressDoesNotForwardNativePrivateOutput(t *testing.T) {
	folder := t.TempDir()
	tool := downloadTool(t, "#!/bin/sh\necho 'Requesting recovery info... synthetic-private-value' >&2\necho 'Preparing download authorization... synthetic-private-value' >&2\nexit 1\n")
	stages := make(chan map[string]any, 4)
	client := New(tool, "x", nil, rpc.NewSerial(0), func(event string, params any) {
		if event == "download.stage" {
			stages <- params.(map[string]any)
		}
	}, env.Paths{IPADir: folder})
	client.execDownload(context.Background(), &downloadJob{id: "fixture-job"}, []string{"download"})
	for _, expected := range []string{"recovery", "authorization"} {
		stage := <-stages
		if stage["stage"] != expected || len(stage) != 2 {
			t.Fatalf("unexpected public progress: %+v", stage)
		}
	}
}
