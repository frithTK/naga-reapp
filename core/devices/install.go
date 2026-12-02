package devices

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/execx"
	ipa "restore/core/package"
)

type InstallResult struct {
	OK      bool   `json:"ok"`
	Bundle  string `json:"bundle_id,omitempty"`
	Version string `json:"version,omitempty"`
	Name    string `json:"name,omitempty"`
}

type InstallHooks struct {
	Stage            func(string) error
	BeforeCommand    func() error
	CommandConfirmed func() error
}

func (h *InstallHooks) stage(stage string) error {
	if h != nil && h.Stage != nil {
		return h.Stage(stage)
	}
	return nil
}

func (c *Client) Install(ctx context.Context, udid, ipaPath, expectBundle string) (*InstallResult, error) {
	return c.InstallWithHooks(ctx, udid, ipaPath, expectBundle, nil)
}

// BeforeCommand runs inside the command queue, immediately before exec. A
// durable intent failure must prevent launching go-ios, including on retries.
func (c *Client) InstallWithHooks(ctx context.Context, udid, ipaPath, expectBundle string, hooks *InstallHooks) (*InstallResult, error) {
	return c.installWithFile(ctx, udid, ipaPath, nil, expectBundle, hooks)
}

func (c *Client) installWithFile(ctx context.Context, udid, ipaPath string, file *os.File, expectBundle string, hooks *InstallHooks) (*InstallResult, error) {
	if err := hooks.stage("checking"); err != nil {
		return nil, err
	}
	if udid == "" {
		return nil, rerr.New(rerr.DeviceNotFound, "не выбран телефон")
	}
	if ipaPath == "" {
		return nil, rerr.New(rerr.InvalidPath, "не указан путь к пакету")
	}
	var st os.FileInfo
	var err error
	if file != nil {
		st, err = file.Stat()
	} else {
		st, err = os.Stat(ipaPath)
	}
	if err != nil || st.IsDir() {
		return nil, rerr.New(rerr.InvalidPath, "файл пакета не найден").WithRaw(ipaPath)
	}

	var info *ipa.Info
	if file != nil {
		info, err = ipa.InspectFile(file)
	} else {
		info, err = ipa.Inspect(ipaPath)
	}
	if err != nil {
		return nil, err
	}

	if err := hooks.stage("connecting"); err != nil {
		return nil, err
	}
	var devs []Device
	if hooks != nil {
		devs, err = c.listOnce(ctx)
	} else {
		devs, err = c.List(ctx)
	}
	if err != nil {
		return nil, err
	}
	var deviceOS string
	found := false
	for _, d := range devs {
		if d.UDID == udid {
			found = true
			deviceOS = d.ProductVersion
			break
		}
	}
	if !found {
		return nil, rerr.New(rerr.DeviceNotFound, "телефон не подключён")
	}
	if err := compatGate(info.MinimumOS, deviceOS); err != nil {
		return nil, err
	}

	installPath := ipaPath
	if file == nil && env.HasNonASCII(ipaPath) {
		copied, cleanup, err := env.LatinCopy(ipaPath, c.IPADir)
		if err != nil {
			return nil, rerr.New(rerr.InvalidPath, "не удалось скопировать пакет в латинский путь").
				WithHint("освободите место или сохраните пакет в каталог латиницей").
				WithRaw(err.Error())
		}
		defer cleanup()
		installPath = copied
	}
	var extraFiles []*os.File
	if file != nil {
		installPath, extraFiles = installFileCommand(file, installPath)
	}

	var res execx.Result
	queueErr := c.Queue.Do(ctx, func() error {
		if c.checkRoute != nil {
			if err := c.checkRoute(ctx); err != nil {
				return err
			}
		}
		if hooks != nil && hooks.BeforeCommand != nil {
			if err := hooks.BeforeCommand(); err != nil {
				return err
			}
		}
		res = execx.Run(ctx, c.Bin, []string{"install", "--path=" + installPath, "--udid=" + udid}, execx.Options{
			Timeout:    10 * time.Minute,
			WaitDelay:  time.Second,
			Setpgid:    true,
			Env:        c.iosEnv(),
			ExtraFiles: extraFiles,
			OnStderr: func(line string) {
				if hooks != nil {
					return
				} // New job events use fixed messages, not native output.
				if c.Emit == nil {
					return
				}
				red := rerr.Redact(line)
				if strings.Contains(strings.ToLower(line), `"level":"warn"`) {
					return
				}
				params := map[string]any{"message": red}
				var m map[string]any
				if json.Unmarshal([]byte(line), &m) == nil {
					params["raw"] = m
					if msg, ok := m["msg"].(string); ok {
						params["message"] = rerr.Redact(msg)
					}
				}
				c.Emit("install.progress", params)
			},
		})
		return nil
	})
	if queueErr != nil {
		if hooks != nil || c.boundTarget != nil {
			return nil, queueErr
		}
		return nil, rerr.New(rerr.Cancelled, "установка отменена")
	}

	if err := deviceErr(res); err != nil {
		if c.Log != nil && hooks == nil {
			code, msg := rerr.Internal, err.Error()
			if e, ok := err.(*rerr.E); ok {
				code, msg = e.Code, e.Message
			}
			c.Log.Error("install failed",
				"udid", udid,
				"ipa", ipaPath,
				"code", code,
				"msg", msg,
				"raw", rerr.Redact(res.Combined()),
			)
		}
		return nil, err
	}
	if hooks != nil && hooks.CommandConfirmed != nil {
		if err := hooks.CommandConfirmed(); err != nil {
			return nil, err
		}
	}
	if err := hooks.stage("verifying"); err != nil {
		// Proxy success is confirmed; a cancelled readback is not pre-command cancellation.
		if ctx.Err() == nil {
			return nil, err
		}
	}
	if expectBundle == "" {
		return &InstallResult{OK: true}, nil
	}
	var apps []App
	var listErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second):
			}
		}
		apps, listErr = c.Apps(ctx, udid, false)
		if listErr != nil {
			// The installer already finished. A failed reread is not proof the app is missing.
			return &InstallResult{OK: true}, nil
		}
		if found := observedInstall(apps, expectBundle); found != nil {
			return found, nil
		}
	}
	return nil, rerr.New(rerr.InstallFailed, "телефон не показал приложение после установки").
		WithHint("войдите на iPhone в App Store тем же Apple ID, с которого скачан пакет")
}

func observedInstall(apps []App, bundle string) *InstallResult {
	for _, a := range apps {
		if a.BundleID == bundle {
			return &InstallResult{OK: true, Bundle: a.BundleID, Version: a.Version, Name: a.Name}
		}
	}
	return nil
}

func compatGate(minOS, deviceOS string) error {
	if ipa.TooNew(minOS, deviceOS) {
		return rerr.New(rerr.IncompatibleOS, "эта версия требует iOS "+minOS+", на телефоне "+deviceOS).
			WithHint("выберите более старую версию")
	}
	return nil
}
