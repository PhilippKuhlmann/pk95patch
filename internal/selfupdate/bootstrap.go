package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Server is a new installation on a Linux machine with systemd ("pk95patch install").
type Server struct {
	Version   string
	Listen    string // ":8445"
	PublicURL string
	Proxy     bool // plain HTTP behind a reverse proxy
}

const (
	serverUnit  = "/etc/systemd/system/pk95patch.service"
	serverEnv   = "/etc/pk95patch/pk95patch.env"
	serverExe   = "/usr/local/bin/pk95patch"
	serverData  = "/var/lib/pk95patch"
	serverAgent = "/opt/pk95patch/agents"
)

var publicRe = regexp.MustCompile(`^https?://[A-Za-z0-9.:\[\]-]+$`)

// Install puts the signed files of this version in place, creates the service and the update helper.
func (s Server) Install(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return errors.New("nur unter Linux möglich")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("systemd fehlt auf diesem System")
	}
	_, port, err := net.SplitHostPort(s.Listen)
	n, perr := strconv.Atoi(port)
	if err != nil || perr != nil || n < 1 || n > 65535 || strings.ContainsAny(s.Listen, " \t\n\"'\\%$") {
		return fmt.Errorf("--listen %q: erwartet wird z. B. :8445", s.Listen)
	}
	if s.PublicURL != "" && !publicRe.MatchString(s.PublicURL) {
		return fmt.Errorf("--url %q: erwartet wird z. B. https://patch.example.de", s.PublicURL)
	}
	for _, p := range []string{serverUnit, filepath.Join(serverData, "pk95patch.db")} {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("PK95 Patch ist hier schon installiert (%s)", p)
		}
	}
	// Checked before anything is changed: the helper refuses such directories.
	for _, dir := range []string{"/usr/local", "/usr/local/bin", "/opt", "/opt/pk95patch", serverAgent} {
		if err := onlyRoot(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w (chown root:root %s && chmod 755 %s)", err, dir, dir)
		}
	}
	ln, err := net.Listen("tcp", s.Listen)
	if err != nil {
		return fmt.Errorf("der Port ist nicht frei: %w", err)
	}
	ln.Close()

	fmt.Println("Programme laden und prüfen …")
	c := Client{Version: s.Version}
	m, err := c.Release(ctx, s.Version)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp("", "pk95patch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	server := ServerFile(runtime.GOOS, runtime.GOARCH)
	for _, name := range append(AgentFiles(), server) {
		if err := c.Download(ctx, m, name, filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	if err := m.Save(stage); err != nil {
		return err
	}

	fmt.Println("Dienst einrichten …")
	for dir, mode := range map[string]os.FileMode{"/opt/pk95patch": 0o755, serverAgent: 0o755, filepath.Dir(serverEnv): 0o755, filepath.Dir(serverExe): 0o755} {
		if err := os.MkdirAll(dir, mode); err != nil {
			return err
		}
	}
	put := func(name, target string) error {
		tmp := target + ".pk95new"
		os.Remove(tmp)
		if err := copyFile(filepath.Join(stage, name), tmp); err != nil {
			return err
		}
		return os.Rename(tmp, target)
	}
	for _, name := range append(AgentFiles(), ManifestFile, SigFile) {
		if err := put(name, filepath.Join(serverAgent, name)); err != nil {
			return err
		}
	}
	if err := put(server, serverExe); err != nil {
		return err
	}
	if _, err := user.Lookup("pk95patch"); err != nil {
		if out, err := exec.Command("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", serverData, "--shell", "/usr/sbin/nologin", "pk95patch").CombinedOutput(); err != nil {
			return fmt.Errorf("Benutzer pk95patch anlegen: %w %s", err, out)
		}
	}
	env := "# Einstellungen von PK95 Patch (alle Variablen: README). Danach: systemctl restart pk95patch\nPK95PATCH_LISTEN=" + s.Listen + "\n"
	if s.PublicURL != "" {
		env += "PK95PATCH_PUBLIC_URL=" + s.PublicURL + "\n"
	}
	if s.Proxy {
		env += "PK95PATCH_NO_TLS=1\n"
	}
	if _, err := os.Stat(serverEnv); errors.Is(err, os.ErrNotExist) { // keeps the settings of an earlier installation
		if err := os.WriteFile(serverEnv, []byte(env), 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(serverUnit, []byte(serviceUnit), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--now", "pk95patch.service"}} {
		if _, err := systemctl(args...); err != nil {
			return err
		}
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		var st started
		if readDir(serverData, startedFile, &st) == nil && st.Version == s.Version {
			break
		}
		if time.Now().After(end) {
			return errors.New("der Dienst startet nicht (journalctl -u pk95patch)")
		}
	}
	_, err = Helper{Version: s.Version, Service: "pk95patch.service", Exe: serverExe}.Setup()
	return err
}

// SetupCode is the code for the first login.
func (Server) SetupCode() string {
	b, _ := os.ReadFile(filepath.Join(serverData, "setup-code"))
	return strings.TrimSpace(string(b))
}

// The service may write only its data directory; ports below 1024 need the capability.
const serviceUnit = `[Unit]
Description=PK95 Patch
Documentation=https://github.com/PhilippKuhlmann/pk95patch
After=network-online.target
Wants=network-online.target

[Service]
User=pk95patch
Group=pk95patch
Environment=PK95PATCH_DATA_DIR=` + serverData + `
Environment=PK95PATCH_AGENT_DIR=` + serverAgent + `
EnvironmentFile=` + serverEnv + `
ExecStart=` + serverExe + `
Restart=always
RestartSec=5
StateDirectory=pk95patch
StateDirectoryMode=0700
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
`
