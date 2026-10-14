//go:build !linux

package jobs

// Cross-generation reconciliation cannot release a device until native process
// ownership is implemented and verified (Windows Job Object, X6.04).
const recoveredWorkerOwned = false
