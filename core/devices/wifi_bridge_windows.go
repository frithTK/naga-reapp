//go:build windows

package devices

func (c *Client) ensureBridge() {}

func (c *Client) iosEnv() []string { return c.commandEnv }
