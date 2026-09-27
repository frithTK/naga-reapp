package service

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"restore/core/apple"
	"restore/core/devices"
	"restore/core/downloads"
	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/execx"
	ipa "restore/core/package"
	"restore/core/rpc"
)

type Service struct {
	Paths    env.Paths
	Accounts *env.Accounts
	RPC      *rpc.Server
	Apple    *apple.Client
	Devices  *devices.Client
}

func New(paths env.Paths, accounts *env.Accounts, srv *rpc.Server, ap *apple.Client, dev *devices.Client) *Service {
	s := &Service{Paths: paths, Accounts: accounts, RPC: srv, Apple: ap, Devices: dev}
	s.register()
	return s
}

func (s *Service) register() {
	s.RPC.Handle("core.ping", s.ping)
	s.RPC.Handle("device.list", s.deviceList)
	s.RPC.Handle("device.info", s.deviceInfo)
	s.RPC.Handle("device.apps", s.deviceApps)
	s.RPC.Handle("device.uninstall", s.deviceUninstall)
	s.RPC.Handle("auth.slots", s.authSlots)
	s.RPC.Handle("auth.status", s.authStatus)
	s.RPC.Handle("auth.login", s.authLogin)
	s.RPC.Handle("auth.submitCode", s.authSubmitCode)
	s.RPC.Handle("auth.cancelLogin", s.authCancel)
	s.RPC.Handle("auth.logout", s.authLogout)
	s.RPC.Handle("auth.probe", s.authProbe)
	s.RPC.Handle("account.purchases", s.accountPurchases)
	s.RPC.Handle("app.lookup", s.appLookup)
	s.RPC.Handle("app.claimLicense", s.appClaimLicense)
	s.RPC.Handle("app.versions", s.appVersions)
	s.RPC.Handle("app.versionMeta", s.appVersionMeta)
	s.RPC.Handle("app.pickCompat", s.appPickCompat)
	s.RPC.Handle("app.fit", s.appFit)
	s.RPC.Handle("catalog.apps", s.catalogApps)
	s.RPC.Handle("download.start", s.downloadStart)
	s.RPC.Handle("download.cancel", s.downloadCancel)
	s.RPC.Handle("download.pause", s.downloadPause)
	s.RPC.Handle("download.resume", s.downloadResume)
	s.RPC.Handle("install.start", s.installStart)
	s.RPC.Handle("downloads.list", s.downloadsList)
	s.RPC.Handle("downloads.remove", s.downloadsRemove)
	s.RPC.Handle("downloads.import", s.downloadsImport)
	s.RPC.Handle("downloads.inspect", s.downloadsInspect)
}

func decode[T any](params json.RawMessage) (T, error) {
	var v T
	if len(params) == 0 || string(params) == "null" {
		return v, nil
	}
	err := json.Unmarshal(params, &v)
	return v, err
}

func (s *Service) ping(ctx context.Context, _ json.RawMessage) (any, error) {
	ipatoolVer := s.Apple.ToolVersion(ctx)
	iosVer := iosVersion(ctx, s.Paths.IOS)
	bag := apple.FetchBagSnapshot(ctx)
	out := map[string]any{
		"version":   rpc.Version,
		"ipatool":   map[string]string{"path": s.Paths.Ipatool, "version": ipatoolVer},
		"ios":       map[string]string{"path": s.Paths.IOS, "version": iosVer},
		"ipa_dir":   s.Paths.IPADir,
		"log_file":  s.Paths.LogFile,
		"state_dir": s.Paths.StateDir,
		"bag": map[string]any{
			"sap_version":                bag.SAPVersion,
			"has_auth":                   bag.HasAuth,
			"has_sap_setup":              bag.HasSAPSetup,
			"has_mzfinance_volume_store": bag.HasMZFinanceVolumeStore,
		},
	}
	if bag.Unexpected {
		out["bag"].(map[string]any)["bag_unexpected"] = true
	}
	if bag.Error != "" {
		out["bag"].(map[string]any)["error"] = bag.Error
	}
	return out, nil
}

func iosVersion(ctx context.Context, bin string) string {
	res := execx.Run(ctx, bin, []string{"version"}, execx.Options{Timeout: 5 * time.Second})
	var m map[string]any
	if execx.DecodeJSON(res.Stdout, &m) {
		if v, ok := m["version"].(string); ok {
			return v
		}
	}
	if strings.Contains(res.Stdout, "1.") {
		return strings.TrimSpace(res.Stdout)
	}
	return strings.TrimSpace(res.Combined())
}

func (s *Service) deviceList(ctx context.Context, _ json.RawMessage) (any, error) {
	devs, err := s.Devices.List(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"devices": devs}, nil
}

type udidParams struct {
	UDID   string `json:"udid"`
	System bool   `json:"system"`
}

func (s *Service) deviceInfo(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[udidParams](params)
	if err != nil {
		return nil, err
	}
	return s.Devices.Info(ctx, p.UDID)
}

func (s *Service) deviceApps(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[udidParams](params)
	if err != nil {
		return nil, err
	}
	apps, err := s.Devices.Apps(ctx, p.UDID, p.System)
	if err != nil {
		return nil, err
	}
	return map[string]any{"apps": apps}, nil
}

type uninstallParams struct {
	UDID     string `json:"udid"`
	BundleID string `json:"bundle_id"`
}

func (s *Service) deviceUninstall(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[uninstallParams](params)
	if err != nil {
		return nil, err
	}
	if err := s.Devices.Uninstall(ctx, p.UDID, p.BundleID); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

func (s *Service) authSlots(_ context.Context, _ json.RawMessage) (any, error) {
	return map[string]any{"slots": s.Accounts.PublicSlots()}, nil
}

func (s *Service) authStatus(ctx context.Context, _ json.RawMessage) (any, error) {
	return s.Apple.Status(ctx)
}

type loginParams struct {
	Slot            string `json:"slot"`
	Email           string `json:"email"`
	Password        string `json:"password"`
	UseSlotPassword bool   `json:"use_slot_password"`
}

func (s *Service) authLogin(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[loginParams](params)
	if err != nil {
		return nil, err
	}
	email, password := p.Email, p.Password
	if p.Slot != "" {
		if slot, ok := s.Accounts.Slots[p.Slot]; ok {
			if email == "" {
				email = slot.Email
			}
			if p.UseSlotPassword || password == "" {
				password = slot.Password
			}
		}
	}
	return s.Apple.Login(ctx, email, password)
}

type codeParams struct {
	Code string `json:"code"`
}

func (s *Service) authSubmitCode(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[codeParams](params)
	if err != nil {
		return nil, err
	}
	return s.Apple.SubmitCode(ctx, p.Code)
}

func (s *Service) authCancel(_ context.Context, _ json.RawMessage) (any, error) {
	s.Apple.CancelLogin()
	return map[string]any{"cancelled": true}, nil
}

func (s *Service) authLogout(ctx context.Context, _ json.RawMessage) (any, error) {
	if err := s.Apple.Logout(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

func (s *Service) authProbe(ctx context.Context, _ json.RawMessage) (any, error) {
	return s.Apple.Probe(ctx)
}

func (s *Service) accountPurchases(context.Context, json.RawMessage) (any, error) {
	return map[string]any{"items": []any{}, "message": "список не отдан"}, nil
}

type lookupParams struct {
	Query string `json:"query"`
	Kind  string `json:"kind"`
}

type claimParams struct {
	AppID      int64   `json:"app_id"`
	BundleID   string  `json:"bundle_id"`
	Price      float64 `json:"price"`
	PriceKnown bool    `json:"price_known"`
}

func (s *Service) appClaimLicense(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[claimParams](params)
	if err != nil {
		return nil, err
	}
	if err := s.Apple.ClaimLicense(ctx, p.AppID, p.BundleID, p.PriceKnown, p.Price); err != nil {
		return nil, err
	}
	return map[string]any{"app_id": p.AppID}, nil
}

func (s *Service) appLookup(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[lookupParams](params)
	if err != nil {
		return nil, err
	}
	hits, err := s.Apple.Lookup(ctx, p.Query, p.Kind)
	if err != nil {
		return nil, err
	}
	return map[string]any{"results": hits}, nil
}

type appIDParams struct {
	AppID     int64  `json:"app_id"`
	VersionID string `json:"version_id"`
}

func (s *Service) appVersions(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[appIDParams](params)
	if err != nil {
		return nil, err
	}
	vers, err := s.Apple.Versions(ctx, p.AppID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"versions": vers}, nil
}

func (s *Service) appVersionMeta(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[appIDParams](params)
	if err != nil {
		return nil, err
	}
	return s.Apple.VersionMeta(ctx, p.AppID, p.VersionID)
}

type pickParams struct {
	AppID           int64  `json:"app_id"`
	DeviceOS        string `json:"device_os"`
	BeforeVersionID string `json:"before_version_id"`
}

func (s *Service) appPickCompat(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[pickParams](params)
	if err != nil {
		return nil, err
	}
	return s.Apple.PickCompat(ctx, p.AppID, p.DeviceOS, p.BeforeVersionID)
}

type fitParams struct {
	UDID       string   `json:"udid"`
	AppID      int64    `json:"app_id"`
	VersionIDs []string `json:"version_ids"`
	VersionID  string   `json:"version_id"`
	IPAPath    string   `json:"ipa_path"`
}

func (s *Service) appFit(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[fitParams](params)
	if err != nil {
		return nil, err
	}
	info, err := s.Devices.Info(ctx, p.UDID)
	if err != nil {
		return nil, err
	}
	device := ipa.DeviceFit{
		ProductVersion: info.ProductVersion,
		Family:         info.Family,
		DiskFree:       info.DiskFree,
	}
	if p.IPAPath != "" {
		if !insideDir(s.Paths.IPADir, p.IPAPath) {
			return nil, rerr.New(rerr.InvalidPath, "пакет не из библиотеки")
		}
		pkg, err := ipa.Inspect(p.IPAPath)
		if err != nil {
			return nil, err
		}
		ok, reason := ipa.Fit(device, *pkg)
		return map[string]any{"ok": ok, "reason": reason}, nil
	}
	ids := p.VersionIDs
	if len(ids) == 0 && p.VersionID != "" {
		ids = []string{p.VersionID}
	}
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		pkg := ipa.Info{}
		if meta, err := s.Apple.VersionMeta(ctx, p.AppID, id); err == nil && meta != nil {
			pkg.MinimumOS = meta.MinimumOS
			pkg.Size = meta.Size
		}
		ok, reason := ipa.Fit(device, pkg)
		out = append(out, map[string]any{"version_id": id, "ok": ok, "reason": reason})
	}
	return map[string]any{"results": out}, nil
}

func insideDir(root, path string) bool {
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

type dlParams struct {
	AppID         int64  `json:"app_id"`
	VersionID     string `json:"version_id"`
	OutDir        string `json:"out_dir"`
	JobID         string `json:"job_id"`
	ExpectVersion string `json:"expect_version"`
}

func (s *Service) downloadStart(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[dlParams](params)
	if err != nil {
		return nil, err
	}
	return s.Apple.DownloadStart(ctx, p.AppID, p.VersionID, p.OutDir, p.ExpectVersion)
}

func (s *Service) downloadCancel(_ context.Context, params json.RawMessage) (any, error) {
	p, err := decode[dlParams](params)
	if err != nil {
		return nil, err
	}
	if err := s.Apple.DownloadCancel(p.JobID); err != nil {
		return nil, err
	}
	return map[string]any{"cancelled": true}, nil
}

func (s *Service) downloadPause(_ context.Context, params json.RawMessage) (any, error) {
	p, err := decode[dlParams](params)
	if err != nil {
		return nil, err
	}
	if err := s.Apple.DownloadPause(p.JobID); err != nil {
		return nil, err
	}
	return map[string]any{"paused": true}, nil
}

func (s *Service) downloadResume(_ context.Context, params json.RawMessage) (any, error) {
	p, err := decode[dlParams](params)
	if err != nil {
		return nil, err
	}
	if err := s.Apple.DownloadResume(p.JobID); err != nil {
		return nil, err
	}
	return map[string]any{"resumed": true}, nil
}

type installParams struct {
	UDID   string `json:"udid"`
	IPA    string `json:"ipa_path"`
	Bundle string `json:"bundle_id"`
}

func (s *Service) installStart(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[installParams](params)
	if err != nil {
		return nil, err
	}
	return s.Devices.Install(ctx, p.UDID, p.IPA, p.Bundle)
}

type catalogParams struct {
	BundleIDs []string `json:"bundle_ids"`
	AppIDs    []int64  `json:"app_ids"`
	Country   string   `json:"country"`
}

func (s *Service) catalogApps(ctx context.Context, params json.RawMessage) (any, error) {
	p, err := decode[catalogParams](params)
	if err != nil {
		return nil, err
	}
	if p.Country == "" {
		p.Country = s.Apple.Country(ctx)
	}
	apps, err := s.Apple.CatalogApps(ctx, p.BundleIDs, p.AppIDs, p.Country)
	if err != nil {
		return nil, err
	}
	return map[string]any{"apps": apps}, nil
}

func (s *Service) downloadsList(_ context.Context, _ json.RawMessage) (any, error) {
	items, err := downloads.List(s.Paths.IPADir)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].AppID != 0 && s.Paths.IconsDir != "" {
			icon := filepath.Join(s.Paths.IconsDir, strconv.FormatInt(items[i].AppID, 10)+".png")
			if st, err := os.Stat(icon); err == nil && st.Size() > 0 {
				items[i].IconPath = icon
			}
		}
	}
	return map[string]any{"items": items, "dir": s.Paths.IPADir}, nil
}

type pathParams struct {
	Path string `json:"path"`
}

func (s *Service) downloadsImport(_ context.Context, params json.RawMessage) (any, error) {
	p, err := decode[pathParams](params)
	if err != nil {
		return nil, err
	}
	return downloads.Import(s.Paths.IPADir, p.Path)
}

func (s *Service) downloadsInspect(_ context.Context, params json.RawMessage) (any, error) {
	p, err := decode[pathParams](params)
	if err != nil {
		return nil, err
	}
	if !insideDir(s.Paths.IPADir, p.Path) {
		return nil, rerr.New(rerr.InvalidPath, "пакет не из библиотеки")
	}
	return downloads.InspectCopy(p.Path)
}

func (s *Service) downloadsRemove(_ context.Context, params json.RawMessage) (any, error) {
	p, err := decode[pathParams](params)
	if err != nil {
		return nil, err
	}
	if err := downloads.Remove(s.Paths.IPADir, p.Path); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// KeyringNote captures whether the process sees a session keyring. Recorded for
// the GUI vs terminal comparison in research/auth-matrix.md.
func KeyringNote() string {
	out, err := exec.Command("keyctl", "show").CombinedOutput()
	if err != nil {
		return "keyctl show: " + err.Error()
	}
	s := string(out)
	if strings.Contains(s, "ipatool") {
		return "session keyring содержит запись ipatool-rs"
	}
	return "session keyring без записи ipatool-rs (вход из другого контекста не виден)"
}
