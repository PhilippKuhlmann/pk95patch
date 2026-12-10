package core_test

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
	"pk95patch/internal/store"
)

func TestServerUpdate(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	raw, _ := json.Marshal(selfupdate.Manifest{Product: "pk95patch", Version: "0.2.0", Released: 1, Notes: "Neu"})
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if strings.HasSuffix(r.URL.Path, ".sig") {
			_, _ = w.Write([]byte(selfupdate.Sign(key, raw)))
			return
		}
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	oldBase, oldKeys, oldState := selfupdate.Base, selfupdate.Keys, selfupdate.StateDir
	defer func() { selfupdate.Base, selfupdate.Keys, selfupdate.StateDir = oldBase, oldKeys, oldState }()
	selfupdate.Base, selfupdate.Keys, selfupdate.StateDir = srv.URL, base64.StdEncoding.EncodeToString(pub), t.TempDir()

	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "pk95patch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := core.New(st, core.Options{Version: "0.1.0", DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	events := func(title string) int {
		list, _ := st.Events(context.Background(), "", 0, 100)
		n := 0
		for _, e := range list {
			if strings.Contains(e.Title, title) {
				n++
			}
		}
		return n
	}
	c.UpdateTick(context.Background())
	c.UpdateTick(context.Background())
	if i := c.Update(); asked != 2 || !i.Available || i.Latest != "0.2.0" || i.CanInstall || i.Helper || events("0.2.0 ist verfügbar") != 1 {
		t.Fatalf("asked %d: %+v", asked, i)
	}
	if err := c.InstallUpdate("admin"); err == nil {
		t.Error("installed without the helper")
	}
	write := func(name string, v any) {
		b, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(selfupdate.StateDir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("helper.json", map[string]string{})

	// a running job holds the update back, a started update holds jobs back
	if _, err := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "m1", Hostname: "srv", Version: "1.0"}); err != nil {
		t.Fatal(err)
	}
	id := hostByName(t, c, "srv").ID
	if _, err := c.Enqueue(id, model.JobScan, model.JobParams{}, "admin"); err != nil {
		t.Fatal(err)
	}
	j, ok, err := st.ClaimJob(id, time.Now().Unix())
	if !ok || err != nil {
		t.Fatal(err)
	}
	if err := c.InstallUpdate("admin"); err == nil || !strings.Contains(err.Error(), "srv") {
		t.Errorf("with a running job: %v", err)
	}
	j.State = model.JobOK
	_ = st.FinishJob(j)
	if err := c.InstallUpdate("admin"); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := selfupdate.Requested(dir); !ok || v != "0.2.0" {
		t.Errorf("request %q", v)
	}
	if fi, err := os.Stat(filepath.Join(dir, "update", "before-update.db")); err != nil || fi.Size() == 0 || fi.Mode().Perm() != 0o600 {
		t.Errorf("copy of the database: %v", err)
	}
	if _, err := c.Enqueue(id, model.JobScan, model.JobParams{}, "admin"); err != core.ErrUpdating {
		t.Errorf("job during the update: %v", err)
	}
	if err := c.InstallUpdate("admin"); err == nil {
		t.Error("asked twice")
	}

	// the helper does not react; then it reports a failure – once
	_ = selfupdate.Request(dir, "0.2.0", time.Now().Add(-5*time.Minute))
	if i := c.Update(); i.Phase != "failed" || !i.CanInstall {
		t.Errorf("dead helper: %+v", i)
	}
	selfupdate.CancelRequest(dir)
	now := time.Now().Unix()
	write("status.json", selfupdate.Status{State: selfupdate.Failed, From: "0.1.0", Version: "0.2.0", Started: now, Finished: now, Error: "startet nicht.", Restored: true})
	c.UpdateTick(context.Background())
	c.UpdateTick(context.Background())
	if i := c.Update(); i.Phase != "failed" || !i.Restored || !i.CanInstall || events("fehlgeschlagen") != 1 {
		t.Errorf("failed: %+v, %d events", i, events("fehlgeschlagen"))
	}
	write("status.json", selfupdate.Status{State: selfupdate.Running, Version: "0.2.0", Started: now - 3600})
	if i := c.Update(); i.Phase != "failed" {
		t.Errorf("interrupted helper: %+v", i)
	}

	// "online" off or the switch off: nothing goes out by itself
	c.SetNow(func() time.Time { return time.Now().Add(24 * time.Hour) })
	s := c.Settings()
	s.Online = false
	_, _ = c.SaveSettings(s)
	asked = 0
	c.UpdateTick(context.Background())
	s.Online = true
	_, _ = c.SaveSettings(s)
	_ = c.SetUpdateAutoCheck(false)
	c.UpdateTick(context.Background())
	if asked != 0 {
		t.Errorf("asked %d times", asked)
	}
}
