package ipa

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"

	plist "howett.net/plist"

	rerr "restore/core/errors"
)

type Info struct {
	BundleID          string `json:"bundle_id"`
	ShortVersion      string `json:"bundle_short_version"`
	BundleVersion     string `json:"bundle_version"`
	MinimumOS         string `json:"minimum_os_version"`
	HasITunesMetadata bool   `json:"has_itunes_metadata"`
	HasSinf           bool   `json:"has_sinf"`
}

func ExpectedShort(path, expect string) error {
	expect = strings.TrimSpace(expect)
	if expect == "" {
		return nil
	}
	info, err := Inspect(path)
	if err != nil {
		return err
	}
	got := strings.TrimSpace(info.ShortVersion)
	if got == "" || SameRelease(got, expect) {
		return nil
	}
	return rerr.New(rerr.Internal, "скачалась другая сборка")
}

func Inspect(path string) (*Info, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, rerr.New(rerr.InvalidPath, "это не пакет приложения").WithRaw(path)
	}
	defer zr.Close()

	out := &Info{}
	var plistFile *zip.File
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		base := filepath.Base(name)
		if strings.EqualFold(base, "iTunesMetadata.plist") {
			out.HasITunesMetadata = true
		}
		if strings.HasSuffix(strings.ToLower(base), ".sinf") {
			out.HasSinf = true
		}
		if isMainInfoPlist(name) {
			plistFile = f
		}
	}
	if plistFile == nil {
		return nil, rerr.New(rerr.InvalidPath, "это не пакет приложения").
			WithHint("внутри нет Payload/*.app/Info.plist")
	}
	rc, err := plistFile.Open()
	if err != nil {
		return nil, rerr.New(rerr.InvalidPath, "не удалось прочитать Info.plist").WithRaw(err.Error())
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return nil, rerr.New(rerr.InvalidPath, "не удалось прочитать Info.plist").WithRaw(err.Error())
	}
	if err := decodeInfoPlist(raw, out); err != nil {
		return nil, err
	}
	return out, nil
}

func isMainInfoPlist(name string) bool {
	name = filepath.ToSlash(name)
	parts := strings.Split(name, "/")
	if len(parts) != 3 {
		return false
	}
	return parts[0] == "Payload" && strings.HasSuffix(parts[1], ".app") && parts[2] == "Info.plist"
}

func decodeInfoPlist(raw []byte, out *Info) error {
	var m map[string]any
	if _, err := plist.Unmarshal(raw, &m); err != nil {
		dec := plist.NewDecoder(bytes.NewReader(raw))
		if err2 := dec.Decode(&m); err2 != nil {
			return rerr.New(rerr.InvalidPath, "не удалось разобрать Info.plist").WithRaw(err.Error())
		}
	}
	out.BundleID = strVal(m, "CFBundleIdentifier")
	out.ShortVersion = strVal(m, "CFBundleShortVersionString")
	out.BundleVersion = strVal(m, "CFBundleVersion")
	out.MinimumOS = strVal(m, "MinimumOSVersion")
	return nil
}

func strVal(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return ""
	}
}
