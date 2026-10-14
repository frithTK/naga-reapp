package ipa

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	plist "howett.net/plist"

	rerr "restore/core/errors"
)

type Info struct {
	BundleID             string   `json:"bundle_id"`
	DisplayName          string   `json:"display_name,omitempty"`
	IconFiles            []string `json:"-"`
	ShortVersion         string   `json:"bundle_short_version"`
	BundleVersion        string   `json:"bundle_version"`
	MinimumOS            string   `json:"minimum_os_version"`
	DeviceFamilies       []string `json:"device_families,omitempty"`
	RequiredCapabilities []string `json:"required_capabilities,omitempty"`
	Size                 int64    `json:"size,omitempty"`
	HasITunesMetadata    bool     `json:"has_itunes_metadata"`
	HasSinf              bool     `json:"has_sinf"`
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
	file, err := os.Open(path)
	if err != nil {
		return nil, rerr.New(rerr.InvalidPath, "это не пакет приложения").WithRaw(path)
	}
	defer file.Close()
	return InspectFile(file)
}

// InspectFile reads the exact opened package without reopening its pathname.
func InspectFile(file *os.File) (*Info, error) {
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, rerr.New(rerr.InvalidPath, "это не пакет приложения")
	}
	zr, err := zip.NewReader(file, st.Size())
	if err != nil {
		return nil, rerr.New(rerr.InvalidPath, "это не пакет приложения")
	}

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
	raw, err := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
	if err != nil {
		return nil, rerr.New(rerr.InvalidPath, "не удалось прочитать Info.plist").WithRaw(err.Error())
	}
	if len(raw) > 1<<20 {
		return nil, rerr.New(rerr.InvalidPath, "Info.plist слишком большой")
	}
	if err := decodeInfoPlist(raw, out); err != nil {
		return nil, err
	}
	out.Size = st.Size()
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
	out.DisplayName = strVal(m, "CFBundleDisplayName")
	if out.DisplayName == "" {
		out.DisplayName = strVal(m, "CFBundleName")
	}
	out.ShortVersion = strVal(m, "CFBundleShortVersionString")
	out.BundleVersion = strVal(m, "CFBundleVersion")
	out.MinimumOS = strVal(m, "MinimumOSVersion")
	out.DeviceFamilies = deviceFamilies(m["UIDeviceFamily"])
	out.RequiredCapabilities = requiredCaps(m["UIRequiredDeviceCapabilities"])
	out.IconFiles = iconFileNames(m)
	return nil
}

func iconFileNames(m map[string]any) []string {
	var out []string
	add := func(value any) {
		switch v := value.(type) {
		case string:
			if v != "" {
				out = append(out, v)
			}
		case []any:
			for _, item := range v {
				if name, ok := item.(string); ok && name != "" {
					out = append(out, name)
				}
			}
		}
	}
	add(m["CFBundleIconFile"])
	add(m["CFBundleIconFiles"])
	for _, key := range []string{"CFBundleIcons", "CFBundleIcons~ipad"} {
		icons, _ := m[key].(map[string]any)
		primary, _ := icons["CFBundlePrimaryIcon"].(map[string]any)
		add(primary["CFBundleIconFiles"])
		add(primary["CFBundleIconName"])
	}
	return out
}

func deviceFamilies(v any) []string {
	var nums []any
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		nums = t
	default:
		nums = []any{t}
	}
	var out []string
	seen := map[string]bool{}
	for _, n := range nums {
		name := ""
		switch x := n.(type) {
		case uint64:
			name = familyNum(int(x))
		case int64:
			name = familyNum(int(x))
		case int:
			name = familyNum(x)
		case float64:
			name = familyNum(int(x))
		case string:
			name = familyNum(atoi(x))
		}
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func familyNum(n int) string {
	switch n {
	case 1:
		return "iphone"
	case 2:
		return "ipad"
	default:
		return ""
	}
}

func atoi(s string) int {
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func requiredCaps(v any) []string {
	switch t := v.(type) {
	case []any:
		var out []string
		for _, item := range t {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case map[string]any:
		var out []string
		for k, val := range t {
			if on, ok := val.(bool); ok && on && k != "" {
				out = append(out, k)
			}
		}
		return out
	default:
		return nil
	}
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
