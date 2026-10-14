package execx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type Result struct {
	Stdout string
	Stderr string
	Code   int
	Err    error
}

func (r Result) Combined() string {
	if r.Stdout == "" {
		return r.Stderr
	}
	if r.Stderr == "" {
		return r.Stdout
	}
	return r.Stdout + "\n" + r.Stderr
}

type Options struct {
	Timeout    time.Duration
	WaitDelay  time.Duration
	Env        []string
	Dir        string
	Setpgid    bool
	OnStderr   func(line string)
	OnStdout   func(line string)
	OnProcess  func(*os.Process)
	ExtraFiles []*os.File
}

func Run(ctx context.Context, bin string, args []string, opts Options) Result {
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.ExtraFiles = opts.ExtraFiles
	cmd.WaitDelay = opts.WaitDelay
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if len(opts.Env) > 0 {
		cmd.Env = opts.Env
	}
	if opts.Setpgid {
		applySetpgid(cmd)
	}
	applyNoWindow(cmd)

	stdin, err := os.Open(os.DevNull)
	if err != nil {
		return Result{Err: err, Code: -1}
	}
	defer stdin.Close()
	cmd.Stdin = stdin

	var stdout, stderr bytes.Buffer
	if opts.OnStdout != nil {
		cmd.Stdout = io.MultiWriter(&stdout, &lineWriter{fn: opts.OnStdout})
	} else {
		cmd.Stdout = &stdout
	}
	if opts.OnStderr != nil {
		cmd.Stderr = io.MultiWriter(&stderr, &lineWriter{fn: opts.OnStderr})
	} else {
		cmd.Stderr = &stderr
	}

	if err := cmd.Start(); err != nil {
		return Result{Err: err, Code: -1}
	}
	if opts.OnProcess != nil && cmd.Process != nil {
		opts.OnProcess(cmd.Process)
	}
	err = cmd.Wait()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String(), Err: err}
	if cmd.ProcessState != nil {
		res.Code = cmd.ProcessState.ExitCode()
	} else if err != nil {
		res.Code = -1
	}
	return res
}

type lineWriter struct {
	mu  sync.Mutex
	buf []byte
	fn  func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		j := bytes.IndexByte(w.buf, '\r')
		cut := -1
		sep := 1
		if i >= 0 && (j < 0 || i <= j) {
			cut = i
		} else if j >= 0 {
			cut = j
		}
		if cut < 0 {
			break
		}
		line := string(w.buf[:cut])
		w.buf = w.buf[cut+sep:]
		if line != "" {
			w.fn(line)
		}
	}
	return len(p), nil
}

// FirstJSON returns the first JSON value in s that is not a go-ios log line.
func FirstJSON(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if looksJSON(s) && !isLogLine(s) {
		return s
	}
	var chunk strings.Builder
	in := false
	depth := 0
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if !in {
			if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
				if isLogLine(t) {
					continue
				}
				in = true
				chunk.Reset()
				chunk.WriteString(t)
				depth = jsonDepth(t)
				if depth <= 0 && json.Valid([]byte(t)) {
					return t
				}
				continue
			}
			continue
		}
		chunk.WriteByte('\n')
		chunk.WriteString(t)
		depth += jsonDepth(t)
		if depth <= 0 {
			out := chunk.String()
			if json.Valid([]byte(out)) {
				return out
			}
			in = false
		}
	}
	out := chunk.String()
	if json.Valid([]byte(out)) {
		return out
	}
	return ""
}

func looksJSON(s string) bool {
	return (strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")) && json.Valid([]byte(s))
}

func isLogLine(s string) bool {
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil {
		return false
	}
	_, hasLevel := m["level"]
	_, hasTime := m["time"]
	return hasLevel && hasTime
}

func jsonDepth(s string) int {
	d := 0
	inStr := false
	esc := false
	for _, c := range s {
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			d++
		case '}', ']':
			d--
		}
	}
	return d
}

func DecodeJSON(s string, dest any) bool {
	raw := FirstJSON(s)
	if raw == "" {
		return false
	}
	return json.Unmarshal([]byte(raw), dest) == nil
}
