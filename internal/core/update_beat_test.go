package core_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
	"pk95patch/internal/store"
)

// A helper that was killed must not hold all jobs back until its time limit.
func TestServerUpdateKilledHelper(t *testing.T) {
	releaseSource(t, "0.2.0")
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "pk95patch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := core.New(st, core.Options{Version: "0.1.0", DataDir: dir}) // the demo knows no updates
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "m1", Hostname: "srv", Version: "1.0"}); err != nil {
		t.Fatal(err)
	}
	id := hostByName(t, c, "srv").ID
	path := filepath.Join(selfupdate.StateDir, "status.json")
	b, _ := json.Marshal(selfupdate.Status{State: selfupdate.Running, Step: "restart", Version: "0.2.0", Started: time.Now().Unix(), Beats: true})
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Enqueue(id, model.JobScan, model.JobParams{}, "admin"); err != core.ErrUpdating {
		t.Errorf("while it runs: %v", err)
	}
	last := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(path, last, last); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Enqueue(id, model.JobScan, model.JobParams{}, "admin"); err != nil || c.Update().Phase != selfupdate.Failed {
		t.Errorf("killed: %v, phase %s", err, c.Update().Phase)
	}
}
