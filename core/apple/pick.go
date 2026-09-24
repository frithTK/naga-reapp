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

	for i := latest; i >= 0; i-- {
		minOS, short, err := probe(i)
		if err != nil {
			return PickResult{}, err
		}
		if minOS == "" || ipa.TooNew(minOS, deviceOS) {
			continue
		}
		return PickResult{
			VersionID:          vers[i].ExternalVersionID,
			MinimumOS:          minOS,
			BundleShortVersion: short,
			Steps:              steps,
		}, nil
	}
	return PickResult{Steps: steps}, rerr.New(rerr.IncompatibleOS, "нет версии, которая встанет на этот iPhone").
		WithHint("выберите более старую версию")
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
