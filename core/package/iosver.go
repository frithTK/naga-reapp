package ipa

import (
	"regexp"
	"strconv"
	"strings"
)

var iosBits = regexp.MustCompile(`\d+`)

type Triple struct {
	Major, Minor, Patch int
}

func Parse(s string) Triple {
	parts := iosBits.FindAllString(s, 3)
	var t Triple
	if len(parts) > 0 {
		t.Major, _ = strconv.Atoi(parts[0])
	}
	if len(parts) > 1 {
		t.Minor, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		t.Patch, _ = strconv.Atoi(parts[2])
	}
	return t
}

func SameRelease(a, b string) bool {
	pa := Parse(a)
	pb := Parse(b)
	return !pa.Less(pb) && !pb.Less(pa)
}

func (a Triple) Less(b Triple) bool {
	if a.Major != b.Major {
		return a.Major < b.Major
	}
	if a.Minor != b.Minor {
		return a.Minor < b.Minor
	}
	return a.Patch < b.Patch
}

// TooNew reports whether minOS is strictly newer than deviceOS.
// Empty either side is not a block.
func TooNew(minOS, deviceOS string) bool {
	if strings.TrimSpace(minOS) == "" || strings.TrimSpace(deviceOS) == "" {
		return false
	}
	min := Parse(minOS)
	dev := Parse(deviceOS)
	return dev.Less(min)
}
