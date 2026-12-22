//go:build !windows

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/model"
)

// graces sets short times for the end of a script.
func graces(t *testing.T, report, term time.Duration) {
	oldReport, oldTerm, oldRoot := reportGrace, termGrace, procRoot
	t.Cleanup(func() { reportGrace, termGrace, procRoot = oldReport, oldTerm, oldRoot })
	reportGrace, termGrace, procRoot = report, term, t.TempDir()
}

func timed(t *testing.T, script string) (string, int, time.Duration, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, _, exit, err := RunScript(ctx, script, nil)
	return out, exit, time.Since(start), err
}

// fakeProc lets the shell enter a process of its group into /proc and take it out again.
func fakeProc(name string) (enter, leave string) {
	d := procRoot + "/4711"
	return "mkdir -p '" + d + "'; echo \"4711 (" + name + ") S 1 $$ $$ 0\" > '" + d + "/stat'\n", "rm '" + d + "/stat'\n"
}

// The time limit during an installation: nobody touches the package manager, the script ends by
// itself and its result counts.
func TestTimeLimitDuringInstall(t *testing.T) {
	graces(t, 10*time.Second, 100*time.Millisecond)
	for _, name := range []string{"apt-get", "dpkg", "dnf5", "rpm"} {
		enter, leave := fakeProc(name)
		// longer than both the limit and the time to clean up
		out, exit, took, err := timed(t, "trap 'echo term; exit 143' TERM\n"+enter+"sleep 1\n"+leave+"sleep 0.2\necho result\nexit 4\n")
		if err != nil || exit != 4 || out != "result\n" || took < time.Second {
			t.Errorf("%s: %q exit %d %v after %v", name, out, exit, err, took)
		}
	}
}

// Without a package manager the script may clean up; what does not end is killed with everything
// it started.
func TestTimeLimit(t *testing.T) {
	graces(t, 100*time.Millisecond, 10*time.Second)
	dir := t.TempDir()
	_ = os.MkdirAll(procRoot+"/99", 0o755)
	_ = os.WriteFile(procRoot+"/99/stat", []byte("99 (apt-get) S 1 1 1 0"), 0o644) // somebody else's
	if _, exit, _, err := timed(t, "trap 'touch \""+dir+"/clean\"; exit 143' TERM\nsleep 30 & wait $!\n"); err == nil || exit != -1 {
		t.Errorf("exit %d err %v", exit, err)
	}
	if _, err := os.Stat(dir + "/clean"); err != nil {
		t.Error("the script could not clean up")
	}
	termGrace = 500 * time.Millisecond
	if _, _, took, err := timed(t, "trap '' TERM\n(sleep 2; touch '"+dir+"/late') &\nsleep 20\nsleep 20\n"); err == nil || took > 8*time.Second {
		t.Errorf("not killed: %v after %v", err, took)
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(dir + "/late"); err == nil {
		t.Error("a child survived")
	}
}

// The package manager starts only after TERM: it is not killed either.
func TestNoKillWhilePackagesBusy(t *testing.T) {
	graces(t, time.Second, 300*time.Millisecond)
	dir := t.TempDir()
	enter, leave := fakeProc("dpkg")
	timed(t, "trap '' TERM\nsleep 0.4\n"+enter+"sleep 2\ntouch '"+dir+"/installed'\n"+leave+"sleep 20\n")
	if _, err := os.Stat(filepath.Join(dir, "installed")); err != nil {
		t.Error("the package manager was cut off")
	}
}

// The same with the real /proc: a program called dpkg in the group of the script.
func TestPackagesBusyProc(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs /proc")
	}
	graces(t, 10*time.Second, 100*time.Millisecond)
	procRoot = "/proc"
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip(err)
	}
	bin, err := os.ReadFile(sleep)
	if err != nil {
		t.Fatal(err)
	}
	dpkg := filepath.Join(t.TempDir(), "dpkg")
	if err := os.WriteFile(dpkg, bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// a multi-call program (busybox) goes by its name and does not work as a copy
	if out, err := exec.Command(dpkg, "0").CombinedOutput(); err != nil {
		t.Skipf("no copy of sleep: %v %s", err, out)
	}
	if out, exit, _, err := timed(t, "trap 'exit 143' TERM\n'"+dpkg+"' 2\necho result\n"); err != nil || exit != 0 || out != "result\n" {
		t.Errorf("%q exit %d %v", out, exit, err)
	}
}

// After the time limit the server hears regularly that the job goes on.
func TestOverdueReported(t *testing.T) {
	oldP, oldO := progressEvery, overdueEvery
	defer func() { progressEvery, overdueEvery = oldP, oldO }()
	progressEvery, overdueEvery = 50*time.Millisecond, 200*time.Millisecond
	var mu sync.Mutex
	var before, after int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/agent/v1/progress" {
			var p model.AgentProgress
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			if p.Overdue {
				after++
			} else {
				before++
			}
			mu.Unlock()
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()
	a, err := New(Config{Server: srv.URL, Token: "tok"}, slog.New(slog.NewTextHandler(new(strings.Builder), nil)))
	if err != nil {
		t.Fatal(err)
	}
	a.Exec = func(_ context.Context, _ string, live io.Writer) (string, string, int, error) {
		_, _ = io.WriteString(live, "Installiere: openssl\n")
		time.Sleep(2 * time.Second)
		return "\n@@end\n", "", 0, nil
	}
	a.handle(context.Background(), model.AgentJob{ID: 7, Kind: model.JobScan, Timeout: 1})
	mu.Lock()
	defer mu.Unlock()
	if before != 1 || after < 2 || after > 6 {
		t.Errorf("reports before the limit %d, after it %d", before, after)
	}
}
