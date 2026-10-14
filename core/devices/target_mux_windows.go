//go:build windows

package devices

import (
	"context"
	"net"
)

func targetMuxUpstream() (string, string) { return defaultMuxAddr() }

func listenTargetMux() (net.Listener, string, func(), error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", nil, err
	}
	return ln, "tcp://" + ln.Addr().String(), func() {}, nil
}

// Windows uses network entries from Apple Mobile Device Service. No Linux
// discovery or USB relabeling is used if the selected network route is absent.
func findTargetNetwork(context.Context, string) string          { return "" }
func targetNetworkMatches(context.Context, string, string) bool { return false }
