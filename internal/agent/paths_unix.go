//go:build !windows

package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Paths on Linux.
const (
	ConfigPath = "/etc/pk95patch-agent/agent.json"
	UnitPath   = "/etc/systemd/system/pk95patch-agent.service"
	BinaryPath = "/usr/local/bin/pk95patch-agent"
)

// MachineID is /etc/machine-id, else a hash of the host name.
func MachineID() string {
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if b, err := os.ReadFile(p); err == nil {
			if s := strings.TrimSpace(string(b)); s != "" {
				return strings.ToLower(s)
			}
		}
	}
	return hostHash()
}

// EnsureDataDir: nothing to prepare on Linux (Windows: the protected data directory).
func EnsureDataDir() (string, error) { return "", nil }

// procRoot is replaced by the tests.
var procRoot = "/proc"

// packageManagers: the start of the process names that change packages (dnf5, dpkg-deb, rpmdb …).
var packageManagers = []string{"apt", "dpkg", "dnf", "microdnf", "yum", "rpm"}

// packagesBusy: does a package manager run in the process group? Killed it would leave
// half-installed packages, so nobody may do that, however long it takes.
func packagesBusy(pgid int) bool {
	stats, _ := filepath.Glob(procRoot + "/[0-9]*/stat")
	for _, p := range stats {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		// "pid (name) state ppid pgrp …"; the name may contain anything
		s := string(b)
		i, j := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if i < 0 || j < i {
			continue
		}
		f := strings.Fields(s[j+1:])
		if len(f) < 3 || f[0] == "Z" || f[2] != strconv.Itoa(pgid) {
			continue
		}
		name := s[i+1 : j]
		if slices.ContainsFunc(packageManagers, func(m string) bool { return strings.HasPrefix(name, m) }) {
			return true
		}
	}
	return false
}

// After the time limit: how long a script may take for its report once the package manager has
// finished, and for cleaning up when it was told to stop.
var reportGrace, termGrace = 15 * time.Minute, 3 * time.Minute

// ended waits until the script has ended, at most grace; time in which a package manager works
// does not count.
func ended(p *os.Process, grace time.Duration) bool {
	end := time.Now().Add(grace)
	for {
		if p.Signal(syscall.Signal(0)) != nil { // collected by cmd.Wait
			return true
		}
		if packagesBusy(p.Pid) {
			end = time.Now().Add(grace)
		} else if time.Now().After(end) {
			return false
		}
		time.Sleep(min(time.Second, grace/10+time.Millisecond))
	}
}

// stopScript deals with a script that reached its time limit. While a package manager is at work
// it goes on, reports and releases its holds itself. Otherwise: TERM to the shell alone (lib.sh
// cleans up), then KILL to the whole process group, also to whatever the script left behind.
func stopScript(p *os.Process) error {
	if packagesBusy(p.Pid) && ended(p, reportGrace) {
		return os.ErrProcessDone // its own result counts
	}
	if p.Signal(syscall.SIGTERM) != nil {
		return os.ErrProcessDone
	}
	ended(p, termGrace)
	for packagesBusy(p.Pid) {
		time.Sleep(time.Second)
	}
	_ = syscall.Kill(-p.Pid, syscall.SIGKILL)
	return nil
}

// scriptCommand runs the script with /bin/sh -s in its own process group (time limit: stopScript).
func scriptCommand(ctx context.Context, script string) (*exec.Cmd, func(), error) {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return stopScript(cmd.Process) }
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LANG=C"}
	return cmd, func() {}, nil
}

func newExeName(exe string) string { return exe + ".new" }

// oldExeName: the previous version while the new one is on trial (trial.go).
func oldExeName(exe string) string { return exe + ".old" }

// replaceExe puts the new program file in place (atomic rename); the previous one stays as a
// second name of the same file until then.
func replaceExe(tmp, exe string) error {
	_ = os.Remove(oldExeName(exe))
	_ = os.Link(exe, oldExeName(exe)) // a file system without links: no way back, but the update counts
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Remove(oldExeName(exe))
		return err
	}
	return nil
}

// restoreExe puts the previous version back.
func restoreExe(exe string) error { return os.Rename(oldExeName(exe), exe) }

func cleanupOld(exe string) { _ = os.Remove(oldExeName(exe)) }

// stopped: a signal of stopScript ended the script (lib.sh answers TERM with 143), it did not
// finish by itself.
func stopped(ee *exec.ExitError) bool {
	ws, ok := ee.Sys().(syscall.WaitStatus)
	return ok && (ws.Signaled() || ws.ExitStatus() == 128+int(syscall.SIGTERM))
}
