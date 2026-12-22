package selfupdate

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Files between server and helper. The data directory belongs to the server, StateDir to root:
// each side writes only its own, the helper reads the other one without following links out of it.
const (
	requestFile = "update/request.json" // data directory: install this version
	startedFile = "update/started.json" // data directory: the server runs and listens
	helperFile  = "helper.json"         // StateDir: the helper is set up
	statusFile  = "status.json"         // StateDir: the last update
	unfinished  = "unfinished"          // StateDir: exists while an update runs; starts a killed helper again
)

// States of an update.
const (
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

// MaxRun is the longest time an update takes (TimeoutStartSec of the unit).
const MaxRun = 30 * time.Minute

// The helper touches status.json every beatEvery; after beatLost without a touch it does not run
// any more (killed, power loss).
const (
	beatEvery = 10 * time.Second
	beatLost  = time.Minute
)

// requestAge: an older request is dropped, nobody waits for it any more.
const requestAge = 10 * time.Minute

type request struct {
	Version   string `json:"version"`
	Requested int64  `json:"requested"`
}

type started struct {
	Version string `json:"version"`
	PID     int    `json:"pid"`
}

// Status is what the helper reports about the last update.
type Status struct {
	State    string `json:"state"`
	Step     string `json:"step,omitempty"` // while it runs
	From     string `json:"from"`
	Version  string `json:"version"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished,omitempty"`
	Error    string `json:"error,omitempty"`
	// Restored: the new version did not start, the previous one is back.
	Restored bool `json:"restored,omitempty"`
	// Beats: this helper touches the file while it runs (older ones do not); Seen is the last touch.
	Beats bool      `json:"beats,omitempty"`
	Seen  time.Time `json:"-"`
}

// Interrupted reports that the update never ended: its helper does not run any more.
func (s Status) Interrupted(now time.Time) bool {
	switch {
	case s.State != Running:
		return false
	case s.Beats:
		return now.Sub(s.Seen).Abs() > beatLost
	}
	return now.Sub(time.Unix(s.Started, 0)) > MaxRun
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // what a helper killed by a power loss left behind must be readable
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readJSON reads a small regular file below root.
func readJSON(root *os.Root, name string, v any) error {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0) // a pipe must not block
	if err != nil {
		return err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func readDir(dir, name string, v any) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return readJSON(root, name, v)
}

// HelperReady reports whether the helper is set up on this machine.
func HelperReady() bool {
	_, err := os.Stat(filepath.Join(StateDir, helperFile))
	return err == nil
}

// LastStatus returns the last update of the helper.
func LastStatus() (Status, bool) {
	var s Status
	err := readDir(StateDir, statusFile, &s)
	if st, serr := os.Stat(filepath.Join(StateDir, statusFile)); serr == nil {
		s.Seen = st.ModTime()
	}
	return s, err == nil && s.State != ""
}

// Request asks the helper to install a version.
func Request(dataDir, version string, now time.Time) error {
	if err := os.MkdirAll(filepath.Join(dataDir, "update"), 0o700); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dataDir, requestFile), request{Version: version, Requested: now.Unix()})
}

// Requested returns the version asked for that the helper has not taken yet.
func Requested(dataDir string) (version string, at time.Time, ok bool) {
	var r request
	if readDir(dataDir, requestFile, &r) != nil {
		return "", time.Time{}, false
	}
	return r.Version, time.Unix(r.Requested, 0), true
}

// CancelRequest takes a request back.
func CancelRequest(dataDir string) { _ = os.Remove(filepath.Join(dataDir, requestFile)) }

// ReportStarted tells the helper that this version runs and listens.
func ReportStarted(dataDir, version string) error {
	if err := os.MkdirAll(filepath.Join(dataDir, "update"), 0o700); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dataDir, startedFile), started{Version: version, PID: os.Getpid()})
}
