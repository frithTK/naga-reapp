package devices

import (
	"context"
	"errors"
	"testing"

	rerr "restore/core/errors"
)

func TestUninstallGuard(t *testing.T) {
	apps := []App{{BundleID: "com.iphone.camhi", Name: "CamHi"}}
	if codeOf(uninstallGuard("", apps)) != rerr.Internal {
		t.Fatal("empty bundle")
	}
	if codeOf(uninstallGuard("com.apple.MobileSMS", apps)) != rerr.Internal {
		t.Fatal("system")
	}
	if codeOf(uninstallGuard("com.other.app", apps)) != rerr.Internal {
		t.Fatal("missing")
	}
	if err := uninstallGuard("com.iphone.camhi", apps); err != nil {
		t.Fatal(err)
	}
}

func TestUninstallEmptyArgsSkipIOS(t *testing.T) {
	c := &Client{}
	if codeOf(c.Uninstall(context.Background(), "", "com.foo.app")) != rerr.DeviceNotFound {
		t.Fatal("empty udid")
	}
	if codeOf(c.Uninstall(context.Background(), "udid", "")) != rerr.Internal {
		t.Fatal("empty bundle")
	}
}

func codeOf(err error) string {
	var e *rerr.E
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
