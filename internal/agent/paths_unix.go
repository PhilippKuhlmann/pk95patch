//go:build !windows

package agent

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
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

// scriptCommand runs the script with /bin/sh -s in its own process group (killed on timeout).
func scriptCommand(ctx context.Context, script string) (*exec.Cmd, func(), error) {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LANG=C"}
	return cmd, func() {}, nil
}

func newExeName(exe string) string { return exe + ".new" }

// replaceExe puts the new program file in place (atomic rename).
func replaceExe(tmp, exe string) error { return os.Rename(tmp, exe) }
