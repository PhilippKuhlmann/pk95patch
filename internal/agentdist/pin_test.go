package agentdist

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// The compiled certificate check accepts exactly the pinned certificate, and no script block is
// left: .NET calls the check on threads without a PowerShell runspace, where one fails.
func TestWindowsPin(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	raw := srv.Certificate().Raw
	sum := sha256.Sum256(raw)
	fp := hex.EncodeToString(sum[:])
	s, err := InstallScriptPS(Params{ServerURL: "https://192.168.10.5:8445", Fingerprint: fp})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(s), pinPS()) || strings.Contains(string(s), "ValidationCallback = {") {
		t.Errorf("install.ps1 without the compiled check:\n%s", s)
	}
	ps := "pwsh"
	if runtime.GOOS == "windows" {
		ps = "powershell.exe" // 5.1, whose compiler knows only C# 5
	}
	if _, err := exec.LookPath(ps); err != nil {
		t.Skip(ps + " not installed")
	}
	code := "$ErrorActionPreference='Stop'; " + pinPS() + "; " + pinPS() + // twice: one-liner and install.ps1
		"; $c=[Security.Cryptography.X509Certificates.X509Certificate]::new([Convert]::FromBase64String('" + base64.StdEncoding.EncodeToString(raw) + "'))" +
		"; foreach($p in '" + strings.ToUpper(fp) + "','" + strings.Repeat("0", 64) + "'){ [PK95Pin]::For($p).Invoke($null,$c,$null,'RemoteCertificateChainErrors') }" +
		"; [PK95Pin]::For('" + strings.ToUpper(fp) + "').Invoke($null,$null,$null,'None')"
	out, err := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", code).CombinedOutput()
	if got := strings.Fields(string(out)); err != nil || strings.Join(got, " ") != "True False False" {
		t.Errorf("pinned, other, none: %v %s", err, out)
	}
}
