// Package agent is the runtime of pk95patch-agent: it polls the PK95 Patch server over HTTPS
// for jobs (scan, upgrade, reboot), runs the embedded host scripts and sends the results back.
// The agent only runs the scripts built into its own binary; the server sends a job kind and
// validated parameters, never shell code.
package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/hostscript"
	"pk95patch/internal/livelog"
	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
)

// Version of the agent (set by cmd/pk95patch-agent from -ldflags).
var Version = "dev"

// ServiceName is the systemd unit / Windows service of the agent (paths: paths_*.go).
const ServiceName = "pk95patch-agent"

// Config is the agent configuration file (JSON, mode 0600: it holds the token).
type Config struct {
	Server      string `json:"server"`
	Token       string `json:"token"`
	HostID      string `json:"host_id"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Insecure    bool   `json:"insecure,omitempty"`
}

// Load reads the config file.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if c.Server == "" || c.Token == "" {
		return c, fmt.Errorf("%s: server oder token fehlt – Agent mit „pk95patch-agent install“ neu registrieren", path)
	}
	return c, nil
}

// Save writes the config atomically with mode 0600 in a 0700 directory.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NormalizeFingerprint turns "AB:CD:…" or "abcd…" into 64 lower-case hex characters.
func NormalizeFingerprint(fp string) (string, error) {
	s := strings.ToLower(strings.NewReplacer(":", "", " ", "", "-", "").Replace(strings.TrimSpace(fp)))
	if s == "" {
		return "", nil
	}
	if len(s) != 64 {
		return "", fmt.Errorf("Fingerprint muss ein SHA-256-Wert sein (64 Hex-Zeichen), nicht %d", len(s))
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", errors.New("Fingerprint enthält ungültige Zeichen")
	}
	return s, nil
}

// HTTPClient builds the client: certificate pinning with a fingerprint, no verification with
// insecure, otherwise the system CAs.
func HTTPClient(fingerprint string, insecure bool, timeout time.Duration) (*http.Client, error) {
	fp, err := NormalizeFingerprint(fingerprint)
	if err != nil {
		return nil, err
	}
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	switch {
	case fp != "":
		want, _ := hex.DecodeString(fp)
		tc.InsecureSkipVerify = true // the pinned leaf is the trust anchor
		tc.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("Server sendet kein Zertifikat")
			}
			got := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], want) != 1 {
				return fmt.Errorf("Zertifikat des Servers passt nicht zum hinterlegten Fingerprint (ist %s)", hex.EncodeToString(got[:]))
			}
			return nil
		}
	case insecure:
		tc.InsecureSkipVerify = true
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tc,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          2,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return errors.New("Weiterleitung abgelehnt")
		}
		return nil
	}}, nil
}

// trusted: is the connection to the server protected (HTTPS with a verified certificate)?
// Otherwise anybody on the network could deliver a program file. Plain HTTP to localhost does not
// count either: any local user can listen on a port while the server is away.
func (c Config) trusted() bool {
	return strings.HasPrefix(c.Server, "https://") && model.SecureServer(c.Server) && (!c.Insecure || c.Fingerprint != "")
}

// ErrUnauthorized: the server rejected the token or key.
var ErrUnauthorized = errors.New("vom Server abgelehnt (HTTP 401)")

// Client talks to the server.
type Client struct {
	Server string
	Token  string
	HTTP   *http.Client
}

// httpError: the server answered with an error.
type httpError struct {
	code int
	msg  string
}

func (e *httpError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.code, e.msg) }

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Server, "/")+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pk95patch-agent/"+Version)
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return &httpError{resp.StatusCode, e.Error}
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// hostHash: a stable id from the host name when the system has none.
func hostHash() string {
	h, _ := os.Hostname()
	sum := sha256.Sum256([]byte(strings.ToLower(h)))
	return hex.EncodeToString(sum[:16])
}

// Register enrolls this host with the enrollment key. token is the current token of a host that
// is registered already ("" = none): the server gives it new access only with this proof.
func Register(ctx context.Context, server, key, token, fingerprint string, insecure bool) (model.AgentRegistered, error) {
	hc, err := HTTPClient(fingerprint, insecure, 45*time.Second)
	if err != nil {
		return model.AgentRegistered{}, err
	}
	c := &Client{Server: server, HTTP: hc}
	host, _ := os.Hostname()
	var res model.AgentRegistered
	err = c.post(ctx, "/agent/v1/register", model.AgentRegister{Key: key, AgentID: MachineID(), Hostname: host, Version: Version, Token: token}, &res)
	if errors.Is(err, ErrUnauthorized) {
		return res, errors.New("Anmeldeschlüssel wurde abgelehnt")
	}
	if err == nil && (res.Token == "" || res.HostID == "") {
		err = errors.New("Server hat keinen Token geliefert")
	}
	return res, err
}

// Agent is the polling loop.
type Agent struct {
	Cfg  Config
	Log  *slog.Logger
	poll *Client
	send *Client
	// Exec runs a script (tests replace it).
	// live (may be nil) also receives the log while the script runs.
	Exec func(ctx context.Context, script string, live io.Writer) (stdout, stderr string, exit int, err error)
	// Exe is the program file a self-update replaces (default: the running executable).
	Exe string
	// Polled is called after each successful poll (nil = nobody wants to know).
	Polled func()

	updateErr    string               // reported with the next poll
	updateFailed map[string]time.Time // version → not before (an hour after a failure, a day after it was taken back)
}

// ErrRestart: the agent replaced its program file; the caller exits and systemd starts the
// new version.
var ErrRestart = errors.New("neue Version installiert, Neustart")

// maxAgentSize bounds the download of a new agent build.
const maxAgentSize = 100 << 20

// New prepares an agent from its config.
func New(cfg Config, log *slog.Logger) (*Agent, error) {
	pc, err := HTTPClient(cfg.Fingerprint, cfg.Insecure, 60*time.Second)
	if err != nil {
		return nil, err
	}
	sc, err := HTTPClient(cfg.Fingerprint, cfg.Insecure, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	return &Agent{Cfg: cfg, Log: log, poll: &Client{Server: cfg.Server, Token: cfg.Token, HTTP: pc},
		send: &Client{Server: cfg.Server, Token: cfg.Token, HTTP: sc}, Exec: RunScript}, nil
}

// Run polls until ctx is done.
func (a *Agent) Run(ctx context.Context) error {
	host, _ := os.Hostname()
	backoff := 5 * time.Second
	a.Log.Info("agent started", "server", a.Cfg.Server, "version", Version)
	a.takenBack()
	for ctx.Err() == nil {
		var job model.AgentJob
		req := model.AgentPoll{Version: Version, Hostname: host, OS: runtime.GOOS, Arch: runtime.GOARCH, UpdateError: a.updateErr}
		err := a.poll.post(ctx, "/agent/v1/poll", req, &job)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			wait := backoff
			if errors.Is(err, ErrUnauthorized) {
				wait = 5 * time.Minute
				a.Log.Error("token rejected – host deleted on the server? Re-install with a new command", "err", err)
			} else {
				a.Log.Warn("poll failed", "err", err, "retry", wait)
				backoff = min(backoff*2, 2*time.Minute)
			}
			sleep(ctx, wait)
			continue
		}
		backoff = 5 * time.Second
		if a.Polled != nil {
			a.Polled()
		}
		if job.ID != 0 {
			a.handle(ctx, job) // jobs first; the update follows when the agent is idle
			continue
		}
		if job.Update != nil && a.mayUpdate(job.Update.Version) {
			if err := a.SelfUpdate(ctx, *job.Update); err != nil {
				a.Log.Error("self-update failed", "version", job.Update.Version, "err", err)
				a.updateErr = "Version " + job.Update.Version + ": " + err.Error()
				a.updateFailed[job.Update.Version] = time.Now().Add(time.Hour)
				continue
			}
			a.Log.Info("self-update installed, restarting", "version", job.Update.Version)
			return ErrRestart
		}
		if job.Update != nil {
			sleep(ctx, 25*time.Second) // update pending but on hold: do not poll in a tight loop
		}
	}
	return nil
}

// takenBack: a version that did not work here (trial.go) is reported to the server and rests.
func (a *Agent) takenBack() {
	exe, err := a.exe()
	if err != nil {
		return
	}
	if t := readTrial(exe); t != nil && t.Version != Version && time.Since(time.Unix(t.Back, 0)) < trialAgain {
		a.updateErr = "Version " + t.Version + ": " + t.Reason + ". Der Agent ist wieder auf Version " + Version + "."
		a.updateFailed = map[string]time.Time{t.Version: time.Unix(t.Back, 0).Add(trialAgain)}
	}
}

// mayUpdate: not while this version is on trial (its way back would be lost), and not again soon
// after a failure.
func (a *Agent) mayUpdate(version string) bool {
	if a.updateFailed == nil {
		a.updateFailed = map[string]time.Time{}
	}
	if exe, err := a.exe(); err == nil && onTrial(exe) {
		return false
	}
	return time.Now().After(a.updateFailed[version])
}

// exe is the program file a self-update replaces.
func (a *Agent) exe() (string, error) {
	if a.Exe != "" {
		return a.Exe, nil
	}
	return ProgramFile()
}

// signedSum checks the signature of the release with the key built into this agent and returns the
// SHA-256 of the build for this platform. The server only passes the release on: whoever controls
// it can at most offer a genuine, newer one.
func signedSum(u model.AgentUpdate) (string, error) {
	if len(u.Manifest) == 0 || len(u.Signature) == 0 {
		return "", errors.New("die Agent-Dateien auf dem Server haben keine Signatur – sie gehören nicht zu einer veröffentlichten Version von PK95 Patch")
	}
	m, err := selfupdate.Open(u.Manifest, u.Signature)
	if err != nil {
		return "", err
	}
	if m.Version != u.Version {
		return "", fmt.Errorf("angeboten ist die Version %.40q, signiert %s", u.Version, m.Version)
	}
	if !selfupdate.Newer(m.Version, Version) {
		return "", fmt.Errorf("installiert ist %s, die Version %s ist nicht neuer", Version, m.Version)
	}
	name := agentdist.FileName(runtime.GOOS, runtime.GOARCH)
	f, ok := m.Files[name]
	if !ok {
		return "", fmt.Errorf("die Version %s enthält die Datei %s nicht", m.Version, name)
	}
	return f.SHA256, nil
}

// SelfUpdate downloads the offered build from the server, checks it against the signed release and
// replaces the program file atomically (a running process keeps its old file).
func (a *Agent) SelfUpdate(ctx context.Context, u model.AgentUpdate) error {
	if !a.Cfg.trusted() {
		return errors.New("keine geschützte Verbindung zum Server (HTTPS mit geprüftem Zertifikat) – Agent mit dem Befehl aus der Weboberfläche neu installieren")
	}
	if !strings.HasPrefix(u.Path, "/agent/download/") || strings.Contains(u.Path, "..") {
		return fmt.Errorf("ungültiger Download-Pfad %q", u.Path)
	}
	want, err := signedSum(u)
	if err != nil {
		return err
	}
	exe, err := a.exe()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.Cfg.Server, "/")+u.Path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "pk95patch-agent/"+Version)
	req.Header.Set("Authorization", "Bearer "+a.Cfg.Token)
	// same TLS settings (pinning) as the polls, but no overall timeout: the file is several MB
	dl := *a.send.HTTP
	dl.Timeout = 0
	resp, err := dl.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Download: HTTP %d", resp.StatusCode)
	}
	tmp := newExeName(exe)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxAgentSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxAgentSize {
		err = errors.New("Datei zu groß")
	}
	if err == nil {
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			err = fmt.Errorf("Prüfsumme stimmt nicht (erwartet %s, erhalten %s)", want[:12]+"…", got[:12]+"…")
		}
	}
	if err == nil {
		// the new build must at least start
		out, verr := exec.CommandContext(ctx, tmp, "version").CombinedOutput()
		f := strings.Fields(string(out))
		i := slices.Index(f, "pk95patch-agent") + 1
		switch {
		case verr != nil || i == 0 || i == len(f):
			err = fmt.Errorf("neue Version startet nicht: %v %s", verr, strings.TrimSpace(string(out)))
		case f[i] != u.Version:
			// the server would offer it again and again, with a restart every time
			err = fmt.Errorf("die Agent-Datei auf dem Server hat die Version %.40q statt %q – Agent-Dateien des Servers erneuern", f[i], u.Version)
		}
	}
	if err == nil {
		err = (&trial{Version: u.Version, From: Version}).save(exe)
	}
	if err == nil {
		if err = replaceExe(tmp, exe); err != nil {
			_ = os.Remove(trialPath(exe))
		}
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	a.updateErr = ""
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// handle runs one job and reports its result (retrying for up to 30 minutes).
func (a *Agent) handle(ctx context.Context, job model.AgentJob) {
	res := model.AgentResult{ID: job.ID}
	script, err := hostscript.BuildFor(runtime.GOOS, job.Kind, job.Params)
	if err != nil {
		res.Exit, res.Error = -1, "Agent lehnt den Auftrag ab: "+err.Error()
	} else {
		timeout := time.Duration(job.Timeout) * time.Second
		if timeout <= 0 || timeout > 4*time.Hour {
			timeout = time.Duration(hostscript.Timeout(job.Kind)) * time.Second
		}
		a.Log.Info("job started", "id", job.ID, "kind", job.Kind)
		jctx, cancel := context.WithTimeout(context.Background(), timeout) // a stopping agent still finishes the job
		live := &livelog.Buf{}
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() { defer close(done); a.progress(job.ID, live, time.Now().Add(timeout), stop) }()
		res.Output, res.Log, res.Exit, err = a.Exec(jctx, script, live)
		close(stop)
		<-done
		cancel()
		if err != nil {
			res.Error = err.Error()
		}
		a.Log.Info("job finished", "id", job.ID, "exit", res.Exit)
	}
	deadline := time.Now().Add(30 * time.Minute)
	wait := 5 * time.Second
	for {
		err := a.send.post(context.Background(), "/agent/v1/result", res, nil)
		if err == nil || errors.Is(err, ErrUnauthorized) || time.Now().After(deadline) {
			if err != nil {
				a.Log.Error("result not delivered", "id", job.ID, "err", err)
			}
			return
		}
		a.Log.Warn("sending result failed", "id", job.ID, "err", err)
		sleep(ctx, wait)
		if ctx.Err() != nil {
			return
		}
		wait = min(wait*2, time.Minute)
	}
}

// progressEvery: how often the log of a running job goes to the server.
var progressEvery = 4 * time.Second

// overdueEvery: how often the server hears that a job goes on after its time limit.
var overdueEvery = time.Minute

// progress posts the log of a running job until stop is closed (best effort: errors and
// servers without the endpoint are ignored). After the time limit it also says that the job goes
// on, whether there is a new log or not.
func (a *Agent) progress(id int64, live *livelog.Buf, limit time.Time, stop <-chan struct{}) {
	t := time.NewTicker(progressEvery)
	defer t.Stop()
	var sent int64
	var said time.Time
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		log, total := live.Tail(64 << 10)
		overdue := time.Now().After(limit)
		if total == sent && (!overdue || time.Since(said) < overdueEvery) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.send.post(ctx, "/agent/v1/progress", model.AgentProgress{ID: id, Log: log, Overdue: overdue}, nil); err == nil {
			sent, said = total, time.Now()
		}
		cancel()
	}
}

// capped keeps at most n bytes.
type capped struct {
	buf bytes.Buffer
	n   int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.n - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// RunScript runs a script with /bin/sh -s in its own process group. ctx is its time limit: a running
// package manager is never cut off, so it may return much later.
func RunScript(ctx context.Context, script string, live io.Writer) (string, string, int, error) {
	cmd, cleanup, err := scriptCommand(ctx, script)
	if err != nil {
		return "", "", -1, err
	}
	defer cleanup()
	out, errOut := &capped{n: 32 << 20}, &capped{n: 2 << 20}
	cmd.Stdout, cmd.Stderr = out, errOut
	if live != nil {
		cmd.Stderr = io.MultiWriter(errOut, live)
	}
	cmd.WaitDelay = 10 * time.Second
	err = cmd.Run()
	exit := 0
	var ee *exec.ExitError
	switch {
	case err == nil:
	case ctx.Err() != nil && (!errors.As(err, &ee) || stopped(ee)):
		return out.buf.String(), errOut.buf.String(), -1, errors.New("Zeitlimit überschritten")
	case errors.As(err, &ee): // also of a script that finished after the limit (stopScript)
		exit, err = ee.ExitCode(), nil
	}
	return out.buf.String(), errOut.buf.String(), exit, err
}

// Unit is the systemd unit of the agent.
const Unit = `[Unit]
Description=PK95 Patch Agent
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/pk95patch-agent run
Restart=always
RestartSec=10
# package managers need full root; the agent only runs its built-in scripts
KillMode=process

[Install]
WantedBy=multi-user.target
`
