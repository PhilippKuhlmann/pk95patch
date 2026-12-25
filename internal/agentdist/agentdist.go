// Package agentdist is the server side of the agent distribution: the catalog of agent
// binaries (with SHA-256), the install script and the one-liner shown in the web UI.
// Adapted from PK95 Monitoring (Linux only).
package agentdist

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"text/template"
	"time"

	"pk95patch/internal/model"
)

//go:embed install.sh.tmpl install.ps1.tmpl
var templateFS embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{"shq": shQuote, "psq": psQuote, "pin": pinPS}).ParseFS(templateFS, "*.tmpl"))

// Binary is one agent build offered for download.
type Binary struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	File      string `json:"file"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Available bool   `json:"available"`
}

// Targets are the platforms the server distributes.
var Targets = []struct{ OS, Arch string }{{"linux", "amd64"}, {"linux", "arm64"}, {"windows", "amd64"}, {"windows", "arm64"}}

// FileName is the file of a build in the agent directory.
func FileName(goos, goarch string) string {
	if goos == "windows" {
		return "pk95patch-agent-" + goos + "-" + goarch + ".exe"
	}
	return "pk95patch-agent-" + goos + "-" + goarch
}

type cached struct {
	size  int64
	mtime time.Time
	sum   string
}

// Catalog lists the agent binaries in a directory (hashes cached by size and mtime).
type Catalog struct {
	dir, version string
	mu           sync.Mutex
	cache        map[string]cached
}

// The signed description of the release the agent files belong to lies next to them; the agents
// check it (agent.SelfUpdate).
const (
	ManifestFile = "release.json"
	SigFile      = "release.json.sig"
)

// Release returns the signed description of the agent files (nil = none, a build of its own).
func (c *Catalog) Release() (manifest, sig []byte) {
	m, err := os.ReadFile(filepath.Join(c.dir, ManifestFile))
	s, serr := os.ReadFile(filepath.Join(c.dir, SigFile))
	if err != nil || serr != nil || len(m) > 256<<10 || len(s) > 1<<10 {
		return nil, nil
	}
	return m, s
}

// NewCatalog serves the binaries in dir, built as version.
func NewCatalog(dir, version string) *Catalog {
	return &Catalog{dir: dir, version: version, cache: map[string]cached{}}
}

// Version is the agent version the server distributes.
func (c *Catalog) Version() string { return c.version }

// Binaries lists every target; missing files have Available false.
func (c *Catalog) Binaries() []Binary {
	out := make([]Binary, 0, len(Targets))
	for _, t := range Targets {
		b, _ := c.binary(t.OS, t.Arch)
		out = append(out, b)
	}
	return out
}

// Lookup returns the binary for a platform and its path.
func (c *Catalog) Lookup(goos, goarch string) (Binary, string, bool) {
	for _, t := range Targets {
		if t.OS == goos && t.Arch == goarch {
			b, path := c.binary(goos, goarch)
			return b, path, b.Available
		}
	}
	return Binary{}, "", false
}

func (c *Catalog) binary(goos, goarch string) (Binary, string) {
	b := Binary{OS: goos, Arch: goarch, File: FileName(goos, goarch)}
	path := filepath.Join(c.dir, b.File)
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return b, path
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cache[b.File]
	if !ok || e.size != st.Size() || !e.mtime.Equal(st.ModTime()) {
		sum, err := hashFile(path)
		if err != nil {
			delete(c.cache, b.File)
			return b, path
		}
		e = cached{size: st.Size(), mtime: st.ModTime(), sum: sum}
		c.cache[b.File] = e
	}
	b.Size, b.SHA256, b.Available = e.size, e.sum, true
	return b, path
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Params fill the install script and the one-liner.
type Params struct {
	ServerURL   string
	Fingerprint string // SHA-256 of a self-signed server certificate; empty with a CA certificate
	PubKeyPin   string // base64 SHA-256 of the certificate's public key (curl --pinnedpubkey)
	Version     string
}

func (p Params) clean() Params {
	return Params{
		ServerURL:   strings.TrimRight(keep(p.ServerURL, "-._~:/?#[]@+,;="), "/"),
		Fingerprint: strings.ToLower(keep(strings.NewReplacer(":", "", " ", "", "-", "").Replace(p.Fingerprint), "")),
		PubKeyPin:   cleanPin(p.PubKeyPin),
		Version:     keep(p.Version, "-._+"),
	}
}

func cleanPin(pin string) string {
	pin = strings.TrimPrefix(keep(pin, "+/="), "sha256//")
	if b, err := base64.StdEncoding.DecodeString(pin); err != nil || len(b) != sha256.Size {
		return ""
	}
	return pin
}

// PinFromCert returns the curl --pinnedpubkey value of a certificate (without "sha256//").
func PinFromCert(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}

func keep(s, extra string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(extra, r) {
			return r
		}
		return -1
	}, strings.TrimSpace(s))
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// psQuote: a PowerShell string in single quotes.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// InstallScriptPS renders install.ps1 (Windows).
func InstallScriptPS(p Params) ([]byte, error) {
	p = p.clean()
	if p.ServerURL == "" {
		return nil, errors.New("Server-URL fehlt")
	}
	if !model.SecureServer(p.ServerURL) {
		return nil, errors.New("Der Agent braucht eine HTTPS-Adresse des Servers")
	}
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "install.ps1.tmpl", p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pinSourceCS is the certificate check of Windows PowerShell: only the certificate with this
// SHA-256 is accepted. It has to be compiled code: .NET calls the check on a thread without a
// PowerShell runspace, where a script block fails ("Unerwarteter Fehler beim Senden"). C# 5 (the
// compiler of Windows PowerShell 5.1), no single quotes (it stands in a PowerShell string).
const pinSourceCS = `public static class PK95Pin{static string p;public static System.Net.Security.RemoteCertificateValidationCallback For(string v){p=v;return Check;}` +
	`public static bool Check(object s,System.Security.Cryptography.X509Certificates.X509Certificate c,System.Security.Cryptography.X509Certificates.X509Chain h,System.Net.Security.SslPolicyErrors e){` +
	`if(c==null)return false;using(var a=System.Security.Cryptography.SHA256.Create()){return System.BitConverter.ToString(a.ComputeHash(c.GetRawCertData())).Replace("-","")==p;}}}`

// pinPS is the PowerShell statement that defines PK95Pin once per session (the one-liner and
// install.ps1 run in the same one).
func pinPS() string {
	return "if(-not('PK95Pin'-as[type])){Add-Type " + psQuote(pinSourceCS) + "}"
}

// CommandWindows returns the one-liner for an administrator PowerShell ("" without a build).
func CommandWindows(p Params, key string, bins []Binary) string {
	p = p.clean()
	key = keep(key, "-._~+=/")
	sums := map[string]string{}
	for _, b := range bins {
		if b.OS == "windows" && b.Available && b.SHA256 != "" {
			sums[b.Arch] = strings.ToLower(keep(b.SHA256, ""))
		}
	}
	if len(sums) == 0 || !model.SecureServer(p.ServerURL) {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("[Net.ServicePointManager]::SecurityProtocol='Tls12'; ")
	if p.Fingerprint != "" {
		// only the server with this certificate may deliver the installer
		fmt.Fprintf(&sb, "%s; [Net.ServicePointManager]::ServerCertificateValidationCallback=[PK95Pin]::For('%s'); ", pinPS(), strings.ToUpper(p.Fingerprint))
	}
	fmt.Fprintf(&sb, "& ([scriptblock]::Create((irm %s))) -Key %s", psQuote(p.ServerURL+"/agent/install.ps1"), psQuote(key))
	for _, arch := range []string{"amd64", "arm64"} {
		if s := sums[arch]; s != "" {
			fmt.Fprintf(&sb, " -Sha256%s %s", strings.ToUpper(arch[:1])+arch[1:], s)
		}
	}
	return sb.String()
}

// InstallScript renders install.sh.
func InstallScript(p Params) ([]byte, error) {
	p = p.clean()
	if p.ServerURL == "" {
		return nil, errors.New("Server-URL fehlt")
	}
	if !model.SecureServer(p.ServerURL) {
		return nil, errors.New("Der Agent braucht eine HTTPS-Adresse des Servers")
	}
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "install.sh.tmpl", p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Command returns the one-liner for the web UI ("" when no binary is available).
func Command(p Params, key string, bins []Binary) string {
	p = p.clean()
	key = keep(key, "-._~+=/")
	sums := map[string]string{}
	for _, b := range bins {
		if b.OS == "linux" && b.Available && b.SHA256 != "" {
			sums[b.Arch] = strings.ToLower(keep(b.SHA256, ""))
		}
	}
	if len(sums) == 0 || !model.SecureServer(p.ServerURL) {
		return ""
	}
	var sb strings.Builder
	// The key goes ahead of the script through the pipe (echo is built into the shell): the command
	// line of a process is visible to every user. install.sh still takes --key from older commands.
	fmt.Fprintf(&sb, "{ echo %s; curl -fsSL", `"PK95PATCH_KEY='`+key+`'"`)
	if p.Fingerprint != "" {
		sb.WriteString(" -k")
	}
	if p.PubKeyPin != "" {
		fmt.Fprintf(&sb, " --pinnedpubkey %s", shQuote("sha256//"+p.PubKeyPin))
	}
	fmt.Fprintf(&sb, " %s; } | $(command -v sudo) bash -s --", shQuote(p.ServerURL+"/agent/install.sh"))
	if p.Fingerprint != "" {
		fmt.Fprintf(&sb, " --fingerprint %s", p.Fingerprint)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		if s := sums[arch]; s != "" {
			fmt.Fprintf(&sb, " --sha256-%s %s", arch, s)
		}
	}
	return sb.String()
}

// The commands that remove the agent again. They hold no secret and work without the server.
// Windows cannot delete a program while it runs: "uninstall" leaves its own file, the shell
// removes the folder afterwards, but only when uninstalling worked.
const (
	UninstallCommand        = `$(command -v sudo) /usr/local/bin/pk95patch-agent uninstall`
	UninstallCommandWindows = `& "$env:ProgramFiles\PK95Patch\pk95patch-agent.exe" uninstall; if ($LASTEXITCODE -eq 0) { Start-Sleep 2; Remove-Item -Recurse -Force "$env:ProgramFiles\PK95Patch" }`
)
