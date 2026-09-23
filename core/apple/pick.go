package apple

import (
	"sort"
	"strconv"

	rerr "restore/core/errors"
	ipa "restore/core/package"
)

type PickResult struct {
	VersionID          string `json:"version_id"`
	MinimumOS          string `json:"minimum_os"`
	BundleShortVersion string `json:"bundle_short_version"`
	Steps              int    `json:"steps"`
}

type versionMetaFn func(versionID string) (minimumOS, bundleShort string, err error)

func pickCompat(versions []Version, meta versionMetaFn, deviceOS, beforeVersionID string) (PickResult, error) {
	vers := append([]Version(nil), versions...)
	if allNumericIDs(vers) {
		sort.Slice(vers, func(i, j int) bool {
			a, _ := strconv.ParseInt(vers[i].ExternalVersionID, 10, 64)
			b, _ := strconv.ParseInt(vers[j].ExternalVersionID, 10, 64)
			return a < b
		})
	}
	if beforeVersionID != "" {
		cut := -1
		for i, v := range vers {
			if v.ExternalVersionID == beforeVersionID {
				cut = i
				break
			}
		}
		if cut >= 0 {
			vers = vers[:cut]
		}
	}
	if len(vers) == 0 {
		return PickResult{}, rerr.New(rerr.IncompatibleOS, "нет версии, которая встанет на этот iPhone").
			WithHint("выберите более старую версию")
	}

	latest := len(vers) - 1
	for i, v := range vers {
		if v.IsLatest {
			latest = i
		}
	}

	steps := 0
	probe := func(i int) (minimumOS, bundleShort string, err error) {
		steps++
		return meta(vers[i].ExternalVersionID)
	}

	minOS, short, err := probe(latest)
	if err != nil {
		return PickResult{}, err
	}
	if !ipa.TooNew(minOS, deviceOS) {
		return PickResult{VersionID: vers[latest].ExternalVersionID, MinimumOS: minOS, BundleShortVersion: short, Steps: steps}, nil
	}

	best := -1
	var bestMin, bestShort string
	lo, hi := 0, latest-1
	for lo <= hi {
		mid := (lo + hi) / 2
		minOS, short, err = probe(mid)
		if err != nil {
			return PickResult{}, err
		}
		if minOS == "" {
			hi = mid - 1
			continue
		}
		if ipa.TooNew(minOS, deviceOS) {
			hi = mid - 1
			continue
		}
		best, bestMin, bestShort = mid, minOS, short
		lo = mid + 1
	}
	for best >= 0 && ipa.TooNew(bestMin, deviceOS) {
		best--
		if best < 0 {
			break
		}
		bestMin, bestShort, err = probe(best)
		if err != nil {
			return PickResult{}, err
		}
	}
	if best < 0 {
		return PickResult{Steps: steps}, rerr.New(rerr.IncompatibleOS, "нет версии, которая встанет на этот iPhone").
			WithHint("выберите более старую версию")
	}
	return PickResult{
		VersionID:          vers[best].ExternalVersionID,
		MinimumOS:          bestMin,
		BundleShortVersion: bestShort,
		Steps:              steps,
	}, nil
}

func allNumericIDs(vers []Version) bool {
	if len(vers) == 0 {
		return false
	}
	for _, v := range vers {
		if _, err := strconv.ParseInt(v.ExternalVersionID, 10, 64); err != nil {
			return false
		}
	}
	return true
}
