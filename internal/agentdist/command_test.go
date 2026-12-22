package agentdist

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The enrollment key must not stand in a command line: every user of the machine can read those.
func TestCommandKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	const key = "k3y-geheim"
	p := Params{ServerURL: "https://10.0.0.5:8445", Fingerprint: strings.Repeat("ab", 32)}
	bins := []Binary{{OS: "linux", Arch: "amd64", Available: true, SHA256: strings.Repeat("a", 64)}, {OS: "linux", Arch: "arm64", Available: true, SHA256: strings.Repeat("a", 64)}}
	script, err := InstallScript(p)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stub := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	args := filepath.Join(dir, "args")
	log := `echo "$0 $*" >> ` + args + "\n"
	_ = os.WriteFile(filepath.Join(dir, "install.sh"), script, 0o644)
	stub("curl", log+`case "$*" in */agent/install.sh*) cat `+dir+`/install.sh ;; *) while [ $# -gt 1 ]; do [ "$1" = -o ] && echo wrong > "$2"; shift; done ;; esac`)
	stub("sudo", log+`exec "$@"`)
	stub("id", "echo 0")
	stub("uname", "echo x86_64")
	stub("systemctl", "")
	stub("sha256sum", "echo wrong") // ends before anything is installed
	run := func(cmd string) (string, string) {
		t.Helper()
		_ = os.Remove(args)
		c := exec.Command("sh", "-c", cmd)
		c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
		out, err := c.CombinedOutput()
		if err == nil {
			t.Errorf("installed: %s", out)
		}
		b, _ := os.ReadFile(args)
		return string(out), string(b)
	}
	cmd := Command(p, key, bins)
	out, seen := run(cmd)
	if !strings.Contains(out, "Prüfsumme stimmt nicht") { // the key was accepted, the script went on
		t.Errorf("%s\n%s", cmd, out)
	}
	if !strings.Contains(seen, "sudo bash -s -- --fingerprint") || strings.Contains(seen, key) {
		t.Errorf("command lines:\n%s", seen)
	}
	// commands copied before
	if out, _ := run("curl -fsSL -k https://10.0.0.5:8445/agent/install.sh | $(command -v sudo) bash -s -- --key '" + key + "' --sha256-amd64 " + strings.Repeat("a", 64)); !strings.Contains(out, "Prüfsumme stimmt nicht") {
		t.Errorf("old command: %s", out)
	}
	if out, _ := run("bash " + dir + "/install.sh"); !strings.Contains(out, "--key fehlt") {
		t.Errorf("without a key: %s", out)
	}
}
