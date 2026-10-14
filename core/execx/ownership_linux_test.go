//go:build linux

package execx

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOwnedExecHelper(t *testing.T) {
	mode := os.Getenv("NAGA_EXEC_OWNER_HELPER")
	if mode == "" {
		return
	}
	if mode == "leaf" {
		for {
			time.Sleep(time.Hour)
		}
	}
	bin, _ := os.Executable()
	Run(context.Background(), bin, []string{"-test.run=^TestOwnedExecHelper$"}, Options{Setpgid: true, Env: append(os.Environ(), "NAGA_EXEC_OWNER_HELPER=leaf"), OnProcess: func(process *os.Process) { fmt.Fprintln(os.Stdout, process.Pid) }})
	os.Exit(0)
}
func TestOwnedCommandStopsWhenOwnerDies(t *testing.T) {
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	owner := exec.Command(bin, "-test.run=^TestOwnedExecHelper$")
	owner.Env = append(os.Environ(), "NAGA_EXEC_OWNER_HELPER=owner")
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Process.Kill(); _ = owner.Wait() }()
	ready := make(chan int, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		pid, _ := strconv.Atoi(strings.TrimSpace(line))
		ready <- pid
	}()
	var pid int
	select {
	case pid = <-ready:
		if pid <= 0 {
			t.Fatal("command not started")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("owner timeout")
	}
	process, _ := os.FindProcess(pid)
	defer process.Kill()
	_ = owner.Process.Kill()
	_ = owner.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if os.IsNotExist(err) {
			return
		}
		if end := strings.LastIndex(string(data), ")"); end >= 0 {
			fields := strings.Fields(string(data)[end+1:])
			if len(fields) > 0 && (fields[0] == "Z" || fields[0] == "X") {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("owned command remained alive after owner SIGKILL")
}
