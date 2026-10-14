package devices

import (
	"context"
	"os"
	"strings"

	rerr "restore/core/errors"
)

type Transport string

const (
	TransportUSB     Transport = "usb"
	TransportNetwork Transport = "network"
)

// Empty transport preserves the legacy caller's routing. New operations must
// use an explicit transport; the adapter never retries through another route.
type Target struct {
	UDID      string    `json:"udid"`
	Transport Transport `json:"transport,omitempty"`
}

func (t Target) Validate() error {
	if t.Transport != "" && t.Transport != TransportUSB && t.Transport != TransportNetwork {
		return rerr.New("INVALID_TRANSPORT", "выберите USB или Wi-Fi")
	}
	if t.UDID == "" || len(t.UDID) > 128 || strings.ContainsAny(t.UDID, "\x00\r\n") {
		return rerr.New(rerr.DeviceNotFound, "не выбран телефон")
	}
	return nil
}

type Capabilities struct {
	Backend    string      `json:"backend"`
	Snapshot   bool        `json:"snapshot"`
	Info       bool        `json:"info"`
	Apps       bool        `json:"apps"`
	Install    bool        `json:"install"`
	Uninstall  bool        `json:"uninstall"`
	Watch      bool        `json:"watch"`
	Transports []Transport `json:"transports"`
}

type InstallRequest struct {
	Target Target
	IPA    string
	Bundle string
	File   *os.File
}

type DeviceEvent struct{ Devices []Device }

// DeviceBackend is the only device interface used by the service. Native
// backends can implement it later without changing jobs or the store client.
type DeviceBackend interface {
	Capabilities() Capabilities
	Snapshot(context.Context) ([]Device, error)
	Info(context.Context, Target) (*Info, error)
	Apps(context.Context, Target, bool) ([]App, error)
	Install(context.Context, InstallRequest, *InstallHooks) (*InstallResult, error)
	Uninstall(context.Context, Target, string) error
	Watch(context.Context) (<-chan DeviceEvent, error)
}

type GoIOSBackend struct{ client *Client }

func NewGoIOSBackend(client *Client) *GoIOSBackend { return &GoIOSBackend{client: client} }

var _ DeviceBackend = (*GoIOSBackend)(nil)

func (b *GoIOSBackend) Capabilities() Capabilities {
	return Capabilities{Backend: "go-ios", Snapshot: true, Info: true, Apps: true,
		Install: true, Uninstall: true, Transports: []Transport{TransportUSB, TransportNetwork}}
}

func (b *GoIOSBackend) Snapshot(ctx context.Context) ([]Device, error) {
	return b.client.List(ctx) // Keep the established discovery/Wi-Fi setup behavior.
}

func (b *GoIOSBackend) bind(ctx context.Context, target Target) (*Client, func(), error) {
	if err := target.Validate(); err != nil {
		return nil, nil, err
	}
	if target.Transport == "" {
		return b.client, func() {}, nil
	}
	scope, err := openTargetMux(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	c := &Client{Bin: b.client.Bin, Log: b.client.Log, Queue: b.client.Queue,
		Emit: b.client.Emit, IPADir: b.client.IPADir, commandEnv: scope.environment(),
		boundTarget: &target, checkRoute: scope.check}
	return c, scope.close, nil
}

func (b *GoIOSBackend) Info(ctx context.Context, target Target) (*Info, error) {
	c, closeScope, err := b.bind(ctx, target)
	if err != nil {
		return nil, err
	}
	defer closeScope()
	info, err := c.Info(ctx, target.UDID)
	if err == nil && target.Transport != "" {
		info.Network = target.Transport == TransportNetwork
	}
	return info, err
}

func (b *GoIOSBackend) Apps(ctx context.Context, target Target, system bool) ([]App, error) {
	c, closeScope, err := b.bind(ctx, target)
	if err != nil {
		return nil, err
	}
	defer closeScope()
	return c.Apps(ctx, target.UDID, system)
}

func (b *GoIOSBackend) Install(ctx context.Context, req InstallRequest, hooks *InstallHooks) (*InstallResult, error) {
	c, closeScope, err := b.bind(ctx, req.Target)
	if err != nil {
		return nil, err
	}
	defer closeScope()
	return c.installWithFile(ctx, req.Target.UDID, req.IPA, req.File, req.Bundle, hooks)
}

func (b *GoIOSBackend) Uninstall(ctx context.Context, target Target, bundle string) error {
	c, closeScope, err := b.bind(ctx, target)
	if err != nil {
		return err
	}
	defer closeScope()
	return c.Uninstall(ctx, target.UDID, bundle)
}

func (*GoIOSBackend) Watch(context.Context) (<-chan DeviceEvent, error) {
	return nil, rerr.New("DEVICE_WATCH_UNAVAILABLE", "события подключения пока недоступны; используется опрос")
}
