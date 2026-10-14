package env

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Paths struct {
	Root        string
	Ipatool     string
	IOS         string
	AppleBridge string
	LogFile     string
	IPADir      string
	StateDir    string
	IconsDir    string
	MetaDir     string
}

func Resolve(ipatoolFlag, iosFlag, logFlag string) Paths {
	migrateStateDir()
	root := findRoot()
	state := defaultStateDir()
	p := Paths{Root: root, StateDir: state}
	p.Ipatool = firstExisting(append([]string{ipatoolFlag}, toolBeside(root, "ipatool")...)...)
	p.IOS = firstExisting(append([]string{iosFlag}, toolBeside(root, "ios")...)...)
	p.AppleBridge = FindAppleBridge(root, "")
	if logFlag != "" {
		p.LogFile = logFlag
	} else {
		p.LogFile = defaultLogPath()
	}
	legacyIPA := filepath.Join(state, "ipa")
	p.IPADir = PlaceIPADir(state)
	_ = os.MkdirAll(p.IPADir, 0o700)
	secureASCIIIPAParent(p.IPADir)
	lockIPADir(p.IPADir)
	if p.IPADir != legacyIPA {
		copyIPALibrary(legacyIPA, p.IPADir)
	}
	p.IconsDir = filepath.Join(state, "icons")
	p.MetaDir = filepath.Join(state, "meta")
	return p
}

// FindAppleBridge never consults PATH. An explicit development override must
// resolve on its own; a bad override must not silently run a bundled binary.
func FindAppleBridge(root, explicit string) string {
	if explicit == "" {
		explicit = os.Getenv("NAGA_APPLE_BRIDGE")
	}
	candidates := []string{explicit}
	if explicit == "" {
		name := "naga-apple-bridge"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		candidates = []string{filepath.Join(root, name), filepath.Join(root, "tools", "bin", name)}
	}
	for _, path := range candidates {
		if path == "" {
			continue
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		info, err := os.Stat(absolute)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			continue
		}
		return absolute
	}
	return ""
}

// PlaceIPADir returns an ASCII directory for IPA files. A non-ASCII state
// dir (unicode $HOME) is relocated to /var/tmp/naga-restore-<uid>/ipa so
// ipatool -o never sees runes >127. os.TempDir() is often tmpfs.
func PlaceIPADir(stateDir string) string {
	dir := filepath.Join(stateDir, "ipa")
	if !HasNonASCII(dir) {
		return dir
	}
	return FallbackIPADir(runtime.GOOS, os.Getenv("ProgramData"), os.Getuid())
}

// FallbackIPADir is the ASCII IPA directory used when stateDir itself is not ASCII.
func FallbackIPADir(goos, programData string, uid int) string {
	if goos == "windows" {
		base := programData
		if base == "" {
			base = `C:\ProgramData`
		}
		return filepath.Join(base, "naga-restore", "ipa")
	}
	return filepath.Join("/var/tmp", fmt.Sprintf("naga-restore-%d", uid), "ipa")
}

func secureASCIIIPAParent(ipaDir string) {
	parent := filepath.Dir(ipaDir)
	base := filepath.Base(parent)
	if strings.HasPrefix(base, "naga-restore-") && strings.HasPrefix(parent, "/var/tmp/") {
		_ = os.MkdirAll(parent, 0o700)
		_ = os.Chmod(parent, 0o700)
	}
}

func copyIPALibrary(src, dst string) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	_ = os.MkdirAll(dst, 0o700)
	_ = os.Chmod(dst, 0o700)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".ipa") && !strings.HasSuffix(strings.ToLower(name), ".ipa.json") {
			continue
		}
		to := filepath.Join(dst, name)
		if _, err := os.Stat(to); err == nil {
			continue
		}
		if err := copyFile(filepath.Join(src, name), to); err != nil {
			continue
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func findRoot() string {
	if v := os.Getenv("NAGA_ROOT"); v != "" {
		return v
	}
	if v := os.Getenv("RESTORE_ROOT"); v != "" {
		return v
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		for i := 0; i < 6; i++ {
			if looksLikeRoot(dir) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	wd, _ := os.Getwd()
	dir := wd
	for i := 0; i < 6; i++ {
		if looksLikeRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return wd
}

func toolBeside(root, name string) []string {
	bin := filepath.Join(root, "tools", "bin")
	return []string{
		filepath.Join(bin, name),
		filepath.Join(bin, name+".exe"),
	}
}

func looksLikeRoot(dir string) bool {
	for _, name := range []string{"ipatool", "ipatool.exe"} {
		if _, err := os.Stat(filepath.Join(dir, "tools", "bin", name)); err == nil {
			return true
		}
	}
	return false
}

func lockIPADir(dir string) {
	if runtime.GOOS != "windows" {
		_ = os.Chmod(dir, 0o700)
		return
	}
	userBytes, err := exec.Command("whoami").Output()
	if err != nil {
		return
	}
	user := strings.TrimSpace(string(userBytes))
	if user == "" {
		return
	}
	for _, d := range []string{filepath.Dir(dir), dir} {
		_ = exec.Command("icacls", d, "/inheritance:r",
			"/grant:r", `SYSTEM:(OI)(CI)F`,
			"/grant:r", `Administrators:(OI)(CI)F`,
			"/grant:r", user+":(OI)(CI)F",
		).Run()
	}
}

func firstExisting(cands ...string) string {
	for _, c := range cands {
		if c == "" {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if len(cands) > 0 {
		return cands[0]
	}
	return ""
}

func defaultStateDir() string {
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, "naga-restore")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "naga-restore")
}

func oldStateDir() string {
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, "restore")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "restore")
}

func migrateStateDir() {
	dst := defaultStateDir()
	if _, err := os.Stat(dst); err == nil {
		return
	}
	src := oldStateDir()
	st, err := os.Stat(src)
	if err != nil || !st.IsDir() {
		return
	}
	_ = os.Rename(src, dst)
}

func defaultLogPath() string {
	return filepath.Join(defaultStateDir(), "core.log")
}

func DefaultConfigDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "naga-restore")
}

func HasCyrillic(p string) bool {
	return strings.ContainsFunc(p, func(r rune) bool {
		return r >= 0x0400 && r <= 0x04FF
	})
}

func HasNonASCII(p string) bool {
	return strings.ContainsFunc(p, func(r rune) bool {
		return r > 127
	})
}

// LatinCopy copies src to an ASCII-only path. Prefers ipaDir when that
// directory is ASCII; otherwise uses a temp dir. cleanup removes the copy.
func LatinCopy(src, ipaDir string) (dst string, cleanup func(), err error) {
	cleanup = func() {}
	dir := ipaDir
	useTemp := dir == "" || HasNonASCII(dir)
	if useTemp {
		tmp, e := os.MkdirTemp("", "naga-ipa-")
		if e != nil {
			return "", cleanup, fmt.Errorf("temp: %w", e)
		}
		dir = tmp
		cleanup = func() { _ = os.RemoveAll(tmp) }
	}
	dst = filepath.Join(dir, fmt.Sprintf("naga-install-%d.ipa", time.Now().UnixNano()))
	if !useTemp {
		cleanup = func() { _ = os.Remove(dst) }
	}
	in, e := os.Open(src)
	if e != nil {
		cleanup()
		cleanup = func() {}
		return "", cleanup, e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if e != nil {
		cleanup()
		cleanup = func() {}
		return "", cleanup, e
	}
	_, e = io.Copy(out, in)
	cerr := out.Close()
	if e != nil || cerr != nil {
		cleanup()
		cleanup = func() {}
		if e != nil {
			return "", cleanup, e
		}
		return "", cleanup, cerr
	}
	return dst, cleanup, nil
}
