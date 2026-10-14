package apple

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"restore/core/rpc"
)

func TestSearchReadsNativeTrackID(t *testing.T) {
	hits := parseSearch(`[{"trackId":985746746,"trackName":"Discord","bundleId":"com.hammerandchisel.discord","price":0}, {"trackId":0}, {"trackName":"broken"}]`)
	if len(hits) != 1 || hits[0].AppID != 985746746 || hits[0].Name != "Discord" || !hits[0].PriceKnown {
		t.Fatalf("native search response is not usable: %+v", hits)
	}
}

func TestNameSearchFindsOtherRegionWithoutAuthorizingForeignPrice(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "commands")
	tool := writeTool(t, `#!/bin/sh
printf '%s\n' "$*" >> '`+ledger+`'
case " $* " in
  *" auth info "*) echo '{"email":"synthetic@example.invalid","store_front":"143480-2,34"}' ;;
  *" search Discord "*" --country TR "*) echo '[{"trackId":10,"trackName":"Other app","bundleId":"a.other","price":4.99}]' ;;
  *" search Discord "*" --country US "*) echo '[{"trackId":985746746,"trackName":"Discord - Talk, Play, Hang Out","bundleId":"com.hammerandchisel.discord","price":0},{"trackId":10,"trackName":"Other app","bundleId":"a.other","price":0}]' ;;
  *) exit 90 ;;
esac
`)
	c := &Client{Bin: tool, StoreQ: rpc.NewSerial(0)}
	hits, err := c.Lookup(context.Background(), "Discord", "")
	if err != nil || len(hits) != 2 {
		t.Fatalf("lookup: %+v %v", hits, err)
	}
	if hits[0].AppID != 985746746 || hits[0].PriceKnown {
		t.Fatalf("Discord missing or foreign price authorized: %+v", hits[0])
	}
	if hits[1].AppID != 10 || !hits[1].PriceKnown || hits[1].Price != 4.99 {
		t.Fatalf("home price overwritten by another region: %+v", hits[1])
	}
	commands, err := os.ReadFile(ledger)
	if err != nil || strings.Count(string(commands), "search Discord") != 2 ||
		strings.Contains(string(commands), "purchase") || strings.Contains(string(commands), "auth login") {
		t.Fatalf("unexpected search side effects: %s %v", commands, err)
	}
}

func TestNameSearchPreservesPartialResults(t *testing.T) {
	for _, failedRegion := range []string{"TR", "US", "both"} {
		t.Run(failedRegion, func(t *testing.T) {
			body := `#!/bin/sh
case " $* " in
`
			for _, region := range []string{"TR", "US"} {
				body += `*" --country ` + region + ` "*) `
				if failedRegion == region || failedRegion == "both" {
					body += "echo 'connection timeout' >&2; exit 1 ;;\n"
				} else {
					body += `echo '[{"trackId":985746746,"trackName":"Discord","bundleId":"com.hammerandchisel.discord"}]' ;;` + "\n"
				}
			}
			body += "*) exit 90 ;;\nesac\n"
			c := &Client{Bin: writeTool(t, body), StoreQ: rpc.NewSerial(0)}
			hits, err := c.searchNames(context.Background(), "Discord", "TR")
			if failedRegion == "both" {
				if err == nil {
					t.Fatal("both failed searches must report an error")
				}
			} else if err != nil || len(hits) != 1 || hits[0].AppID != 985746746 {
				t.Fatalf("partial result lost: %+v %v", hits, err)
			}
		})
	}
}

func TestNameSearchDoesNotRepeatUSCatalog(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "commands")
	tool := writeTool(t, "#!/bin/sh\nprintf 'search\\n' >> '"+ledger+"'\necho '[]'\n")
	c := &Client{Bin: tool, StoreQ: rpc.NewSerial(0)}
	_, err := c.searchNames(context.Background(), "Discord", "US")
	commands, readErr := os.ReadFile(ledger)
	if err != nil || readErr != nil || string(commands) != "search\n" {
		t.Fatalf("repeated US search: %q %v %v", commands, err, readErr)
	}
}

func TestLookupKindSupportsNamesContainingPeriods(t *testing.T) {
	for _, name := range []string{"Я.Музыка", "Battle.net", "Discord - Talk, Play, Hang Out", "Дискорд"} {
		if kind := guessKind(name); kind != "name" {
			t.Errorf("%q is %s, want name", name, kind)
		}
	}
	for _, bundle := range []string{"com.hammerandchisel.discord", "tv.twitch"} {
		if kind := guessKind(bundle); kind != "bundle" {
			t.Errorf("%q is %s, want bundle", bundle, kind)
		}
	}
}
