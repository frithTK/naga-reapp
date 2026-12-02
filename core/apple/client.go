package apple

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/execx"
	"restore/core/rpc"
)

const probeAppID = int64(979100289) // CamHi — same canary target

type Client struct {
	Bin                string
	KeychainPassphrase string
	Log                *slog.Logger
	StoreQ             *rpc.Serial
	DownloadMu         sync.Mutex
	Emit               func(event string, params any)
	Paths              env.Paths

	mu              sync.Mutex
	sessionChecked  *time.Time
	login           *loginSession
	downloads       map[string]*downloadJob
	catalog         *Catalog
	meta            *MetaCache
	sessionMu       sync.Mutex
	sessionUsers    int
	sessionMutating bool
	sessionPending  bool
}

func New(bin, passphrase string, log *slog.Logger, storeQ *rpc.Serial, emit func(string, any), paths env.Paths) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		Bin:                bin,
		KeychainPassphrase: passphrase,
		Log:                log,
		StoreQ:             storeQ,
		Emit:               emit,
		Paths:              paths,
		downloads:          map[string]*downloadJob{},
		catalog:            NewCatalog(paths, log),
		meta:               NewMetaCache(paths.MetaDir),
	}
}

func (c *Client) emit(event string, params any) {
	if c.Emit != nil {
		c.Emit(event, params)
	}
}

func (c *Client) flags() []string {
	return []string{"--format", "json", "--keychain-passphrase", c.KeychainPassphrase}
}

func (c *Client) storeArgs(verbose bool, rest ...string) []string {
	args := c.flags()
	if verbose {
		args = append(args, "--verbose")
	}
	return append(args, rest...)
}

func (c *Client) storeRun(ctx context.Context, verbose bool, timeout time.Duration, rest ...string) execx.Result {
	var res execx.Result
	err := c.StoreQ.Do(ctx, func() error {
		res = execx.Run(ctx, c.Bin, c.storeArgs(verbose, rest...), c.storeOpts(execx.Options{Timeout: timeout}))
		return nil
	})
	if err != nil {
		res.Code = -1
		res.Err = rerr.New(rerr.Cancelled, "операция магазина отменена")
	}
	return res
}

func (c *Client) storeOpts(base execx.Options) execx.Options {
	if c.Paths.StateDir == "" {
		return base
	}
	_ = os.MkdirAll(c.Paths.StateDir, 0o700)
	base.Dir = c.Paths.StateDir
	return base
}

func (c *Client) ToolVersion(ctx context.Context) string {
	res := execx.Run(ctx, c.Bin, []string{"-V"}, execx.Options{Timeout: 5 * time.Second})
	s := strings.TrimSpace(res.Stdout)
	if s == "" {
		s = strings.TrimSpace(res.Stderr)
	}
	return firstLine(s)
}

type Account struct {
	Email               string  `json:"email"`
	Name                string  `json:"name"`
	DirectoryServicesID string  `json:"directory_services_id"`
	StoreFront          string  `json:"store_front"`
	Country             string  `json:"country,omitempty"`
	Pod                 string  `json:"pod,omitempty"`
	LoggedIn            bool    `json:"logged_in"`
	SessionCheckedAt    *string `json:"session_checked_at"`
	KeyringNote         string  `json:"keyring_note,omitempty"`
}

func (c *Client) Status(ctx context.Context) (*Account, error) {
	res := c.storeRun(ctx, false, 15*time.Second, "auth", "info")
	if e, ok := res.Err.(*rerr.E); ok {
		return nil, e
	}
	raw := rerr.Redact(res.Combined())
	if res.Code != 0 || strings.Contains(strings.ToLower(res.Combined()), "not logged in") {
		return &Account{LoggedIn: false, SessionCheckedAt: nil}, nil
	}
	acc, err := parseAccount(res.Stdout)
	if err != nil {
		return nil, rerr.New(rerr.AppleServiceChanged, "не удалось разобрать auth info").WithRaw(raw)
	}
	c.mu.Lock()
	checked := c.sessionChecked
	c.mu.Unlock()
	acc.LoggedIn = acc.Email != ""
	if checked != nil {
		s := checked.UTC().Format(time.RFC3339)
		acc.SessionCheckedAt = &s
	}
	return acc, nil
}

func parseAccount(stdout string) (*Account, error) {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		return nil, rerr.New(rerr.NotLoggedIn, "вход не выполнен")
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil, rerr.New(rerr.AppleServiceChanged, "auth info не JSON")
	}
	acc := &Account{
		Email:               str(m, "email"),
		Name:                str(m, "name"),
		DirectoryServicesID: str(m, "directory_services_id"),
		StoreFront:          str(m, "store_front"),
		Pod:                 str(m, "pod"),
	}
	acc.Country = env.CountryFromStoreFront(acc.StoreFront)
	return acc, nil
}

func (c *Client) Logout(ctx context.Context) error {
	release, err := c.mutateSession(ctx)
	if err != nil {
		return err
	}
	defer release()
	c.CancelLogin()
	res := c.storeRun(ctx, false, 15*time.Second, "auth", "revoke")
	if res.Code != 0 {
		return failStore(res)
	}
	c.mu.Lock()
	c.sessionChecked = nil
	c.mu.Unlock()
	return nil
}

func (c *Client) Probe(ctx context.Context) (*Account, error) {
	res := c.storeRun(ctx, true, 45*time.Second, "version", "list", "-i", strconv.FormatInt(probeAppID, 10))
	if e, ok := res.Err.(*rerr.E); ok {
		return nil, e
	}
	combined := res.Combined()
	if res.Code != 0 {
		err := rerr.MapApple(combined, rerr.AppleHint{})
		if err.Code == rerr.SessionExpired || err.Code == rerr.NotLoggedIn {
			c.mu.Lock()
			c.sessionChecked = nil
			c.mu.Unlock()
			return nil, err
		}
		// Any authenticated response (even empty songList) proves the session.
		if err.Code == rerr.OwnedButNotServed || err.Code == rerr.AppNotOwned ||
			err.Code == rerr.AppUnavailable || err.Code == rerr.TransientStoreError {
			return c.markChecked(ctx)
		}
		return nil, err
	}
	return c.markChecked(ctx)
}

func (c *Client) markChecked(ctx context.Context) (*Account, error) {
	now := time.Now()
	c.mu.Lock()
	c.sessionChecked = &now
	c.mu.Unlock()
	return c.Status(ctx)
}

func (c *Client) Country(ctx context.Context) string {
	acc, err := c.Status(ctx)
	if err != nil || acc == nil || acc.Country == "" {
		return "US"
	}
	return acc.Country
}

type LookupHit struct {
	Name        string  `json:"name"`
	BundleID    string  `json:"bundle_id"`
	AppID       int64   `json:"app_id"`
	Version     string  `json:"version,omitempty"`
	Price       float64 `json:"price"`
	PriceKnown  bool    `json:"price_known"`
	ArtworkURL  string  `json:"artwork_url,omitempty"`
	SizeBytes   int64   `json:"size_bytes,omitempty"`
	Seller      string  `json:"seller,omitempty"`
	ReleaseDate string  `json:"release_date,omitempty"`
	Genre       string  `json:"genre,omitempty"`
	IconPath    string  `json:"icon_path,omitempty"`
}

func (c *Client) Lookup(ctx context.Context, query, kind string) ([]LookupHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, rerr.New(rerr.Internal, "пустой запрос")
	}
	if kind == "" {
		kind = guessKind(query)
	}
	country := c.Country(ctx)

	switch kind {
	case "app_id":
		id := query
		res := c.storeRunWithRetry(ctx, "version", "list", "-i", id)
		if res.Code != 0 {
			return nil, failStore(res)
		}
		var metadata struct {
			AppName  string `json:"app_name"`
			BundleID string `json:"bundle_id"`
		}
		_ = execx.DecodeJSON(res.Stdout, &metadata)
		name := metadata.AppName
		if name == "" {
			name = query
		}
		return []LookupHit{{AppID: atoi64(id), Name: name, BundleID: metadata.BundleID}}, nil
	case "bundle":
		res := c.storeRunWithRetry(ctx, "version", "list", "-b", query)
		if res.Code != 0 {
			return nil, failStore(res)
		}
		var payload struct {
			AppID int64 `json:"app_id"`
		}
		_ = execx.DecodeJSON(res.Stdout, &payload)
		return []LookupHit{{BundleID: query, AppID: payload.AppID}}, nil
	default:
		return c.searchNames(ctx, query, country)
	}
}

func guessKind(q string) string {
	allDigits := true
	for _, r := range q {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	if allDigits && len(q) >= 5 {
		return "app_id"
	}
	if isBundleQuery(q) {
		return "bundle"
	}
	return "name"
}

func parseSearch(stdout string) []LookupHit {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		return nil
	}
	var arr []map[string]any
	if json.Unmarshal([]byte(raw), &arr) != nil {
		return nil
	}
	out := make([]LookupHit, 0, len(arr))
	for _, m := range arr {
		h := LookupHit{
			Name:        str(m, "name", "trackName"),
			BundleID:    str(m, "bundle_id", "bundleId"),
			Version:     str(m, "version", "versionString"),
			ArtworkURL:  firstNonEmpty(str(m, "artworkUrl512"), str(m, "artworkUrl100"), str(m, "artworkUrl60")),
			Seller:      str(m, "sellerName"),
			ReleaseDate: str(m, "currentVersionReleaseDate", "releaseDate"),
			Genre:       str(m, "primaryGenreName"),
			SizeBytes:   int64From(m, "fileSizeBytes"),
		}
		h.AppID = int64From(m, "trackId", "id", "app_id")
		if h.AppID <= 0 {
			continue
		}
		if p, ok := numberAny(m["price"]); ok {
			h.Price = p
			h.PriceKnown = true
		}
		out = append(out, h)
	}
	return out
}

type Version struct {
	Index             int    `json:"index"`
	ExternalVersionID string `json:"external_version_id"`
	VersionString     string `json:"version_string,omitempty"`
	IsLatest          bool   `json:"is_latest"`
}

func (c *Client) Versions(ctx context.Context, appID int64) ([]Version, error) {
	id := strconv.FormatInt(appID, 10)
	res := c.storeRunWithRetry(ctx, "version", "list", "-i", id)
	if res.Code != 0 {
		return nil, failStore(res)
	}
	var payload struct {
		AppID                   int64  `json:"app_id"`
		LatestExternalVersionID string `json:"latest_external_version_id"`
		Versions                []struct {
			ExternalVersionID string  `json:"external_version_id"`
			VersionString     *string `json:"version_string"`
		} `json:"versions"`
	}
	if !execx.DecodeJSON(res.Stdout, &payload) {
		return nil, rerr.New(rerr.AppleServiceChanged, "не удалось разобрать список версий").WithRaw(rerr.Redact(res.Combined()))
	}
	if len(payload.Versions) == 0 {
		return nil, rerr.New(rerr.OwnedButNotServed, "Apple не вернула пакет приложения").WithRaw(rerr.Redact(res.Combined()))
	}
	out := make([]Version, 0, len(payload.Versions))
	last := len(payload.Versions) - 1
	for i, v := range payload.Versions {
		isLatest := false
		if payload.LatestExternalVersionID != "" {
			isLatest = v.ExternalVersionID == payload.LatestExternalVersionID
		} else {
			isLatest = i == last
		}
		item := Version{Index: i + 1, ExternalVersionID: v.ExternalVersionID, IsLatest: isLatest}
		if v.VersionString != nil {
			item.VersionString = *v.VersionString
		}
		out = append(out, item)
	}
	return out, nil
}

type VersionMeta struct {
	BundleShortVersion string `json:"bundle_short_version"`
	BundleVersion      string `json:"bundle_version"`
	DisplayName        string `json:"display_name,omitempty"`
	BundleID           string `json:"bundle_id,omitempty"`
	ReleaseDate        string `json:"release_date,omitempty"`
	MinimumOS          string `json:"minimum_os_version,omitempty"`
	Size               int64  `json:"size,omitempty"`
	Miss               bool   `json:"miss,omitempty"`
}

func (c *Client) VersionMeta(ctx context.Context, appID int64, versionID string) (*VersionMeta, error) {
	if c.meta != nil {
		if cached, ok := c.meta.Get(appID, versionID); ok {
			if cached.Miss {
				return nil, rerr.New(rerr.AppleServiceChanged, "мета этой версии ранее не отдалась").WithHint("попробуйте другую версию")
			}
			return cached, nil
		}
	}
	id := strconv.FormatInt(appID, 10)
	res := c.storeRunWithRetry(ctx, "version", "meta", "-i", id, "--version-id", versionID)
	if res.Code != 0 {
		mapped := failStore(res)
		if e, ok := mapped.(*rerr.E); ok && shouldCacheMiss(e.Code) && c.meta != nil {
			c.meta.Put(appID, versionID, &VersionMeta{Miss: true})
		}
		return nil, mapped
	}
	var payload struct {
		BundleShortVersion string         `json:"bundle_short_version"`
		BundleVersion      string         `json:"bundle_version"`
		ReleaseDate        string         `json:"release_date"`
		MinimumOS          string         `json:"minimum_os_version"`
		Extra              map[string]any `json:"extra"`
	}
	if !execx.DecodeJSON(res.Stdout, &payload) {
		return nil, rerr.New(rerr.AppleServiceChanged, "не удалось разобрать meta версии").WithRaw(rerr.Redact(res.Combined()))
	}
	meta := &VersionMeta{
		BundleShortVersion: payload.BundleShortVersion,
		BundleVersion:      payload.BundleVersion,
		ReleaseDate:        payload.ReleaseDate,
		MinimumOS:          payload.MinimumOS,
	}
	if payload.Extra != nil {
		meta.DisplayName = str(payload.Extra, "bundleDisplayName")
		meta.BundleID = str(payload.Extra, "softwareVersionBundleId")
		if meta.MinimumOS == "" {
			meta.MinimumOS = str(payload.Extra, "minimumOSVersion", "MinimumOSVersion")
		}
		meta.Size = int64From(payload.Extra, "fileSizeBytes")
	}
	if c.meta != nil {
		c.meta.Put(appID, versionID, meta)
	}
	return meta, nil
}

func shouldCacheMiss(code string) bool {
	switch code {
	case rerr.TransientStoreError, rerr.AppleServiceChanged, rerr.SessionExpired, rerr.NotLoggedIn, rerr.OwnedButNotServed:
		return false
	default:
		return true
	}
}

func (c *Client) PickCompat(ctx context.Context, appID int64, deviceOS, beforeVersionID string) (PickResult, error) {
	vers, err := c.Versions(ctx, appID)
	if err != nil {
		return PickResult{}, err
	}
	step := 0
	return pickCompat(vers, func(versionID string) (string, string, error) {
		step++
		c.emit("pick.progress", map[string]any{
			"step":       step,
			"version_id": versionID,
		})
		m, err := c.VersionMeta(ctx, appID, versionID)
		if err != nil {
			return "", "", err
		}
		c.emit("pick.progress", map[string]any{
			"step":                 step,
			"version_id":           versionID,
			"minimum_os":           m.MinimumOS,
			"bundle_short_version": m.BundleShortVersion,
		})
		return m.MinimumOS, m.BundleShortVersion, nil
	}, deviceOS, beforeVersionID)
}

func (c *Client) storeRunWithRetry(ctx context.Context, rest ...string) execx.Result {
	var res execx.Result
	for attempt := 1; attempt <= 3; attempt++ {
		res = c.storeRun(ctx, true, 60*time.Second, rest...)
		if res.Code == 0 {
			return res
		}
		if _, ok := res.Err.(*rerr.E); ok {
			return res
		}
		mapped := rerr.MapApple(res.Combined(), rerr.AppleHint{})
		if !rerr.IsTransient5002(mapped) {
			return res
		}
		if attempt == 3 {
			res.Err = rerr.New(rerr.AppleServiceChanged, "магазин трижды ответил неизвестной ошибкой").WithRaw(mapped.Raw)
			return res
		}
		c.Log.Info("retry transient 5002", "attempt", attempt)
	}
	return res
}

func failStore(res execx.Result) error {
	if e, ok := res.Err.(*rerr.E); ok {
		return e
	}
	return rerr.MapApple(res.Combined(), rerr.AppleHint{})
}

func str(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case string:
				return t
			case float64:
				return strconv.FormatInt(int64(t), 10)
			}
		}
	}
	return ""
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func numberAny(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		if t == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func int64From(m map[string]any, keys ...string) int64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case float64:
				return int64(t)
			case json.Number:
				n, _ := t.Int64()
				return n
			case string:
				return atoi64(t)
			}
		}
	}
	return 0
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
