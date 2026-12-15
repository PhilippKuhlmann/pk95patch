package fake

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
	"pk95patch/internal/store"
)

func publicCore(t *testing.T) *core.Core {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c, err := core.New(st, core.Options{Version: "0.0.1", DataDir: t.TempDir(), Demo: true, Public: true, Instance: "Muster GmbH"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type refuse struct{ n *atomic.Int32 }

func (r refuse) RoundTrip(q *http.Request) (*http.Response, error) {
	r.n.Add(1)
	return nil, &net.OpError{Op: "dial", Err: net.UnknownNetworkError(q.URL.Host)}
}

// Nothing leaves the public demo: not while it fills, not from the scheduler, the notifications or
// the look for updates – even with channels that would work.
func TestPublicDemoStaysInside(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var calls atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			calls.Add(1)
			conn.Close()
		}
	}()
	old, base := http.DefaultTransport, selfupdate.Base
	http.DefaultTransport, selfupdate.Base = refuse{&calls}, "http://"+ln.Addr().String()
	defer func() { http.DefaultTransport, selfupdate.Base = old, base }()

	c := publicCore(t)
	if err := SetupPublic(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	for _, hc := range []*http.Client{c.OSV.HTTP, c.EOL.HTTP} {
		if _, ok := hc.Transport.(*lookups); !ok {
			t.Fatalf("lookups over %T", hc.Transport)
		}
		if _, err := hc.Get("https://www.example.com/"); err == nil {
			t.Error("another address answers")
		}
	}
	if _, ok := c.Registry.(*Runner); !ok {
		t.Errorf("registry is %T", c.Registry)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	n := c.Settings().Notify
	n.MinSeverity, n.SMTPHost, n.SMTPSec = "info", "127.0.0.1", "none"
	if n.SMTPPort, err = net.LookupPort("tcp", port); err != nil {
		t.Fatal(err)
	}
	n.HookEnabled, n.HookKind, n.HookURL = true, "json", "http://"+ln.Addr().String()+"/hook"
	if errs, err := c.SaveNotify(n); err != nil || len(errs) > 0 {
		t.Fatal(errs, err)
	}
	c.Alert("upgrade_failed", "critical", "web01", "Test", "")
	c.FlushAlerts()
	if err := c.SendReport(""); err != nil {
		t.Error(err)
	}
	if err := c.TestNotify(context.Background(), n.Settings); err != nil {
		t.Error(err)
	}
	c.FlushAlerts()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	c.Run(ctx)
	if calls.Load() != 0 {
		t.Errorf("%d connections", calls.Load())
	}
	for _, h := range c.Hosts() {
		if h.Transport != model.TransportDemo {
			t.Errorf("%s is reached over %s", h.Name, h.Transport)
		}
	}
}

// The first visitor finds two months of history, findings and support dates.
func TestPublicDemoIsFilled(t *testing.T) {
	c := publicCore(t)
	began := time.Now()
	if err := SetupPublic(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	l, err := newLookups()
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, h := range c.Hosts() {
		r := c.HostRisk(h.ID)
		if r.Error != "" || r.Partial || r.OS == nil {
			t.Errorf("%s: %q partial %v os %v", h.Name, r.Error, r.Partial, r.OS)
		}
		for _, s := range r.Software {
			found += len(s.Vulns)
			// what the file does not know looks like "no findings": it must know every version
			if r.Ecosystem != "" && s.Source != "" && s.ID != "kernel" && !strings.HasPrefix(r.Ecosystem, "Rocky") {
				if _, ok := l.Queries[r.Ecosystem+"|"+s.Source+"|"+s.SourceVersion]; !ok {
					t.Errorf("%s: no sample for %s %s %s – run samples/gen.go", h.Name, r.Ecosystem, s.Source, s.SourceVersion)
				}
			}
		}
		if own, other, err := c.St.CountPkgEvents(store.PkgFilter{HostID: h.ID}); err != nil || own == 0 || own+other < 2 {
			t.Errorf("%s: package history %d own, %d other, %v", h.Name, own, other, err)
		}
		if strings.Contains(h.Name+c.State(h.ID).Inv.Hostname, "example.de") {
			t.Errorf("%s: %s", h.Name, c.State(h.ID).Inv.Hostname)
		}
	}
	if found < 300 {
		t.Errorf("only %d findings", found)
	}
	jobs, err := c.St.Jobs(store.JobFilter{Limit: 1000})
	if err != nil || len(jobs) < 100 {
		t.Fatalf("%d jobs, %v", len(jobs), err)
	}
	kinds := map[string]int{}
	for i, j := range jobs {
		kinds[j.Kind+" "+j.State]++
		if j.State == model.JobQueued || j.State == model.JobRunning || j.Started == 0 || j.Ended < j.Started || j.Ended > time.Now().Unix()+1 {
			t.Errorf("job %+v", j)
		}
		if i > 0 && j.Created > jobs[i-1].Created {
			t.Errorf("job %d is out of order", j.ID)
		}
	}
	for _, k := range []string{"scan ok", "scan failed", "upgrade ok", "upgrade failed", "reboot ok", "app ok", "docker ok", "restart ok"} {
		if kinds[k] == 0 {
			t.Errorf("no job %q in %v", k, kinds)
		}
	}
	r := c.ReportData("", time.Now().AddDate(0, 0, -40), time.Now())
	if r.Hosts != 14 || len(c.Plans()) != 1 || len(c.Blocks()) != 1 || len(c.Freezes()) != 1 {
		t.Errorf("%d hosts, %d plans, %d blocks, %d freezes", r.Hosts, len(c.Plans()), len(c.Blocks()), len(c.Freezes()))
	}
	// the policies do not install while somebody looks: not even in their window
	updates := c.Overview().Totals.SecPkgs
	c.SetNow(func() time.Time {
		return time.Date(began.Year(), began.Month(), began.Day()+1, 3, 5, 0, 0, time.Local)
	})
	for range 3 {
		c.Tick()
		if err := idle(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}
	if now := c.Overview().Totals.SecPkgs; now != updates || updates == 0 {
		t.Errorf("security updates %d → %d", updates, now)
	}
}
