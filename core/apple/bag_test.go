package apple

import "testing"

func TestSnapshotFromCurrentBag(t *testing.T) {
	inner := map[string]any{
		"authenticateAccount": "https://buy.itunes.apple.com/WebObjects/MZFinance.woa/wa/authenticate",
		"sign-sap-setup":      "https://fpinit.itunes.apple.com/v1/signSapSetup/legacy",
		"sign-sap-setup-cert": "https://s.mzstatic.com/sap/setupCert.plist",
		"sign-sap-version":    "200",
	}
	s := snapshotFromMap(inner)
	if !s.HasAuth || !s.HasSAPSetup || s.SAPVersion != 200 {
		t.Fatalf("%+v", s)
	}
	if s.HasMZFinanceVolumeStore {
		t.Fatal("current bag has no mzfinance volume store")
	}
	if s.Unexpected {
		t.Fatal("auth and sap present")
	}
}

func TestSnapshotUnexpectedWithoutAuth(t *testing.T) {
	s := snapshotFromMap(map[string]any{"sign-sap-setup": "https://x"})
	if !s.Unexpected || s.HasAuth {
		t.Fatalf("%+v", s)
	}
}

func TestMZFinanceVolumeStoreURL(t *testing.T) {
	ok := "https://p14-buy.itunes.apple.com/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct?guid=X"
	if !isMZFinanceVolumeStoreURL(ok) {
		t.Fatal("pod mzfinance")
	}
	if isMZFinanceVolumeStoreURL("https://downloaddispatch.itunes.apple.com/ent/download") {
		t.Fatal("dispatch must be rejected")
	}
	if isMZFinanceVolumeStoreURL("https://buy.itunes.apple.com.evil.test/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct") {
		t.Fatal("lookalike host")
	}
	s := snapshotFromMap(map[string]any{
		"authenticateAccount": "https://buy.itunes.apple.com/WebObjects/MZFinance.woa/wa/authenticate",
		"sign-sap-setup":      "https://fpinit.itunes.apple.com/v1/signSapSetup/legacy",
		"someKey":             ok,
	})
	if !s.HasMZFinanceVolumeStore {
		t.Fatal("scan values")
	}
}
