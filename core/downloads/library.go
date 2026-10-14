package downloads

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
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
		if id, err := strconv.ParseInt(bundle, 10, 64); err == nil && id > 0 {
			item.AppID = id
			item.BundleID = ""
		}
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
		// Repair display data for older downloads without rewriting ownership
		// sidecars: an install may already have captured that exact metadata.
		if info, err := ipa.Inspect(path); err == nil {
			if info.BundleID != "" {
				item.BundleID = info.BundleID
			}
			if info.ShortVersion != "" {
				item.Version = info.ShortVersion
			}
			if info.DisplayName != "" && (item.Name == "" || item.Name == bundle || item.Name == item.BundleID) {
				item.Name = info.DisplayName
			}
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

// ReadInstallSidecar distinguishes a local import from unreadable/corrupt
// ownership metadata. A corrupt sidecar must not silently become an import.
func ReadInstallSidecar(path string) (Sidecar, error) {
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return Sidecar{}, invalidSource()
	}
	defer parent.Close()
	sidecar, _, _, err := readInstallMetadata(parent, filepath.Base(path)+".json")
	return sidecar, err
}

func decodeInstallMetadata(data []byte) (Sidecar, error) {
	var sidecar Sidecar
	trimmed := strings.TrimSpace(string(data))
	if !strings.HasPrefix(trimmed, "{") || json.Unmarshal(data, &sidecar) != nil {
		return Sidecar{}, invalidSource()
	}
	sidecar.Email = strings.TrimSpace(sidecar.Email)
	if (sidecar.AppID != 0 || sidecar.VersionID != "") && sidecar.Email == "" {
		return Sidecar{}, invalidSource()
	}
	return sidecar, nil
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

func WriteSidecar(ipaPath string, sc Sidecar) error {
	if sc.SavedAt == "" {
		sc.SavedAt = time.Now().UTC().Format(time.RFC3339)
	}
	b, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return err
	}
	parent, err := os.OpenRoot(filepath.Dir(ipaPath))
	if err != nil {
		return invalidSource()
	}
	defer parent.Close()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	name := ".metadata-" + hex.EncodeToString(nonce[:])
	file, err := parent.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return invalidSource()
	}
	defer parent.Remove(name)
	_, err = file.Write(b)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = parent.Rename(name, filepath.Base(ipaPath)+".json")
	}
	if err == nil {
		err = syncMetadata(parent)
	}
	if err != nil {
		return invalidSource()
	}
	return nil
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
