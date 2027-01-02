package hostscript

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pk95patch/internal/model"
)

func TestValidate(t *testing.T) {
	bad := []string{"foo;rm -rf /", "-x", "$(id)", "a'b", "a b", "`id`", "pkg|cat", ""}
	for _, n := range bad {
		if err := Validate(model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{n}}); err == nil {
			t.Errorf("%q accepted", n)
		}
	}
	good := []string{"linux-image-*", "php8.2-fpm", "libc6:amd64", "g++", "mysql-?", "openssl"}
	if err := Validate(model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity, Exclude: good}); err != nil {
		t.Errorf("valid names rejected: %v", err)
	}
	if err := Validate("rm", model.JobParams{}); err == nil {
		t.Error("unknown kind accepted")
	}
	if err := Validate(model.JobUpgrade, model.JobParams{Mode: "everything"}); err == nil {
		t.Error("unknown mode accepted")
	}
	if err := Validate(model.JobUpgrade, model.JobParams{Mode: model.ModePackages}); err == nil {
		t.Error("packages mode without packages accepted")
	}
}

func TestBuild(t *testing.T) {
	s, err := Build(model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity, Exclude: []string{"mysql-*", "linux-image-*"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "PK95_MODE='security'") || !strings.Contains(s, "PK95_EXCLUDE='mysql-* linux-image-*'") {
		t.Errorf("parameters missing:\n%s", s[:300])
	}
	if !strings.Contains(s, "pk_upgradable") || !strings.Contains(s, "install --only-upgrade") {
		t.Error("script body missing")
	}
	scan, _ := Build(model.JobScan, model.JobParams{})
	if strings.Contains(scan, "PK95_MODE='") {
		t.Error("scan carries upgrade parameters")
	}
	for _, kind := range []string{model.JobScan, model.JobUpgrade, model.JobReboot} {
		s, err := Build(kind, model.JobParams{Mode: model.ModeAll})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(s)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: syntax error: %v %s", kind, err, out)
		}
	}
}

// stubs creates fake apt-get, dpkg-query and apt-mark that print the output of a Debian 12
// host; apt-get install records its arguments in dir/args.
func stubs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("dpkg-query", `case " $* " in
*Version*proxmox-backup-server*) [ -n "$STUB_PBS" ] && printf '3.2.7-1'; exit 0 ;;
*" pve-manager proxmox-backup-server "*) { [ -n "$STUB_PVE" ] || [ -n "$STUB_PBS" ]; } && printf 'ii \n'; exit 0 ;;
*" pve-manager "*) [ -n "$STUB_PVE" ] && printf 'ii \n'; exit 0 ;;
*" proxmox-backup-server "*) [ -n "$STUB_PBS" ] && printf 'ii \n'; exit 0 ;;
*Status-Abbrev*) ;;
*Package*) printf 'openssl\nlibssl3\ntzdata\nmariadb-server\nproxmox-ve\n'; exit 0 ;;
esac
printf 'ii \topenssl\t3.0.11-1~deb12u2\topenssl\t3.0.11-1~deb12u2\tamd64\n'
printf 'ii \tlibssl3\t3.0.11-1~deb12u2\topenssl\t3.0.11-1~deb12u2\tamd64\n'
printf 'ii \ttzdata\t2024a-0+deb12u1\ttzdata\t2024a-0+deb12u1\tall\n'
printf 'ii \tmariadb-server\t1:10.11.6-0+deb12u1\tmariadb\t1:10.11.6-0+deb12u1\tamd64\n'
printf 'rc \told-removed\t1.0-1\told-removed\t1.0-1\tamd64\n'
printf 'hi \theld-one\t2.0-1\theld-one\t2.0-1\tamd64\n'
`)
	write("apt-mark", `case "$1" in
showhold) echo tzdata ;;
showauto) echo libssl3; echo libfoo ;;
hold|unhold) echo "$@" >> "`+dir+`/holds" ;;
auto) shift; echo "$@" > "`+dir+`/automark" ;;
esac
exit 0`)
	write("apt-get", `case " $* " in
*" update "*) echo "Hit:1 http://deb.debian.org/debian bookworm InRelease"; exit 0 ;;
*" -s "*" dist-upgrade "*)
	echo "Inst pve-manager [8.2.7] (8.3.0 Proxmox:bookworm/pve-no-subscription [amd64])"
	echo "Inst libssl3 [3.0.11-1~deb12u2] (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])"
	echo "Inst libnew2 (2.0-1 Debian:12.8/stable [amd64])"
	echo "Remv libold1 [1.0-1]"
	[ -n "$STUB_REMOVE" ] && echo "Remv surprise [1.0]"
	exit 0 ;;
*" dist-upgrade "*) echo "$@" > "`+dir+`/args"; exit 0 ;;
*" -s "*" install "*)
	# STUB_NEEDS_REMOVE: the upgrade of mariadb-server would need a removal
	case " $* " in *" mariadb-server "*) [ -n "$STUB_NEEDS_REMOVE" ] && exit 100 ;; esac
	exit 0 ;;
*" -s "*)
	echo "Reading package lists..."
	echo "The following packages have been kept back:"
	echo "  pve-manager proxmox-ve"
	echo "The following packages will be upgraded:"
	echo "  libssl3 openssl"
	echo "Inst libssl3 [3.0.11-1~deb12u2] (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])"
	echo "Inst openssl [3.0.11-1~deb12u2] (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])"
	echo "Inst tzdata [2024a-0+deb12u1] (2025b-0+deb12u1 Debian:12.8/stable [all])"
	echo "Inst mariadb-server [1:10.11.6-0+deb12u1] (1:10.11.9-0+deb12u1 Debian:12.8/stable, Debian-Security:12/stable-security [amd64])"
	echo "Inst linux-image-6.1.0-28-amd64 (6.1.119-1 Debian-Security:12/stable-security [amd64])"
	echo "Conf libssl3 (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])"
	exit 0 ;;
*" install "*) echo "$@" > "`+dir+`/args"; echo "Setting up openssl ..." >&2; exit 0 ;;
esac
exit 1
`)
	return dir
}

func runScript(t *testing.T, dir, kind string, p model.JobParams) (Inventory, string) {
	t.Helper()
	return runScriptEnv(t, dir, kind, p)
}

func runScriptEnv(t *testing.T, dir, kind string, p model.JobParams, env ...string) (Inventory, string) {
	t.Helper()
	s, err := Build(kind, p)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-s")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(s)
	cmd.Env = append(append(os.Environ(), "PK95_TEST_PATH="+dir), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var ee *exec.ExitError
	if err != nil && !(slices.Contains(env, "ALLOW_EXIT=1") && errors.As(err, &ee)) {
		t.Fatalf("%s: %v\nstderr: %s\nstdout: %s", kind, err, stderr.String(), out)
	}
	return Parse(string(out)), stderr.String()
}

func TestScanScriptApt(t *testing.T) {
	dir := stubs(t)
	inv, _ := runScript(t, dir, model.JobScan, model.JobParams{})
	if !inv.Complete || inv.PkgMgr != "apt" || inv.Refresh != 0 {
		t.Fatalf("incomplete: %+v", inv)
	}
	if len(inv.Installed) != 5 { // rc (removed) is left out, hi (held) counts
		t.Errorf("installed = %d: %+v", len(inv.Installed), inv.Installed)
	}
	if !slices.Equal(inv.Held, []string{"tzdata"}) {
		t.Errorf("held = %v", inv.Held)
	}
	want := map[string]Upgrade{
		"libssl3":                    {Name: "libssl3", Current: "3.0.11-1~deb12u2", New: "3.0.15-1~deb12u1", Security: true},
		"tzdata":                     {Name: "tzdata", Current: "2024a-0+deb12u1", New: "2025b-0+deb12u1"},
		"mariadb-server":             {Name: "mariadb-server", Current: "1:10.11.6-0+deb12u1", New: "1:10.11.9-0+deb12u1", Security: true},
		"linux-image-6.1.0-28-amd64": {Name: "linux-image-6.1.0-28-amd64", New: "6.1.119-1", Security: true},
	}
	if len(inv.Upgradable) != 5 {
		t.Fatalf("upgradable = %+v", inv.Upgradable)
	}
	for _, u := range inv.Upgradable {
		w, ok := want[u.Name]
		if !ok {
			continue
		}
		if u.Current != w.Current || u.New != w.New || u.Security != w.Security {
			t.Errorf("%s = %+v, want %+v", u.Name, u, w)
		}
	}
	if u := inv.Upgradable[0]; u.Origin != "Debian-Security:12/stable-security" {
		t.Errorf("origin = %q", u.Origin)
	}
	if !slices.Equal(inv.KeptBack, []string{"pve-manager", "proxmox-ve"}) {
		t.Errorf("kept back = %v", inv.KeptBack)
	}
	if fp := inv.FullPlan; fp == nil || !slices.Equal(fp.Install, []string{"pve-manager", "libssl3", "libnew2"}) || !slices.Equal(fp.Remove, []string{"libold1"}) {
		t.Errorf("full plan = %+v", inv.FullPlan)
	}
}

// Mode full: dist-upgrade, but only with the removals the user allowed.
func TestFullUpgradeApt(t *testing.T) {
	dir := stubs(t)
	inv, log := runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeFull, Remove: []string{"libold1"}})
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	if inv.Status != 0 || !strings.Contains(string(args), "dist-upgrade") || !strings.Contains(string(args), "--force-confold") {
		t.Fatalf("status %d args %q log %s", inv.Status, args, log)
	}
	if !slices.Contains(inv.Plan, "pve-manager") {
		t.Errorf("plan = %v", inv.Plan)
	}
	if inv.FullPlan == nil { // the report afterwards looks like a scan
		t.Error("report without full plan")
	}
	// apt now wants to remove another package: refused
	dir = stubs(t)
	s, _ := Build(model.JobUpgrade, model.JobParams{Mode: model.ModeFull, Remove: []string{"libold1"}})
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(s)
	cmd.Env = append(os.Environ(), "PK95_TEST_PATH="+dir, "STUB_REMOVE=1")
	out, _ := cmd.Output()
	inv = Parse(string(out))
	if inv.Status != 4 || !strings.Contains(inv.Error, "surprise") || strings.Contains(inv.Error, "libold1") {
		t.Errorf("status %d error %q", inv.Status, inv.Error)
	}
	if _, err := os.Stat(filepath.Join(dir, "args")); err == nil {
		t.Error("dist-upgrade ran despite an unexpected removal")
	}
	// names are validated like package names
	if err := Validate(model.JobUpgrade, model.JobParams{Mode: model.ModeFull, Remove: []string{"x; rm -rf /"}}); err == nil {
		t.Error("bad removal name accepted")
	}
}

func TestUpgradeScriptApt(t *testing.T) {
	cases := []struct {
		name string
		p    model.JobParams
		want []string
	}{
		{"security without databases", model.JobParams{Mode: model.ModeSecurity, Exclude: []string{"mariadb-*"}},
			[]string{"libssl3", "openssl", "linux-image-6.1.0-28-amd64"}},
		{"all, held package skipped", model.JobParams{Mode: model.ModeAll},
			[]string{"libssl3", "openssl", "mariadb-server", "linux-image-6.1.0-28-amd64"}},
		{"pattern", model.JobParams{Mode: model.ModePackages, Packages: []string{"open*"}}, []string{"openssl"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := stubs(t)
			// a file matching the pattern must not be expanded by the shell
			_ = os.WriteFile(filepath.Join(dir, "openssl-trap"), nil, 0o644)
			inv, log := runScript(t, dir, model.JobUpgrade, tc.p)
			if !slices.Equal(inv.Plan, tc.want) {
				t.Errorf("plan = %v, want %v (log %s)", inv.Plan, tc.want, log)
			}
			if inv.Status != 0 || !inv.Complete {
				t.Errorf("status %d complete %v", inv.Status, inv.Complete)
			}
			args, _ := os.ReadFile(filepath.Join(dir, "args"))
			if !strings.Contains(string(args), "install --only-upgrade "+strings.Join(tc.want, " ")) {
				t.Errorf("apt-get args = %q", args)
			}
			if !strings.Contains(string(args), "--force-confold") || !strings.Contains(string(args), "--no-remove") {
				t.Errorf("options missing: %q", args)
			}
			// libssl3 was installed automatically: it is marked automatic again
			mark, _ := os.ReadFile(filepath.Join(dir, "automark"))
			if want := slices.Contains(tc.want, "libssl3"); want != (strings.TrimSpace(string(mark)) == "libssl3") {
				t.Errorf("auto marks = %q", mark)
			}
		})
	}
}

// Packages left over from an older release, and a system without a source for security updates.
func TestOffers(t *testing.T) {
	dir := stubs(t)
	etc := t.TempDir()
	osr := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(etc, "os-release"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// the output of apt 3.0: a package of the release, one that is only installed, one that is pinned
	// down but offered, one of another architecture
	if err := os.WriteFile(filepath.Join(dir, "apt-cache"), []byte(`#!/bin/sh
if [ $# -gt 1 ]; then
cat <<'X'
openssl:
  Installed: 3.0.11-1~deb12u2
  Candidate: 3.0.15-1~deb12u1
  Version table:
     3.0.15-1~deb12u1 500
        500 http://security.debian.org/debian-security bookworm-security/main amd64 Packages
 *** 3.0.11-1~deb12u2 100
        100 /var/lib/dpkg/status
libssl1.1:
  Installed: 1.1.1w-0+deb11u1
  Candidate: 1.1.1w-0+deb11u1
  Version table:
 *** 1.1.1w-0+deb11u1 100
        100 /var/lib/dpkg/status
tzdata:
  Installed: 2024a-0+deb12u1
  Candidate: 2024a-0+deb12u1
  Version table:
     2025b-0+deb12u1 -1
         -1 http://deb.debian.org/debian bookworm/main amd64 Packages
 *** 2024a-0+deb12u1 100
        100 /var/lib/dpkg/status
libold1:i386:
  Installed: 1.0-1
  Candidate: 1.0-1
  Version table:
 *** 1.0-1 100
        100 /var/lib/dpkg/status
X
exit 0
fi
echo "Package files:"
echo " 100 /var/lib/dpkg/status"
echo "     release a=now"
echo " 500 http://download.proxmox.com/debian/pve trixie/pve-no-subscription amd64 Packages"
echo "     release o=Proxmox,a=stable,n=trixie,l=Proxmox VE No-Subscription Debian Repository,c=pve-no-subscription,b=amd64"
[ -n "$STUB_SECURITY" ] && echo " 500 $STUB_SECURITY amd64 Packages"
echo "Pinned packages:"
echo "     debian-security-support -> 1:13 with priority 500"
`), 0o755); err != nil {
		t.Fatal(err)
	}
	debian := "ID=debian\nVERSION_ID=\"13\"\n"
	for _, x := range []struct {
		os, source string
		missing    bool
	}{
		{debian, "", true},
		{debian, "http://deb.debian.org/debian trixie/main", true},
		{debian, "http://security.debian.org/debian-security trixie-security/main", false},
		{debian, "https://mirror.example.lan/debian trixie-security/main", false},
		{"ID=ubuntu\nVERSION_ID=\"24.04\"\n", "http://archive.ubuntu.com/ubuntu noble-security/main", false},
		{"ID=debian\n", "http://deb.debian.org/debian sid/main", false}, // no release, no security source
		{"ID=raspbian\nVERSION_ID=\"12\"\n", "", false},
	} {
		osr(x.os)
		inv, log := runScriptEnv(t, dir, model.JobScan, model.JobParams{}, "PK95_TEST_ETC="+etc, "STUB_SECURITY="+x.source)
		if inv.NoSecurity != x.missing || !slices.Equal(inv.Orphans, []string{"libssl1.1", "libold1"}) || !inv.Complete {
			t.Errorf("%q %q: missing %v orphans %v (log %s)", x.os, x.source, inv.NoSecurity, inv.Orphans, log)
		}
	}
}

// The same against the real apt of the machine (CI runs on Ubuntu): most packages have a source, and
// there is one for security updates.
func TestOffersReal(t *testing.T) {
	if _, err := exec.LookPath("apt-cache"); err != nil {
		t.Skip("no apt on this machine")
	}
	lib, err := os.ReadFile("lib.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(string(lib) + "\nPM=apt\nsec installed\ndpkg-query -W -f='${Package}\\n'\npk_offers\nsec end\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	s := Sections(string(out))
	all, orphans := len(nonEmpty(s["installed"])), len(nonEmpty(s["orphans"]))
	t.Logf("%d packages, %d without a source: %.300s", all, orphans, strings.Join(s["orphans"], " "))
	if all < 50 || orphans > all/2 || len(nonEmpty(s["nosecsrc"])) != 0 {
		t.Errorf("%d of %d packages without a source, security source %v", orphans, all, s["nosecsrc"])
	}
}

func TestScanWithoutPackageManager(t *testing.T) {
	dir := t.TempDir()
	s, _ := Build(model.JobScan, model.JobParams{})
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(s)
	// only the base system: no apt, no dnf
	cmd.Env = []string{"PATH=/usr/bin:/bin", "PK95_TEST_PATH=" + dir}
	out, _ := cmd.Output()
	if _, err := exec.LookPath("apt-get"); err == nil {
		t.Skip("apt-get installed on this machine")
	}
	if _, err := exec.LookPath("dnf"); err == nil {
		t.Skip("dnf installed on this machine")
	}
	inv := Parse(string(out))
	if inv.Error == "" || inv.Complete {
		t.Errorf("want error, got %+v", inv)
	}
}

func TestParseDnf(t *testing.T) {
	out := `
@@os
NAME="Rocky Linux"
VERSION_ID="9.4"
ID="rocky"
PRETTY_NAME="Rocky Linux 9.4 (Blue Onyx)"
@@kernel
5.14.0-427.13.1.el9_4.x86_64
x86_64
@@uptime
12345.67 4000.00
@@pkgmgr
dnf
@@virt
container=none
vm=kvm
@@refresh
0
@@installed
openssl-libs	1:3.0.7-27.el9	openssl-3.0.7-27.el9.src.rpm		x86_64
postgresql-server	13.14-1.el9_3	postgresql-13.14-1.el9_3.src.rpm		x86_64
@@held
@@upgradable
openssl-libs	1:3.0.7-27.el9	1:3.0.7-28.el9_4	0	baseos
postgresql-server	13.14-1.el9_3	13.16-1.el9_4	1	appstream
systemd	252-32.el9_4	252-32.el9_4.7	0	baseos
@@advisories
RLSA-2024:6783 Low/Sec.       openssl-libs-1:3.0.7-28.el9_4.x86_64
RLSA-2024:5927 Important/Sec. postgresql-server-13.16-1.el9_4.x86_64
RLSA-2024:9999 security Critical postgresql-server-13.16-1.el9_4.x86_64 2024-09-01
@@reboot
kernel
@@auto
dnf-automatic.timer
@@end
`
	inv := Parse(out)
	if !inv.Complete || inv.OS.ID != "rocky" || inv.OS.VersionID != "9.4" || inv.Uptime != 12345 {
		t.Fatalf("%+v", inv)
	}
	if inv.Installed[0].Source != "openssl" || inv.Installed[1].Source != "postgresql" {
		t.Errorf("sources: %+v", inv.Installed)
	}
	if inv.Container != "" || inv.VM != "kvm" {
		t.Errorf("virt = %q / %q", inv.Container, inv.VM)
	}
	if !inv.RebootRequired() || inv.Reboot != "kernel" {
		t.Errorf("reboot = %q", inv.Reboot)
	}
	u := inv.Upgradable
	if !u[0].Security || u[0].Advisory != "RLSA-2024:6783" || u[0].Severity != "Low" {
		t.Errorf("openssl-libs = %+v", u[0])
	}
	if u[1].Severity != "Critical" || u[1].Advisory != "RLSA-2024:9999" {
		t.Errorf("worst advisory wins: %+v", u[1])
	}
	if u[2].Security {
		t.Errorf("systemd is no security update: %+v", u[2])
	}
	if !slices.Equal(inv.Auto, []string{"dnf-automatic.timer"}) {
		t.Errorf("auto = %v", inv.Auto)
	}
}

func TestParseUpgradeFailure(t *testing.T) {
	inv := Parse("\n@@pkgmgr\napt\n@@plan\nopenssl\n@@status\n100\n")
	if inv.Status != 100 || !slices.Equal(inv.Plan, []string{"openssl"}) || inv.Complete {
		t.Errorf("%+v", inv)
	}
	if Parse("garbage").Complete {
		t.Error("garbage parsed as complete")
	}
}

// dnfStubs fakes a Fedora/Rocky host with dnf5-style advisory lines (with a date column).
func dnfStubs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("dnf", `case " $* " in
*" makecache "*) exit 0 ;;
*" updateinfo "*)
	echo "FEDORA-2025-1 security Important libstdc++-14.2.1-7.fc41.x86_64 2025-01-10 12:00:00"
	echo "FEDORA-2025-2 security Moderate  openssl-libs-1:3.2.2-9.fc41.x86_64 2025-01-11 08:00:00"
	exit 0 ;;
*" repoquery "*)
	printf 'libstdc++\t0:14.2.1-7.fc41\tx86_64\tupdates\n\n'
	printf 'openssl-libs\t1:3.2.2-9.fc41\tx86_64\tupdates\n\n'
	printf 'libstdcxx-other\t0:1.0-2.fc41\tx86_64\tupdates\n\n'
	exit 0 ;;
*" upgrade "*) echo "$@" > "`+dir+`/args"; exit 0 ;;
esac
exit 0
`)
	write("rpm", `case " $* " in
*" -qa "*) printf 'libstdc++\t14.2.1-6.fc41\tgcc-14.2.1-6.fc41.src.rpm\t\tx86_64\n' ;;
*) echo "14.2.1-6.fc41" ;;
esac
`)
	return dir
}

func TestDnfScripts(t *testing.T) {
	if _, err := exec.LookPath("apt-get"); err == nil {
		t.Skip("apt-get installed: the stub dnf would not be chosen")
	}
	dir := dnfStubs(t)
	inv, _ := runScript(t, dir, model.JobScan, model.JobParams{})
	if inv.PkgMgr != "dnf" || len(inv.Upgradable) != 3 {
		t.Fatalf("%+v", inv)
	}
	sec := map[string]bool{}
	for _, u := range inv.Upgradable {
		sec[u.Name] = u.Security
	}
	if !sec["libstdc++"] || !sec["openssl-libs"] || sec["libstdcxx-other"] {
		t.Errorf("security flags = %v", sec)
	}
	inv, _ = runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity, Exclude: []string{"kernel*"}})
	if !slices.Equal(inv.Plan, []string{"libstdc++", "openssl-libs"}) {
		t.Errorf("plan = %v", inv.Plan)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	if !strings.Contains(string(args), "-x kernel* upgrade libstdc++ openssl-libs") {
		t.Errorf("dnf args = %q", args)
	}
}

// A Proxmox VE node: "all" runs a guarded dist-upgrade, exclusions are held meanwhile, the
// enterprise repository without subscription is reported, and guests are counted.
func TestProxmoxScripts(t *testing.T) {
	dir := stubs(t)
	pve := t.TempDir()
	_ = os.WriteFile(filepath.Join(pve, "corosync.conf"), []byte("totem {\n  cluster_name: prod\n}\n"), 0o644)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("pveversion", `echo "pve-manager/8.2.7/3e0176e6bb2ade3b (running kernel: 6.8.12-2-pve)"`)
	write("pvecm", `printf 'Votequorum information\nQuorate:          Yes\n'`)
	write("qm", `printf '      VMID NAME   STATUS     MEM(MB)\n       100 dc01   running    4096\n       101 old    stopped    1024\n       102 web    running    2048\n'`)
	write("pct", `printf 'VMID       Status     Lock         Name\n200        running                 dns\n'`)
	// a running backup and an open console (does not count)
	write("pvenode", `echo '[{"upid":"UPID:a","type":"vzdump","status":""},{"upid":"UPID:b","type":"vncproxy"}]'`)
	write("proxmox-backup-manager", `echo '[{"upid":"UPID:c","worker_type":"backup"},{"upid":"UPID:d","worker_type":"verificationjob"}]'`)
	// never restart this machine: harmless stand-ins for the reboot commands
	write("systemctl", `echo "$@" >> "`+dir+`/reboots"`)
	write("shutdown", `echo "$@" >> "`+dir+`/reboots"`)
	write("setsid", `"$@"`)
	// apt: dist-upgrade simulation, the enterprise repository answers 401
	write("apt-get", `case " $* " in
*" update "*) echo "E: Failed to fetch https://enterprise.proxmox.com/debian/pve/dists/bookworm/InRelease  401  Unauthorized [IP: 1.2.3.4 443]"; exit 100 ;;
*" -s "*)
	echo "Inst pve-manager [8.2.7] (8.3.0 Proxmox:bookworm/pve-no-subscription [amd64])"
	echo "Inst libssl3 [3.0.11-1~deb12u2] (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])"
	[ -n "$STUB_REMOVE" ] && echo "Remv proxmox-ve [8.2.0]"
	exit 0 ;;
*" dist-upgrade "*) echo "$@" > "`+dir+`/args"; exit 0 ;;
*" install "*) echo "$@" > "`+dir+`/args"; exit 0 ;;
esac
exit 1
`)
	write("apt-mark", `case "$1" in
hold|unhold) echo "$@" >> "`+dir+`/holds" ;;
esac
exit 0`)
	run := func(kind string, p model.JobParams, env ...string) Inventory {
		s, _ := Build(kind, p)
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), append([]string{"PK95_TEST_PATH=" + dir, "PK95_TEST_PVE=" + pve, "STUB_PVE=1"}, env...)...)
		out, _ := cmd.Output()
		return Parse(string(out))
	}
	inv := run(model.JobScan, model.JobParams{})
	if inv.PVE == nil || inv.PVE.Product != "pve" || inv.PVE.Version != "8.2.7" || inv.PVE.Cluster != "prod" || inv.PVE.Quorate != "yes" ||
		inv.PVE.VMs != 2 || inv.PVE.CTs != 1 || inv.PVE.Ceph || inv.PVE.Tasks != 1 || inv.PVE.PBS {
		t.Fatalf("pve = %+v", inv.PVE)
	}
	// a Proxmox Backup Server: two running tasks
	pbs := run(model.JobScan, model.JobParams{}, "STUB_PVE=", "STUB_PBS=1")
	if p := pbs.PVE; p == nil || p.Product != "pbs" || p.Version != "3.2.7-1" || !p.PBS || p.Tasks != 2 || p.Cluster != "" {
		t.Errorf("pbs = %+v", p)
	}
	// guarded reboot: two VMs run, the host refuses
	if g := run(model.JobReboot, model.JobParams{Guard: true}); !strings.HasPrefix(g.Error, "Neustart zurückgestellt") || g.Scheduled || g.PVE == nil {
		t.Errorf("guard: %+v", g)
	}
	if !slices.Equal(inv.RepoIssues, []string{"enterprise-unauthorized"}) || inv.Refresh != 100 {
		t.Errorf("repo issues = %v refresh %d", inv.RepoIssues, inv.Refresh)
	}
	if len(inv.Upgradable) != 2 {
		t.Errorf("upgradable = %+v", inv.Upgradable)
	}
	// all updates: dist-upgrade with the excluded package held for the time of the upgrade
	inv = run(model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Exclude: []string{"mariadb-*"}})
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	holds, _ := os.ReadFile(filepath.Join(dir, "holds"))
	if inv.Status != 0 || !strings.Contains(string(args), "dist-upgrade") || !strings.Contains(string(args), "--force-confold") {
		t.Errorf("status %d args %q", inv.Status, args)
	}
	if string(holds) != "hold mariadb-server\nunhold mariadb-server\n" {
		t.Errorf("holds = %q", holds)
	}
	// security only: single packages without removals, as on plain Debian
	_ = os.Remove(filepath.Join(dir, "args"))
	run(model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity})
	args, _ = os.ReadFile(filepath.Join(dir, "args"))
	if !strings.Contains(string(args), "--no-remove") || !strings.Contains(string(args), "install --only-upgrade libssl3") {
		t.Errorf("security args = %q", args)
	}
	// a dist-upgrade that would remove Proxmox itself is refused
	_ = os.Remove(filepath.Join(dir, "args"))
	inv = run(model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "STUB_REMOVE=1")
	if inv.Status != 4 || !strings.Contains(inv.Error, "proxmox-ve") {
		t.Errorf("guard: status %d error %q", inv.Status, inv.Error)
	}
	if _, err := os.Stat(filepath.Join(dir, "args")); err == nil {
		t.Error("dist-upgrade ran despite the removal of proxmox-ve")
	}
}

// fakeProc builds a /proc with processes that map deleted libraries.
func fakeProc(t *testing.T) string {
	t.Helper()
	proc := t.TempDir()
	add := func(pid, maps, cgroup string) {
		d := filepath.Join(proc, pid)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "maps"), []byte(maps), 0o644)
		_ = os.WriteFile(filepath.Join(d, "cgroup"), []byte(cgroup), 0o644)
	}
	old := "7f00-7f10 r-xp 00000000 08:01 1234   /usr/lib/x86_64-linux-gnu/libssl.so.3 (deleted)\n"
	add("1", "5600-5610 r-xp 00000000 08:01 1   /usr/lib/systemd/systemd\n", "0::/init.scope\n")
	add("100", "5600-5610 r-xp 00000000 08:01 2   /usr/sbin/nginx\n"+old, "0::/system.slice/nginx.service\n")
	add("101", old, "0::/system.slice/nginx.service\n")
	add("102", old, "0::/system.slice/dbus.service\n")
	add("103", "7f00-7f10 rw-s 00000000 00:01 9   /tmp/cache (deleted)\n", "0::/system.slice/php8.2-fpm.service\n")
	add("104", "7f00-7f10 r-xp 00000000 08:01 3   /lib/x86_64-linux-gnu/libc.so.6 (deleted)\n", "0::/system.slice/system-getty.slice/getty@tty1.service\n")
	add("105", old, "0::/user.slice/user-1000.slice/session-3.scope\n")
	add("106", "5600-5610 r-xp 00000000 08:01 4   /usr/sbin/cron (deleted)\n", "1:name=systemd:/system.slice/cron.service\n")
	// the script itself (old /bin/sh after an upgrade) runs in the agent's cgroup: not listed
	add("108", "5600-5610 r-xp 00000000 08:01 5   /usr/bin/dash (deleted)\n", "0::/system.slice/pk95patch-agent.service\n")
	add("107", old, "0::/system.slice/system-container\\x2dgetty.slice/container-getty@1.service\n")
	// below a scope or service the names belong to a container, not to the host (audit 12/2026)
	add("109", old, "0::/system.slice/docker-abc.scope/system.slice/sshd.service\n")
	add("110", old, "0::/system.slice/x y.service\n")
	return proc
}

func TestRestartServices(t *testing.T) {
	dir := stubs(t)
	proc := fakeProc(t)
	_ = os.WriteFile(filepath.Join(dir, "systemctl"), []byte(`#!/bin/sh
[ "$1" = restart ] || exit 1
[ "$2" = bad.service ] && exit 1
echo "$@" >> "`+dir+`/restarts"
`), 0o755)
	run := func(kind string, p model.JobParams) Inventory {
		s, err := Build(kind, p)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), "PK95_TEST_PATH="+dir, "PK95_TEST_PROC="+proc)
		out, _ := cmd.Output()
		return Parse(string(out))
	}
	inv := run(model.JobScan, model.JobParams{})
	want := []Service{{Unit: "container-getty@1.service", Protected: true}, {Unit: "cron.service"}, {Unit: "dbus.service", Protected: true},
		{Unit: "getty@tty1.service", Protected: true}, {Unit: "nginx.service"}}
	if !inv.RestartKnown || !slices.Equal(inv.Restart, want) {
		t.Fatalf("restart = %+v", inv.Restart)
	}
	// a restart job: protected services are refused, failures reported
	inv = run(model.JobRestart, model.JobParams{Units: []string{"nginx.service", "dbus.service", "bad.service"}})
	wantR := []Restarted{{"nginx.service", "ok"}, {"dbus.service", "protected"}, {"bad.service", "failed"}}
	if !slices.Equal(inv.Restarted, wantR) || !inv.RestartKnown {
		t.Errorf("restarted = %+v", inv.Restarted)
	}
	// upgrade with restart: the unprotected ones only
	_ = os.Remove(filepath.Join(dir, "restarts"))
	inv = run(model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity, Restart: true})
	got, _ := os.ReadFile(filepath.Join(dir, "restarts"))
	if string(got) != "restart cron.service\nrestart nginx.service\n" || len(inv.Restarted) != 2 {
		t.Errorf("restarts = %q, restarted %+v", got, inv.Restarted)
	}
	// without the option nothing is restarted
	_ = os.Remove(filepath.Join(dir, "restarts"))
	run(model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity})
	if _, err := os.Stat(filepath.Join(dir, "restarts")); err == nil {
		t.Error("restarted without the option")
	}
	for _, bad := range []string{"nginx", "x;reboot.service", "-x.service", "a b.service", "*.service", "a'b.service"} {
		if Validate(model.JobRestart, model.JobParams{Units: []string{bad}}) == nil {
			t.Errorf("unit %q accepted", bad)
		}
	}
	if Validate(model.JobRestart, model.JobParams{Units: []string{`systemd-fsck@dev-disk-by\x2duuid-12.service`}}) != nil {
		t.Error("escaped unit refused")
	}
}

// Patch plan on Proxmox VE: facts of the cluster, guests, migrations (plain and HA), Ceph noout.
func TestPVEPlanScripts(t *testing.T) {
	dir := stubs(t)
	pve := t.TempDir()
	_ = os.WriteFile(filepath.Join(pve, "corosync.conf"), []byte("totem {\n  cluster_name: prod\n}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pve, "ceph.conf"), []byte("[global]\n"), 0o644)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("pveversion", `echo "pve-manager/8.2.7/3e0176e6bb2ade3b (running kernel: 6.8.12-2-pve)"`)
	write("pvecm", `printf 'Quorate:          Yes\nFlags:            Quorate Qdevice\n'`)
	write("qm", `printf '      VMID NAME   STATUS     MEM(MB)\n       100 dc01   running    4096\n       101 old    stopped    1024\n'`)
	write("pct", `printf 'VMID       Status     Lock         Name\n200        running                 dns\n201        stopped    backup       mail\n'`)
	write("pvenode", `echo '[]'`)
	write("pvesr", `printf 'JobID Target\n100-0 local/pve02\n'`)
	write("ha-manager", `case "$1" in
status) echo "quorum OK"; echo "service ct:200 (${STUB_HA_NODE:-pve01}, started)" ;;
migrate) echo "$@" >> "`+dir+`/ha.log" ;;
esac`)
	write("ceph", `case "$*" in
"health --format json") echo '{"status":"HEALTH_WARN","checks":{"OSDMAP_FLAGS":{"severity":"HEALTH_WARN"}},"mutes":[]}' ;;
"osd set noout"|"osd unset noout") echo "$@" >> "`+dir+`/ceph.log" ;;
*) exit 1 ;;
esac`)
	write("pvesh", `case "$1 $2" in
"get /cluster/status") echo '[{"id":"cluster","name":"prod","quorate":1,"type":"cluster"},{"id":"node/pve01","name":"pve01","online":1,"type":"node"},{"id":"node/pve02","name":"pve02","online":1,"type":"node"},{"id":"node/pve03","name":"pve03","online":0,"type":"node"}]' ;;
"get /nodes/pve01/qemu/100/status/current") echo '{"status":"running","vmid":100}' ;;
"get /nodes/pve01/qemu/101/status/current") echo '{"status":"stopped","vmid":101}' ;;
"create /nodes/pve01/qemu/100/migrate") echo "$@" >> "`+dir+`/migrate.log"; echo "UPID:pve01:0001:qmigrate:100:root@pam:" ;;
"create /nodes/pve01/qemu/101/migrate") echo "$@" >> "`+dir+`/migrate.log"; echo "UPID:pve01:0002:qmigrate:101:root@pam:" ;;
"get /nodes/pve01/tasks/UPID:pve01:0001:qmigrate:100:root@pam:/status") echo '{"exitstatus":"OK","status":"stopped"}' ;;
"get /nodes/pve01/tasks/UPID:pve01:0002:qmigrate:101:root@pam:/status") echo '{"exitstatus":"migration aborted","status":"stopped"}' ;;
*) exit 1 ;;
esac`)
	run := func(kind string, p model.JobParams, env ...string) Inventory {
		s, err := Build(kind, p)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), append([]string{"PK95_TEST_PATH=" + dir, "PK95_TEST_PVE=" + pve, "STUB_PVE=1"}, env...)...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, _ := cmd.Output()
		inv := Parse(string(out))
		if inv.PVE == nil {
			t.Fatalf("%s: no pve section\n%s\n%s", kind, out, stderr.String())
		}
		return inv
	}
	inv := run(model.JobScan, model.JobParams{})
	p := inv.PVE
	if p.Node == "" || !p.QDevice || p.HA != 1 || p.Replication != 1 || !p.Ceph || p.CephHealth != "noout" || p.Quorate != "yes" {
		t.Errorf("facts = %+v", p)
	}
	if !slices.Equal(p.Nodes, []PVENode{{"pve01", true}, {"pve02", true}, {"pve03", false}}) {
		t.Errorf("nodes = %+v", p.Nodes)
	}
	want := []Guest{{"qemu", 100, "running", "dc01", false}, {"qemu", 101, "stopped", "old", false}, {"lxc", 200, "running", "dns", true}, {"lxc", 201, "stopped", "mail", false}}
	if !slices.Equal(p.GuestList, want) {
		t.Errorf("guests = %+v", p.GuestList)
	}
	// migrations: a running VM live, a stopped one offline (fails here), the HA container via the HA manager
	inv = run(model.JobPVE, model.JobParams{Action: model.PVEMigrate, Moves: []string{"qemu:100:pve01:pve02", "qemu:101:pve01:pve02", "lxc:200:pve01:pve02"}}, "STUB_HA_NODE=pve02")
	wantM := []Moved{{"qemu", 100, "pve02", true, ""}, {"qemu", 101, "pve02", false, "migration aborted"}, {"lxc", 200, "pve02", true, "HA"}}
	if !slices.Equal(inv.Moved, wantM) {
		t.Errorf("moved = %+v", inv.Moved)
	}
	mig, _ := os.ReadFile(filepath.Join(dir, "migrate.log"))
	if !strings.Contains(string(mig), "create /nodes/pve01/qemu/100/migrate --target pve02 --online 1 --with-local-disks 1\n") ||
		!strings.Contains(string(mig), "create /nodes/pve01/qemu/101/migrate --target pve02\n") {
		t.Errorf("pvesh = %q", mig)
	}
	if ha, _ := os.ReadFile(filepath.Join(dir, "ha.log")); string(ha) != "migrate ct:200 pve02\n" {
		t.Errorf("ha-manager = %q", ha)
	}
	inv = run(model.JobPVE, model.JobParams{Action: model.PVENooutSet})
	if c, _ := os.ReadFile(filepath.Join(dir, "ceph.log")); inv.Ceph != "ok" || string(c) != "osd set noout\n" {
		t.Errorf("noout: %q %q", inv.Ceph, c)
	}
	for _, bad := range []string{"qemu:100:pve01", "vm:100:a:b", "qemu:0:a:b", "qemu:100:a;b:c", "qemu:100:-a:b"} {
		if Validate(model.JobPVE, model.JobParams{Action: model.PVEMigrate, Moves: []string{bad}}) == nil {
			t.Errorf("move %q accepted", bad)
		}
	}
	if Validate(model.JobPVE, model.JobParams{Action: "rm"}) == nil {
		t.Error("unknown action accepted")
	}
}

// One update that needs a removal must not stop the others; a policy full-upgrade with an
// unexpected removal installs the rest without removals.
func TestUpgradeSetsAside(t *testing.T) {
	run := func(p model.JobParams, env ...string) (Inventory, string) {
		dir := stubs(t)
		s, err := Build(model.JobUpgrade, p)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), append([]string{"PK95_TEST_PATH=" + dir}, env...)...)
		out, _ := cmd.Output()
		args, _ := os.ReadFile(filepath.Join(dir, "args"))
		return Parse(string(out)), string(args)
	}
	inv, args := run(model.JobParams{Mode: model.ModeAll}, "STUB_NEEDS_REMOVE=1")
	if !slices.Equal(inv.Skipped, []string{"mariadb-server"}) || slices.Contains(inv.Plan, "mariadb-server") || inv.Status != 0 {
		t.Errorf("skipped %v plan %v status %d", inv.Skipped, inv.Plan, inv.Status)
	}
	if !strings.Contains(args, "install --only-upgrade libssl3 openssl linux-image-6.1.0-28-amd64") {
		t.Errorf("args = %q", args)
	}
	// without the problem nothing is set aside
	if inv, _ := run(model.JobParams{Mode: model.ModeAll}); len(inv.Skipped) != 0 || !slices.Contains(inv.Plan, "mariadb-server") {
		t.Errorf("plain: skipped %v plan %v", inv.Skipped, inv.Plan)
	}
	// policy full-upgrade: apt wants to remove libold1, which the preview did not show
	inv, args = run(model.JobParams{Mode: model.ModeFull, Fallback: true})
	if inv.Status != 0 || inv.Error != "" || strings.Contains(args, "dist-upgrade") || !strings.Contains(args, "install --only-upgrade") {
		t.Errorf("fallback: status %d error %q args %q", inv.Status, inv.Error, args)
	}
}

// Debian major upgrade: the check finds the sources without the new release, the upgrade
// switches the sources (disabling the chosen ones) and backs them up, and refuses removals of
// vital packages with the sources restored.
func TestRelease(t *testing.T) {
	setup := func() (dir, etc, bk string) {
		dir = stubs(t)
		etc, bk = t.TempDir(), t.TempDir()
		_ = os.MkdirAll(filepath.Join(etc, "apt", "sources.list.d"), 0o755)
		_ = os.WriteFile(filepath.Join(etc, "os-release"), []byte("ID=debian\nVERSION_ID=\"12\"\nVERSION_CODENAME=bookworm\n"), 0o644)
		_ = os.WriteFile(filepath.Join(etc, "apt", "sources.list"), []byte("deb http://deb.debian.org/debian bookworm main non-free-firmware\ndeb http://deb.debian.org/debian bookworm-updates main\ndeb http://security.debian.org/debian-security bookworm-security main\n"), 0o644)
		_ = os.WriteFile(filepath.Join(etc, "apt", "sources.list.d", "jellyfin.sources"), []byte("Types: deb\nURIs: https://repo.jellyfin.org/debian\nSuites: bookworm\nComponents: main\n"), 0o644)
		_ = os.WriteFile(filepath.Join(etc, "apt", "sources.list.d", "docker.list"), []byte("deb [signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian bookworm stable\n"), 0o644)
		_ = os.WriteFile(filepath.Join(etc, "apt", "sources.list.d", "old.list"), []byte("# deb http://example.org bookworm main\n"), 0o644)
		write := func(name, body string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		write("dpkg", `case "$1" in --audit) exit 0 ;; --get-selections) echo "openssl install" ;; esac; exit 0`)
		write("apt-get", `case " $* " in
*" update "*)
	files=""
	for a in "$@"; do case $a in Dir::Etc::sourceparts=*) files="$files ${a#*=}/*" ;; Dir::Etc::sourcelist=*) files="$files ${a#*=}" ;; esac; done
	[ -z "$files" ] && files="$PK95_TEST_ETC/apt/sources.list $PK95_TEST_ETC/apt/sources.list.d/*.list $PK95_TEST_ETC/apt/sources.list.d/*.sources"
	if cat $files 2>/dev/null | grep -q 'jellyfin' && cat $files 2>/dev/null | grep -q 'trixie'; then
		echo "E: The repository 'https://repo.jellyfin.org/debian trixie Release' does not have a Release file."; exit 100
	fi
	echo "Hit:1 http://deb.debian.org/debian"; exit 0 ;;
*" -s "*" full-upgrade "*) [ -n "$STUB_REMV" ] && echo "Remv $STUB_REMV [1]"; echo "Remv libold1 [1]"; exit 0 ;;
*" -s "*) exit 0 ;;
*" upgrade "*|*" full-upgrade "*|*" install "*) echo "$@" >> "`+dir+`/apt.log"; exit 0 ;;
esac
exit 1`)
		return
	}
	run := func(dir, etc, bk, kind string, p model.JobParams, env ...string) Inventory {
		s, err := Build(kind, p)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), append([]string{"PK95_TEST_PATH=" + dir, "PK95_TEST_ETC=" + etc, "PK95_TEST_BACKUP=" + bk}, env...)...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, _ := cmd.Output()
		inv := Parse(string(out))
		if inv.Release == nil && inv.Error == "" {
			t.Fatalf("%s: no result\n%s\n%s", kind, out, stderr.String())
		}
		return inv
	}
	p := model.JobParams{From: "bookworm", To: "trixie"}
	dir, etc, bk := setup()
	inv := run(dir, etc, bk, model.JobReleaseCheck, p)
	r := inv.Release
	if r == nil || r.From != "bookworm" || r.To != "trixie" || r.Audit != "ok" || len(r.Free) == 0 {
		t.Fatalf("check = %+v (error %q)", r, inv.Error)
	}
	want := map[string]SourceCheck{
		"sources.list":     {File: "sources.list", Official: true, OK: true},
		"docker.list":      {File: "docker.list", OK: true},
		"jellyfin.sources": {File: "jellyfin.sources", Detail: "E: The repository 'https://repo.jellyfin.org/debian trixie Release' does not have a Release file."},
	}
	if len(r.Sources) != 3 {
		t.Errorf("sources = %+v", r.Sources)
	}
	for _, sc := range r.Sources {
		if sc != want[sc.File] {
			t.Errorf("%s = %+v", sc.File, sc)
		}
	}
	// the check changed nothing
	if b, _ := os.ReadFile(filepath.Join(etc, "apt", "sources.list")); strings.Contains(string(b), "trixie") {
		t.Error("check changed the sources")
	}
	// the upgrade: jellyfin disabled, the rest switched
	p.Disable = []string{"jellyfin.sources"}
	inv = run(dir, etc, bk, model.JobRelease, p)
	if inv.Error != "" || inv.Status != 0 || inv.Release == nil || inv.Release.Backup == "" {
		t.Fatalf("upgrade: error %q status %d release %+v", inv.Error, inv.Status, inv.Release)
	}
	main, _ := os.ReadFile(filepath.Join(etc, "apt", "sources.list"))
	if strings.Count(string(main), "trixie") != 3 || strings.Contains(string(main), "bookworm") {
		t.Errorf("sources.list = %s", main)
	}
	if b, _ := os.ReadFile(filepath.Join(etc, "apt", "sources.list.d", "docker.list")); !strings.Contains(string(b), "debian trixie stable") {
		t.Errorf("docker.list = %s", b)
	}
	if _, err := os.Stat(filepath.Join(etc, "apt", "sources.list.d", "jellyfin.sources.pk95-disabled")); err != nil {
		t.Error("jellyfin not disabled")
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "apt.log")); !strings.Contains(string(log), "upgrade --without-new-pkgs") || !strings.Contains(string(log), "--force-confold full-upgrade") {
		t.Errorf("apt = %s", log)
	}
	if b, err := os.ReadFile(filepath.Join(inv.Release.Backup, "sources.list")); err != nil || !strings.Contains(string(b), "bookworm") {
		t.Errorf("backup: %v %s", err, b)
	}
	// without disabling jellyfin the new lists fail: sources restored, nothing installed
	dir, etc, bk = setup()
	p.Disable = nil
	inv = run(dir, etc, bk, model.JobRelease, p)
	if !strings.Contains(inv.Error, "Paketlisten für trixie") {
		t.Errorf("failing source: %q", inv.Error)
	}
	if b, _ := os.ReadFile(filepath.Join(etc, "apt", "sources.list")); !strings.Contains(string(b), "bookworm") {
		t.Error("sources not restored")
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "apt.log")); strings.Contains(string(log), "without-new-pkgs") {
		t.Error("upgraded despite the failing source")
	}
	// a vital package would go: refused, restored
	dir, etc, bk = setup()
	p.Disable = []string{"jellyfin.sources"}
	inv = run(dir, etc, bk, model.JobRelease, p, "STUB_REMV=openssh-server")
	if !strings.Contains(inv.Error, "openssh-server") {
		t.Errorf("vital removal: %q", inv.Error)
	}
	if _, err := os.Stat(filepath.Join(etc, "apt", "sources.list.d", "jellyfin.sources")); err != nil {
		t.Error("disabled source not restored")
	}
	// wrong release: refused
	dir, etc, bk = setup()
	if inv := run(dir, etc, bk, model.JobReleaseCheck, model.JobParams{From: "bullseye", To: "bookworm"}); !strings.Contains(inv.Error, "nicht mit") {
		t.Errorf("wrong release: %q", inv.Error)
	}
	for _, bad := range []model.JobParams{{From: "bookworm", To: "forky"}, {From: "bookworm", To: "trixie", Disable: []string{"../x.list"}}, {From: "bookworm", To: "trixie", Disable: []string{"sources.list"}}} {
		if Validate(model.JobRelease, bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// Releasing a lock runs apt-mark and then a complete scan.
func TestHold(t *testing.T) {
	dir := stubs(t)
	inv, _ := runScript(t, dir, model.JobHold, model.JobParams{Action: "unhold", Packages: []string{"tzdata"}})
	if !inv.Complete || len(inv.Installed) == 0 {
		t.Errorf("no scan after unhold: %+v", inv)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "holds")); string(b) != "unhold tzdata\n" {
		t.Errorf("apt-mark = %q", b)
	}
	for _, bad := range []model.JobParams{{Action: "unhold", Packages: []string{"tz*"}}, {Action: "purge", Packages: []string{"tzdata"}}, {Action: "hold"}} {
		if Validate(model.JobHold, bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	// a full-upgrade that installs nothing (held dependency) is reported as such
	if fp := Parse("\n@@fullplan\nnone\n@@end\n").FullPlan; fp == nil || len(fp.Install) != 0 {
		t.Errorf("none = %+v", fp)
	}
}

// A download error (mirror being synced) is retried after refreshing the lists; other errors not.
func TestDownloadRetry(t *testing.T) {
	run := func(failures int, msg string) (Inventory, int) {
		dir := stubs(t)
		apt, _ := os.ReadFile(filepath.Join(dir, "apt-get"))
		// the first <failures> installs fail with msg
		stub := strings.Replace(string(apt), `*" install "*) echo "$@" > "`+dir+`/args";`, `*" install "*)
	n=$(cat "`+dir+`/tries" 2>/dev/null || echo 0); n=$((n + 1)); echo $n > "`+dir+`/tries"
	if [ $n -le `+strconv.Itoa(failures)+` ]; then echo "`+msg+`" >&2; exit 100; fi
	echo "$@" > "`+dir+`/args";`, 1)
		if stub == string(apt) {
			t.Fatal("stub not patched")
		}
		_ = os.WriteFile(filepath.Join(dir, "apt-get"), []byte(stub), 0o755)
		s, _ := Build(model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity})
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), "PK95_TEST_PATH="+dir, "PK95_TEST_RETRY_WAIT=0")
		out, _ := cmd.Output()
		b, _ := os.ReadFile(filepath.Join(dir, "tries"))
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return Parse(string(out)), n
	}
	hash := "E: Failed to fetch http://repository.netdata.cloud/x.deb  Hash Sum mismatch"
	if inv, n := run(1, hash); inv.Status != 0 || n != 2 {
		t.Errorf("one mirror error: status %d tries %d", inv.Status, n)
	}
	if inv, n := run(5, hash); inv.Status != 100 || n != 3 {
		t.Errorf("lasting mirror error: status %d tries %d", inv.Status, n)
	}
	if inv, n := run(1, "E: Sub-process /usr/bin/dpkg returned an error code (1)"); inv.Status != 100 || n != 1 {
		t.Errorf("dpkg error retried: status %d tries %d", inv.Status, n)
	}
}

// Update blocks: the blocked version is left out and held for the run (released afterwards);
// another version of the package is not blocked.
func TestBlock(t *testing.T) {
	dir := stubs(t)
	inv, log := runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Block: []string{"mariadb-*@10.11.9", "openssl@3.0.14"}})
	if slices.Contains(inv.Plan, "mariadb-server") || !slices.Contains(inv.Plan, "openssl") {
		t.Errorf("plan = %v (log %s)", inv.Plan, log)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "holds")); string(b) != "hold mariadb-server\nunhold mariadb-server\n" {
		t.Errorf("holds = %q", b)
	}
	if !strings.Contains(log, "Update-Sperre") {
		t.Errorf("log = %s", log)
	}
	cases := []struct {
		pat, ver, name, nv string
		want               bool
	}{
		{"php8.4-*", "8.4.24", "php8.4-fpm", "8.4.24-1+0~20251121.1+debian12~1.gbp1", true},
		{"php8.4-*", "8.4.24", "php8.4-fpm", "1:8.4.24-1", true},
		{"php8.4-*", "8.4.24", "php8.4-fpm", "8.4.240-1", false},
		{"php8.4-*", "8.4.24", "php8.4-fpm", "8.4.25-1", false},
		{"php8.4-*", "", "php8.4-cli", "8.4.25-1", true},
		{"php8.4-*", "", "php8.3-cli", "8.3.9-1", false},
	}
	for _, c := range cases {
		if got := BlockMatches(c.pat, c.ver, c.name, c.nv); got != c.want {
			t.Errorf("%+v = %v", c, got)
		}
	}
	for _, bad := range []string{"php", "php@8;rm", "a b@1", "@1"} {
		if Validate(model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Block: []string{bad}}) == nil {
			t.Errorf("block %q accepted", bad)
		}
	}
}

// Docker: scans list the containers; the docker job pulls and recreates a Compose service in
// its project directory (taken from the container labels).
func TestDockerScripts(t *testing.T) {
	dir := stubs(t)
	proj, _ := filepath.EvalSymlinks(t.TempDir())
	_ = os.WriteFile(filepath.Join(proj, "compose.yaml"), []byte("services: {}\n"), 0o644)
	stub := `case "$*" in
"ps -aq") echo c1; echo c2 ;;
"compose version") echo "Docker Compose version v2.29" ;;
image\ inspect\ *.Created*sha256:i1) printf '%s\n' created=2026-12-01T10:00:00Z org.opencontainers.image.version=1.32.4 'org.opencontainers.image.title=a|b' 'EVIL_VERSION=1|x' SECRET=abc NODE_VERSION=20.1 '@@end' ;;
image\ inspect\ *.Created*) exit 1 ;;
inspect\ --format\ *Name*) echo "/vaultwarden|vaultwarden/server:latest|sha256:i1|running|\"vaultwarden\"|\"vaultwarden\""; echo "/builder|myapp:dev|sha256:i2|exited|-|-"; printf '%s\n' '/evil|x|sha256:i2|running|"a\n@@end"|"b|c"' ;;
"image inspect --format {{join .RepoDigests \" \"}} sha256:i1") echo "vaultwarden/server@sha256:old" ;;
"image inspect --format {{join .RepoDigests \" \"}} sha256:i2") echo "" ;;
ps\ -a\ --filter\ label=com.docker.compose.project=vaultwarden*) echo c1 ;;
ps\ -a\ --filter\ label=com.docker.compose.project=evil*) echo c9 ;;
ps\ -a\ --filter*) ;;
"inspect --format {{.Image}} c9") echo sha256:i9 ;;
image\ inspect\ *sha256:i9) echo "/srv/volume" ;;
inspect\ *c9) echo "/srv/volume" ;;
image\ inspect\ *com.docker.compose*) ;;
*working_dir*) echo "` + proj + `" ;;
*config_files*) echo "` + proj + `/compose.yaml" ;;
*{{.Image}}*) echo sha256:i1 ;;
*State.Status*) echo running ;;
compose\ *) echo "$*" >> "` + dir + `/compose.log" ;;
esac
exit 0`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\n"+stub), 0o755); err != nil {
		t.Fatal(err)
	}
	inv, log := runScript(t, dir, model.JobScan, model.JobParams{})
	want := []Container{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", ImageID: "sha256:i1", State: "running", Project: "vaultwarden", Service: "vaultwarden", Digests: []string{"vaultwarden/server@sha256:old"}},
		{Name: "builder", Image: "myapp:dev", ImageID: "sha256:i2", State: "exited"},
	}
	if !inv.DockerKnown || len(inv.Docker) != 3 || inv.Docker[0].Name != want[0].Name || inv.Docker[0].Project != "vaultwarden" ||
		!slices.Equal(inv.Docker[0].Digests, want[0].Digests) || inv.Docker[1].Project != "" || inv.Docker[2].Project != "" || inv.Docker[2].Service != "" || len(inv.Docker[1].Digests) != 0 {
		t.Fatalf("docker = %+v (log %s)", inv.Docker, log)
	}
	// what the image says about itself: known keys with harmless values only
	if f := inv.Docker[0].Facts; len(f) != 3 || f["created"] != "2026-12-01T10:00:00Z" || f["org.opencontainers.image.version"] != "1.32.4" || f["NODE_VERSION"] != "20.1" || inv.Docker[1].Facts != nil {
		t.Errorf("facts = %v, %v", f, inv.Docker[1].Facts)
	}
	ds, _ := Build(model.JobDocker, model.JobParams{Targets: []string{"vaultwarden/vaultwarden", "gone/app", "evil/app"}})
	runDocker := func() Inventory {
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(ds)
		cmd.Env = append(os.Environ(), "PK95_TEST_PATH="+dir, "PK95_TEST_DC_UID="+strconv.Itoa(os.Getuid()))
		out, _ := cmd.Output()
		return Parse(string(out))
	}
	// a compose file others can write: root must not run it (audit 12/2026)
	_ = os.Chmod(filepath.Join(proj, "compose.yaml"), 0o666)
	if inv := runDocker(); len(inv.DockerUpdated) != 3 || inv.DockerUpdated[0].OK || !strings.Contains(inv.DockerUpdated[0].Detail, "Compose-Datei") {
		t.Errorf("writable compose file: %+v", inv.DockerUpdated)
	}
	_ = os.Chmod(filepath.Join(proj, "compose.yaml"), 0o644)
	if cl, _ := os.ReadFile(filepath.Join(dir, "compose.log")); len(cl) > 0 {
		t.Errorf("compose ran on a writable file: %s", cl)
	}
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(ds)
	cmd.Env = append(os.Environ(), "PK95_TEST_PATH="+dir, "PK95_TEST_DC_UID="+strconv.Itoa(os.Getuid()))
	out, _ := cmd.Output() // exit 1: one service failed
	inv = Parse(string(out))
	// evil: the project directory comes from a label of the image
	if len(inv.DockerUpdated) != 3 || !inv.DockerUpdated[0].OK || inv.DockerUpdated[1].OK || inv.DockerUpdated[2].OK || !strings.Contains(inv.DockerUpdated[2].Detail, "aus dem Image") {
		t.Errorf("updated = %+v (log %s)", inv.DockerUpdated, log)
	}
	cl, _ := os.ReadFile(filepath.Join(dir, "compose.log"))
	if !strings.Contains(string(cl), "compose -p vaultwarden --project-directory "+proj+" -f "+proj+"/compose.yaml pull vaultwarden") ||
		!strings.Contains(string(cl), "up -d --no-deps vaultwarden") {
		t.Errorf("compose = %s", cl)
	}
	for _, bad := range []string{"Vault/x", "a", "a/b c", "../x/y", "a/-x"} {
		if Validate(model.JobDocker, model.JobParams{Targets: []string{bad}}) == nil {
			t.Errorf("target %q accepted", bad)
		}
	}
}

// Ubuntu: the check asks do-release-upgrade whether the release is offered; the upgrade runs it.
func TestReleaseUbuntu(t *testing.T) {
	dir := stubs(t)
	etc, bk := t.TempDir(), t.TempDir()
	_ = os.MkdirAll(filepath.Join(etc, "apt", "sources.list.d"), 0o755)
	_ = os.WriteFile(filepath.Join(etc, "os-release"), []byte("ID=ubuntu\nVERSION_ID=\"22.04\"\nVERSION_CODENAME=jammy\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "dpkg"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "apt-get"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "do-release-upgrade"), []byte(`#!/bin/sh
case "$*" in
-c) echo "Checking for a new Ubuntu release"; [ -n "$STUB_OFFER" ] && echo "New release '24.04.1 LTS' available." ;;
*) echo "$*" > "`+dir+`/dru.log"; sed -i.bak 's/jammy/noble/' "`+etc+`/os-release" ;;
esac
exit 0
`), 0o755)
	run := func(kind string, env ...string) Inventory {
		s, err := Build(kind, model.JobParams{From: "jammy", To: "noble"})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(s)
		cmd.Env = append(os.Environ(), append([]string{"PK95_TEST_PATH=" + dir, "PK95_TEST_ETC=" + etc, "PK95_TEST_BACKUP=" + bk}, env...)...)
		out, _ := cmd.Output()
		return Parse(string(out))
	}
	if r := run(model.JobReleaseCheck).Release; r == nil || r.Tool != "do-release-upgrade" || r.Offer != "no" {
		t.Errorf("not offered: %+v", r)
	}
	if r := run(model.JobReleaseCheck, "STUB_OFFER=1").Release; r == nil || r.Offer != "yes" || r.Audit != "ok" {
		t.Errorf("offered: %+v", r)
	}
	inv := run(model.JobRelease)
	if inv.Error != "" || inv.Status != 0 || inv.Release == nil {
		t.Errorf("upgrade: error %q status %d", inv.Error, inv.Status)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "dru.log")); !strings.Contains(string(b), "DistUpgradeViewNonInteractive") {
		t.Errorf("do-release-upgrade = %q", b)
	}
}

// Hook scripts: pre-upgrade runs before, post-upgrade after with the result; a failing pre
// script stops the installation; unsafe (group-writable) scripts are skipped.
func TestUpgradeHooks(t *testing.T) {
	for _, fail := range []bool{false, true} {
		dir := stubs(t)
		hooks := filepath.Join(dir, "hooks")
		mk := func(phase, name, body string, mode os.FileMode) {
			d := filepath.Join(hooks, phase+".d")
			_ = os.MkdirAll(d, 0o755)
			f := filepath.Join(d, name)
			if err := os.WriteFile(f, []byte("#!/bin/sh\n"+body+"\n"), mode); err != nil {
				t.Fatal(err)
			}
			_ = os.Chmod(f, mode)
		}
		_ = os.MkdirAll(hooks, 0o755)
		_ = os.Chmod(hooks, 0o755)
		code := "0"
		if fail {
			code = "3"
		}
		mk("pre-upgrade", "10-maint", `echo "pre $PK95_PHASE $PK95_PACKAGES" >> "`+dir+`/hooklog"; exit `+code, 0o755)
		mk("pre-upgrade", "README.md", "exit 1", 0o755)
		mk("post-upgrade", "90-done", `echo "post $PK95_RESULT" >> "`+dir+`/hooklog"`, 0o755)
		mk("post-upgrade", "50-unsafe", `echo unsafe >> "`+dir+`/hooklog"`, 0o777)
		// a name with line breaks must not open report sections (audit 12/2026)
		mk("post-upgrade", "x\n@@installed\nzzfake\t9.9.9-1\tzzfake\t9.9.9-1\tamd64\n@@hooks\ny", "exit 0", 0o777)
		_ = os.Chmod(filepath.Join(hooks, "post-upgrade.d"), 0o755)
		_ = os.Chmod(filepath.Join(hooks, "pre-upgrade.d"), 0o755)
		inv, log := runScriptEnv(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"openssl"}},
			"PK95_TEST_HOOKS="+hooks, "PK95_TEST_HOOKS_UID="+strconv.Itoa(os.Getuid()), "ALLOW_EXIT=1")
		hl, _ := os.ReadFile(filepath.Join(dir, "hooklog"))
		args, _ := os.ReadFile(filepath.Join(dir, "args"))
		state := map[string]string{}
		for _, h := range inv.Hooks {
			state[h.Phase+"/"+h.Name] = h.State
		}
		if fail {
			if string(hl) != "pre pre-upgrade openssl\n" || len(args) > 0 || !strings.Contains(inv.Error, "pre-upgrade/10-maint") || inv.Status != 6 {
				t.Errorf("failing pre hook: log %q args %q error %q status %d", hl, args, inv.Error, inv.Status)
			}
			if state["pre-upgrade/10-maint"] != "3" || state["post-upgrade/90-done"] != "ready" {
				t.Errorf("hooks = %v", state)
			}
			continue
		}
		if string(hl) != "pre pre-upgrade openssl\npost 0\n" || !strings.Contains(string(args), "openssl") {
			t.Errorf("hooks ran: %q args %q\n%s", hl, args, log)
		}
		for _, p := range inv.Installed {
			if p.Name == "zzfake" {
				t.Errorf("hook file name forged an installed package")
			}
		}
		if !inv.HooksKnown || state["pre-upgrade/10-maint"] != "0" || state["post-upgrade/90-done"] != "0" || state["post-upgrade/50-unsafe"] != "unsafe" || state["post-upgrade/x?@@installed?zzfake?9.9.9-1?zzfake?9.9.9-1?amd64?@@hooks?y"] != "unsafe" || len(inv.Hooks) != 4 {
			t.Errorf("hooks = %+v", inv.Hooks)
		}
	}
}

// Web applications: the scan finds WordPress, Nextcloud and Nextcloud AIO; the app job updates
// them as the owner of the files (runuser) with a database backup first (WordPress).
func TestAppScripts(t *testing.T) {
	dir := stubs(t)
	bk, logf := t.TempDir(), filepath.Join(dir, "calls.log")
	root, _ := filepath.EvalSymlinks(t.TempDir()) // macOS: /var is a link
	mk := func(p, body string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		if err := os.WriteFile(filepath.Join(root, p), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("site1/wp-includes/version.php", "<?php\n$wp_version = '6.5.2';\n")
	mk("site1/wp-content/old/wp-includes/version.php", "<?php\n$wp_version = '4.0';\n") // pruned
	mk("my site/wp-includes/version.php", "<?php\n$wp_version = '6.0';\n")              // space: skipped
	mk("cloud/occ", "<?php\n")
	mk("cloud/version.php", "<?php\n$OC_VersionString = '29.0.4';\n")
	mk("cloud/updater/updater.phar", "")
	mk("cloud/config/config.php", "<?php\n$CONFIG = array (\n  'overwrite.cli.url' => 'https://cloud.example.de',\n  'maintenance' => false,\n);\n")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("runuser", `echo "runuser $2" >> "`+logf+`"; shift 3; exec "$@"`)
	write("wp", `shift 2; echo "wp $*" >> "`+logf+`"
case "$*" in
"core check-update"*) echo 6.5.5 ;;
"plugin list"*) echo akismet; echo wordpress-seo ;;
"theme list"*) ;;
"option get home"*) echo https://www.example.de ;;
"db export -"*) echo "-- dump" ;;
"core update") printf '<?php\n$wp_version = %s;\n' "'6.5.5'" > "`+root+`/site1/wp-includes/version.php" ;;
esac
exit 0`)
	write("php", `echo "php $*" >> "`+logf+`"
case "$*" in
*occ\ update:check) echo "Nextcloud 29.0.8 is available. Get more information on how to update at https://docs.nextcloud.com/."; echo "Update for calendar to version 4.7.16 is available." ;;
*occ\ status*) echo '{"installed":true,"version":"29.0.8.1","maintenance":false,"needsDbUpgrade":false}' ;;
*updater.phar*) printf '<?php\n$OC_VersionString = %s;\n' "'29.0.8'" > "`+root+`/cloud/version.php" ;;
esac
exit 0`)
	write("docker", `echo "docker $*" >> "`+logf+`"
case "$*" in
"inspect nextcloud-aio-mastercontainer") exit 0 ;;
*cat\ /var/www/html/version.php) printf '<?php\n$OC_VersionString = %s;\n' "'30.0.1'" ;;
*configuration.json) echo '{"domain":"cloud2.example.de","borg_backup_host_location":"/mnt/backup"}' ;;
*{{.Image}}*) echo sha256:m1 ;;
*State.Status*) echo running/healthy ;;
esac
exit 0`)
	env := []string{"PK95_TEST_APPS=" + root, "PK95_TEST_BACKUP=" + bk, "PK95_TEST_WAIT=0"}
	inv, log := runScriptEnv(t, dir, model.JobScan, model.JobParams{}, env...)
	if !inv.AppsKnown || len(inv.Apps) != 3 {
		t.Fatalf("apps = %+v\nlog %s", inv.Apps, log)
	}
	wp, nc, aio := inv.Apps[1], inv.Apps[0], inv.Apps[2] // sorted by path: cloud, site1
	me := strings.TrimSpace(func() string { o, _ := exec.Command("id", "-un").Output(); return string(o) }())
	if wp.Kind != AppWordPress || wp.Path != root+"/site1" || wp.Version != "6.5.2" || wp.New != "6.5.5" || wp.Plugins != 2 || wp.Themes != 0 ||
		wp.Owner != me || wp.Name != "https://www.example.de" || wp.Note != "" {
		t.Errorf("wordpress = %+v", wp)
	}
	if nc.Kind != AppNextcloud || nc.Version != "29.0.4" || nc.New != "29.0.8" || nc.Plugins != 1 || nc.Themes != -1 || nc.Name != "https://cloud.example.de" {
		t.Errorf("nextcloud = %+v", nc)
	}
	if aio.Kind != AppAIO || aio.Version != "30.0.1" || aio.Note != "backup" || aio.Name != "cloud2.example.de" || aio.Target() != "aio" {
		t.Errorf("aio = %+v", aio)
	}
	p := model.JobParams{Action: model.AppAll, Backup: true, Targets: []string{wp.Target(), nc.Target(), "aio"}}
	inv, log = runScriptEnv(t, dir, model.JobApp, p, env...)
	if len(inv.AppUpdated) != 3 {
		t.Fatalf("updated = %+v\nlog %s", inv.AppUpdated, log)
	}
	for i, want := range []AppUpdated{
		{Target: wp.Target(), OK: true, Detail: "mit Plugins und Themes", From: "6.5.2", To: "6.5.5"},
		{Target: nc.Target(), OK: true, Detail: "mit Apps", From: "29.0.4", To: "29.0.8"},
		{Target: "aio", OK: true, Detail: "Container erneuert", From: "30.0.1", To: "30.0.1"},
	} {
		if inv.AppUpdated[i] != want {
			t.Errorf("updated[%d] = %+v, want %+v", i, inv.AppUpdated[i], want)
		}
	}
	if len(inv.Apps) != 3 || inv.Apps[1].Version != "6.5.5" {
		t.Errorf("apps afterwards = %+v", inv.Apps)
	}
	calls, _ := os.ReadFile(logf)
	for _, w := range []string{"runuser " + me, "wp core update", "wp core update-db", "wp plugin update --all", "wp theme update --all",
		"updater.phar --no-interaction", "occ app:update --all", "docker exec --env AUTOMATIC_UPDATES=1 --env DAILY_BACKUP=1 nextcloud-aio-mastercontainer /daily-backup.sh"} {
		if !strings.Contains(string(calls), w) {
			t.Errorf("missing call %q in\n%s", w, calls)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(bk, "wordpress", "wp*.sql*")); len(m) != 1 {
		t.Errorf("backups = %v", m)
	}
	// only the core: no plugin updates
	_ = os.WriteFile(logf, nil, 0o644)
	inv, _ = runScriptEnv(t, dir, model.JobApp, model.JobParams{Action: model.AppCore, Targets: []string{wp.Target()}}, env...)
	if calls, _ := os.ReadFile(logf); strings.Contains(string(calls), "plugin update") || len(inv.AppUpdated) != 1 || !inv.AppUpdated[0].OK {
		t.Errorf("core only: %+v\n%s", inv.AppUpdated, calls)
	}
	// the owner's code may not hold the job (audit 12/2026): all calls of a site share one budget
	_ = os.WriteFile(logf, nil, 0o644)
	write("wp", `shift 2; echo "wp $*" >> "`+logf+`"
case "$*" in
"core update") sleep 3 ;;
"db export -"*) echo "-- dump" ;;
esac
exit 0`)
	inv, _ = runScriptEnv(t, dir, model.JobApp, model.JobParams{Action: model.AppAll, Targets: []string{wp.Target()}}, append(env, "PK95_TEST_APP_BUDGET=2", "ALLOW_EXIT=1")...)
	if calls, _ := os.ReadFile(logf); len(inv.AppUpdated) != 1 || inv.AppUpdated[0].OK || strings.Contains(string(calls), "plugin update") && !strings.Contains(inv.AppUpdated[0].Detail, "40 Minuten") {
		t.Errorf("budget: %+v\n%s", inv.AppUpdated, calls)
	}
	for _, bad := range []string{"wordpress:site", "wordpress:/a/../b", "nextcloud:/a b", "joomla:/x", "aio2", "wordpress:/a;b", "nextcloud:/-x/../y", "wordpress:/a/./b"} {
		if Validate(model.JobApp, model.JobParams{Action: model.AppCore, Targets: []string{bad}}) == nil {
			t.Errorf("target %q accepted", bad)
		}
	}
	if Validate(model.JobApp, model.JobParams{Action: "plugins", Targets: []string{"aio"}}) == nil {
		t.Error("unknown action accepted")
	}
}

// Installations of which somebody else controls a part must not run as their owner.
func TestAppsUnsafe(t *testing.T) {
	dir := stubs(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	logf := filepath.Join(dir, "calls.log")
	write := func(p, body string, mode os.FileMode) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "runuser"), "#!/bin/sh\necho \"$*\" >> '"+logf+"'\n", 0o755)
	write(filepath.Join(dir, "php"), "#!/bin/sh\n", 0o755)
	write(filepath.Join(dir, "wp"), "#!/bin/sh\n", 0o755)
	// files below …/victim/ belong to www-data (33), the rest to the test user (= the attacker)
	write(filepath.Join(dir, "ls"), `#!/bin/sh
for p; do :; done
d=$(cd "$(dirname "$p")" 2>/dev/null && pwd -P)/$(basename "$p")
case $d in
*/victim/*) /bin/ls "$@" | awk -v o="$([ "$1" = -ldn ] && echo 33 || echo www-data)" '{ $3 = o; print }' ;;
*) exec /bin/ls "$@" ;;
esac
`, 0o755)
	nc := func(name string) string {
		p := filepath.Join(root, name)
		write(p+"/occ", "<?php\n", 0o644)
		write(p+"/version.php", "<?php\n$OC_VersionString = '29.0.4';\n", 0o644)
		return p
	}
	conf := "<?php\n$CONFIG = array (\n  'overwrite.cli.url' => 'https://victim.example.de',\n);\n"
	write(root+"/victim/conf/config.php", conf, 0o644)
	if err := os.Symlink(root+"/victim/conf", nc("a-link")+"/config"); err != nil {
		t.Fatal(err)
	}
	write(nc("b-open")+"/config/config.php", conf, 0o644)
	_ = os.Chmod(root+"/b-open", 0o777)
	write(nc("c-file")+"/config/config.php", conf, 0o644)
	_ = os.Chmod(root+"/c-file/occ", 0o666)
	write(root+"/d-wp/wp-includes/version.php", "<?php\n$wp_version = '6.5.2';\n", 0o644)
	write(root+"/d-wp/wp-config.php", "<?php\n", 0o644)
	_ = os.Chmod(root+"/d-wp/wp-config.php", 0o666)
	write(nc("e-good")+"/config/config.php", conf, 0o644)
	// a named pipe instead of a file: the scan must not wait for it
	write(nc("f-pipe")+"/config/config.php", conf, 0o644)
	_ = os.Remove(root + "/f-pipe/version.php")
	if out, err := exec.Command("mkfifo", root+"/f-pipe/version.php").CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v %s", err, out)
	}
	// code directories below the entry files count too (audit 12/2026): a plugin directory
	// writable for everyone lets any local user put code there
	write(root+"/g-wp/wp-includes/version.php", "<?php\n$wp_version = '6.5.2';\n", 0o644)
	write(root+"/g-wp/wp-config.php", "<?php\n", 0o644)
	write(root+"/g-wp/wp-content/mu-plugins/x.php", "<?php\n", 0o644)
	_ = os.Chmod(root+"/g-wp/wp-content/mu-plugins", 0o777)
	inv, log := runScriptEnv(t, dir, model.JobScan, model.JobParams{}, "PK95_TEST_APPS="+root)
	if len(inv.Apps) != 6 {
		t.Fatalf("apps = %+v\nlog %s", inv.Apps, log)
	}
	for i, a := range inv.Apps {
		want := "unsafe"
		if i == 4 {
			want = ""
		}
		if a.Note != want || (want != "" && a.Name != "") {
			t.Errorf("%s: note %q name %q, want note %q", a.Path, a.Note, a.Name, want)
		}
	}
	calls, _ := os.ReadFile(logf)
	if n := strings.Count(string(calls), "\n"); n != 1 || !strings.Contains(string(calls), "env HOME=/nonexistent php "+root+"/e-good/occ update:check") {
		t.Errorf("calls = %s", calls)
	}
	var targets []string
	for _, a := range inv.Apps[:4] {
		targets = append(targets, a.Target())
	}
	_ = os.Remove(logf)
	inv, _ = runScriptEnv(t, dir, model.JobApp, model.JobParams{Action: model.AppAll, Targets: targets}, "PK95_TEST_APPS="+root+"/none", "PK95_TEST_BACKUP="+t.TempDir(), "ALLOW_EXIT=1")
	if len(inv.AppUpdated) != 4 || slices.ContainsFunc(inv.AppUpdated, func(u AppUpdated) bool { return u.OK || !strings.Contains(u.Detail, "andere Benutzer") }) {
		t.Errorf("updated = %+v", inv.AppUpdated)
	}
	if calls, err := os.ReadFile(logf); err == nil {
		t.Errorf("code of an unsafe installation ran: %s", calls)
	}
}

// The package log: dpkg.log (also rotated) and apt/history.log, local times converted, from Since on.
func TestPkgLogApt(t *testing.T) {
	dir, logs := stubs(t), t.TempDir()
	if runtime.GOOS == "darwin" { // GNU date -d @N and -f FILE
		stub := `#!/usr/bin/perl
use POSIX qw(strftime mktime);
my ($mode, $arg, $fmt);
while (@ARGV) { my $a = shift; if ($a eq '-d' || $a eq '-f') { $mode = $a; $arg = shift } else { $fmt = substr($a, 1) } }
if (!$mode) { print strftime($fmt, localtime), "\n"; exit }
if ($mode eq '-d') { $arg =~ s/^@//; print strftime($fmt, localtime($arg)), "\n"; exit }
open(my $f, '<', $arg); while (<$f>) { /^(\d+)-(\d+)-(\d+) (\d+):(\d+):(\d+)$/ or next; print strftime($fmt, localtime(mktime($6, $5, $4, $3, $2 - 1, $1 - 1900, 0, 0, -1))), "\n" }
`
		if err := os.WriteFile(filepath.Join(dir, "date"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	at := func(sec int) string { return base.Add(time.Duration(sec) * time.Second).Format("2006-01-02 15:04:05") }
	apt := func(sec int) string { return strings.Replace(at(sec), " ", "  ", 1) } // history.log has two blanks
	_ = os.MkdirAll(filepath.Join(logs, "apt"), 0o755)
	put := func(name, s string, gz bool) {
		b := []byte(s)
		if gz {
			var z bytes.Buffer
			w := gzip.NewWriter(&z)
			_, _ = w.Write(b)
			_ = w.Close()
			b = z.Bytes()
		}
		if err := os.WriteFile(filepath.Join(logs, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("dpkg.log.2.gz", at(-86400)+" install curl:amd64 <none> 7.1\n"+base.AddDate(-2, 0, 0).Format("2006-01-02 15:04:05")+" install ancient:all <none> 1\n", true)
	put("dpkg.log", at(0)+" startup archives unpack\n"+at(1)+" upgrade curl:amd64 7.1 7.2\n"+at(1)+" status unpacked curl:amd64 7.2\n"+at(2)+" upgrade same:all 1 1\n"+
		at(600)+" remove nano:amd64 8.0 <none>\n"+at(600)+" purge nano:amd64 8.0 <none>\n"+at(900)+" install local-tool:all <none> 1.0\n", false)
	put("apt/history.log", "\nStart-Date: "+apt(0)+"\nCommandline: apt-get\tupgrade @@end\nRequested-By: sabine (1000)\nUpgrade: curl:amd64 (7.1, 7.2)\nEnd-Date: "+apt(3)+"\n"+
		"\nStart-Date: "+apt(599)+"\nCommandline: apt purge nano\nPurge: nano:amd64 (8.0)\n", false)

	inv, log := runScriptEnv(t, dir, model.JobScan, model.JobParams{}, "PK95_TEST_LOG="+logs)
	if inv.PkgLog == nil || !inv.Complete {
		t.Fatalf("no log: %s", log)
	}
	l, u := inv.PkgLog, base.Unix()
	want := []PkgLogEntry{
		{TS: u - 86400, Action: "install", Name: "curl", Arch: "amd64", New: "7.1"},
		{TS: u + 1, Action: "upgrade", Name: "curl", Arch: "amd64", Old: "7.1", New: "7.2"},
		{TS: u + 600, Action: "remove", Name: "nano", Arch: "amd64", Old: "8.0"},
		{TS: u + 900, Action: "install", Name: "local-tool", Arch: "all", New: "1.0"},
	}
	if !slices.Equal(l.Changes, want) {
		t.Errorf("changes:\n%+v\nwant\n%+v", l.Changes, want)
	}
	runs := []PkgRun{{Start: u, End: u + 3, User: "sabine", Command: "apt-get upgrade @@end"}, {Start: u + 599, Command: "apt purge nano"}}
	if !slices.Equal(l.Runs, runs) {
		t.Errorf("runs: %+v", l.Runs)
	}
	if d := time.Now().Unix() - l.Now; d < 0 || d > 60 {
		t.Errorf("now is off by %d s", d)
	}
	inv, _ = runScriptEnv(t, dir, model.JobScan, model.JobParams{Since: u + 600}, "PK95_TEST_LOG="+logs)
	if !slices.Equal(inv.PkgLog.Changes, want[2:]) || len(inv.PkgLog.Runs) != 1 {
		t.Errorf("since: %+v", inv.PkgLog)
	}
	if err := Validate(model.JobScan, model.JobParams{Since: -1}); err == nil {
		t.Error("negative time accepted")
	}
}

// Kinds that do not use a field must not pass it on unchecked (audit 12/2026): no value may carry
// a quote, and the builders only write the fields of the job's kind.
func TestValidateQuotesEveryKind(t *testing.T) {
	evil := "x'; echo PK95INJ; '"
	cases := []struct {
		kind string
		p    model.JobParams
	}{
		{model.JobScan, model.JobParams{Packages: []string{evil}}},
		{model.JobReboot, model.JobParams{Mode: evil}},
		{model.JobPVE, model.JobParams{Action: model.PVENooutSet, Moves: []string{evil}}},
		{model.JobReleaseCheck, model.JobParams{From: "win11-24h2", To: "win11-25h2", Mode: evil}},
		{model.JobScan, model.JobParams{Winget: "a’b"}},
		{model.JobScan, model.JobParams{Targets: []string{"a\nb"}}},
	}
	for _, c := range cases {
		for _, goos := range []string{"linux", "windows"} {
			if s, err := BuildFor(goos, c.kind, c.p); err == nil && strings.Contains(s, "PK95INJ") {
				t.Errorf("%s/%s: injected value built: %+v", goos, c.kind, c.p)
			}
		}
		if err := Validate(c.kind, c.p); err == nil {
			t.Errorf("%s: %+v accepted", c.kind, c.p)
		}
	}
	s, err := BuildFor("windows", model.JobScan, model.JobParams{Packages: []string{"openssl"}})
	if err != nil || strings.Contains(s, "openssl") {
		t.Errorf("scan must not pass on upgrade fields: %v", err)
	}
	s, err = BuildFor("linux", model.JobPVE, model.JobParams{Action: model.PVENooutSet, Moves: []string{"qemu:100:a:b"}})
	if err != nil || strings.Contains(s, "qemu:100") {
		t.Errorf("noout must not pass on moves: %v", err)
	}
}

// A client cannot make the server keep lists or lines without bound (audit 12/2026).
func TestSectionsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("@@apps\n")
	for i := 0; i < 3000; i++ {
		b.WriteString("wordpress\t/var/www/x\t6.5\twww-data\t-\t0\t0\t-\t-\n")
	}
	b.WriteString("@@os\nPRETTY_NAME=\"" + strings.Repeat("A", 100000) + "\"\n")
	b.WriteString("@@" + strings.Repeat("x", 100) + "\nhidden\n")
	s := Sections(b.String())
	if len(s["apps"]) != 500 || len(s["os"][0]) > maxLine || len(s) != 2 {
		t.Errorf("apps %d, os line %d, sections %d", len(s["apps"]), len(s["os"][0]), len(s))
	}
}

// A policy with delay or rollout ring installs exactly the approved version; a newer one that
// appeared since the scan waits (audit 12/2026).
func TestPin(t *testing.T) {
	dir := stubs(t)
	inv, log := runScript(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"openssl", "libssl3"},
		Pin: []string{"openssl@3.0.14-1~deb12u1", "libssl3@3.0.15-1~deb12u1"}})
	if slices.Contains(inv.Plan, "openssl") || !slices.Contains(inv.Plan, "libssl3") || !strings.Contains(log, "Noch nicht freigegeben") {
		t.Errorf("plan = %v (log %s)", inv.Plan, log)
	}
	for _, bad := range []string{"openssl", "openssl@", "open*@1", "openssl@1 2", "openssl@1;x"} {
		if Validate(model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Pin: []string{bad}}) == nil {
			t.Errorf("pin %q accepted", bad)
		}
	}
	if !ValidPin("openssl@1:3.0.15-1~deb12u1") {
		t.Error("epoch refused")
	}
}
