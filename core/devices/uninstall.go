package devices

import (
	"context"
	"strings"
	"time"

	rerr "restore/core/errors"
)

func uninstallGuard(bundleID string, apps []App) error {
	if bundleID == "" {
		return rerr.New(rerr.Internal, "не указано приложение")
	}
	if strings.HasPrefix(bundleID, "com.apple.") {
		return rerr.New(rerr.Internal, "системное приложение нельзя удалить")
	}
	for _, a := range apps {
		if a.BundleID == bundleID {
			return nil
		}
	}
	return rerr.New(rerr.Internal, "этого приложения нет на телефоне")
}

func (c *Client) Uninstall(ctx context.Context, udid, bundleID string) error {
	if udid == "" {
		return rerr.New(rerr.DeviceNotFound, "не выбран телефон")
	}
	if bundleID == "" {
		return rerr.New(rerr.Internal, "не указано приложение")
	}
	devs, err := c.List(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, d := range devs {
		if d.UDID == udid {
			found = true
			break
		}
	}
	if !found {
		return rerr.New(rerr.DeviceNotFound, "этот телефон сейчас не на кабеле")
	}
	apps, err := c.Apps(ctx, udid, false)
	if err != nil {
		return err
	}
	if err := uninstallGuard(bundleID, apps); err != nil {
		return err
	}
	res := c.run(ctx, []string{"uninstall", bundleID, "--udid=" + udid}, time.Minute)
	return deviceErr(res)
}
