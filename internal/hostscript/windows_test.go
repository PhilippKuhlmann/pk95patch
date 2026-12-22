package hostscript

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"pk95patch/internal/model"
)

// The Windows scripts must run on Windows PowerShell 5.1: no syntax that only PowerShell 7 knows.
func TestWindowsScriptsPS51(t *testing.T) {
	ps7 := regexp.MustCompile(`\?\?|\?\.|\s&&\s|\s\|\|\s|ForEach-Object\s+-Parallel|\$\w+\s*\?\s*\S+\s*:`)
	single := regexp.MustCompile(`(^|[^@])\(Pk-[^()]*\)(\.Count|\.Length|\[)`)
	native := regexp.MustCompile(`& \$?\w[^|]*2>`)
	assigned := regexp.MustCompile(`(?m)(\$\w+) = Pk-`)
	files, _ := filepath.Glob("win/*.ps1")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for i, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue
			}
			if ps7.MatchString(l) {
				t.Errorf("%s:%d: PowerShell-7-only syntax: %s", f, i+1, strings.TrimSpace(l))
			}
			// a function's single result arrives as one object, which has no Count and no [0] there
			if single.MatchString(l) {
				t.Errorf("%s:%d: result of a function counted or indexed without @(…): %s", f, i+1, strings.TrimSpace(l))
			}
			// under 'Stop' the first line a program writes to a redirected stderr ends the script
			if native.MatchString(l) && !strings.Contains(l, "$ErrorActionPreference = 'Continue'; &") {
				t.Errorf("%s:%d: redirected stderr under ErrorActionPreference 'Stop': %s", f, i+1, strings.TrimSpace(l))
			}
		}
		for _, m := range assigned.FindAllStringSubmatch(string(b), -1) {
			if use := regexp.MustCompile(regexp.QuoteMeta(m[1]) + `(\.Count|\.Length|\[)`); use.Match(b) {
				t.Errorf("%s: %s holds the result of a function without @(…) and is counted or indexed", f, m[1])
			}
		}
	}
}

func winFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	put := func(name string, v any) {
		var b []byte
		if s, ok := v.(string); ok {
			b = []byte(s)
		} else {
			b, _ = json.Marshal(v)
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os := map[string]any{"caption": "Microsoft Windows 11 Pro", "version": "10.0.26100", "build": "26100.2605", "display": "24H2", "product": 1,
		"arch": "AMD64", "host": "PC-BUERO1", "uptime": 86400, "vm": "none", "reboot": false, "auoptions": 3}
	put("os.json", os)
	put("installed.json", []map[string]string{{"name": "Google Chrome", "version": "131.0.6778.86"}, {"name": "7-Zip 24.08 (x64)", "version": "24.08"}})
	put("hotfix.json", []string{"KB5046617"})
	wu := []map[string]any{
		{"name": "KB5048667", "kb": "KB5048667", "title": "2024-12 Kumulatives Update für Windows 11 Version 24H2 für x64-basierte Systeme (KB5048667)", "severity": "Critical", "type": "software", "security": true},
		{"name": "KB2267602", "kb": "KB2267602", "title": "Security Intelligence-Update für Microsoft Defender Antivirus - KB2267602", "severity": "", "type": "definition", "security": true},
		{"name": "upd-1a2b3c4d", "kb": "", "title": "Intel Corporation - Display - 31.0.101.5590", "severity": "", "type": "driver", "security": false},
		{"name": "KB5044284", "kb": "KB5044284", "title": "Windows 11, version 25H2", "severity": "", "type": "feature", "security": false},
		{"name": "KB5049613", "kb": "KB5049613", "title": "Kumulatives Update für .NET Framework", "severity": "", "type": "software", "security": false},
	}
	put("wu.json", wu)
	put("winget.txt", "\r-\r\\\rName                 ID              Version        Verfügbar      Quelle\n"+
		"------------------------------------------------------------------------------\n"+
		"Google Chrome        Google.Chrome   131.0.6778.86  131.0.6778.140 winget\n"+
		"7-Zip 24.08 (x64)    7zip.7zip       24.08          24.09          winget\n"+
		"2 Aktualisierungen verfügbar.\n")
	put("upgradecheck.json", map[string]any{"free": 51200, "ram": 16384, "tpm": "2.0", "secureboot": "on", "compat": "Green", "reason": "-"})
	put("wuresult.json", []map[string]any{{"name": "KB5048667", "ok": true, "code": 2}, {"name": "KB2267602", "ok": true, "code": 2}})
	os["reboot"] = true
	put("after/os.json", os)
	put("after/installed.json", []map[string]string{{"name": "Google Chrome", "version": "131.0.6778.86"}})
	put("after/hotfix.json", []string{"KB5046617", "KB5048667"})
	put("after/wu.json", wu[2:])
	return dir
}

// winText reads a file a script wrote: PowerShell 5.1 begins UTF-8 files with a BOM.
func winText(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(string(b), "\ufeff", ""), "\r", ""))
}

func runWin(t *testing.T, dir, kind string, p model.JobParams, env ...string) (Inventory, string) {
	t.Helper()
	// on Windows the PowerShell the agent uses (5.1), elsewhere PowerShell 7
	ps := "pwsh"
	if runtime.GOOS == "windows" {
		ps = "powershell.exe"
	}
	if _, err := exec.LookPath(ps); err != nil {
		t.Skip(ps + " not installed")
	}
	s, err := BuildFor("windows", kind, p)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "job.ps1")
	_ = os.WriteFile(f, append([]byte{0xEF, 0xBB, 0xBF}, s...), 0o644)
	cmd := exec.Command(ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f)
	cmd.Env = append(append(os.Environ(), "PK95_TEST_WIN="+dir), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, _ := cmd.Output()
	return Parse(string(out)), stderr.String()
}

func TestWindowsScan(t *testing.T) {
	dir := winFixtures(t)
	inv, log := runWin(t, dir, model.JobScan, model.JobParams{})
	if !inv.Complete || inv.OS.ID != "windows" || inv.OS.Name != "Windows 11 Pro 24H2" || inv.OS.Variant != "workstation" || inv.PkgMgr != "winupdate" || inv.Kernel != "26100.2605" {
		t.Fatalf("scan: %+v\n%s", inv.OS, log)
	}
	if len(inv.Upgradable) != 7 {
		t.Fatalf("upgradable = %+v", inv.Upgradable)
	}
	u := inv.Upgradable[0]
	if u.Name != "KB5048667" || !u.Security || u.Severity != "Critical" || u.Advisory != "KB5048667" || !strings.Contains(u.Title, "Kumulatives") || u.Origin != "Windows Update" {
		t.Errorf("first = %+v", u)
	}
	g := inv.Upgradable[5]
	if g.Name != "winget:Google.Chrome" || g.Current != "131.0.6778.86" || g.New != "131.0.6778.140" || g.Origin != "winget" {
		t.Errorf("winget = %+v", g)
	}
	if !slices.ContainsFunc(inv.Installed, func(p Package) bool { return p.Name == "KB5046617" }) || len(inv.Installed) != 3 {
		t.Errorf("installed = %+v", inv.Installed)
	}
	if inv.Reboot != "no" || len(inv.Auto) != 0 {
		t.Errorf("reboot %q auto %v", inv.Reboot, inv.Auto)
	}
}

func TestWindowsUpgrade(t *testing.T) {
	cases := []struct {
		name string
		p    model.JobParams
		want []string
	}{
		{"security", model.JobParams{Mode: model.ModeSecurity}, []string{"KB5048667", "KB2267602"}},
		{"all, 7-Zip excluded", model.JobParams{Mode: model.ModeAll, Exclude: []string{"winget:7zip*"}}, []string{"KB5048667", "KB2267602", "KB5049613", "winget:Google.Chrome"}},
		{"blocked", model.JobParams{Mode: model.ModeSecurity, Block: []string{"KB5048667@"}}, []string{"KB2267602"}},
		{"driver by hand", model.JobParams{Mode: model.ModePackages, Packages: []string{"upd-1a2b3c4d"}}, []string{"upd-1a2b3c4d"}},
		{"all with drivers, no winget", model.JobParams{Mode: model.ModeAll, Drivers: true, Winget: "never"}, []string{"KB5048667", "KB2267602", "upd-1a2b3c4d", "KB5049613"}},
		{"security and winget", model.JobParams{Mode: model.ModeSecurity, Winget: "always"}, []string{"KB5048667", "KB2267602", "winget:Google.Chrome", "winget:7zip.7zip"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := winFixtures(t)
			inv, log := runWin(t, dir, model.JobUpgrade, tc.p)
			if !slices.Equal(inv.Plan, tc.want) || inv.Status != 0 || !inv.Complete {
				t.Errorf("plan %v status %d complete %v\n%s", inv.Plan, inv.Status, inv.Complete, log)
			}
			if inv.Reboot != "yes" || len(inv.Upgradable) != 3 { // the report after the installation
				t.Errorf("after: reboot %q upgradable %d", inv.Reboot, len(inv.Upgradable))
			}
		})
	}
}

func TestWindowsReboot(t *testing.T) {
	dir := winFixtures(t)
	inv, _ := runWin(t, dir, model.JobReboot, model.JobParams{Countdown: 900})
	b := winText(filepath.Join(dir, "shutdown.log"))
	if !inv.Scheduled || !strings.Contains(b, "/r /t 900") || !strings.Contains(b, "15 Minute") {
		t.Errorf("reboot: scheduled %v log %q", inv.Scheduled, b)
	}
	// Windows refuses (no right to, a shutdown is planned already): that is no restart
	for code, want := range map[string]string{"5": "Code 5", "1190": "bereits ein Herunterfahren"} {
		_ = os.WriteFile(filepath.Join(dir, "shutdown.exit"), []byte(code), 0o644)
		if inv, _ := runWin(t, dir, model.JobReboot, model.JobParams{Countdown: 60}); inv.Scheduled || !strings.Contains(inv.Error, want) {
			t.Errorf("shutdown refused with %s: scheduled %v error %q", code, inv.Scheduled, inv.Error)
		}
	}
	if _, err := BuildFor("windows", model.JobRestart, model.JobParams{Units: []string{"x.service"}}); err == nil {
		t.Error("restart job built for Windows")
	}
}

// Windows hook scripts: pre-upgrade with the package list, post-upgrade with the result; a failing
// pre script stops the installation.
func TestWindowsHooks(t *testing.T) {
	for _, fail := range []bool{false, true} {
		dir := winFixtures(t)
		hooks := filepath.Join(t.TempDir(), "hooks")
		mk := func(phase, name, body string) {
			_ = os.MkdirAll(filepath.Join(hooks, phase+".d"), 0o755)
			if err := os.WriteFile(filepath.Join(hooks, phase+".d", name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		hl := filepath.Join(dir, "hooklog")
		code := "0"
		if fail {
			code = "4"
		}
		mk("pre-upgrade", "10-pre.ps1", `Add-Content -LiteralPath '`+hl+`' "pre $env:PK95_PACKAGES"; Write-Output 'pre ran'; exit `+code)
		mk("post-upgrade", "90-post.ps1", `Add-Content -LiteralPath '`+hl+`' "post $env:PK95_RESULT"`)
		mk("post-upgrade", "50-unsafe.ps1", `Add-Content -LiteralPath '`+hl+`' 'unsafe'`)
		mk("post-upgrade", "notes.txt", "x")
		inv, log := runWin(t, dir, model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity}, "PK95_TEST_HOOKS="+hooks)
		got := winText(hl)
		lines := strings.Split(got, "\n")
		state := map[string]string{}
		for _, h := range inv.Hooks {
			state[h.Phase+"/"+h.Name] = h.State
		}
		if fail {
			if len(lines) != 1 || inv.Status != 6 || !strings.Contains(inv.Error, "pre-upgrade/10-pre.ps1") || state["pre-upgrade/10-pre.ps1"] != "4" {
				t.Errorf("failing pre: %q status %d error %q hooks %v\n%s", got, inv.Status, inv.Error, state, log)
			}
			if _, err := os.Stat(filepath.Join(dir, "installed.log")); err == nil {
				t.Error("installed despite the failing pre script")
			}
			continue
		}
		if !slices.Equal(lines, []string{"pre KB5048667 KB2267602", "post 0"}) || !strings.Contains(log, "pre ran") {
			t.Errorf("hook log %q\n%s", got, log)
		}
		if state["pre-upgrade/10-pre.ps1"] != "0" || state["post-upgrade/90-post.ps1"] != "0" || state["post-upgrade/50-unsafe.ps1"] != "unsafe" || len(inv.Hooks) != 3 {
			t.Errorf("hooks = %+v", inv.Hooks)
		}
	}
}

// Windows feature upgrade: the check reports the facts read-only, the upgrade pins the target
// and installs the feature update.
func TestWindowsRelease(t *testing.T) {
	dir := winFixtures(t)
	p := model.JobParams{From: "win11-24h2", To: "win11-25h2"}
	inv, log := runWin(t, dir, model.JobReleaseCheck, p)
	r := inv.Release
	if r == nil || r.Tool != "windows-update" || r.Offer != "yes" || r.Free["C:"] != 51200 || r.RAM != 16384 || r.TPM != "2.0" || r.SecureBoot != "on" || r.Compat != "Green" || r.Reason != "" {
		t.Fatalf("check: %+v\n%s", r, log)
	}
	if _, err := os.Stat(filepath.Join(dir, "target.log")); err == nil {
		t.Error("the check changed the target version")
	}
	inv, log = runWin(t, dir, model.JobRelease, p)
	tl, il := winText(filepath.Join(dir, "target.log")), winText(filepath.Join(dir, "installed.log"))
	if inv.Status != 0 || inv.Error != "" || tl != "Windows 11 25H2" || il != "KB5044284" || inv.Reboot != "yes" {
		t.Errorf("upgrade: status %d error %q target %q installed %q reboot %q\n%s", inv.Status, inv.Error, tl, il, inv.Reboot, log)
	}
	// not offered: nothing installed
	inv, _ = runWin(t, dir, model.JobRelease, model.JobParams{From: "win11-24h2", To: "win11-26h2"})
	if inv.Status != 4 || !strings.Contains(inv.Error, "26H2") {
		t.Errorf("not offered: %d %q", inv.Status, inv.Error)
	}
	if WinReleaseOK("win11-25h2", "win11-24h2") || !WinReleaseOK("win10-22h2", "win11-25h2") || WinReleaseOK("win11-24h2", "bookworm") {
		t.Error("WinReleaseOK")
	}
	if _, err := Build(model.JobRelease, p); err == nil {
		t.Error("Windows upgrade built as shell script")
	}
}

// The Windows Update history: KB as the name, who installed it; no Defender signatures, Store apps,
// failed or older entries.
func TestWindowsPkgLog(t *testing.T) {
	dir := winFixtures(t)
	now := time.Now().Unix()
	h := func(ago int64, op, result int, client, title string) map[string]any {
		return map[string]any{"ts": now - ago, "op": op, "result": result, "client": client, "title": title}
	}
	b, _ := json.Marshal([]map[string]any{
		h(100, 1, 2, "PK95 Patch", "2026-12 Kumulatives Update (KB5048667)"), h(200, 1, 2, "UpdateOrchestrator", "Intel - Display - 31.0"),
		h(300, 2, 2, "", "Update (KB5040000)"), h(400, 1, 4, "UpdateOrchestrator", "Fehlgeschlagen (KB5041111)"),
		h(500, 1, 2, "Windows Defender", "Security Intelligence-Update - KB2267602"), h(600, 1, 2, "x", "9WZDNCRFJBMP-Microsoft.WindowsStore"),
		h(9000, 1, 2, "UpdateOrchestrator", "Alt (KB5042222)")})
	if err := os.WriteFile(filepath.Join(dir, "history.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	inv, log := runWin(t, dir, model.JobScan, model.JobParams{Since: now - 5000})
	want := []PkgLogEntry{
		{TS: now - 100, Action: "install", Name: "KB5048667", Client: "PK95 Patch", Title: "2026-12 Kumulatives Update (KB5048667)"},
		{TS: now - 200, Action: "install", Name: "Intel - Display - 31.0", Client: "UpdateOrchestrator", Title: "Intel - Display - 31.0"},
		{TS: now - 300, Action: "remove", Name: "KB5040000", Title: "Update (KB5040000)"},
	}
	if inv.PkgLog == nil || !inv.Complete || !slices.Equal(inv.PkgLog.Changes, want) {
		t.Errorf("log: %+v\n%s", inv.PkgLog, log)
	}
}
