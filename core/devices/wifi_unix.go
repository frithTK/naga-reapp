//go:build unix

package devices

func defaultMuxAddr() (string, string) {
	return "unix", "/var/run/usbmuxd"
}
