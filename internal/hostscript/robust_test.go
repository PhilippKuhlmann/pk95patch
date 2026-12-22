//go:build !windows

package hostscript

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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

// A link swapped between "who owns it?" and the check must not run the attacker's code as the
// owner seen first.
func TestAppOwnerSwapped(t *testing.T) {
	dir := stubs(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	calls := filepath.Join(dir, "calls.log")
	putFile(t, dir+"/runuser", "#!/bin/sh\necho \"$*\" >> '"+calls+"'\n", 0o755)
	putFile(t, dir+"/php", "#!/bin/sh\n", 0o755)
	putFile(t, dir+"/wp", "#!/bin/sh\n", 0o755)
	putFile(t, dir+"/id", "#!/bin/sh\ncase \"$*\" in '-u www-data'|'-g www-data') echo 33 ;; *) exec /usr/bin/id \"$@\" ;; esac\n", 0o755)
	// below victim/ everything belongs to www-data (33), the rest to the test user (the attacker);
	// right after the first look at the owner the attacker puts the own site in place
	putFile(t, dir+"/ls", `#!/bin/sh
for p; do :; done
d=$(cd "$(dirname "$p")" 2>/dev/null && pwd -P)/$(basename "$p")
case $d in
*/victim/*) /bin/ls "$@" | awk -v o="$([ "$1" = -ldn ] && echo 33 || echo www-data)" '{ $3 = o; print }' ;;
*) /bin/ls "$@" ;;
esac
e=`+root+`/eve
if [ "$1" = -ld ] && [ -h $e/site ]; then rm $e/site; mv $e/real $e/site; fi
`, 0o755)
	for _, s := range []string{"victim/wp", "eve/real"} {
		putFile(t, filepath.Join(root, s, "wp-includes/version.php"), "<?php\n$wp_version = '6.5.2';\n", 0o644)
		putFile(t, filepath.Join(root, s, "wp-config.php"), "<?php\n", 0o644)
	}
	if err := os.Symlink(root+"/victim/wp", root+"/eve/site"); err != nil {
		t.Fatal(err)
	}
	inv, log := runScriptEnv(t, dir, model.JobApp, model.JobParams{Action: model.AppAll, Targets: []string{"wordpress:" + root + "/eve/site"}},
		"PK95_TEST_APPS="+root+"/none", "PK95_TEST_BACKUP="+t.TempDir(), "ALLOW_EXIT=1")
	if fi, err := os.Lstat(root + "/eve/site"); err != nil || !fi.IsDir() {
		t.Fatal("the swap did not happen")
	}
	if c := readFile(calls); c != "" || len(inv.AppUpdated) != 1 || inv.AppUpdated[0].OK {
		t.Errorf("code ran after the swap: %s\n%+v\n%s", c, inv.AppUpdated, log)
	}
}

// What could still be added after the check counts as unsafe: sticky directories inside the
// application, and the wp-config.php WordPress looks for in the directory above.
func TestAppStickyUnsafe(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	site := func(name string, config bool) string {
		p := filepath.Join(root, name)
		putFile(t, p+"/wp-includes/version.php", "<?php\n", 0o644)
		if config {
			putFile(t, p+"/wp-config.php", "<?php\n", 0o644)
		}
		return p
	}
	sticky := func(p string) {
		_ = os.MkdirAll(p, 0o755)
		if err := os.Chmod(p, 0o777|os.ModeSticky); err != nil {
			t.Fatal(err)
		}
	}
	good := site("good", true)
	plug := site("plug", true)
	sticky(plug + "/wp-content/plugins")
	sticky(root + "/shared")
	inShared, noConfig := site("shared/a", true), site("shared/b", false)
	for _, c := range []struct {
		path string
		want string
	}{{good, "safe"}, {plug, "unsafe"}, {inShared, "safe"}, {noConfig, "unsafe"}} {
		out := runLib(t, t.TempDir(), `if pk_wp_safe "$(id -un)" "`+c.path+`"; then echo safe; else echo unsafe; fi`)
		if strings.TrimSpace(out) != c.want {
			t.Errorf("%s: %q, want %s", c.path, out, c.want)
		}
	}
}

// The exclusions are held before apt plans the full upgrade – and the plan is checked again
// before a retry with new package lists.
func TestFullUpgradeChecksRealPlan(t *testing.T) {
	run := func(apt string) (Inventory, string) {
		dir := stubs(t)
		putFile(t, dir+"/apt-mark", `#!/bin/sh
case "$1" in hold) touch "`+dir+`/held" ;; unhold) rm -f "`+dir+`/held" ;; esac`, 0o755)
		putFile(t, dir+"/apt-get", strings.ReplaceAll("#!/bin/sh\nD=DIR\ncase \" $* \" in\n"+apt+"\nesac\nexit 0\n", "DIR", dir), 0o755)
		inv, _ := runScriptEnv(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Exclude: []string{"mariadb-*"}},
			"STUB_PVE=1", "PK95_TEST_PVE="+t.TempDir(), "PK95_TEST_RETRY_WAIT=0", "ALLOW_EXIT=1")
		if _, err := os.Stat(dir + "/held"); err == nil {
			t.Error("hold not released")
		}
		return inv, readFile(dir + "/args")
	}
	inst := `echo "Inst pve-manager [8.2.7] (8.3.0 Proxmox:bookworm/x [amd64])"`
	inv, args := run(`*" -s "*) ` + inst + `; [ -f $D/held ] && echo "Remv proxmox-ve [8.2.0]"; exit 0 ;;
*" dist-upgrade "*) echo "$@" >> $D/args ;;`)
	if args != "" || inv.Status != 4 || !strings.Contains(inv.Error, "proxmox-ve") {
		t.Errorf("removal caused by a hold: status %d error %q args %q", inv.Status, inv.Error, args)
	}
	inv, args = run(`*" update "*) n=$(cat $D/n 2>/dev/null || echo 0); echo $((n + 1)) > $D/n ;;
*" -s "*) ` + inst + `; [ "$(cat $D/n)" -ge 2 ] && echo "Remv proxmox-ve [8.2.0]"; exit 0 ;;
*" dist-upgrade "*) echo run >> $D/args; echo "E: Failed to fetch http://x/y  Hash Sum mismatch"; exit 100 ;;`)
	if args != "run\n" || inv.Status != 4 || !strings.Contains(inv.Error, "proxmox-ve") {
		t.Errorf("other plan before the retry: status %d error %q args %q", inv.Status, inv.Error, args)
	}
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

// harmless replaces everything that could restart this machine.
func harmless(t *testing.T, dir string) {
	for _, n := range []string{"systemctl", "shutdown", "setsid", "nohup"} {
		putFile(t, dir+"/"+n, "#!/bin/sh\nexit 0\n", 0o755)
	}
}

// Proxmox does not answer: "0 guests" means nothing, the restart waits.
func TestPVEUnknown(t *testing.T) {
	dir := stubs(t)
	harmless(t, dir)
	pve := t.TempDir()
	env := []string{"STUB_PVE=1", "PK95_TEST_PVE=" + pve, "ALLOW_EXIT=1"}
	tools := []string{"qm", "pct", "pvenode", "pvecm", "pveversion", "ha-manager", "pvesr", "pvesh"}
	for _, n := range tools {
		putFile(t, dir+"/"+n, "#!/bin/sh\nexit 0\n", 0o755)
	}
	putFile(t, pve+"/corosync.conf", "", 0o644)
	guard := func() Inventory {
		inv, _ := runScriptEnv(t, dir, model.JobReboot, model.JobParams{Guard: true}, env...)
		return inv
	}
	if inv := guard(); !inv.Scheduled || inv.Error != "" {
		t.Errorf("idle node: %+v", inv)
	}
	for _, n := range []string{"qm", "pct", "pvenode"} {
		putFile(t, dir+"/"+n, "#!/bin/sh\nexit 111\n", 0o755)
		if inv := guard(); inv.Scheduled || !strings.HasPrefix(inv.Error, "Neustart zurückgestellt") || inv.PVE == nil || !inv.PVE.Unknown {
			t.Errorf("%s fails: scheduled %v error %q", n, inv.Scheduled, inv.Error)
		}
		putFile(t, dir+"/"+n, "#!/bin/sh\nexit 0\n", 0o755)
	}
	_ = os.Remove(pve + "/corosync.conf") // the cluster file system is not mounted
	if inv := guard(); inv.Scheduled || inv.PVE == nil || !inv.PVE.Unknown {
		t.Errorf("empty /etc/pve: %+v", inv)
	}
}

// "kernel": only for the same flavour, and not again when a restart brought the old one back.
func TestKernelReboot(t *testing.T) {
	need := func(running string, installed []string, env ...string) string {
		dir := t.TempDir()
		putFile(t, dir+"/uname", "#!/bin/sh\necho "+running+"\n", 0o755)
		for _, k := range installed {
			putFile(t, dir+"/boot/vmlinuz-"+k, "", 0o644)
		}
		return Parse(runLib(t, dir, "PM=none\npk_reboot", append(env, "PK95_TEST_BOOT="+dir+"/boot")...)).Reboot
	}
	for _, c := range []struct {
		running, other, want string
	}{
		{"6.1.0-18-amd64", "6.1.0-28-amd64", "kernel"},
		{"6.1.0-28-amd64", "6.1.0-18-amd64", "no"},
		{"6.1.0-28-amd64", "6.1.0-28-rt-amd64", "no"},
		{"6.1.0-28-amd64", "6.1.0-29-cloud-amd64", "no"},
		{"6.12.25+rpt-rpi-2712", "6.12.25+rpt-rpi-v8", "no"},
		{"6.12.25+rpt-rpi-2712", "6.12.34+rpt-rpi-2712", "kernel"},
		{"6.12.43+deb13-amd64", "6.12.48+deb13-amd64", "kernel"},
		{"5.15.0-100-generic", "5.15.0-101-generic", "kernel"},
		{"6.8.12-2-pve", "6.8.12-4-pve", "kernel"},
		{"5.14.0-427.13.1.el9_4.x86_64", "5.14.0-503.11.1.el9_5.x86_64", "kernel"},
		{"5.14.0-427.13.1.el9_4.x86_64", "5.14.0-503.11.1.el9_5.x86_64+rt", "no"},
	} {
		if got := need(c.running, []string{c.running, c.other}); got != c.want {
			t.Errorf("%s with %s: %s, want %s", c.running, c.other, got, c.want)
		}
	}
	// a container runs the kernel of its host: one installed inside never starts, however new
	for virt, want := range map[string]string{"lxc": "no", "docker": "no", "none": "kernel"} {
		dir := t.TempDir()
		putFile(t, dir+"/uname", "#!/bin/sh\necho 6.1.0-18-amd64\n", 0o755)
		putFile(t, dir+"/systemd-detect-virt", "#!/bin/sh\necho "+virt+"\n", 0o755)
		putFile(t, dir+"/boot/vmlinuz-6.1.0-28-amd64", "", 0o644)
		if got := Parse(runLib(t, dir, "PM=none\npk_reboot", "PK95_TEST_BOOT="+dir+"/boot")).Reboot; got != want {
			t.Errorf("container %s with a newer kernel: %s, want %s", virt, got, want)
		}
	}
	// a pinned kernel: one restart by PK95 Patch, then no more – until the next new kernel
	dir := stubs(t)
	harmless(t, dir)
	state := dir + "/state"
	putFile(t, dir+"/uname", "#!/bin/sh\necho 6.8.4-2-pve\n", 0o755)
	putFile(t, dir+"/boot/vmlinuz-6.8.4-2-pve", "", 0o644)
	putFile(t, dir+"/boot/vmlinuz-6.8.12-4-pve", "", 0o644)
	env := []string{"PK95_TEST_STATE=" + state, "PK95_TEST_BOOT=" + dir + "/boot"}
	if inv, log := runScriptEnv(t, dir, model.JobReboot, model.JobParams{Guard: true}, append(env, "PK95_TEST_BOOTID=b1")...); !inv.Scheduled {
		t.Fatalf("no restart: %s", log)
	}
	again := func(boot string) string {
		return Parse(runLib(t, dir, "PM=none\npk_reboot", append(env, "PK95_TEST_BOOTID="+boot)...)).Reboot
	}
	if got := again("b1"); got != "kernel" {
		t.Errorf("not restarted yet: %s", got)
	}
	if got := again("b2"); got != "no" {
		t.Errorf("restarted with the old kernel: %s", got)
	}
	putFile(t, dir+"/boot/vmlinuz-6.8.12-5-pve", "", 0o644)
	if got := again("b2"); got != "kernel" {
		t.Errorf("a new kernel: %s", got)
	}
}

// Excluded packages, and in a run with approved versions the others, must not come in as
// dependencies: held for the run.
func TestExcludedHeld(t *testing.T) {
	dir := stubs(t)
	inv, _ := runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Exclude: []string{"libssl*"}})
	if h := readFile(dir + "/holds"); h != "hold libssl3\nunhold libssl3\n" || slices.Contains(inv.Plan, "libssl3") {
		t.Errorf("holds %q plan %v", h, inv.Plan)
	}
	dir = stubs(t)
	runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"openssl"}, Pin: []string{"openssl@3.0.15-1~deb12u1"}})
	if h := readFile(dir + "/holds"); h != "hold libssl3 mariadb-server\nunhold libssl3 mariadb-server\n" {
		t.Errorf("approved versions: holds %q", h)
	}
	// a choice by hand has no such rule
	dir = stubs(t)
	runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"openssl"}})
	if h := readFile(dir + "/holds"); h != "" {
		t.Errorf("by hand: holds %q", h)
	}
}

// Compose files: an ACL that lets somebody else write shows as group write; a project directory
// everybody can add files to is not trusted, sticky or not.
func TestComposeTrust(t *testing.T) {
	dir := t.TempDir()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	f := root + "/compose.yaml"
	putFile(t, f, "services: {}\n", 0o664)
	// the file's group is root's
	putFile(t, dir+"/ls", "#!/bin/sh\n/bin/ls \"$@\" | awk '{ $4 = 0; print }'\n", 0o755)
	from, to := strings.Index(dockerSh, "# pk_dc_owner UID"), strings.Index(dockerSh, "rc=0\nsec dockerupd")
	check := func(path, acl string) string {
		putFile(t, dir+"/getfacl", "#!/bin/sh\nprintf 'user::rw-\\n"+acl+"group::rw-\\nmask::rw-\\nother::r--\\n'\n", 0o755)
		return strings.TrimSpace(runLib(t, dir, dockerSh[from:to]+`if pk_dc_trusted "`+path+`"; then echo trusted; else echo refused; fi`,
			"PK95_TEST_DC_UID="+strconv.Itoa(os.Getuid())))
	}
	if got := check(f, ""); got != "trusted" {
		t.Errorf("no ACL: %s", got)
	}
	if got := check(f, "user:1005:r--\\n"); got != "trusted" {
		t.Errorf("ACL to read: %s", got)
	}
	if got := check(f, "user:1005:rw-\\n"); got != "refused" {
		t.Errorf("ACL to write: %s", got)
	}
	_ = os.Chmod(f, 0o644)
	_ = os.Mkdir(root+"/sub", 0o755)
	_ = os.Chmod(root, 0o777|os.ModeSticky)
	if got := check(root, ""); got != "refused" {
		t.Errorf("sticky project directory: %s", got)
	}
	if got := check(root+"/sub", ""); got != "trusted" {
		t.Errorf("below a sticky directory: %s", got)
	}
}

// The backups of "shop-test" are not those of "shop"; what a site prints has a limit.
func TestSiteBackup(t *testing.T) {
	dir := stubs(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	bk := t.TempDir()
	site := root + "/shop"
	putFile(t, site+"/wp-includes/version.php", "<?php\n$wp_version = '6.5.2';\n", 0o644)
	putFile(t, dir+"/runuser", "#!/bin/sh\nshift 3\nexec \"$@\"\n", 0o755)
	putFile(t, dir+"/php", "#!/bin/sh\n", 0o755)
	putFile(t, dir+"/wp", "#!/bin/sh\ncase \"$*\" in *'db export'*) head -c 5000 /dev/zero | tr '\\0' x ;; esac\n", 0o755)
	base := bk + "/wordpress/wp" + strings.ReplaceAll(site, "/", "_")
	var other []string
	for i := range 4 {
		other = append(other, fmt.Sprintf("%s-test%d-20200101-00000%d.sql.gz", base, i, i))
		putFile(t, other[i], "x", 0o600)
		putFile(t, fmt.Sprintf("%s-20200101-00000%d.sql.gz", base, i), "x", 0o600)
		old := time.Now().Add(-time.Hour)
		_ = os.Chtimes(other[i], old, old)
	}
	p := model.JobParams{Action: model.AppCore, Targets: []string{"wordpress:" + site}}
	env := []string{"PK95_TEST_APPS=" + root + "/none", "PK95_TEST_BACKUP=" + bk, "ALLOW_EXIT=1"}
	inv, log := runScriptEnv(t, dir, model.JobApp, p, env...)
	if len(inv.AppUpdated) != 1 || !inv.AppUpdated[0].OK {
		t.Fatalf("updated %+v\n%s", inv.AppUpdated, log)
	}
	for _, o := range other {
		if _, err := os.Stat(o); err != nil {
			t.Errorf("backup of another site deleted: %s", filepath.Base(o))
		}
	}
	if own, _ := filepath.Glob(base + "-2*"); len(own) != 3 {
		t.Errorf("own backups: %v", own)
	}
	inv, _ = runScriptEnv(t, dir, model.JobApp, p, append(env, "PK95_TEST_BACKUP_MAX=1000")...)
	if len(inv.AppUpdated) != 1 || inv.AppUpdated[0].OK || !strings.Contains(inv.AppUpdated[0].Detail, "freien Platzes") {
		t.Errorf("too big: %+v", inv.AppUpdated)
	}
}

func TestSiteOutputCapped(t *testing.T) {
	dir := t.TempDir()
	out := runLib(t, dir, `f=$(mktemp)
pk_cap 1024 sh -c 'head -c 300000 /dev/zero; exit 7' >"$f"
echo "exit $? size $(wc -c <"$f" | tr -d ' ')"
rm -f "$f"
echo "ask $(pk_ask 5 sh -c 'echo eins; echo zwei >&2')"`)
	if out != "exit 7 size 1024\nask eins\n" && out != "exit 7 size 2048\nask eins\n" { // old bash counts in KB
		t.Errorf("out = %q", out)
	}
	// a process left behind with the output open does not hold the script
	start := time.Now()
	out = runLib(t, dir, `echo "ask $(pk_ask 5 sh -c 'echo da; sleep 25 &')"`)
	if out != "ask da\n" || time.Since(start) > 15*time.Second {
		t.Errorf("left behind: %q after %v", out, time.Since(start))
	}
}

// No complete copy of the package sources, no release upgrade.
func TestReleaseNeedsBackup(t *testing.T) {
	dir := stubs(t)
	etc := t.TempDir()
	putFile(t, etc+"/os-release", "ID=debian\nVERSION_CODENAME=bookworm\n", 0o644)
	putFile(t, etc+"/apt/sources.list", "deb http://deb.debian.org/debian bookworm main\n", 0o644)
	putFile(t, etc+"/apt/sources.list.d/x.list", "deb http://x.example bookworm main\n", 0o644)
	putFile(t, dir+"/cp", "#!/bin/sh\nexit 1\n", 0o755)
	inv, _ := runScriptEnv(t, dir, model.JobRelease, model.JobParams{From: "bookworm", To: "trixie"},
		"PK95_TEST_ETC="+etc, "PK95_TEST_BACKUP="+t.TempDir(), "ALLOW_EXIT=1")
	if !strings.Contains(inv.Error, "nicht nach") || readFile(dir+"/args") != "" {
		t.Errorf("error %q args %q", inv.Error, readFile(dir+"/args"))
	}
	if !strings.Contains(readFile(etc+"/apt/sources.list.d/x.list"), "bookworm") {
		t.Error("sources changed")
	}
}

// An automatic restart waits while dpkg or rpm works.
func TestRebootWaitsForPackages(t *testing.T) {
	dir := stubs(t)
	harmless(t, dir)
	locks := t.TempDir()
	lock := locks + "/var/lib/dpkg/lock-frontend"
	putFile(t, lock, "", 0o640)
	fi, _ := os.Stat(lock)
	ino := strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Ino), 10)
	run := func(line string, guard bool) Inventory {
		putFile(t, locks+"/proc/locks", line+"\n", 0o644)
		inv, _ := runScriptEnv(t, dir, model.JobReboot, model.JobParams{Guard: guard}, "PK95_TEST_LOCKS="+locks, "PK95_TEST_WAIT=0", "ALLOW_EXIT=1")
		return inv
	}
	held := "1: POSIX  ADVISORY  WRITE 4711 fd:01:" + ino + " 0 EOF"
	if inv := run(held, true); inv.Scheduled || !strings.HasPrefix(inv.Error, "Neustart zurückgestellt") {
		t.Errorf("locked: scheduled %v error %q", inv.Scheduled, inv.Error)
	}
	if inv := run(held, false); !inv.Scheduled { // by hand: the person decides
		t.Errorf("by hand: error %q", inv.Error)
	}
	if inv := run("1: POSIX  ADVISORY  WRITE 4711 fd:01:1"+ino+" 0 EOF", true); !inv.Scheduled {
		t.Errorf("another lock: error %q", inv.Error)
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
