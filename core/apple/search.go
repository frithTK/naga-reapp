package apple

import (
	"context"
	"sort"
	"strings"
	"time"

	rerr "restore/core/errors"
)

// Public catalog searches do not change the account's download storefront.
// A second catalog also finds apps removed only from the account's region.
func (c *Client) searchNames(ctx context.Context, query, country string) ([]LookupHit, error) {
	country = strings.ToUpper(country)
	regions := []string{country}
	if country != "US" {
		regions = append(regions, "US")
	}
	hits := make([]LookupHit, 0)
	seen := make(map[int64]bool)
	var firstErr error
	succeeded := false
	for _, region := range regions {
		res := c.storeRun(ctx, false, 20*time.Second, "search", query, "--limit", "20", "--country", region)
		if res.Code != 0 {
			err := failStore(res)
			if e, ok := err.(*rerr.E); ctx.Err() != nil || (ok && e.Code == rerr.Cancelled) {
				return nil, err
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		succeeded = true
		for _, hit := range parseSearch(res.Stdout) {
			if seen[hit.AppID] {
				continue
			}
			if region != country {
				// A price from another catalog cannot authorize a local purchase.
				hit.PriceKnown = false
				hit.Price = 0
			}
			seen[hit.AppID] = true
			hits = append(hits, hit)
		}
	}
	if !succeeded {
		return nil, firstErr
	}
	q := strings.ToLower(query)
	rank := func(name string) int {
		name = strings.ToLower(name)
		switch {
		case name == q:
			return 0
		case strings.HasPrefix(name, q):
			return 1
		case strings.Contains(name, q):
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return rank(hits[i].Name) < rank(hits[j].Name) })
	return hits, nil
}

func isBundleQuery(query string) bool {
	parts := strings.Split(query, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == '_' || r == '-') {
				return false
			}
		}
	}
	// Recognize short reverse-DNS identifiers such as tv.twitch, while names
	// containing a period (Battle.net, Я.Музыка) remain ordinary name searches.
	switch parts[0] {
	case "com", "org", "net", "ru", "io", "tv", "uk", "de", "fr", "jp", "cn", "app":
		return true
	}
	return len(parts) >= 3
}
