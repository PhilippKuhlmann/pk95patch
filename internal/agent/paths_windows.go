//go:build windows

package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

func envDir(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// Paths on Windows.
var (
	DataDir    = filepath.Join(envDir("ProgramData", `C:\ProgramData`), "PK95Patch")
	ConfigPath = filepath.Join(DataDir, "agent.json")
	BinaryPath = filepath.Join(envDir("ProgramFiles", `C:\Program Files`), "PK95Patch", "pk95patch-agent.exe")
	LogPath    = filepath.Join(DataDir, "agent.log")
)

// MachineID is the MachineGuid of Windows, else a hash of the host name.
func MachineID() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("MachineGuid"); err == nil && v != "" {
			return strings.ToLower(v)
		}
	}
	return hostHash()
}

// scriptCommand writes the script to a file (UTF-8 with BOM: Windows PowerShell 5.1 reads it
// as UTF-8 only then) and runs it with powershell.exe -File.
func scriptCommand(ctx context.Context, script string) (*exec.Cmd, func(), error) {
	if _, err := EnsureDataDir(); err != nil {
		return nil, nil, err
	}
	dir := filepath.Join(DataDir, "run")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	f := filepath.Join(dir, fmt.Sprintf("job-%d.ps1", time.Now().UnixNano()))
	if err := os.WriteFile(f, append([]byte{0xEF, 0xBB, 0xBF}, script...), 0o600); err != nil {
		return nil, nil, err
	}
	ps := filepath.Join(envDir("SystemRoot", `C:\Windows`), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f)
	return cmd, func() { _ = os.Remove(f) }, nil
}

// newExeName: Windows runs only files with an executable extension.
func newExeName(exe string) string { return strings.TrimSuffix(exe, ".exe") + ".new.exe" }

// replaceExe: a running program file cannot be overwritten, but renamed – the old one moves
// aside (removed when the new version works, trial.go), the new one takes its place.
func replaceExe(tmp, exe string) error {
	old := oldExeName(exe)
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Rename(old, exe)
		return err
	}
	return nil
}

// oldExeName: the previous version while the new one is on trial (trial.go).
func oldExeName(exe string) string { return strings.TrimSuffix(exe, ".exe") + ".old.exe" }

func badExeName(exe string) string { return strings.TrimSuffix(exe, ".exe") + ".bad.exe" }

// restoreExe puts the previous version back; the running one moves aside (removed at the next start).
func restoreExe(exe string) error {
	_ = os.Remove(badExeName(exe))
	if err := os.Rename(exe, badExeName(exe)); err != nil {
		return err
	}
	if err := os.Rename(oldExeName(exe), exe); err != nil {
		_ = os.Rename(badExeName(exe), exe)
		return err
	}
	return nil
}

// cleanupOld removes program files that an update or its way back moved aside.
func cleanupOld(exe string) {
	_ = os.Remove(oldExeName(exe))
	_ = os.Remove(badExeName(exe))
}

// stopped: at the time limit powershell.exe is ended (the installations run in the Windows services
// and go on).
func stopped(*exec.ExitError) bool { return true }
