package core

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/registry"
	"pk95patch/internal/store"
)

type registryFunc func(ctx context.Context, image string) (string, error)

func (f registryFunc) Digest(ctx context.Context, image string) (string, error) { return f(ctx, image) }
func (f registryFunc) Facts(context.Context, string, string) (registry.Facts, error) {
	return registry.Facts{}, nil
}

// Registries that do not answer hold the worker up only once and only for a limited time, and their
// containers stay in the list.
func TestImageCheckLimits(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "pk95patch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := New(st, Options{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	old := registryBudget
	defer func() { registryBudget = old }()
	asked := map[string]int{}
	c.Registry = registryFunc(func(ctx context.Context, image string) (string, error) {
		asked[image]++
		switch {
		case strings.HasPrefix(image, "down.example/"):
			return "", fmt.Errorf("%w: timeout", registry.ErrUnreachable)
		case strings.HasPrefix(image, "slow.example/"):
			<-ctx.Done()
			return "", fmt.Errorf("%w: %w", registry.ErrUnreachable, ctx.Err())
		case strings.HasPrefix(image, "loud.example/"):
			return "", fmt.Errorf("%s", strings.Repeat("x", 1<<20))
		}
		return "sha256:" + strings.Repeat("a", 64), nil
	})
	cts := func(images ...string) (out []hostscript.Container) {
		for _, i := range images {
			out = append(out, hostscript.Container{Name: i, Image: i, Digests: []string{"x@sha256:" + strings.Repeat("a", 64)}})
		}
		return out
	}
	states := func(list []hostscript.Container, checks []ImageCheck) string {
		m := map[string]string{}
		for _, v := range containerViews(hostscript.Inventory{Docker: list}, checks) {
			m[v.Name] = v.Update
		}
		var s []string
		for _, ct := range list {
			s = append(s, m[ct.Name])
		}
		return strings.Join(s, " ")
	}

	list := cts("down.example/a", "down.example/b", "nginx", "loud.example/a")
	checks := c.checkImages(context.Background(), list)
	if got := states(list, checks); got != "unknown unknown current unknown" {
		t.Errorf("states: %s", got)
	}
	if asked["down.example/a"] != 1 || asked["down.example/b"] != 0 {
		t.Errorf("asked a registry that is down again: %v", asked)
	}
	if n := len(checks[3].Error); n == 0 || n > maxMessage {
		t.Errorf("error text of %d bytes stored", n)
	}

	registryBudget = 50 * time.Millisecond
	list = cts("slow.example/a", "slow.example/b", "nginx", "redis")
	start := time.Now()
	checks = c.checkImages(context.Background(), list)
	if got := states(list, checks); got != "unknown unknown current unknown" || time.Since(start) > 5*time.Second { // nginx: known from before
		t.Errorf("states: %s after %s", got, time.Since(start))
	}
	registryBudget = old
	if got := states(cts("redis"), c.checkImages(context.Background(), cts("redis"))); got != "current" {
		t.Errorf("next time: %s", got)
	}
	// our own time was up, that says nothing about the registry
	if ok, _ := st.CacheGet("regdown:slow.example", time.Hour, new(string)); ok {
		t.Error("slow registry marked as down")
	}
}

type factsRegistry struct {
	remote string
	asked  int
	fail   bool
}

func (r *factsRegistry) Digest(context.Context, string) (string, error) { return r.remote, nil }
func (r *factsRegistry) Facts(_ context.Context, _, digest string) (registry.Facts, error) {
	r.asked++
	if r.fail || digest != r.remote {
		return registry.Facts{}, fmt.Errorf("no")
	}
	return registry.Facts{Version: "5.0.12", Created: 1797588000}, nil
}

// The version of a newer image is asked once, and only when a container runs an older one.
func TestImageVersions(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "pk95patch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := New(st, Options{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	r := &factsRegistry{remote: "sha256:" + strings.Repeat("b", 64)}
	c.Registry = r
	ct := func(image, digest string) []hostscript.Container {
		return []hostscript.Container{{Name: "n", Image: image, Digests: []string{"x@" + digest},
			Facts: map[string]string{"created": "2026-11-02T10:00:00Z", registry.LabelSchema: "5.0.9"}}}
	}
	view := func(cts []hostscript.Container) ContainerView {
		return containerViews(hostscript.Inventory{Docker: cts}, c.checkImages(context.Background(), cts))[0]
	}
	if v := view(ct("nodered/node-red", r.remote)); v.Update != CtCurrent || v.Version != "5.0.9" || v.NewVersion != "" || r.asked != 0 {
		t.Errorf("current: %+v, asked %d", v, r.asked)
	}
	old := ct("nodered/node-red", "sha256:"+strings.Repeat("a", 64))
	for range 2 { // the tag is cached already, its version is not
		if v := view(old); v.Update != CtUpdate || v.Version != "5.0.9" || v.NewVersion != "5.0.12" || v.NewBuilt != 1797588000 || v.Built == 0 || r.asked != 1 {
			t.Errorf("outdated: %+v, asked %d", v, r.asked)
		}
	}
	// no answer: the update still shows, and the registry is not asked every time
	r.fail = true
	silent := ct("other/app", "sha256:"+strings.Repeat("a", 64))
	for range 2 {
		if v := view(silent); v.Update != CtUpdate || v.NewVersion != "" || r.asked != 2 {
			t.Errorf("no answer: %+v, asked %d", v, r.asked)
		}
	}
}

// A container started with "docker run" is listed with its newer image, but does not count as an open
// update: nothing here could ever close it.
func TestManualContainersDoNotCount(t *testing.T) {
	remote, old := "sha256:"+strings.Repeat("b", 64), []string{"x@sha256:" + strings.Repeat("a", 64)}
	inv := hostscript.Inventory{Docker: []hostscript.Container{
		{Name: "ollama", Image: "ollama/ollama", State: "exited", Digests: old},
		{Name: "web-1", Image: "ollama/ollama", State: "running", Project: "web", Service: "web", Digests: old},
	}}
	checks := []ImageCheck{{Image: "ollama/ollama", Remote: remote}}
	for _, v := range containerViews(inv, checks) {
		if v.Update != CtUpdate || (v.Target != "") != (v.Name == "web-1") {
			t.Errorf("%+v", v)
		}
	}
	if n := dockerUpdates(inv, checks); n != 1 {
		t.Errorf("%d updates, want the Compose service only", n)
	}
	inv.Docker = inv.Docker[:1]
	if n := dockerUpdates(inv, checks); n != 0 {
		t.Errorf("%d updates nobody can install here", n)
	}
}
