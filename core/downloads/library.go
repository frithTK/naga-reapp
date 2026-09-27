package downloads

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	ipa "restore/core/package"
)

type Item struct {
	Path      string `json:"path"`
	FileName  string `json:"file_name"`
	Size      int64  `json:"size"`
	Modified  string `json:"modified"`
	AppID     int64  `json:"app_id,omitempty"`
	BundleID  string `json:"bundle_id,omitempty"`
	Version   string `json:"version,omitempty"`
	VersionID string `json:"version_id,omitempty"`
	Name      string `json:"name,omitempty"`
	IconPath  string `json:"icon_path,omitempty"`
	Email     string `json:"email,omitempty"`
}

type Sidecar struct {
	AppID     int64  `json:"app_id,omitempty"`
	VersionID string `json:"version_id,omitempty"`
	BundleID  string `json:"bundle_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
	SavedAt   string `json:"saved_at,omitempty"`
	Email     string `json:"email,omitempty"`
}

func List(dir string) ([]Item, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Item{}, nil
		}
		return nil, rerr.New(rerr.Internal, "не удалось прочитать папку загрузок").WithRaw(err.Error())
	}
	var out []Item
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".ipa") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		item := Item{
			Path:     path,
			FileName: e.Name(),
			Size:     st.Size(),
			Modified: st.ModTime().UTC().Format(time.RFC3339),
		}
		bundle, vid, ver := ParseIPAName(e.Name())
		item.BundleID, item.VersionID, item.Version = bundle, vid, ver
		if sc, ok := readSidecar(path); ok {
			if sc.AppID != 0 {
				item.AppID = sc.AppID
			}
			if sc.VersionID != "" {
				item.VersionID = sc.VersionID
			}
			if sc.BundleID != "" {
				item.BundleID = sc.BundleID
			}
			if sc.Name != "" {
				item.Name = sc.Name
			}
			if sc.Version != "" {
				item.Version = sc.Version
			}
			item.Email = sc.Email
		}
		out = append(out, item)
	}
	return out, nil
}

func Remove(dir, path string) error {
	if path == "" {
		return rerr.New(rerr.InvalidPath, "не указан путь")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return rerr.New(rerr.InvalidPath, "плохой путь")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return rerr.New(rerr.Internal, "нет папки загрузок")
	}
	if abs != root && !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
		return rerr.New(rerr.Internal, "можно удалять только пакеты из папки загрузок")
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return rerr.New(rerr.Internal, "не удалось удалить пакет").WithRaw(err.Error())
	}
	_ = os.Remove(abs + ".json")
	return nil
}

type ImportResult struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	BundleID string `json:"bundle_id"`
	HasSinf  bool   `json:"has_sinf"`
}

// AllowInstall reports whether a library IPA may be sent to the phone.
// An empty saved email is a local import. A saved email with no current session is refused.
func AllowInstall(saved, current string) bool {
	saved = strings.TrimSpace(saved)
	current = strings.TrimSpace(current)
	if saved == "" {
		return true
	}
	if current == "" {
		return false
	}
	return strings.EqualFold(saved, current)
}

func Import(dir, src string) (ImportResult, error) {
	if dir == "" || src == "" {
		return ImportResult{}, rerr.New(rerr.InvalidPath, "не указан пакет")
	}
	st, err := os.Stat(src)
	if err != nil || st.IsDir() {
		return ImportResult{}, rerr.New(rerr.InvalidPath, "это не пакет приложения")
	}
	info, err := ipa.Inspect(src)
	if err != nil {
		return ImportResult{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ImportResult{}, rerr.New(rerr.Internal, "не удалось создать каталог пакетов").WithRaw(err.Error())
	}
	name := importFileName(info)
	dest := filepath.Join(dir, name)
	if _, err := os.Stat(dest); err == nil {
		return ImportResult{}, rerr.New(rerr.InvalidPath, "такой пакет уже в библиотеке")
	}
	if err := copyFile(src, dest); err != nil {
		_ = os.Remove(dest)
		return ImportResult{}, err
	}
	display := info.DisplayName
	if display == "" {
		display = info.BundleID
	}
	WriteSidecar(dest, Sidecar{
		BundleID: info.BundleID,
		Name:     display,
		Version:  info.ShortVersion,
	})
	return ImportResult{
		Path:     dest,
		Name:     display,
		Version:  info.ShortVersion,
		BundleID: info.BundleID,
		HasSinf:  info.HasSinf,
	}, nil
}

func importFileName(info *ipa.Info) string {
	bundle := info.BundleID
	if bundle == "" || env.HasNonASCII(bundle) {
		bundle = "import"
	}
	ver := info.ShortVersion
	if ver == "" || env.HasNonASCII(ver) {
		ver = "0"
	}
	return sanitizeFilePart(bundle) + "_" + sanitizeFilePart(ver) + ".ipa"
}

func sanitizeFilePart(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		default:
			return r
		}
	}, s)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return rerr.New(rerr.InvalidPath, "это не пакет приложения").WithRaw(err.Error())
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return rerr.New(rerr.Internal, "не удалось скопировать пакет").WithRaw(err.Error())
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dst)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return nil
}

func InspectCopy(path string) (ImportResult, error) {
	info, err := ipa.Inspect(path)
	if err != nil {
		return ImportResult{}, err
	}
	display := info.DisplayName
	if display == "" {
		display = info.BundleID
	}
	return ImportResult{
		Path:     path,
		Name:     display,
		Version:  info.ShortVersion,
		BundleID: info.BundleID,
		HasSinf:  info.HasSinf,
	}, nil
}

func WriteSidecar(ipaPath string, sc Sidecar) {
	if sc.SavedAt == "" {
		sc.SavedAt = time.Now().UTC().Format(time.RFC3339)
	}
	b, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(ipaPath+".json", b, 0o600)
}

func ExtractIcon(ipaPath, dest string) string {
	if dest == "" {
		return ""
	}
	if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
		return dest
	}
	zr, err := zip.OpenReader(ipaPath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	var best *zip.File
	var bestSize int64
	for _, f := range zr.File {
		name := f.Name
		if !strings.Contains(name, ".app/") {
			continue
		}
		base := strings.ToLower(filepath.Base(name))
		if !strings.HasPrefix(base, "appicon") || !strings.HasSuffix(base, ".png") {
			continue
		}
		if int64(f.UncompressedSize64) > bestSize {
			best = f
			bestSize = int64(f.UncompressedSize64)
		}
	}
	if best == nil {
		return ""
	}
	rc, err := best.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, 2<<20))
	if err != nil || len(b) == 0 {
		return ""
	}
	_ = os.MkdirAll(filepath.Dir(dest), 0o700)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return ""
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return ""
	}
	return dest
}

func ParseIPAName(name string) (bundleID, versionID, version string) {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	parts := strings.Split(base, "_")
	if len(parts) < 3 {
		if len(parts) == 2 {
			return parts[0], parts[1], ""
		}
		return base, "", ""
	}
	version = parts[len(parts)-1]
	versionID = parts[len(parts)-2]
	bundleID = strings.Join(parts[:len(parts)-2], "_")
	return bundleID, versionID, version
}

func readSidecar(ipaPath string) (Sidecar, bool) {
	b, err := os.ReadFile(ipaPath + ".json")
	if err != nil {
		return Sidecar{}, false
	}
	var sc Sidecar
	if json.Unmarshal(b, &sc) != nil {
		return Sidecar{}, false
	}
	return sc, true
}

func DirSafe(dir string) string {
	return dir
}
