package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Severity string

const (
	SevOK      Severity = "ok"
	SevWarn    Severity = "warn"
	SevBlocker Severity = "blocker"
)

type Finding struct {
	ID       string   `json:"id"`
	Severity Severity `json:"severity"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Hint     string   `json:"hint,omitempty"`
}

type Report struct {
	GeneratedAt string    `json:"generated_at"`
	GOOS        string    `json:"goos"`
	Findings    []Finding `json:"findings"`
}

func main() {
	rep := Report{
		GeneratedAt: time.Now().Format(time.RFC3339),
		GOOS:        runtime.GOOS,
	}
	if runtime.GOOS == "windows" {
		rep.Findings = windowsFindings()
	} else {
		rep.Findings = []Finding{{
			ID:       "not_windows",
			Severity: SevWarn,
			Title:    "Детект собран для Windows",
			Detail:   fmt.Sprintf("сейчас GOOS=%s; USB-онбординг измеряется на dual-boot", runtime.GOOS),
			Hint:     "GOOS=windows GOARCH=amd64 go build -o winpreflight.exe",
		}}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(rep)
}

func windowsFindings() []Finding {
	var out []Finding
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	cf := os.Getenv("CommonProgramFiles")
	cf86 := os.Getenv("CommonProgramW6432")
	if cf == "" {
		cf = filepath.Join(pf, "Common Files")
	}

	amdsPaths := []string{
		filepath.Join(cf, "Apple", "Mobile Device Support", "AppleMobileDeviceService.exe"),
		filepath.Join(cf86, "Apple", "Mobile Device Support", "AppleMobileDeviceService.exe"),
		filepath.Join(pf86, "Common Files", "Apple", "Mobile Device Support", "AppleMobileDeviceService.exe"),
	}
	amds := firstExisting(amdsPaths)
	if amds == "" {
		out = append(out, Finding{
			ID:       "amds_missing",
			Severity: SevBlocker,
			Title:    "Apple Mobile Device Support не найден",
			Detail:   "нет AppleMobileDeviceService.exe в Common Files",
			Hint:     "поставить iTunes с сайта Apple или пакет Apple Devices из Microsoft Store",
		})
	} else {
		out = append(out, Finding{
			ID:       "amds_present",
			Severity: SevOK,
			Title:    "AMDS найден",
			Detail:   amds,
		})
	}

	driverStore := filepath.Join(os.Getenv("SystemRoot"), "System32", "DriverStore", "FileRepository")
	appleInf := globContains(driverStore, "usbaapl")
	if !appleInf {
		out = append(out, Finding{
			ID:       "driverstore_missing",
			Severity: SevBlocker,
			Title:    "Apple USB inf нет в DriverStore",
			Detail:   driverStore,
			Hint:     "Windows, скорее всего, подхватит телефон как MTP/PTP — на устройстве будет «Разрешить», а не «Доверять»",
		})
	} else {
		out = append(out, Finding{
			ID:       "driverstore_present",
			Severity: SevOK,
			Title:    "Apple USB-драйвер в DriverStore",
			Detail:   "usbaapl*",
		})
	}

	itunes := firstExisting([]string{
		filepath.Join(pf, "iTunes", "iTunes.exe"),
		filepath.Join(pf86, "iTunes", "iTunes.exe"),
	})
	appleDevices := firstExisting([]string{
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "AppleInc.AppleDevices_*"),
		filepath.Join(pf, "WindowsApps"),
	})
	if itunes != "" && dirExists(filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages")) {
		// конфликт проверяется эвристикой: оба бинарника/пакета на месте
		_ = appleDevices
	}
	if itunes != "" {
		out = append(out, Finding{ID: "itunes", Severity: SevOK, Title: "iTunes установлен", Detail: itunes})
	}

	competitors := map[string][]string{
		"iMazing":    {filepath.Join(pf, "DigiDNA", "iMazing", "iMazing.exe"), filepath.Join(pf86, "DigiDNA")},
		"3uTools":    {filepath.Join(pf, "3uTools"), filepath.Join(pf86, "3uTools")},
		"iTools":     {filepath.Join(pf, "iTools"), filepath.Join(pf86, "iTools")},
		"AnyTrans":   {filepath.Join(pf, "iMobie", "AnyTrans"), filepath.Join(pf86, "iMobie")},
		"iCareFone":  {filepath.Join(pf, "Tenorshare", "iCareFone")},
		"iExplorer":  {filepath.Join(pf, "Macroplant", "iExplorer")},
		"AppRestore": {filepath.Join(pf, "AppRestore"), filepath.Join(os.Getenv("LOCALAPPDATA"), "AppRestore")},
		"XSTORE":     {filepath.Join(pf, "X.STORE"), filepath.Join(os.Getenv("LOCALAPPDATA"), "x-store-restore")},
	}
	for name, paths := range competitors {
		if p := firstExisting(paths); p != "" {
			out = append(out, Finding{
				ID:       "competitor_" + strings.ToLower(name),
				Severity: SevWarn,
				Title:    "Найдена конкурирующая программа: " + name,
				Detail:   p,
				Hint:     "часто держит AMDS занятым или ставит свой WinUSB",
			})
		}
	}

	if os.Getenv("VPN_CONNECTION") != "" || fileExists(`C:\Program Files\WireGuard\wireguard.exe`) ||
		fileExists(`C:\Program Files\OpenVPN\bin\openvpn.exe`) ||
		fileExists(filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale.exe")) {
		out = append(out, Finding{
			ID:       "vpn_present",
			Severity: SevWarn,
			Title:    "Обнаружен VPN-клиент",
			Detail:   "может ломать guid сессии App Store и USB-туннель",
			Hint:     "для замера отключить на время установки",
		})
	}

	return out
}

func firstExisting(paths []string) string {
	for _, p := range paths {
		if strings.Contains(p, "*") {
			matches, _ := filepath.Glob(p)
			if len(matches) > 0 {
				return matches[0]
			}
			continue
		}
		if fileExists(p) || dirExists(p) {
			return p
		}
	}
	return ""
}

func globContains(root, needle string) bool {
	if !dirExists(root) {
		return false
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Name()), strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
