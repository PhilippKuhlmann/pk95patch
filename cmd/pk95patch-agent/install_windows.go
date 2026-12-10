//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"pk95patch/internal/agent"
)

// auKey: the Windows Update policy PK95 Patch sets – download, but do not install by itself
// (AUOptions 3), and never restart while someone is signed in.
const auKey = `SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU`

func needRoot() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("bitte in einer PowerShell als Administrator ausführen")
	}
	return nil
}

// logWriter: the service log (C:\ProgramData\PK95Patch\agent.log, restarted above 5 MB).
func logWriter() io.Writer {
	if fi, err := os.Stat(agent.LogPath); err == nil && fi.Size() > 5<<20 {
		_ = os.Rename(agent.LogPath, agent.LogPath+".1")
	}
	f, err := os.OpenFile(agent.LogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return os.Stderr
	}
	return f
}

// run: as a Windows service when the service manager started us, else in the foreground.
func run() error {
	if exe, err := os.Executable(); err == nil {
		agent.CleanupOld(exe)
	}
	isSvc, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	// before the log is opened: an unsafe directory is moved aside
	moved, err := agent.EnsureDataDir()
	if err != nil {
		return err
	}
	if isSvc {
		log := slog.New(slog.NewTextHandler(logWriter(), nil))
		if moved != "" {
			log.Warn("data directory did not belong to an administrator, moved aside", "to", moved)
		}
		return svc.Run(agent.ServiceName, &service{log: log})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := runLoop(ctx, slog.New(slog.NewTextHandler(os.Stderr, nil))); err != nil && !errors.Is(err, agent.ErrRestart) {
		return err
	}
	return nil
}

type service struct{ log *slog.Logger }

// Execute runs the agent; after a self-update it stops with exit code 1 so that the recovery
// actions start the new program file.
func (s *service) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runLoop(ctx, s.log) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(20 * time.Second):
				}
				return false, 0
			}
		case err := <-done:
			if err != nil {
				s.log.Info("service exits for a restart", "err", err)
				return false, 1
			}
			return false, 0
		}
	}
}

func install(args []string) error {
	ia, err := parseInstall(args)
	if err != nil {
		return err
	}
	if err := needRoot(); err != nil {
		return err
	}
	fmt.Printf("Anmeldung bei %s …\n", ia.server)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	reg, err := agent.Register(ctx, ia.server, ia.key, currentToken(), ia.fingerprint, ia.insecure)
	if err != nil {
		return fmt.Errorf("Anmeldung fehlgeschlagen: %w", err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("Dienstverwaltung: %w", err)
	}
	defer m.Disconnect()
	stopService(m)
	// only SYSTEM and administrators may read the configuration (token) and job scripts
	if moved, err := agent.EnsureDataDir(); err != nil {
		return err
	} else if moved != "" {
		fmt.Printf("Hinweis: %s gehörte keinem Administrator und liegt jetzt unter %s.\nEigene Skripte (hooks) von dort bitte prüfen und neu anlegen.\n", agent.DataDir, moved)
	}
	cfg := agent.Config{Server: ia.server, Token: reg.Token, HostID: reg.HostID, Fingerprint: ia.fingerprint, Insecure: ia.insecure}
	if err := agent.Save(agent.ConfigPath, cfg); err != nil {
		return fmt.Errorf("Konfiguration speichern: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(agent.BinaryPath), 0o755); err != nil {
		return err
	}
	if err := copySelf(agent.BinaryPath); err != nil {
		return fmt.Errorf("Programm nach %s kopieren: %w", agent.BinaryPath, err)
	}
	s, err := m.OpenService(agent.ServiceName)
	if err == nil {
		_ = s.Delete()
		s.Close()
		time.Sleep(2 * time.Second)
	}
	s, err = m.CreateService(agent.ServiceName, agent.BinaryPath, mgr.Config{DisplayName: "PK95 Patch Agent", StartType: mgr.StartAutomatic,
		Description: "Prüft und installiert Updates im Auftrag von PK95 Patch."}, "run")
	if err != nil {
		return fmt.Errorf("Dienst anlegen: %w", err)
	}
	defer s.Close()
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 10 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, 86400); err != nil {
		return fmt.Errorf("Wiederanlauf einstellen: %w", err)
	}
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return fmt.Errorf("Wiederanlauf einstellen: %w", err)
	}
	if !ia.keepWU {
		if err := setWindowsUpdate(); err != nil {
			fmt.Println("Hinweis: Windows-Update-Einstellung nicht gesetzt:", err)
		} else {
			fmt.Println("Windows Update lädt Updates nur noch herunter; installiert wird über PK95 Patch.")
		}
	}
	if err := s.Start(); err != nil {
		return fmt.Errorf("Dienst starten: %w", err)
	}
	fmt.Printf("\nPK95 Patch Agent %s ist installiert und läuft (Dienst %s).\n", version, agent.ServiceName)
	fmt.Printf("  Client-ID:     %s\n  Konfiguration: %s\n", reg.HostID, agent.ConfigPath)
	fmt.Println("Der Rechner erscheint gleich in der Weboberfläche; die erste Prüfung läuft sofort.")
	return nil
}

// setWindowsUpdate: download automatically, install only through PK95 Patch, no automatic
// restart while someone is signed in.
func setWindowsUpdate() error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, auKey, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range map[string]uint32{"NoAutoUpdate": 0, "AUOptions": 3, "NoAutoRebootWithLoggedOnUsers": 1} {
		if err := k.SetDWordValue(name, v); err != nil {
			return err
		}
	}
	return nil
}

func stopService(m *mgr.Mgr) {
	s, err := m.OpenService(agent.ServiceName)
	if err != nil {
		return
	}
	defer s.Close()
	if _, err := s.Control(svc.Stop); err != nil {
		return
	}
	for i := 0; i < 20; i++ {
		if q, err := s.Query(); err != nil || q.State == svc.Stopped {
			return
		}
		time.Sleep(time.Second)
	}
}

func uninstall() error {
	if err := needRoot(); err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	stopService(m)
	if s, err := m.OpenService(agent.ServiceName); err == nil {
		_ = s.Delete()
		s.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, auKey, registry.SET_VALUE|registry.WOW64_64KEY); err == nil {
		_ = k.DeleteValue("AUOptions")
		_ = k.DeleteValue("NoAutoRebootWithLoggedOnUsers")
		k.Close()
	}
	_ = os.RemoveAll(agent.DataDir)
	_ = os.Remove(agent.BinaryPath)
	_ = os.Remove(filepath.Dir(agent.BinaryPath))
	fmt.Println("PK95 Patch Agent ist entfernt (Windows Update installiert wieder selbst). Den Rechner in der Weboberfläche löschen, wenn er nicht mehr gebraucht wird.")
	return nil
}
