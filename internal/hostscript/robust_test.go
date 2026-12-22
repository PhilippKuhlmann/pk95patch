//go:build !windows

package hostscript

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"pk95patch/internal/model"
)

// Regression tests of the audit in 12/2026: races, killed runs, tools that do not answer.

func putFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, mode) // whatever the umask
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// runLib runs a few lines after lib.sh (and more) and returns stdout and stderr together.
func runLib(t *testing.T, dir, script string, env ...string) string {
	t.Helper()
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader("{\n" + libSh + "\n" + script + "\n} </dev/null\n")
	cmd.Env = append(append(os.Environ(), "PK95_TEST_PATH="+dir), env...)
	out, _ := cmd.CombinedOutput()
	return string(out)
}

// apt cannot work out the updates: an error, never "no updates". A source that did not load: the
// others count, the scan names the host (without the password of its address).
func TestAptBroken(t *testing.T) {
	dir := stubs(t)
	apt := readFile(dir + "/apt-get")
	putFile(t, dir+"/apt-get", "#!/bin/sh\ncase \" $* \" in *\" -s \"*) echo 'E: Unmet dependencies. Try apt --fix-broken install' >&2; exit 100 ;; esac\nexit 0\n", 0o755)
	inv, _ := runScript(t, dir, model.JobScan, model.JobParams{})
	if !strings.Contains(inv.Error, "Unmet dependencies") || inv.UpgradableKnown || len(inv.Installed) == 0 {
		t.Errorf("scan: error %q known %v", inv.Error, inv.UpgradableKnown)
	}
	inv, _ = runScriptEnv(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "ALLOW_EXIT=1")
	if !strings.Contains(inv.Error, "Unmet dependencies") || inv.Status != 3 || inv.Complete {
		t.Errorf("upgrade: error %q status %d complete %v", inv.Error, inv.Status, inv.Complete)
	}
	putFile(t, dir+"/apt-get", strings.Replace(apt, `*" update "*) `, `*" update "*) echo "Err:3 https://user:geheim@repo.example.de/debian bookworm InRelease"
echo "W: Failed to fetch http://security.debian.org/x  Temporary failure resolving"; echo "W: Some index files failed to download."; exit 0
`, 1), 0o755)
	inv, _ = runScript(t, dir, model.JobScan, model.JobParams{})
	if !slices.Equal(inv.RepoIssues, []string{"fetch-failed:repo.example.de", "fetch-failed:security.debian.org"}) || inv.Refresh != 100 {
		t.Errorf("issues %v refresh %d", inv.RepoIssues, inv.Refresh)
	}
	if inv.Error != "" || !inv.UpgradableKnown || len(inv.Upgradable) != 5 {
		t.Errorf("other sources: error %q upgradable %d", inv.Error, len(inv.Upgradable))
	}
}

func TestDnfBroken(t *testing.T) {
	dir := t.TempDir()
	putFile(t, dir+"/dnf", "#!/bin/sh\nexit 1\n", 0o755)
	out := runLib(t, dir, "PM=dnf\npk_upgradable")
	if inv := Parse(out); !strings.Contains(inv.Error, "nicht berechnen") || inv.UpgradableKnown {
		t.Errorf("out = %s", out)
	}
	putFile(t, dir+"/dnf", "#!/bin/sh\nexit 0\n", 0o755)
	if inv := Parse(runLib(t, dir, "PM=dnf\npk_upgradable")); inv.Error != "" || !inv.UpgradableKnown {
		t.Errorf("no updates: %+v", inv)
	}
}

// The time limit during an installation: on TERM apt finishes and the holds go; after KILL the
// next script releases them, but not those of a script that still runs.
func TestHoldsReleased(t *testing.T) {
	start := func() (string, string, *exec.Cmd) {
		dir := stubs(t)
		state := filepath.Join(dir, "state")
		apt := readFile(dir + "/apt-get")
		slow := strings.Replace(apt, `*" install "*) echo`, `*" install "*) touch "`+dir+`/started"; sleep 2; echo`, 1)
		if slow == apt {
			t.Fatal("stub not patched")
		}
		putFile(t, dir+"/apt-get", slow, 0o755)
		s, _ := Build(model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Block: []string{"mariadb-server@"}})
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Env = append(os.Environ(), "PK95_TEST_PATH="+dir, "PK95_TEST_STATE="+state, "PK95_TEST_BOOTID=b1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for range 300 {
			if _, err := os.Stat(dir + "/started"); err == nil {
				return dir, state, cmd
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("no installation")
		return "", "", nil
	}
	dir, state, cmd := start()
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = cmd.Wait()
	if h := readFile(dir + "/holds"); h != "hold mariadb-server\nunhold mariadb-server\n" || cmd.ProcessState.ExitCode() != 143 {
		t.Errorf("TERM: holds %q exit %d", h, cmd.ProcessState.ExitCode())
	}
	if readFile(dir+"/args") == "" {
		t.Error("TERM cut off the package manager")
	}
	if _, err := os.Stat(state + "/tmphold"); err == nil {
		t.Error("TERM: state file left")
	}

	dir, state, cmd = start()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Wait()
	if h := readFile(dir + "/holds"); h != "hold mariadb-server\n" {
		t.Fatalf("KILL: holds %q", h)
	}
	if fi, err := os.Stat(state); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("state directory: %v %v", fi, err)
	}
	env := []string{"PK95_TEST_STATE=" + state, "PK95_TEST_BOOTID=b1"}
	kept := readFile(state + "/tmphold")
	putFile(t, state+"/tmphold", fmt.Sprintf("%d b1\nmariadb-server\n", os.Getpid()), 0o600)
	runLib(t, dir, "true", env...)
	if h := readFile(dir + "/holds"); strings.Contains(h, "unhold") {
		t.Error("released the holds of a running script")
	}
	putFile(t, state+"/tmphold", kept, 0o600)
	// others could write there: not believed
	_ = os.Chmod(state, 0o777)
	runLib(t, dir, "true", env...)
	if h := readFile(dir + "/holds"); strings.Contains(h, "unhold") {
		t.Error("believed a state directory open to others")
	}
	_ = os.Chmod(state, 0o700)
	runLib(t, dir, "true", env...)
	if h := readFile(dir + "/holds"); h != "hold mariadb-server\nunhold mariadb-server\n" {
		t.Errorf("next script: holds %q", h)
	}
	if _, err := os.Stat(state + "/tmphold"); err == nil {
		t.Error("state file left")
	}
}

// dnf leaves out a repository it cannot load and returns 0: the check is not complete.
func TestDnfSourceMissing(t *testing.T) {
	dir := t.TempDir()
	putFile(t, dir+"/dnf", `#!/bin/sh
case " $* " in *" makecache "*) echo "Error: Failed to download metadata for repo 'epel': Cannot prepare internal mirrorlist" >&2
echo "Ignoring repositories: epel, extras-common" ;; esac
exit 0
`, 0o755)
	inv := Parse(runLib(t, dir, "PM=dnf\npk_refresh 2>/dev/null"))
	if inv.Refresh != 1 || !slices.Equal(inv.RepoIssues, []string{"fetch-failed:epel", "fetch-failed:extras-common"}) {
		t.Errorf("refresh %d issues %v", inv.Refresh, inv.RepoIssues)
	}
	putFile(t, dir+"/dnf", "#!/bin/sh\nexit 0\n", 0o755)
	if inv := Parse(runLib(t, dir, "PM=dnf\npk_refresh 2>/dev/null")); inv.Refresh != 0 || len(inv.RepoIssues) != 0 {
		t.Errorf("all loaded: %d %v", inv.Refresh, inv.RepoIssues)
	}
}

// The exclusions of a full upgrade are held the same way: a killed run leaves none behind.
func TestFullUpgradeHoldsNoted(t *testing.T) {
	dir := stubs(t)
	state := filepath.Join(dir, "state")
	apt := readFile(dir + "/apt-get")
	putFile(t, dir+"/apt-get", strings.Replace(apt, `*" dist-upgrade "*) echo "$@"`, `*" dist-upgrade "*) cat "`+state+`/tmphold" > "`+dir+`/noted"; echo "$@"`, 1), 0o755)
	inv, log := runScriptEnv(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeFull, Remove: []string{"libold1"}, Exclude: []string{"mariadb-*"}},
		"PK95_TEST_STATE="+state, "PK95_TEST_BOOTID=b1")
	if inv.Status != 0 || !strings.Contains(readFile(dir+"/noted"), "mariadb-server") {
		t.Errorf("status %d noted %q log %s", inv.Status, readFile(dir+"/noted"), log)
	}
	if h := readFile(dir + "/holds"); h != "hold mariadb-server\nunhold mariadb-server\n" {
		t.Errorf("holds %q", h)
	}
}
