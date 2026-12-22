//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"pk95patch/internal/agent"
)

// run: systemd service (Restart=always starts the new program file after a self-update).
func run() error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runLoop(ctx, log); err != nil && !errors.Is(err, agent.ErrRestart) {
		return err
	}
	return nil
}

func needRoot() error {
	if os.Geteuid() != 0 {
		return errors.New("bitte als root ausführen (sudo pk95patch-agent …)")
	}
	return nil
}

func install(args []string) error {
	ia, err := parseInstall(args)
	if err != nil {
		return err
	}
	srv, fp, insecure := ia.server, ia.fingerprint, &ia.insecure
	if err := needRoot(); err != nil {
		return err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("systemd (systemctl) fehlt")
	}
	fmt.Printf("Anmeldung bei %s …\n", srv)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	reg, err := agent.Register(ctx, srv, ia.key, currentToken(), fp, *insecure)
	if err != nil {
		return fmt.Errorf("Anmeldung fehlgeschlagen: %w", err)
	}
	_ = exec.Command("systemctl", "stop", agent.ServiceName).Run()
	cfg := agent.Config{Server: srv, Token: reg.Token, HostID: reg.HostID, Fingerprint: fp, Insecure: *insecure}
	if err := agent.Save(agent.ConfigPath, cfg); err != nil {
		return fmt.Errorf("Konfiguration speichern: %w", err)
	}
	if err := copySelf(agent.BinaryPath); err != nil {
		return fmt.Errorf("Programm nach %s kopieren: %w", agent.BinaryPath, err)
	}
	agent.EndTrial(agent.BinaryPath)
	if err := os.WriteFile(agent.UnitPath, []byte(agent.Unit), 0o644); err != nil {
		return fmt.Errorf("systemd-Unit schreiben: %w", err)
	}
	for _, c := range [][]string{{"daemon-reload"}, {"enable", "--now", agent.ServiceName}, {"restart", agent.ServiceName}} {
		if out, err := exec.Command("systemctl", c...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %v: %s", strings.Join(c, " "), err, strings.TrimSpace(string(out)))
		}
	}
	fmt.Printf("\nPK95 Patch Agent %s ist installiert und läuft.\n", version)
	fmt.Printf("  Client-ID:     %s\n  Konfiguration: %s\n", reg.HostID, agent.ConfigPath)
	fmt.Println("Der Client erscheint gleich in der Weboberfläche; die erste Prüfung läuft sofort.")
	return nil
}

func uninstall() error {
	if err := needRoot(); err != nil {
		return err
	}
	_ = exec.Command("systemctl", "disable", "--now", agent.ServiceName).Run()
	_ = os.Remove(agent.UnitPath)
	_ = exec.Command("systemctl", "daemon-reload").Run()
	_ = os.Remove(agent.ConfigPath)
	_ = os.Remove(filepath.Dir(agent.ConfigPath))
	agent.EndTrial(agent.BinaryPath)
	_ = os.Remove(agent.BinaryPath)
	fmt.Println("PK95 Patch Agent ist entfernt. Den Client in der Weboberfläche löschen, wenn er nicht mehr gebraucht wird.")
	return nil
}
