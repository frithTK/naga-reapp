package apple

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"restore/core/downloads"
	"restore/core/env"
)

const lookupURL = "https://itunes.apple.com/lookup"

type CatalogApp struct {
	BundleID    string `json:"bundle_id"`
	AppID       int64  `json:"app_id"`
	Name        string `json:"name"`
	ArtworkURL  string `json:"artwork_url,omitempty"`
	IconPath    string `json:"icon_path,omitempty"`
	Seller      string `json:"seller,omitempty"`
	ReleaseDate string `json:"release_date,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Version     string `json:"version,omitempty"`
}

type Catalog struct {
	paths env.Paths
	log   *slog.Logger
	http  *http.Client
	mu    sync.Mutex
	cache map[string]CatalogApp // key: bundle_id or id:<app_id>
}

func NewCatalog(paths env.Paths, log *slog.Logger) *Catalog {
	if log == nil {
		log = slog.Default()
	}
	c := &Catalog{
		paths: paths,
		log:   log,
		http:  &http.Client{Timeout: 15 * time.Second},
		cache: map[string]CatalogApp{},
	}
	c.load()
	return c
}

func (c *Client) CatalogApps(ctx context.Context, bundleIDs []string, appIDs []int64, country string) ([]CatalogApp, error) {
	if c.catalog == nil {
		c.catalog = NewCatalog(c.Paths, c.Log)
	}
	return c.catalog.Apps(ctx, bundleIDs, appIDs, country)
}

func (c *Client) RememberCatalogApps(apps []CatalogApp) {
	if c.catalog == nil {
		c.catalog = NewCatalog(c.Paths, c.Log)
	}
	for _, app := range apps {
		c.catalog.mu.Lock()
		old := c.catalog.cache["id:"+strconv.FormatInt(app.AppID, 10)]
		c.catalog.mu.Unlock()
		if app.ArtworkURL == "" {
			app.ArtworkURL = old.ArtworkURL
		}
		if app.IconPath == "" {
			app.IconPath = old.IconPath
		}
		if app.Name == "" {
			app.Name = old.Name
		}
		c.catalog.remember(app)
	}
}

func (c *Catalog) Apps(ctx context.Context, bundleIDs []string, appIDs []int64, country string) ([]CatalogApp, error) {
	if country == "" {
		country = "US"
	}
	country = strings.ToLower(country)

	want := make([]CatalogApp, 0, len(bundleIDs)+len(appIDs))
	positions := map[int64]int{}
	add := func(app CatalogApp) {
		if at, exists := positions[app.AppID]; exists {
			if app.IconPath == "" {
				app.IconPath = want[at].IconPath
			}
			want[at] = app
		} else {
			positions[app.AppID] = len(want)
			want = append(want, app)
		}
	}
	var missingIDs []int64
	var missingBundles []string

	c.mu.Lock()
	for _, id := range appIDs {
		if id == 0 {
			continue
		}
		if hit, ok := c.cache["id:"+strconv.FormatInt(id, 10)]; ok {
			hit.IconPath = downloads.CachedIcon(hit.IconPath)
			add(hit)
			if hit.ArtworkURL != "" || hit.IconPath != "" {
				continue
			}
		}
		missingIDs = append(missingIDs, id)
	}
	for _, bid := range bundleIDs {
		bid = strings.TrimSpace(bid)
		if bid == "" {
			continue
		}
		if hit, ok := c.cache[strings.ToLower(bid)]; ok {
			hit.IconPath = downloads.CachedIcon(hit.IconPath)
			add(hit)
			if hit.ArtworkURL != "" || hit.IconPath != "" {
				continue
			}
		}
		missingBundles = append(missingBundles, bid)
	}
	c.mu.Unlock()

	fetched := c.lookupIDs(ctx, missingIDs, country)
	if country != "us" {
		found := map[int64]bool{}
		for _, app := range fetched {
			found[app.AppID] = true
		}
		remaining := make([]int64, 0)
		for _, id := range missingIDs {
			if !found[id] {
				remaining = append(remaining, id)
			}
		}
		fetched = append(fetched, c.lookupIDs(ctx, remaining, "us")...)
	}
	for _, a := range fetched {
		add(a)
	}

	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, bid := range missingBundles {
		bid := bid
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			apps := c.lookupBundles(ctx, []string{bid}, country)
			if len(apps) == 0 && country != "us" {
				apps = c.lookupBundles(ctx, []string{bid}, "us")
			}
			mu.Lock()
			for _, a := range apps {
				add(a)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()

	for i := range want {
		c.ensureIcon(ctx, &want[i])
		c.remember(want[i])
	}
	c.save()
	if len(missingIDs)+len(missingBundles) > 0 && len(fetched) == 0 {
		c.log.Info("catalog.apps: itunes lookup empty (удалённые приложения так и выглядят)")
	}
	return want, nil
}

func (c *Catalog) lookupIDs(ctx context.Context, ids []int64, country string) []CatalogApp {
	if len(ids) == 0 {
		return nil
	}
	var out []CatalogApp
	for i := 0; i < len(ids); i += 20 {
		end := i + 20
		if end > len(ids) {
			end = len(ids)
		}
		parts := make([]string, 0, end-i)
		for _, id := range ids[i:end] {
			parts = append(parts, strconv.FormatInt(id, 10))
		}
		body, err := c.get(ctx, lookupURL+"?id="+strings.Join(parts, ",")+"&country="+country+"&entity=software")
		if err != nil {
			c.log.Info("itunes lookup id failed", "err", err)
			continue
		}
		out = append(out, parseLookup(body)...)
	}
	return out
}

func (c *Catalog) lookupBundles(ctx context.Context, bundles []string, country string) []CatalogApp {
	if len(bundles) == 0 {
		return nil
	}
	var out []CatalogApp
	for _, bid := range bundles {
		body, err := c.get(ctx, lookupURL+"?bundleId="+url.QueryEscape(bid)+"&country="+country+"&entity=software")
		if err != nil {
			c.log.Info("itunes lookup bundle failed", "bundle", bid, "err", err)
			continue
		}
		out = append(out, parseLookup(body)...)
	}
	return out
}

func (c *Catalog) get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func parseLookup(body []byte) []CatalogApp {
	var payload struct {
		Results []map[string]any `json:"results"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return nil
	}
	out := make([]CatalogApp, 0, len(payload.Results))
	for _, m := range payload.Results {
		a := CatalogApp{
			Name:        str(m, "trackName", "name"),
			BundleID:    str(m, "bundleId", "bundle_id"),
			ArtworkURL:  firstNonEmpty(str(m, "artworkUrl512"), str(m, "artworkUrl100"), str(m, "artworkUrl60")),
			Seller:      str(m, "sellerName"),
			ReleaseDate: str(m, "currentVersionReleaseDate"),
			Genre:       str(m, "primaryGenreName"),
			Version:     str(m, "version"),
			SizeBytes:   int64From(m, "fileSizeBytes"),
		}
		switch v := m["trackId"].(type) {
		case float64:
			a.AppID = int64(v)
		case json.Number:
			a.AppID, _ = v.Int64()
		case string:
			a.AppID = atoi64(v)
		}
		if a.AppID == 0 {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (c *Catalog) ensureIcon(ctx context.Context, a *CatalogApp) {
	if a.AppID == 0 {
		return
	}
	_ = os.MkdirAll(c.paths.IconsDir, 0o700)
	dest := filepath.Join(c.paths.IconsDir, fmt.Sprintf("%d.png", a.AppID))
	a.IconPath = ""
	if icon := downloads.CachedIcon(dest); icon != "" {
		a.IconPath = icon
		return
	}
	if a.ArtworkURL == "" {
		return
	}
	u, err := url.Parse(a.ArtworkURL)
	if err != nil || u.Scheme != "https" || !(u.Hostname() == "mzstatic.com" || strings.HasSuffix(u.Hostname(), ".mzstatic.com")) {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.ArtworkURL, nil)
	if err != nil {
		return
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(b) == 0 {
		return
	}
	a.IconPath = downloads.StoreIcon(dest, b)
}

func (c *Catalog) remember(a CatalogApp) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a.BundleID != "" {
		c.cache[strings.ToLower(a.BundleID)] = a
	}
	if a.AppID != 0 {
		c.cache["id:"+strconv.FormatInt(a.AppID, 10)] = a
	}
}

func (c *Catalog) cachePath() string {
	return filepath.Join(c.paths.StateDir, "catalog.json")
}

func (c *Catalog) load() {
	b, err := os.ReadFile(c.cachePath())
	if err != nil {
		return
	}
	var items []CatalogApp
	if json.Unmarshal(b, &items) != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range items {
		if a.BundleID != "" {
			c.cache[strings.ToLower(a.BundleID)] = a
		}
		if a.AppID != 0 {
			c.cache["id:"+strconv.FormatInt(a.AppID, 10)] = a
		}
	}
}

func (c *Catalog) save() {
	c.mu.Lock()
	seen := map[int64]CatalogApp{}
	for _, a := range c.cache {
		if a.AppID != 0 {
			seen[a.AppID] = a
		}
	}
	c.mu.Unlock()
	items := make([]CatalogApp, 0, len(seen))
	for _, a := range seen {
		items = append(items, a)
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(c.paths.StateDir, 0o700)
	tmp := c.cachePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, c.cachePath())
}
