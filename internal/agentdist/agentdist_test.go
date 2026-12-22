package agentdist

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// pwshParse reports PowerShell syntax errors of a script (skipped without pwsh).
func pwshParse(t *testing.T, script string) {
	t.Helper()
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("pwsh not installed")
	}
	f := filepath.Join(t.TempDir(), "x.ps1")
	_ = os.WriteFile(f, []byte(script), 0o644)
	out, err := exec.Command("pwsh", "-NoProfile", "-Command",
		"$e=$null; [void][System.Management.Automation.Language.Parser]::ParseFile('"+f+"',[ref]$null,[ref]$e); $e | ForEach-Object { $_.Message }").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "" {
		t.Errorf("syntax: %v %s\n%s", err, out, script)
	}
}

func TestWindowsInstaller(t *testing.T) {
	bins := []Binary{{OS: "linux", Arch: "amd64", Available: true, SHA256: strings.Repeat("a", 64)},
		{OS: "windows", Arch: "amd64", Available: true, SHA256: strings.Repeat("B", 64)}}
	if FileName("windows", "amd64") != "pk95patch-agent-windows-amd64.exe" || FileName("linux", "arm64") != "pk95patch-agent-linux-arm64" {
		t.Error("file names")
	}
	for _, p := range []Params{{ServerURL: "https://patch.example.de"}, {ServerURL: "https://10.0.0.5:8445", Fingerprint: "AB:CD:" + strings.Repeat("0", 60)}} {
		cmd := CommandWindows(p, "k3y-'x", bins)
		if !strings.Contains(cmd, "-Sha256Amd64 "+strings.Repeat("b", 64)) || strings.Contains(cmd, "Arm64") || !strings.Contains(cmd, "/agent/install.ps1") {
			t.Errorf("command = %s", cmd)
		}
		if (p.Fingerprint != "") != strings.Contains(cmd, "[PK95Pin]::For('"+strings.ToUpper(strings.ReplaceAll(p.Fingerprint, ":", ""))+"')") {
			t.Errorf("pinning: %s", cmd)
		}
		pwshParse(t, cmd)
		s, err := InstallScriptPS(p)
		if err != nil {
			t.Fatal(err)
		}
		pwshParse(t, string(s))
		if !strings.Contains(string(s), "$server = '"+strings.TrimRight(p.ServerURL, "/")+"'") {
			t.Errorf("server line missing:\n%s", s)
		}
	}
	// the Linux command uses only Linux builds
	if c := Command(Params{ServerURL: "https://x"}, "k", bins); strings.Contains(c, "bbbb") || !strings.Contains(c, "aaaa") {
		t.Errorf("linux command = %s", c)
	}
}
