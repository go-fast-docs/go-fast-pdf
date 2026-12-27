// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package pdftest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// peakResident returns the most memory a program that has ended had
// resident, in bytes.
func peakResident(state *os.ProcessState) int64 {
	if state == nil {
		return 0
	}
	ru, ok := state.SysUsage().(*syscall.Rusage)
	if !ok {
		return 0
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return int64(ru.Maxrss) // bytes there, kilobytes elsewhere
	}
	return int64(ru.Maxrss) << 10
}

// contain makes sure a program started by the harness cannot outlive its
// time limit, be left running when the harness dies, or fill the disk,
// whatever input it is given. It returns a function to call when the
// program has returned.
//
//   - The program runs in a process group of its own, and the whole
//     group is killed at the time limit and again on return. A context
//     alone kills only the process it started; a program that works
//     through a child (LibreOffice's launcher does) would leave the
//     child running.
//   - It runs under a file-size limit, so that inside its time limit it
//     cannot write a file larger than maxFileBytes. Shells count the
//     limit in blocks of 512 or of 1024 bytes; the limit is set so that
//     the larger reading gives maxFileBytes and the smaller half of it.
//     Linux holds the limit for every write. macOS was seen not to hold
//     it for a file that is opened again and again to append a little
//     (see TestFileSizeLimitAndAppending); there the time limit and the
//     kill of the group are what bound such a writer.
//   - It runs under a processor-time limit. That is what stops it if the
//     harness itself is killed and nobody is left to enforce the time
//     limit: a program that loops is ended by the kernel.
//
// In another process group, the program no longer receives the
// terminal's interrupt. The limits above are what ends it then.
func contain(cmd *exec.Cmd, maxFileBytes int64, maxCPU time.Duration) (cleanup func()) {
	script := fmt.Sprintf(`ulimit -f %d; ulimit -t %d; exec "$@"`, maxFileBytes/1024, int64(maxCPU/time.Second)+1)
	args := append([]string{"sh", "-c", script, "sh", cmd.Path}, cmd.Args[1:]...)
	cmd.Path, cmd.Args = "/bin/sh", args
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	killGroup := func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.Cancel = killGroup
	// On return the group is killed until nothing is left in it. One
	// kill is not enough: a process the program starts in the instant of
	// the kill is not among those it reaches, and lives on in the group
	// after the program is gone (seen on macOS in CI: a writer still
	// appending to a file after the call returned).
	return func() {
		for range 100 {
			if err := killGroup(); errors.Is(err, syscall.ESRCH) || cmd.Process == nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
