// Package app wires store, core, API and web UI together and runs the HTTP(S) servers.
package app

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/api"
	"pk95patch/internal/core"
	"pk95patch/internal/fake"
	"pk95patch/internal/selfupdate"
	"pk95patch/internal/store"
	"pk95patch/web"
)

// Config is the runtime configuration (from the environment, see README).
type Config struct {
	Version      string
	Listen       string
	HTTPRedirect string
	DataDir      string
	AgentDir     string
	PublicURL    string
	Instance     string
	Demo         bool
	NoTLS        bool
	Registries   []string
	// TrustedProxies: the senders whose X-Forwarded-* headers count (empty: private addresses).
	TrustedProxies []netip.Prefix
	// PublicDemo (PK95_DEMO): the demo for everybody, see publicDemo.
	PublicDemo bool
}

// publicDemo is the configuration of the public demo: plain HTTP behind a proxy, sample names, and
// fresh data in dir. The settings of a real installation do not count.
func publicDemo(cfg Config, dir string) Config {
	return Config{Version: cfg.Version, Listen: cfg.Listen, AgentDir: cfg.AgentDir, TrustedProxies: cfg.TrustedProxies,
		DataDir: dir, PublicURL: "https://patch.muster.example", Instance: "Muster GmbH", Demo: true, NoTLS: true, PublicDemo: true}
}

// Run starts everything and blocks until ctx is done.
func Run(ctx context.Context, cfg Config) error {
	if cfg.PublicDemo {
		dir, err := os.MkdirTemp("", "pk95patch-demo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		cfg = publicDemo(cfg, dir)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "pk95patch.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	c, err := core.New(st, core.Options{Version: cfg.Version, DataDir: cfg.DataDir, PublicURL: cfg.PublicURL,
		Instance: cfg.Instance, Demo: cfg.Demo, Public: cfg.PublicDemo, Registries: cfg.Registries})
	if err != nil {
		return err
	}
	switch {
	case cfg.PublicDemo:
		if err := fake.SetupPublic(ctx, c); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
		if err := api.CreateDemoUser(st); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	case cfg.Demo:
		if err := fake.Setup(c); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}
	if err := ensureSetupCode(st, cfg.DataDir); err != nil {
		return err
	}
	opt := api.Options{Secure: !cfg.NoTLS, TrustedProxies: cfg.TrustedProxies}
	var tlsCfg *tls.Config
	if !cfg.NoTLS {
		cert, err := loadOrCreateCert(cfg.DataDir, publicHost(cfg.PublicURL))
		if err != nil {
			return fmt.Errorf("certificate: %w", err)
		}
		info := certInfo(cert)
		opt.Fingerprint, opt.PubKeyPin, opt.Pinned = info.fingerprint, info.pin, !info.trusted
		tlsCfg = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		log.Printf("certificate SHA-256 fingerprint %s (trusted by system CAs: %v)", info.fingerprint, info.trusted)
		if opt.CustomPinned = !info.trusted && !info.own; opt.CustomPinned {
			log.Printf("WARNING: this system does not trust the custom certificate (unknown CA, chain missing in cert.pem or expired): agents installed now pin exactly this certificate and lose contact when it is renewed. Add the CA to this system and to the clients, restart, then install agents")
		}
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	coreDone := make(chan struct{})
	go func() {
		defer close(coreDone)
		c.Run(runCtx)
	}()
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           api.New(c, agentdist.NewCatalog(cfg.AgentDir, cfg.Version), web.FS, opt),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute, // agent results of big upgrades
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return runCtx },
	}
	addr := cfg.Listen
	if addr == "" {
		addr = ":8445"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() {
		if cfg.NoTLS {
			errc <- srv.Serve(ln)
		} else {
			errc <- srv.ServeTLS(ln, "", "")
		}
	}()
	if err := selfupdate.ReportStarted(cfg.DataDir, cfg.Version); err != nil { // the update helper waits for it
		log.Printf("report start: %v", err)
	}
	if cfg.HTTPRedirect != "" && !cfg.NoTLS {
		redir := redirectServer(cfg)
		go func() {
			if err := redir.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("http redirect: %v", err)
			}
		}()
		defer redir.Close()
	}
	scheme := "https"
	if cfg.NoTLS {
		scheme = "http"
	}
	log.Printf("PK95 Patch %s listening on %s (%s, data: %s, demo: %v)", cfg.Version, cfg.Listen, scheme, cfg.DataDir, cfg.Demo)
	var runErr error
	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			runErr = err
		}
	}
	cancelRun() // ends agent long polls
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && runErr == nil {
		runErr = err
	}
	select {
	case <-coreDone:
	case <-time.After(15 * time.Second):
		log.Printf("core did not stop within 15 s")
	}
	return runErr
}

// redirectServer is the plain-HTTP port. It has short timeouts: nobody needs it for longer than one
// answer, and idle connections would use up the file descriptors of the application.
func redirectServer(cfg Config) *http.Server {
	return &http.Server{Addr: cfg.HTTPRedirect, Handler: redirectHandler(cfg.Listen), MaxHeaderBytes: 64 << 10,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second}
}

// redirectHandler sends every plain-HTTP request to HTTPS. It never serves the application
// itself: forwarded headers can come from anybody, and a password must not travel unencrypted
// (a reverse proxy talks to the HTTPS port).
func redirectHandler(listen string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
			host = "[" + host + "]"
		}
		_, port, _ := net.SplitHostPort(listen)
		target := "https://" + host
		if port != "" && port != "443" {
			target += ":" + port
		}
		http.Redirect(w, r, target+r.URL.RequestURI(), http.StatusMovedPermanently)
	})
}

// ensureSetupCode writes a one-time code while no account exists and logs it.
func ensureSetupCode(st *store.Store, dataDir string) error {
	path := api.SetupCodePath(dataDir)
	n, err := st.UserCount()
	if err != nil {
		return err
	}
	if n > 0 {
		_ = os.Remove(path)
		return nil
	}
	code := ""
	if b, err := os.ReadFile(path); err == nil {
		code = strings.TrimSpace(string(b))
	}
	if code == "" {
		const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
		buf := make([]byte, 8)
		for i := range buf {
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			buf[i] = alphabet[n.Int64()]
		}
		code = string(buf[:4]) + "-" + string(buf[4:])
		if err := os.WriteFile(path, []byte(code+"\n"), 0o600); err != nil {
			return err
		}
	}
	log.Printf("setup code: %s (also in %s)", code, path)
	return nil
}
