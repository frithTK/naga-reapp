package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"testing"
)

type fakeAssetTransport struct {
	data  []byte
	calls int
}

func (f *fakeAssetTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	f.calls++
	start, end, ok := requestedRange(request.Header.Get("Range"))
	if !ok || start >= int64(len(f.data)) {
		return nil, fmt.Errorf("fixture range rejected")
	}
	if end >= int64(len(f.data)) {
		end = int64(len(f.data)) - 1
	}
	header := make(http.Header)
	header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(f.data)))
	return &http.Response{StatusCode: 206, Header: header,
		Body: io.NopCloser(bytes.NewReader(f.data[start : end+1]))}, nil
}

func TestPublicAssetRangeCachePreservesExactReads(t *testing.T) {
	for _, size := range []int{1024, int(rangePageSize) + 4096} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			data := make([]byte, size)
			for i := range data {
				data[i] = byte(i % 251)
			}
			upstream := &fakeAssetTransport{data: data}
			transport := assetTransport{base: upstream,
				stats: &assetStats{statuses: make(map[int]int)}, cache: &rangeCache{pages: make(map[string]rangePage)}}
			reads := [][2]int{{0, 0}, {18, 89}, {900, 999}}
			for _, limits := range reads {
				request, _ := http.NewRequest("GET", "https://updates.cdn-apple.com/public-fixture.ipsw", nil)
				request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", limits[0], limits[1]))
				response, err := transport.RoundTrip(request)
				if err != nil {
					t.Fatal(err)
				}
				actual, err := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if err != nil || !bytes.Equal(actual, data[limits[0]:limits[1]+1]) {
					t.Fatal("cached response changed the requested bytes")
				}
				expected := fmt.Sprintf("bytes %d-%d/%d", limits[0], limits[1], size)
				if response.Header.Get("Content-Range") != expected {
					t.Fatal("cached response changed the requested range")
				}
			}
			if upstream.calls != 1 {
				t.Fatalf("overlapping reads fetched the public page %d times", upstream.calls)
			}
		})
	}
}

func TestPublicAssetCacheDoesNotRewriteOtherHostsOrSpanningRanges(t *testing.T) {
	upstream := &fakeAssetTransport{data: make([]byte, rangePageSize+4096)}
	transport := assetTransport{base: upstream,
		stats: &assetStats{statuses: make(map[int]int)}, cache: &rangeCache{pages: make(map[string]rangePage)}}
	for _, host := range []string{"updates.cdn-apple.com.example.invalid", "downloaddispatch.itunes.apple.com"} {
		request, _ := http.NewRequest("GET", "https://"+host+"/fixture", nil)
		request.Header.Set("Range", "bytes=0-0")
		response, err := transport.RoundTrip(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
	}
	request, _ := http.NewRequest("GET", "https://updates.cdn-apple.com/fixture", nil)
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", rangePageSize-1, rangePageSize+1))
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if len(transport.cache.pages) != 0 || upstream.calls != 3 {
		t.Fatal("cache applied outside its public page scope")
	}
}
