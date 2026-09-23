package apple

import (
	"os"
	"path/filepath"
	"testing"

	rerr "restore/core/errors"
)

func TestParseLookupThree(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "testdata", "itunes_lookup_three.json"))
	if err != nil {
		t.Fatal(err)
	}
	got := parseLookup(b)
	if len(got) != 3 {
		t.Fatalf("len %d", len(got))
	}
	if got[0].AppID != 389801252 || got[0].ArtworkURL == "" || got[0].SizeBytes != 603428864 {
		t.Fatalf("instagram %+v", got[0])
	}
	if got[1].ArtworkURL == "" {
		t.Fatalf("whatsapp artwork empty")
	}
}

func TestParseLookupEmpty(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "testdata", "itunes_lookup_empty.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := parseLookup(b); len(got) != 0 {
		t.Fatalf("want empty, got %+v", got)
	}
}

func TestMetaCacheRoundtrip(t *testing.T) {
	dir := t.TempDir()
	c := NewMetaCache(dir)
	if _, ok := c.Get(1, "x"); ok {
		t.Fatal("empty hit")
	}
	c.Put(1, "x", &VersionMeta{BundleShortVersion: "8.1", MinimumOS: "17.6"})
	got, ok := c.Get(1, "x")
	if !ok || got.BundleShortVersion != "8.1" || got.MinimumOS != "17.6" {
		t.Fatalf("%v %+v", ok, got)
	}
	c.Put(1, "y", &VersionMeta{Miss: true})
	miss, ok := c.Get(1, "y")
	if !ok || !miss.Miss {
		t.Fatalf("negative cache %v %+v", ok, miss)
	}
}

func TestShouldCacheMiss(t *testing.T) {
	if shouldCacheMiss(rerr.TransientStoreError) || shouldCacheMiss(rerr.AppleServiceChanged) ||
		shouldCacheMiss(rerr.SessionExpired) || shouldCacheMiss(rerr.NotLoggedIn) ||
		shouldCacheMiss(rerr.OwnedButNotServed) {
		t.Fatal("must not cache miss on retryable/session codes")
	}
	if !shouldCacheMiss(rerr.AppUnavailable) {
		t.Fatal("stable miss ok")
	}
}

func TestParseSearchArtwork(t *testing.T) {
	raw := `[{"name":"CamHi","bundle_id":"a.b","id":979100289,"artworkUrl512":"https://x/a.png","fileSizeBytes":"1234","sellerName":"Hi","currentVersionReleaseDate":"2024-01-01T00:00:00Z","primaryGenreName":"Photo"}]`
	got := parseSearch(raw)
	if len(got) != 1 {
		t.Fatal(got)
	}
	if got[0].ArtworkURL == "" || got[0].SizeBytes != 1234 || got[0].Seller != "Hi" {
		t.Fatalf("%+v", got[0])
	}
}
