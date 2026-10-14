// Build inside the pinned majd/ipatool source module. This research helper
// exchanges private account-bound download data only with probe-redownload.py.
// It neither signs apps nor opens an application decryption session.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/majd/ipatool/v2/internal/sap/assets"
	"github.com/majd/ipatool/v2/internal/sap/machine"
)

type assetStats struct {
	mu       sync.Mutex
	path     string
	requests int
	bytes    int64
	statuses map[int]int
}

func (s *assetStats) update(status int, count int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status != 0 {
		s.requests++
		s.statuses[status]++
	}
	s.bytes += count
	if s.path != "" {
		data, _ := json.Marshal(struct {
			Requests int         `json:"requests"`
			Bytes    int64       `json:"received_bytes"`
			Statuses map[int]int `json:"statuses"`
		}{s.requests, s.bytes, s.statuses})
		_ = os.WriteFile(s.path, data, 0o600)
	}
}

type countedBody struct {
	io.ReadCloser
	stats *assetStats
}

func (b *countedBody) Read(data []byte) (int, error) {
	count, err := b.ReadCloser.Read(data)
	b.stats.update(0, int64(count))
	return count, err
}

type assetTransport struct {
	base  http.RoundTripper
	stats *assetStats
	cache *rangeCache
}

// The remote image parser makes many overlapping, small reads. Cache bounded
// pages of the public restore image; framework hashes are still checked by Load.
const rangePageSize int64 = 512 * 1024

type rangePage struct {
	data  []byte
	total int64
}

type rangeCache struct {
	mu    sync.Mutex
	pages map[string]rangePage
	order []string
}

func requestedRange(value string) (int64, int64, bool) {
	parts := strings.Split(strings.TrimPrefix(value, "bytes="), "-")
	if !strings.HasPrefix(value, "bytes=") || len(parts) != 2 {
		return 0, 0, false
	}
	start, e1 := strconv.ParseInt(parts[0], 10, 64)
	end, e2 := strconv.ParseInt(parts[1], 10, 64)
	return start, end, e1 == nil && e2 == nil && start >= 0 && end >= start
}

func (t assetTransport) cachedResponse(request *http.Request) (*http.Response, bool, error) {
	start, end, ok := requestedRange(request.Header.Get("Range"))
	if t.cache == nil || request.Method != http.MethodGet || request.URL.Host != "updates.cdn-apple.com" ||
		!ok || start/rangePageSize != end/rangePageSize {
		return nil, false, nil
	}
	base := start / rangePageSize * rangePageSize
	key := request.URL.String() + "#" + strconv.FormatInt(base, 10)
	t.cache.mu.Lock()
	defer t.cache.mu.Unlock()
	page, exists := t.cache.pages[key]
	if !exists {
		expanded := request.Clone(request.Context())
		expanded.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", base, base+rangePageSize-1))
		response, err := t.base.RoundTrip(expanded)
		if err != nil {
			return nil, true, err
		}
		t.stats.update(response.StatusCode, 0)
		data, err := io.ReadAll(io.LimitReader(response.Body, rangePageSize+1))
		_ = response.Body.Close()
		t.stats.update(0, int64(len(data)))
		if err != nil {
			return nil, true, err
		}
		var actualStart, actualEnd, total int64
		_, parseErr := fmt.Sscanf(response.Header.Get("Content-Range"), "bytes %d-%d/%d", &actualStart, &actualEnd, &total)
		if response.StatusCode != http.StatusPartialContent || parseErr != nil || actualStart != base ||
			actualEnd < end || actualEnd >= total || int64(len(data)) != actualEnd-actualStart+1 || int64(len(data)) > rangePageSize {
			return nil, true, fmt.Errorf("invalid public asset cache range")
		}
		page = rangePage{data: data, total: total}
		if len(t.cache.order) >= 256 { // At most 128 MiB of public image pages.
			delete(t.cache.pages, t.cache.order[0])
			t.cache.order = t.cache.order[1:]
		}
		t.cache.pages[key] = page
		t.cache.order = append(t.cache.order, key)
	}
	first, last := start-base, end-base+1
	if first < 0 || last > int64(len(page.data)) {
		return nil, true, fmt.Errorf("public asset cache bounds mismatch")
	}
	header := make(http.Header)
	header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, page.total))
	header.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	return &http.Response{StatusCode: http.StatusPartialContent, Status: "206 Partial Content", Header: header,
		Body: io.NopCloser(bytes.NewReader(page.data[first:last])), ContentLength: end - start + 1, Request: request}, true, nil
}

func (t assetTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	if request.Header.Get("User-Agent") == "" {
		request.Header.Set("User-Agent", "Configurator/2.17 (Macintosh; OS X 15.2; 24C5089c) AppleWebKit/0620.1.16.11.6")
	}
	if response, handled, err := t.cachedResponse(request); handled {
		return response, err
	}
	response, err := t.base.RoundTrip(request)
	if err == nil {
		t.stats.update(response.StatusCode, 0)
		response.Body = &countedBody{response.Body, t.stats}
	}
	return response, err
}

func reply(ok bool, code, blob string) {
	_ = json.NewEncoder(os.Stdout).Encode(struct {
		OK   bool   `json:"ok"`
		Code string `json:"code,omitempty"`
		Blob string `json:"blob,omitempty"`
	}{ok, code, blob})
}

func main() {
	defer func() {
		if recover() != nil {
			reply(false, "NATIVE_PANIC", "")
		}
	}()
	var input struct {
		GUID string `json:"guid"`
		DSID string `json:"dsid"`
	}
	if json.NewDecoder(io.LimitReader(os.Stdin, 4096)).Decode(&input) != nil {
		reply(false, "INVALID_INPUT", "")
		return
	}
	hardware, err := hex.DecodeString(input.GUID)
	if err != nil || len(hardware) != 6 {
		reply(false, "INVALID_HARDWARE_ID", "")
		return
	}
	dsid, err := strconv.ParseUint(input.DSID, 10, 64)
	if err != nil || dsid == 0 {
		reply(false, "INVALID_ACCOUNT_ID", "")
		return
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	transport.TLSHandshakeTimeout = 10 * time.Second
	stats := &assetStats{path: os.Getenv("NAGA_REDOWNLOAD_PROGRESS"), statuses: make(map[int]int)}
	http.DefaultTransport = assetTransport{transport, stats, &rangeCache{pages: make(map[string]rangePage)}}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	bundle, err := assets.Load(ctx)
	if err != nil {
		code := "APPLE_ASSET_LOAD_FAILED"
		if ctx.Err() != nil {
			code = "APPLE_ASSET_TIMEOUT"
		}
		reply(false, code, "")
		return
	}
	authCtx, authCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer authCancel()
	blob, err := machine.GenerateKBSync(authCtx, bundle, hardware, dsid)
	if err != nil || len(blob) == 0 {
		reply(false, "DOWNLOAD_AUTH_DATA_FAILED", "")
		return
	}
	reply(true, "", base64.StdEncoding.EncodeToString(blob))
}
