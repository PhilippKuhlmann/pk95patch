// PK95 Patch: update management for Linux and Windows clients over an agent or SSH, with an
// overview of important software, known vulnerabilities and end-of-life dates.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"pk95patch/internal/api"
	"pk95patch/internal/app"
	"pk95patch/internal/selfupdate"
)

// version is set by the release build (-ldflags "-X main.version=…").
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		command(os.Args[1], os.Args[2:])
		return
	}
	cfg := app.Config{
		Version:      version,
		Listen:       env("PK95PATCH_LISTEN", ":8445"),
		HTTPRedirect: env("PK95PATCH_HTTP_REDIRECT", ""),
		DataDir:      env("PK95PATCH_DATA_DIR", "/data"),
		AgentDir:     env("PK95PATCH_AGENT_DIR", "/opt/pk95patch/agents"),
		PublicURL:    strings.TrimSpace(os.Getenv("PK95PATCH_PUBLIC_URL")),
		Instance:     strings.TrimSpace(os.Getenv("PK95PATCH_INSTANCE")),
		Demo:         envFlag("PK95PATCH_DEMO"),
		NoTLS:        envFlag("PK95PATCH_NO_TLS"),
		Registries:   strings.Split(os.Getenv("PK95PATCH_REGISTRIES"), ","),
		PublicDemo:   envFlag("PK95_DEMO"),
	}
	var err error
	if cfg.TrustedProxies, err = api.ParseProxies(os.Getenv("PK95_TRUSTED_PROXIES")); err != nil {
		log.Fatalf("PK95_TRUSTED_PROXIES: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}

const usage = `PK95 Patch %s

  pk95patch                          Server starten (Einstellungen über PK95PATCH_…, siehe README)
  pk95patch install                  als Dienst einrichten (als root, Linux mit systemd)
                  [--listen :8445] [--url https://patch.example.de] [--proxy]
  pk95patch version                  Version anzeigen
  pk95patch update-helper install    Updates per Klick einrichten (als root, einmalig)
                  [--service NAME] [--data ORDNER] [--agents ORDNER]
  pk95patch update-helper uninstall  wieder entfernen
`

// command runs a subcommand; anything unknown must not start a server by accident.
func command(name string, args []string) {
	switch {
	case name == "version" || name == "--version" || name == "-version" || name == "-v":
		fmt.Printf("pk95patch %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
	case name == "help" || name == "--help" || name == "-h":
		fmt.Printf(usage, version)
	case name == "install":
		if err := install(args); err != nil {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
			os.Exit(1)
		}
	case name == "update-helper" && len(args) > 0:
		if err := updateHelper(args[0], args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, usage, version)
		os.Exit(2)
	}
}

func install(args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	s := selfupdate.Server{Version: version}
	fs.StringVar(&s.Listen, "listen", ":8445", "Adresse und Port")
	fs.StringVar(&s.PublicURL, "url", "", "Adresse, unter der Browser und Agents den Server erreichen")
	fs.BoolVar(&s.Proxy, "proxy", false, "HTTP ohne TLS, hinter einem Reverse-Proxy")
	_ = fs.Parse(args)
	if os.Geteuid() != 0 {
		return errors.New("bitte als root ausführen")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := s.Install(ctx); err != nil {
		return err
	}
	addr := s.PublicURL
	if addr == "" {
		host, _ := os.Hostname()
		scheme := "https"
		if s.Proxy {
			scheme = "http"
		}
		addr = scheme + "://" + host + s.Listen[strings.LastIndex(s.Listen, ":"):]
	}
	fmt.Printf("\nPK95 Patch %s läuft.\n\n  Adresse:          %s\n  Einrichtungscode: %s\n\nEinstellungen: /etc/pk95patch/pk95patch.env\n", version, addr, s.SetupCode())
	return nil
}

func updateHelper(action string, args []string) error {
	fs := flag.NewFlagSet("update-helper "+action, flag.ExitOnError)
	service := fs.String("service", "pk95patch.service", "systemd-Dienst des Servers")
	data := fs.String("data", "", "Datenverzeichnis (sonst aus dem Dienst)")
	agents := fs.String("agents", "", "Ordner der Agent-Programme (sonst aus dem Dienst)")
	_ = fs.Parse(args)
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	h := selfupdate.Helper{Version: version, Service: *service, Exe: exe, DataDir: *data, AgentDir: *agents}
	if action != "run" && os.Geteuid() != 0 {
		return errors.New("bitte als root ausführen")
	}
	switch action {
	case "run": // by the unit
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return h.Run(ctx)
	case "install":
		if h, err = h.Setup(); err != nil {
			return err
		}
		fmt.Printf("Eingerichtet für %s (Daten %s, Agents %s).\nUpdates lassen sich jetzt unter Einstellungen → Aktualisierung installieren.\n", h.Service, h.DataDir, h.AgentDir)
		return nil
	case "uninstall":
		return selfupdate.Remove()
	}
	return fmt.Errorf("unbekannter Befehl %q", action)
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func envFlag(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
