package env

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

const maxLogBytes = 5 * 1024 * 1024

type rotating struct {
	mu   sync.Mutex
	path string
	f    *os.File
}

func OpenLogger(path string) (*slog.Logger, io.Closer, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return slog.Default(), nopCloser{}, err
	}
	w := &rotating{path: path}
	if err := w.open(); err != nil {
		return slog.Default(), nopCloser{}, err
	}
	h := slog.NewTextHandler(io.MultiWriter(os.Stderr, w), &slog.HandlerOptions{Level: slog.LevelInfo})
	return slog.New(h), w, nil
}

func (r *rotating) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return len(p), nil
	}
	st, err := r.f.Stat()
	if err == nil && st.Size()+int64(len(p)) > maxLogBytes {
		_ = r.f.Close()
		_ = os.Rename(r.path, r.path+".old")
		if err := r.openLocked(); err != nil {
			return 0, err
		}
	}
	return r.f.Write(p)
}

func (r *rotating) open() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.openLocked()
}

func (r *rotating) openLocked() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	r.f = f
	return nil
}

func (r *rotating) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f != nil {
		return r.f.Close()
	}
	return nil
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
