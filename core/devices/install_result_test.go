package devices

import "testing"

func TestObservedInstallRequiresBundle(t *testing.T) {
	if observedInstall(nil, "com.naga.test") != nil {
		t.Fatal("empty list matched")
	}
	got := observedInstall([]App{{
		Name: "Тест", BundleID: "com.naga.other", Version: "1",
	}, {
		Name: "Нужное", BundleID: "com.naga.test", Version: "2.0",
	}}, "com.naga.test")
	if got == nil || !got.OK || got.Bundle != "com.naga.test" || got.Version != "2.0" || got.Name != "Нужное" {
		t.Fatalf("%+v", got)
	}
}
