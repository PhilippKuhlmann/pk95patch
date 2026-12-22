// Command pk95patch-agent runs update jobs of PK95 Patch on a Linux or Windows host.
//
//	pk95patch-agent install --server URL --key KEY [--fingerprint SHA256] [--insecure]
//	pk95patch-agent uninstall
//	pk95patch-agent run        (systemd service; also usable in the foreground)
//	pk95patch-agent scan       (run a scan locally and print the parsed result)
//	pk95patch-agent check      (does the server answer and accept this client?)
//	pk95patch-agent version
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"pk95patch/internal/agent"
	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
)

var version = "dev"

func main() {
	agent.Version = version
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "install":
		err = install(os.Args[2:])
	case "uninstall":
		err = uninstall()
	case "run":
		err = run()
	case "scan":
		err = scan()
	case "check":
		err = check()
	case "version", "--version", "-v":
		fmt.Printf("pk95patch-agent %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `PK95 Patch Agent %s

Aufruf: pk95patch-agent <Befehl>

  install    anmelden und als Dienst einrichten (root bzw. Administrator)
             --server URL --key SCHLÜSSEL [--fingerprint SHA256] [--insecure]
  uninstall  Dienst und Konfiguration entfernen
  run        Agent ausführen (Dienstmodus)
  scan       eine Prüfung lokal ausführen und das Ergebnis anzeigen
  check      prüfen, ob der Server antwortet und den Client kennt
  version    Version anzeigen
`, version)
}

// installArgs are the flags of "install".
type installArgs struct {
	server, key, fingerprint string
	insecure, keepWU         bool
}

func parseInstall(args []string) (installArgs, error) {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	server := fs.String("server", "", "Server-URL, z. B. https://patch.example:8445")
	key := fs.String("key", "", "Anmeldeschlüssel aus der Weboberfläche (besser: Umgebungsvariable PK95PATCH_KEY – die Befehlszeile sehen alle Benutzer)")
	fingerprint := fs.String("fingerprint", "", "SHA-256-Fingerprint des Serverzertifikats (selbstsigniert)")
	insecure := fs.Bool("insecure", false, "Zertifikat nicht prüfen (nur zum Testen)")
	keepWU := fs.Bool("keep-windows-update", false, "Windows: Einstellungen von Windows Update nicht ändern")
	_ = fs.Parse(args)
	a := installArgs{server: strings.TrimRight(strings.TrimSpace(*server), "/"), key: strings.TrimSpace(*key), insecure: *insecure, keepWU: *keepWU}
	if a.key == "" {
		a.key = strings.TrimSpace(os.Getenv("PK95PATCH_KEY"))
	}
	if u, err := url.Parse(a.server); a.server == "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return a, errors.New("--server muss eine URL sein, z. B. https://patch.example:8445")
	}
	if !model.SecureServer(a.server) {
		return a, errors.New("--server muss mit https:// beginnen: ohne HTTPS könnte jemand im Netz dem Agent falsche Programme unterschieben")
	}
	if a.key == "" {
		return a, errors.New("--key fehlt (Anmeldeschlüssel aus der Weboberfläche, Seite „Agents“)")
	}
	fp, err := agent.NormalizeFingerprint(*fingerprint)
	a.fingerprint = fp
	return a, err
}

// currentToken: the token of an installation on this machine ("" = none).
func currentToken() string {
	cfg, err := agent.Load(agent.ConfigPath)
	if err != nil {
		return ""
	}
	return cfg.Token
}

func copySelf(target string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	if filepath.Clean(self) == target {
		return nil
	}
	src, err := os.Open(self)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := target + ".new"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, target)
}

// runLoop runs the agent until ctx ends; agent.ErrRestart: another program file is in place (a new
// version, or the previous one because the new one does not work).
func runLoop(ctx context.Context, log *slog.Logger) error {
	exe, err := agent.ProgramFile()
	if err != nil {
		return err
	}
	return agent.RunOnTrial(ctx, exe, log, func(ctx context.Context, polled func()) error { return poll(ctx, log, polled) })
}

func poll(ctx context.Context, log *slog.Logger, polled func()) error {
	for {
		cfg, err := agent.Load(agent.ConfigPath)
		if err == nil {
			a, aerr := agent.New(cfg, log)
			if aerr == nil {
				a.Polled = polled
				err := a.Run(ctx)
				if errors.Is(err, agent.ErrRestart) {
					log.Info("exiting for the new version")
				}
				return err
			}
			err = aerr
		}
		log.Error("agent cannot start, retrying in 1 minute", "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Minute):
		}
	}
}

// check is also what a new version on trial runs with the previous program file.
func check() error {
	cfg, err := agent.Load(agent.ConfigPath)
	if err != nil {
		return err
	}
	a, err := agent.New(cfg, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := a.Reach(ctx); err != nil {
		return fmt.Errorf("%s: %w", cfg.Server, err)
	}
	fmt.Printf("%s antwortet und kennt diesen Client.\n", cfg.Server)
	return nil
}

func scan() error {
	if err := needRoot(); err != nil {
		return err
	}
	script, err := hostscript.BuildFor(runtime.GOOS, model.JobScan, model.JobParams{})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	out, logText, exit, err := agent.RunScript(ctx, script, nil)
	if err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, logText)
	inv := hostscript.Parse(out)
	inv.Installed = nil // long; the count is enough here
	b, _ := json.MarshalIndent(inv, "", "  ")
	fmt.Println(string(b))
	fmt.Printf("Exit-Code %d\n", exit)
	return nil
}
