package apple

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	plist "howett.net/plist"
)

const bagURL = "https://init.itunes.apple.com/bag.xml?ix=5"

type BagSnapshot struct {
	SAPVersion              int    `json:"sap_version,omitempty"`
	HasAuth                 bool   `json:"has_auth"`
	HasSAPSetup             bool   `json:"has_sap_setup"`
	HasMZFinanceVolumeStore bool   `json:"has_mzfinance_volume_store"`
	Unexpected              bool   `json:"bag_unexpected,omitempty"`
	Error                   string `json:"error,omitempty"`
}

func FetchBagSnapshot(ctx context.Context) BagSnapshot {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, bagURL, nil)
	if err != nil {
		return BagSnapshot{Error: "bag request"}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return BagSnapshot{Error: "bag timeout or network"}
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return BagSnapshot{Error: "bag read"}
	}
	snap, err := parseBagBytes(body)
	if err != nil {
		return BagSnapshot{Error: "bag parse"}
	}
	return snap
}

func parseBagBytes(raw []byte) (BagSnapshot, error) {
	var outer map[string]any
	if _, err := plist.Unmarshal(raw, &outer); err != nil {
		dec := plist.NewDecoder(bytes.NewReader(raw))
		if err2 := dec.Decode(&outer); err2 != nil {
			return BagSnapshot{}, err
		}
	}
	innerRaw, ok := outer["bag"].([]byte)
	if !ok {
		return snapshotFromMap(outer), nil
	}
	var inner map[string]any
	if _, err := plist.Unmarshal(innerRaw, &inner); err != nil {
		return BagSnapshot{}, err
	}
	return snapshotFromMap(inner), nil
}

func snapshotFromMap(inner map[string]any) BagSnapshot {
	s := BagSnapshot{
		HasAuth:     strKey(inner, "authenticateAccount") != "",
		HasSAPSetup: strKey(inner, "sign-sap-setup") != "",
	}
	if v := strKey(inner, "sign-sap-version"); v != "" {
		s.SAPVersion, _ = strconv.Atoi(v)
	}
	s.HasMZFinanceVolumeStore = hasMZFinanceVolumeStore(inner)
	s.Unexpected = !s.HasAuth || !s.HasSAPSetup
	return s
}

func strKey(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return ""
	}
}

func hasMZFinanceVolumeStore(m map[string]any) bool {
	for _, v := range m {
		s, ok := v.(string)
		if !ok {
			continue
		}
		if isMZFinanceVolumeStoreURL(s) {
			return true
		}
	}
	return false
}

func isMZFinanceVolumeStoreURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(s), "https://") {
		return false
	}
	noScheme := s[len("https://"):]
	host, path, ok := strings.Cut(noScheme, "/")
	if !ok {
		return false
	}
	host = strings.ToLower(host)
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	if host != "buy.itunes.apple.com" && !isBuyPodHost(host) {
		return false
	}
	path = strings.TrimSuffix("/"+path, "/")
	if q := strings.IndexByte(path, '?'); q >= 0 {
		path = path[:q]
	}
	return path == "/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct"
}

func isBuyPodHost(host string) bool {
	const suf = "-buy.itunes.apple.com"
	if !strings.HasPrefix(host, "p") || !strings.HasSuffix(host, suf) {
		return false
	}
	mid := strings.TrimSuffix(strings.TrimPrefix(host, "p"), suf)
	if mid == "" {
		return false
	}
	for _, c := range mid {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
