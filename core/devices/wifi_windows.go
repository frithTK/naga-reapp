//go:build windows

package devices

func defaultMuxAddr() (string, string) {
	return "tcp", "127.0.0.1:27015"
}
