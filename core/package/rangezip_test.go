package ipa

import (
	"os"
	"testing"
)

func TestMinimumOSFromTail(t *testing.T) {
	path := writeIPA(t, xmlInfoPlist("com.naga.demo", "1.0", "1", "17.6"), false, false)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MinimumOS(memReader{b})
	if err != nil {
		t.Fatal(err)
	}
	if got != "17.6" {
		t.Fatalf("got %q", got)
	}
}

func TestMinimumOSPrefixIsNotCompatible(t *testing.T) {
	path := writeIPA(t, xmlInfoPlist("com.naga.demo", "1.0", "1", "17.6"), false, false)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 2048
	if len(b) < n {
		n = len(b) / 2
	}
	if _, err := MinimumOS(memReader{b[:n]}); err == nil {
		t.Fatal("prefix must not look compatible")
	}
}

type memReader struct{ b []byte }

func (m memReader) Size() int64 { return int64(len(m.b)) }

func (m memReader) ReadAt(off int64, n int) ([]byte, error) {
	if off < 0 || off > int64(len(m.b)) {
		return nil, os.ErrInvalid
	}
	end := off + int64(n)
	if end > int64(len(m.b)) {
		end = int64(len(m.b))
	}
	out := make([]byte, end-off)
	copy(out, m.b[off:end])
	return out, nil
}
