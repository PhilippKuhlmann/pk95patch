package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Helper installs one release (root, started by the path unit).
type Helper struct {
	Version  string // of this program = installed version
	Service  string // systemd service of the server
	Exe      string // its program
	DataDir  string
	AgentDir string

	// StartTimeout: until then the new version has to listen; StableFor: and then keep running.
	StartTimeout, StableFor time.Duration

	client Client
	status Status
}

func systemctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", args...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return s, fmt.Errorf("systemctl %s: %w %s", args[0], err, s)
	}
	return s, nil
}

// Run takes the request and installs the version. The result goes to status.json.
func (h *Helper) Run(ctx context.Context) error {
	if h.StartTimeout == 0 {
		h.StartTimeout, h.StableFor = 90*time.Second, 10*time.Second
	}
	data, err := os.OpenRoot(h.DataDir)
	if err != nil {
		return err
	}
	defer data.Close()
	var r request
	err = readJSON(data, requestFile, &r)
	if rerr := data.Remove(requestFile); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return rerr // it would start the helper again and again
	}
	// taken back before anything else for the same reason: a killed update gets one new start by itself
	if merr := os.Remove(filepath.Join(StateDir, unfinished)); merr != nil && !errors.Is(merr, os.ErrNotExist) {
		return merr
	}
	if s, ok := LastStatus(); ok && s.State == Running {
		if rerr := h.resume(ctx, data, s); rerr != nil {
			return rerr // the version has changed under this program: a request has to come again
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	if age := time.Since(time.Unix(r.Requested, 0)); age > requestAge || age < -requestAge || !ValidVersion(r.Version) {
		return fmt.Errorf("request for %q dropped (age %s)", r.Version, age.Round(time.Second))
	}
	h.client = Client{Version: h.Version}
	h.status = Status{State: Running, From: h.Version, Version: r.Version, Started: time.Now().Unix(), Beats: true}
	stop := beat()
	err = h.install(ctx, data, r.Version)
	stop()
	h.finish(err)
	return err
}

// beat shows the server that the helper is alive until the returned function is called.
func beat() (stop func()) {
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		t := time.NewTicker(beatEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-t.C:
				_ = os.Chtimes(filepath.Join(StateDir, statusFile), now, now)
			}
		}
	}()
	return func() { close(done); <-ended }
}

// finish writes the result.
func (h *Helper) finish(err error) {
	h.status.State, h.status.Step, h.status.Finished = Done, "", time.Now().Unix()
	if err != nil {
		h.status.State, h.status.Error = Failed, err.Error()
	}
	if werr := writeJSON(filepath.Join(StateDir, statusFile), h.status); werr != nil {
		log.Printf("status: %v", werr)
	}
	_ = os.Remove(filepath.Join(StateDir, unfinished))
}

// resume ends an update whose helper was killed (power loss, time limit). Before the step "restart"
// nothing was changed. After it, the new version stays when all files are in place and it runs;
// otherwise the previous one comes back. An error means that the installation was touched.
func (h *Helper) resume(ctx context.Context, data *os.Root, s Status) error {
	if err := onlyRoot(h.Exe, filepath.Dir(h.Exe), h.AgentDir, StateDir); err != nil {
		return err
	}
	log.Printf("update %s → %s was interrupted (%s)", s.From, s.Version, s.Step)
	h.status = s
	h.status.Beats = true
	files := h.files()
	err := errors.New("das Update wurde unterbrochen")
	var touched error
	// any other version was installed by hand since: it stays
	if s.Step == stepRestart && (h.Version == s.From || h.Version == s.Version) {
		if werr := h.step(stepRestart); werr != nil { // the server waits while this runs
			return werr
		}
		stop := beat()
		whole := h.Version == s.Version // the server program is swapped last
		for _, f := range files {
			if _, serr := os.Lstat(f.fresh()); serr == nil {
				whole = false
			}
		}
		if whole {
			err = h.startAndWait(ctx, data, s.Version)
		}
		if err != nil {
			err = h.takeBack(ctx, data, files, err)
			touched = err
		}
		stop()
	}
	for _, f := range files {
		os.Remove(f.fresh())
		os.Remove(f.old())
	}
	os.RemoveAll(filepath.Join(StateDir, "staging"))
	h.finish(err)
	return touched
}

func (h *Helper) step(s string) error {
	log.Printf("update %s → %s: %s", h.Version, h.status.Version, s)
	h.status.Step = s
	return writeJSON(filepath.Join(StateDir, statusFile), h.status)
}

// swap is one file to replace: staged (new) → target, previous copy for the way back.
type swap struct{ staged, target, previous string }

func (f swap) fresh() string { return f.target + ".pk95new" } // the new file next to its target
func (f swap) old() string   { return f.target + ".pk95old" } // the previous one on its way back

// stepRestart: from here on the files change; the copies of the previous version are complete.
const stepRestart = "restart"

// files lists what an update swaps, the server program last. The agents check the release
// themselves: its signed description goes next to their files.
func (h *Helper) files() []swap {
	stage, prev, server := filepath.Join(StateDir, "staging"), filepath.Join(StateDir, "previous"), ServerFile(runtime.GOOS, runtime.GOARCH)
	files := []swap{}
	for _, name := range append(AgentFiles(), ManifestFile, SigFile) {
		files = append(files, swap{filepath.Join(stage, name), filepath.Join(h.AgentDir, name), filepath.Join(prev, name)})
	}
	return append(files, swap{filepath.Join(stage, server), h.Exe, filepath.Join(prev, "pk95patch")})
}

func (h *Helper) install(ctx context.Context, data *os.Root, version string) error {
	if !Newer(version, h.Version) {
		return fmt.Errorf("installiert ist %s, die Version %s ist nicht neuer", h.Version, version)
	}
	if err := onlyRoot(h.Exe, filepath.Dir(h.Exe), h.AgentDir, StateDir); err != nil {
		return err
	}
	if err := h.step("download"); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(StateDir, unfinished), nil, 0o644); err != nil {
		return err
	}
	m, err := h.client.Release(ctx, version)
	if err != nil {
		return err
	}
	stage, prev := filepath.Join(StateDir, "staging"), filepath.Join(StateDir, "previous")
	for _, d := range []string{stage, prev} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
		if err := os.Mkdir(d, 0o700); err != nil {
			return err
		}
	}
	defer os.RemoveAll(stage)
	server := ServerFile(runtime.GOOS, runtime.GOARCH)
	files := h.files()
	for _, name := range append(AgentFiles(), server) {
		if err := h.client.Download(ctx, m, name, filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	if err := m.Save(stage); err != nil {
		return err
	}
	if err := h.step("verify"); err != nil {
		return err
	}
	tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	out, err := exec.CommandContext(tctx, filepath.Join(stage, server), "version").Output()
	cancel()
	if f := strings.Fields(string(out)); err != nil || len(f) < 2 || f[0] != product || f[1] != version {
		return fmt.Errorf("das neue Programm startet auf diesem System nicht (Probelauf: %.80q)", out)
	}
	// Everything that can fail for lack of space happens before the server stops.
	defer func() {
		for _, f := range files {
			os.Remove(f.fresh())
		}
	}()
	for _, f := range files {
		if err := copyFile(f.target, f.previous); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("bisherige Version sichern: %w", err)
		}
		os.Remove(f.fresh())
		if err := copyFile(f.staged, f.fresh()); err != nil {
			return fmt.Errorf("neue Version ablegen: %w", err)
		}
	}
	if d, err := os.Open(prev); err == nil { // the names too must survive a power loss
		_ = d.Sync()
		d.Close()
	}
	if err := h.step(stepRestart); err != nil {
		return err
	}
	if _, err := systemctl("stop", h.Service); err != nil {
		_, _ = systemctl("start", h.Service)
		return err
	}
	err = nil
	for _, f := range files {
		if err = os.Rename(f.fresh(), f.target); err != nil {
			break
		}
	}
	if err == nil {
		err = h.startAndWait(ctx, data, version)
	}
	if err == nil {
		return nil
	}
	return h.takeBack(ctx, data, files, err)
}

// takeBack puts the previous version back after the failure err, which it returns.
func (h *Helper) takeBack(ctx context.Context, data *os.Root, files []swap, err error) error {
	log.Printf("update failed, restoring %s: %v", h.status.From, err)
	// a file without a copy was not there before – but the server program always was
	if _, serr := os.Lstat(files[len(files)-1].previous); serr != nil {
		_, _ = systemctl("start", h.Service)
		return fmt.Errorf("%w; die Kopie der bisherigen Version fehlt", err)
	}
	_, _ = systemctl("stop", h.Service)
	if rerr := restore(files); rerr != nil {
		_, _ = systemctl("start", h.Service)
		return fmt.Errorf("%w; die bisherige Version ließ sich nicht zurückholen: %v", err, rerr)
	}
	_, _ = systemctl("reset-failed", h.Service) // the start limit of the broken version
	if serr := h.startAndWait(context.WithoutCancel(ctx), data, ""); serr != nil {
		return fmt.Errorf("%w; auch die zurückgeholte Version %s startet nicht: %v", err, h.status.From, serr)
	}
	h.status.Restored = true
	return err
}

// startAndWait starts the service and waits until this very process listens and stays. Version ""
// = the previous one: versions before the self-update do not report, then running is enough.
func (h *Helper) startAndWait(ctx context.Context, data *os.Root, version string) error {
	if _, err := systemctl("start", h.Service); err != nil {
		return err
	}
	var since time.Time
	last := 0
	for end := time.Now().Add(h.StartTimeout); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(250 * time.Millisecond) {
		out, _ := systemctl("show", "--property=MainPID", "--value", h.Service)
		pid, _ := strconv.Atoi(out)
		var s started
		up := pid > 0 && (version == "" || readJSON(data, startedFile, &s) == nil && s.Version == version && s.PID == pid)
		switch {
		case !up:
			last = 0
		case pid != last:
			last, since = pid, time.Now()
		case time.Since(since) >= h.StableFor:
			return nil
		}
	}
	return errors.New("die neue Version ist nicht richtig gestartet")
}

func restore(files []swap) error {
	for _, f := range files {
		tmp := f.old()
		os.Remove(tmp)
		err := copyFile(f.previous, tmp)
		if errors.Is(err, os.ErrNotExist) { // was not there before
			os.Remove(f.target)
			continue
		}
		if err == nil {
			err = os.Rename(tmp, f.target)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Chmod(0o755) // whatever the umask
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(to)
	}
	return err
}
