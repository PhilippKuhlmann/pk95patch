package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// After a self-update the new version is on trial: the previous program file stays next to it until
// the new one has reached the server and kept running for a while. A version that crashes again and
// again, or cannot reach the server while the previous one can, is taken back. The code that decides
// runs in the new version, before anything else of it.

// trial is <program>.update.json next to the program file.
type trial struct {
	Version string `json:"version"` // on trial, or taken back
	From    string `json:"from"`    // the version before
	Starts  int    `json:"starts"`  // without a proper end
	// Back: when Version was taken back (unix), Reason why. Until the next try it is not installed.
	Back   int64  `json:"back,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// trialStarts: that many starts may end in a crash. A client that is shut down properly does not
// use them up.
const trialStarts = 3

// Replaced by tests. trialAlive: a version that reached the server and ran that long stays;
// trialPatience: how long it may fail to reach the server before the previous one is asked;
// trialAgain: a version taken back is tried again after that (a new release comes at once).
var (
	trialTick     = 5 * time.Second
	trialAlive    = time.Minute
	trialPatience = 30 * time.Minute
	trialAgain    = 24 * time.Hour
)

func trialPath(exe string) string { return strings.TrimSuffix(exe, ".exe") + ".update.json" }

// readTrial returns nil when there is none (or nothing readable).
func readTrial(exe string) *trial {
	b, err := os.ReadFile(trialPath(exe))
	if err != nil {
		return nil
	}
	var t trial
	if json.Unmarshal(b, &t) != nil || t.Version == "" {
		return nil
	}
	return &t
}

func (t *trial) save(exe string) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tmp := trialPath(exe) + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, trialPath(exe))
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// EndTrial forgets a trial and the previous version: the version in place stays (installed by
// hand, or proven).
func EndTrial(exe string) {
	_ = os.Remove(trialPath(exe))
	cleanupOld(exe)
}

// onTrial: this version has not proven itself yet.
func onTrial(exe string) bool {
	t := readTrial(exe)
	return t != nil && t.Version == Version && t.Back == 0
}

// ProgramFile is the path of the running program.
func ProgramFile() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

// goBack puts the previous version in place. The note is written first: if this ends halfway, the
// next start finishes it.
func (t *trial) goBack(exe, reason string) error {
	t.Back, t.Reason = time.Now().Unix(), reason
	if err := t.save(exe); err != nil {
		return err
	}
	return restoreExe(exe)
}

// beginTrial is called at every start. back: the previous version is in place again, the caller
// exits and the service manager starts it. A nil trial: nothing to prove.
func beginTrial(exe string, log *slog.Logger) (t *trial, back bool) {
	t = readTrial(exe)
	if t == nil || t.Version != Version {
		if t != nil && t.Back == 0 {
			_ = os.Remove(trialPath(exe)) // the swap never happened
		}
		cleanupOld(exe)
		return nil, false
	}
	if _, err := os.Stat(oldExeName(exe)); err != nil {
		_ = os.Remove(trialPath(exe)) // no way back (installed by hand meanwhile)
		return nil, false
	}
	if t.Back > 0 || t.Starts >= trialStarts {
		reason := t.Reason
		if reason == "" {
			reason = fmt.Sprintf("%d-mal nach dem Start abgestürzt", t.Starts)
		}
		err := t.goBack(exe, reason)
		if err == nil {
			log.Error("this version does not work here, going back", "version", Version, "to", t.From, "reason", reason)
			return nil, true
		}
		log.Error("going back failed, staying", "to", t.From, "err", err)
		return nil, false
	}
	t.Starts++
	if err := t.save(exe); err != nil {
		log.Warn("trial of the new version", "err", err)
	}
	return t, false
}

// watch decides about the version on trial. It returns true when the previous one is in place again.
func (t *trial) watch(ctx context.Context, exe string, polled *atomic.Bool, log *slog.Logger) bool {
	start := time.Now()
	asked := start
	tick := time.NewTicker(trialTick)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
		if polled.Load() {
			if time.Since(start) >= trialAlive {
				EndTrial(exe)
				log.Info("new version works", "version", t.Version, "before", t.From)
				return false
			}
			continue
		}
		if time.Since(asked) < trialPatience {
			continue
		}
		// no contact: only when the previous version has one, it is the fault of this one
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := exec.CommandContext(cctx, oldExeName(exe), "check").Run()
		cancel()
		if ctx.Err() != nil {
			return false
		}
		asked = time.Now()
		if err != nil {
			continue
		}
		if err := t.goBack(exe, "erreicht den Server nicht, die bisherige Version schon"); err != nil {
			log.Error("going back failed, staying", "to", t.From, "err", err)
			continue
		}
		log.Error("this version does not reach the server, going back", "version", t.Version, "to", t.From)
		return true
	}
}

// RunOnTrial runs the agent (run) and takes a new version back that does not work: then it returns
// ErrRestart. run calls polled after each successful contact with the server.
func RunOnTrial(ctx context.Context, exe string, log *slog.Logger, run func(ctx context.Context, polled func()) error) error {
	t, back := beginTrial(exe, log)
	if back {
		return ErrRestart
	}
	if t == nil {
		return run(ctx, func() {})
	}
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var ok atomic.Bool
	gone := make(chan bool, 1)
	go func() {
		b := t.watch(rctx, exe, &ok, log)
		if b {
			cancel()
		}
		gone <- b
	}()
	err := run(rctx, func() { ok.Store(true) })
	cancel()
	if <-gone {
		return ErrRestart
	}
	if ctx.Err() != nil && onTrial(exe) { // stopped properly: no crash
		t.Starts = 0
		if serr := t.save(exe); serr != nil {
			log.Warn("trial of the new version", "err", serr)
		}
	}
	return err
}

// Reach asks the server for nothing: nil when it answers and accepts the token.
func (a *Agent) Reach(ctx context.Context) error {
	err := a.poll.post(ctx, "/agent/v1/progress", map[string]int{"id": 0}, nil)
	var he *httpError
	if errors.As(err, &he) && he.code == http.StatusNotFound { // there is no job 0
		return nil
	}
	return err
}
