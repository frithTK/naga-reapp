package devices

import "os"

// Pass the checked descriptor to go-ios. A pathname replacement after the
// durable intent cannot make the child open another package.
func installFileCommand(file *os.File, _ string) (string, []*os.File) {
	return "/proc/self/fd/3", []*os.File{file}
}
