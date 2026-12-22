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
