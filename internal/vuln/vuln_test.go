package vuln

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pk95patch/internal/hostscript"
)

func TestCVSS3(t *testing.T) {
	cases := map[string]float64{
		"CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:H/A:H": 8.1, // CVE-2024-6387 regreSSHion
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H": 9.8,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N": 6.1,
		"CVSS:3.0/AV:L/AC:L/PR:L/UI:N/S:U/C:H/I:N/A:N": 5.5,
		"CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:C/C:H/I:H/A:H": 9.9,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:N": 0,
	}
	for v, want := range cases {
		got, ok := CVSS3(v)
		if !ok || got != want {
			t.Errorf("%s = %v (%v), want %v", v, got, ok, want)
		}
	}
	for _, bad := range []string{"", "CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N", "CVSS:3.1/AV:X"} {
		if _, ok := CVSS3(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The scores are the ones published in the CVE records.
func TestCVSS4(t *testing.T) {
	cases := map[string]float64{
		"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:P/VC:H/VI:H/VA:H/SC:H/SI:H/SA:H": 9.4, // CVE-2026-115557
		"CVSS:4.0/AV:L/AC:H/AT:P/PR:L/UI:N/VC:H/VI:H/VA:H/SC:H/SI:H/SA:H": 8.8, // CVE-2026-129291
		"CVSS:4.0/AV:N/AC:H/AT:P/PR:N/UI:N/VC:L/VI:L/VA:H/SC:N/SI:N/SA:N": 8.3, // CVE-2026-25646
		"CVSS:4.0/AV:N/AC:L/AT:P/PR:N/UI:P/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N": 7.7, // CVE-2026-128090
		"CVSS:4.0/AV:N/AC:L/AT:N/PR:L/UI:N/VC:N/VI:H/VA:H/SC:N/SI:N/SA:N": 7.2, // CVE-2026-116149
		"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:L/VI:N/VA:N/SC:N/SI:N/SA:N": 6.9, // CVE-2026-109259
		"CVSS:4.0/AV:L/AC:H/AT:P/PR:L/UI:N/VC:N/VI:N/VA:H/SC:N/SI:N/SA:N": 5.7, // CVE-2024-7347
		"CVSS:4.0/AV:L/AC:L/AT:P/PR:H/UI:P/VC:N/VI:H/VA:N/SC:N/SI:N/SA:N": 4.1, // CVE-2026-0864
		"CVSS:4.0/AV:L/AC:L/AT:P/PR:N/UI:N/VC:N/VI:N/VA:L/SC:N/SI:L/SA:N": 2.1, // CVE-2025-13837
		"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:N/VI:N/VA:N/SC:N/SI:N/SA:N": 0,
		// supplemental and threat metrics do not change the base score
		"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:N/VI:N/VA:H/SC:N/SI:N/SA:N/S:N/AU:N/R:U/RE:L": 8.7, // CVE-2024-8088
		"CVSS:4.0/AV:L/AC:L/AT:N/PR:L/UI:N/VC:L/VI:L/VA:L/SC:N/SI:N/SA:N/E:P":               4.8, // CVE-2025-11082
	}
	for v, want := range cases {
		if got, ok := CVSS4(v); !ok || got != want {
			t.Errorf("%s = %v (%v), want %v", v, got, ok, want)
		}
	}
	for _, bad := range []string{"", "CVSS:4.0", "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N",         // SA missing
		"CVSS:4.0/AV:X/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N",    // unknown value
		"CVSS:4.0/AV:NA/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N"} { // two values
		if _, ok := CVSS4(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

// Records with only a v4 vector get its score; with both, v3 counts.
func TestAssessCVSS4(t *testing.T) {
	const v3 = `{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:H/A:H"}`
	const v4 = `{"type":"CVSS_V4","score":"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:P/VC:H/VI:H/VA:H/SC:H/SI:H/SA:H"}`
	cases := []struct {
		severity, want string
		score          float64
	}{
		{v4, SevCritical, 9.4},
		{v4 + "," + v3, SevHigh, 8.1},
		{v4 + `,{"type":"Ubuntu","score":"low"}`, SevCritical, 9.4},
		{`{"type":"CVSS_V4","score":"CVSS:4.0/AV:X"}`, SevUnknown, 0},
	}
	for _, c := range cases {
		var r Record
		if err := json.Unmarshal([]byte(`{"id":"DEBIAN-CVE-2026-0001","severity":[`+c.severity+`]}`), &r); err != nil {
			t.Fatal(err)
		}
		if f := Assess(r, "Debian:12", "nginx"); f.Severity != c.want || f.Score != c.score {
			t.Errorf("%s = %s %v, want %s %v", c.severity, f.Severity, f.Score, c.want, c.score)
		}
	}
}

func TestUpstream(t *testing.T) {
	cases := map[string]string{
		"1:9.2p1-2+deb12u2":                     "9.2p1",
		"8.2.20-1~deb12u1":                      "8.2.20",
		"1:3.0.7-27.el9":                        "3.0.7",
		"2.4.52-1ubuntu4.9":                     "2.4.52",
		"8.3.12-1+0~20240913.31+debian12~1.gbp": "8.3.12",
		"17.0.12+7-2~deb12u1":                   "17.0.12",
		"1.22.1-9":                              "1.22.1",
	}
	for in, want := range cases {
		if got := Upstream(in); got != want {
			t.Errorf("Upstream(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetect(t *testing.T) {
	inv := hostscript.Inventory{
		Kernel: "6.1.0-18-amd64",
		Installed: []hostscript.Package{
			{Name: "php-common", Version: "2:93"}, // Debian metapackage: no PHP version
			{Name: "php8.2-fpm", Version: "8.2.20-1~deb12u1", Source: "php8.2"},
			{Name: "php8.2-common", Version: "8.2.20-1~deb12u1", Source: "php8.2"},
			{Name: "php7.4-common", Version: "7.4.33-1+0~20240607.48+debian12~1.gbp", Source: "php7.4"}, // deb.sury.org
			{Name: "nginx", Version: "1.26.2-1~bookworm"},                                               // nginx.org
			{Name: "postgresql-15", Version: "15.8-0+deb12u1"},
			{Name: "openssh-server", Version: "1:9.2p1-2+deb12u2", Source: "openssh"},
			{Name: "pve-manager", Version: "8.2.7"},
		},
		Upgradable: []hostscript.Upgrade{{Name: "php8.2-fpm", Current: "8.2.20-1~deb12u1", New: "8.2.26-1~deb12u1", Security: true}},
	}
	got := map[string]Found{}
	for _, f := range Detect(inv) {
		got[f.ID+" "+f.Cycle] = f
	}
	php82, ok := got["php 8.2"]
	if !ok || php82.Version != "8.2.20-1~deb12u1" || php82.Source != "php8.2" || php82.Vendor || !php82.Security || php82.Upgrade != "8.2.26-1~deb12u1" {
		t.Errorf("php 8.2 = %+v", php82)
	}
	if len(php82.Packages) != 2 {
		t.Errorf("php 8.2 packages = %v (metapackage must not count)", php82.Packages)
	}
	if f, ok := got["php 7.4"]; !ok || !f.Vendor {
		t.Errorf("php 7.4 from sury = %+v", f)
	}
	if f, ok := got["nginx 1.26"]; !ok || !f.Vendor {
		t.Errorf("nginx.org = %+v", f)
	}
	if _, ok := got["postgresql 15"]; !ok {
		t.Errorf("postgresql major cycle missing: %v", got)
	}
	if f := got["proxmox 8.2"]; !f.Vendor {
		t.Errorf("proxmox is a vendor product: %+v", f)
	}
	if f, ok := got["openssh 9.2"]; !ok || f.Vendor || f.Upstream != "9.2p1" {
		t.Errorf("openssh = %+v", f)
	}
	if f, ok := got["kernel 6.1"]; !ok || f.EOLProduct != "linux" {
		t.Errorf("kernel = %+v", f)
	}
	// a container has no kernel of its own
	inv.Container = "lxc"
	for _, f := range Detect(inv) {
		if f.ID == "kernel" {
			t.Errorf("kernel listed for a container: %+v", f)
		}
	}
}

func TestEcosystem(t *testing.T) {
	cases := map[hostscript.OSInfo]string{
		{ID: "debian", VersionID: "12"}:      "Debian:12",
		{ID: "ubuntu", VersionID: "22.04"}:   "Ubuntu:22.04:LTS",
		{ID: "ubuntu", VersionID: "23.10"}:   "Ubuntu:23.10",
		{ID: "ubuntu", VersionID: "24.04"}:   "Ubuntu:24.04:LTS",
		{ID: "rocky", VersionID: "9.4"}:      "Rocky Linux:9",
		{ID: "almalinux", VersionID: "8.10"}: "AlmaLinux:8",
		{ID: "fedora", VersionID: "40"}:      "",
	}
	for o, want := range cases {
		if got := Ecosystem(o); got != want {
			t.Errorf("%v = %q, want %q", o, got, want)
		}
	}
}

func TestJudgeAndDistro(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	cycles := []EOLCycle{{Cycle: "8.2", EOL: "2026-12-31", Support: "2024-12-31"}, {Cycle: "7.4", EOL: "2022-11-28"},
		{Cycle: "8.4", EOL: "2028-12-31", Support: "2026-12-31"}, {Cycle: "1.22", EOL: "true"}}
	c, ok := MatchCycle(cycles, "8.2.20")
	if !ok || c.Cycle != "8.2" {
		t.Fatalf("match = %+v %v", c, ok)
	}
	if s := Judge(c, now); s.State != EOLSoon || s.Days != 39 { // 39.5 days, rounded down
		t.Errorf("8.2 = %+v", s)
	}
	c74, _ := MatchCycle(cycles, "7.4.33")
	if s := Judge(c74, now); s.State != EOLEnded {
		t.Errorf("7.4 = %+v", s)
	}
	c84, _ := MatchCycle(cycles, "8.4.1")
	if s := Judge(c84, now); s.State != EOLSupported {
		t.Errorf("8.4 = %+v", s)
	}
	c122, _ := MatchCycle(cycles, "1.22.1")
	up := Judge(c122, now)
	if up.State != EOLEnded {
		t.Errorf("1.22 = %+v", up)
	}
	if _, ok := MatchCycle(cycles, "9.0"); ok {
		t.Error("9.0 matched")
	}
	// a distribution package follows the distribution release
	osOK := EOLStatus{State: EOLSecurity, EOL: "2028-06-30", Days: 586}
	if s := ViaDistro(&up, osOK, "1.22"); s.State != EOLDistro || s.EOL != "2028-06-30" || s.UpstreamState != EOLEnded || s.Via != "distro" {
		t.Errorf("distro = %+v", s)
	}
	osEnded := EOLStatus{State: EOLEnded, EOL: "2024-06-30"}
	if s := ViaDistro(nil, osEnded, "1.22"); s.State != EOLEnded || s.Via != "os" {
		t.Errorf("os ended = %+v", s)
	}
}

func TestEOLClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/postgresql.json" {
			http.NotFound(w, r)
			return
		}
		// cycle as number, eol as bool or date
		_, _ = w.Write([]byte(`[{"cycle":17,"eol":"2029-11-08","latest":"17.2","lts":false},{"cycle":"9.6","eol":true,"support":false}]`))
	}))
	defer srv.Close()
	c := &EOLClient{Base: srv.URL, HTTP: srv.Client()}
	cycles, err := c.Product(context.Background(), "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	if len(cycles) != 2 || cycles[0].Cycle != "17" || cycles[0].EOL != "2029-11-08" || cycles[1].EOL != "true" || cycles[1].Support != "false" {
		t.Errorf("cycles = %+v", cycles)
	}
	if none, err := c.Product(context.Background(), "unknown"); err != nil || len(none) != 0 {
		t.Errorf("unknown product: %v %v", none, err)
	}
}

func TestAssess(t *testing.T) {
	var dsa, cve, unimportant Record
	_ = json.Unmarshal([]byte(`{"id":"DSA-5724-1","summary":"openssh - security update","upstream":["CVE-2024-6387","DEBIAN-CVE-2024-6387"],
		"affected":[{"package":{"name":"openssh","ecosystem":"Debian:12"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1:9.2p1-2+deb12u3"}]}]}]}`), &dsa)
	_ = json.Unmarshal([]byte(`{"id":"DEBIAN-CVE-2024-6387","published":"2024-07-01T13:15:06Z","upstream":["CVE-2024-6387"],
		"severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:H/A:H"}],
		"affected":[{"package":{"name":"openssh","ecosystem":"Debian:12"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1:9.2p1-2+deb12u3"}]}],"ecosystem_specific":{"urgency":"not yet assigned"}},
		            {"package":{"name":"openssh","ecosystem":"Debian:13"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1:9.7p1-7"}]}]}]}`), &cve)
	_ = json.Unmarshal([]byte(`{"id":"DEBIAN-CVE-2007-2243","affected":[{"package":{"name":"openssh","ecosystem":"Debian:12"},"ecosystem_specific":{"urgency":"unimportant"}}]}`), &unimportant)
	f := Assess(cve, "Debian:12", "openssh")
	if f.ID != "CVE-2024-6387" || f.Severity != SevHigh || f.Score != 8.1 || f.Fixed != "1:9.2p1-2+deb12u3" || f.Published == 0 {
		t.Errorf("cve = %+v", f)
	}
	if f.URL != "https://www.cve.org/CVERecord?id=CVE-2024-6387" {
		t.Errorf("url = %s", f.URL)
	}
	// an advisory about exactly one CVE is shown as that CVE
	if a := Assess(dsa, "Debian:12", "openssh"); a.ID != "CVE-2024-6387" || a.IDs[0] != "DSA-5724-1" || a.Fixed != "1:9.2p1-2+deb12u3" {
		t.Errorf("advisory = %+v", a)
	}
	if u := Assess(unimportant, "Debian:12", "openssh"); u.Severity != SevNone || u.Fixed != "" {
		t.Errorf("unimportant = %+v", u)
	}
	if got := CVEsOf(dsa); len(got) != 1 || got[0] != "CVE-2024-6387" {
		t.Errorf("CVEsOf = %v", got)
	}
}

func TestOSVQueryBatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			_, _ = w.Write([]byte(`{"results":[{"vulns":[{"id":"A","modified":"2026-11-20T01:19:15.099797975Z"},{"id":"B"}],"next_page_token":"p2"},{}]}`))
		case "/v1/query":
			_, _ = w.Write([]byte(`{"vulns":[{"id":"C"}]}`))
		case "/v1/vulns/A":
			_, _ = w.Write([]byte(`{"id":"A","summary":"x"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &OSVClient{Base: srv.URL, HTTP: srv.Client()}
	res, err := c.QueryBatch(context.Background(), []Query{{"Debian:12", "openssh", "1"}, {"Debian:12", "nginx", "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || len(res[0]) != 3 || res[0][2].ID != "C" || res[0][0].Modified != "2026-11-20T01:19:15.099797975Z" || len(res[1]) != 0 {
		t.Errorf("res = %v", res)
	}
	r, err := c.Get(context.Background(), "A")
	if err != nil || r.Summary != "x" {
		t.Errorf("get = %+v %v", r, err)
	}
	if _, err := c.Get(context.Background(), "missing"); err == nil {
		t.Error("missing record without error")
	}
}

// Windows: no Linux kernel; Windows itself and the catalog programs with their winget updates.
func TestDetectWindows(t *testing.T) {
	inv := hostscript.Inventory{OS: hostscript.OSInfo{ID: "windows", Name: "Windows 11 Pro 26H2", Codename: "26H2"}, Kernel: "26300.10075",
		Installed: []hostscript.Package{{Name: "Google Chrome", Version: "131.0.6778.86"}, {Name: "7-Zip 24.08 (x64)", Version: "24.08"},
			{Name: "Python 3.12.7 (64-bit)", Version: "3.12.7150.0"}, {Name: "KB5046617", Version: "installiert"}},
		Upgradable: []hostscript.Upgrade{{Name: "KB5048667", Advisory: "KB5048667", Origin: "Windows Update", Security: true, New: "verfügbar"},
			{Name: "winget:Google.Chrome", New: "131.0.6778.140", Origin: "winget"}, {Name: "winget:Python.Python.3.12", New: "3.12.8", Origin: "winget"}}}
	got := map[string]Found{}
	for _, f := range Detect(inv) {
		got[f.ID] = f
	}
	if _, ok := got["kernel"]; ok {
		t.Error("Linux kernel on Windows")
	}
	if w := got["windows"]; w.Name != "Windows 11 Pro 26H2" || w.Version != "26300.10075" || w.Upgrade != "KB5048667" || !w.Security {
		t.Errorf("windows = %+v", w)
	}
	if c := got["chrome"]; c.Version != "131.0.6778.86" || c.Upgrade != "131.0.6778.140" || c.Cycle != "131.0" {
		t.Errorf("chrome = %+v", c)
	}
	if p := got["python"]; p.Upgrade != "3.12.8" || p.EOLProduct != "python" {
		t.Errorf("python = %+v", p)
	}
	if z := got["7zip"]; z.Version != "24.08" || z.Upgrade != "" {
		t.Errorf("7zip = %+v", z)
	}
	if len(got) != 4 {
		t.Errorf("found = %v", got)
	}
}

func TestWindowsEOL(t *testing.T) {
	cases := []struct {
		o         hostscript.OSInfo
		prod, cyc string
	}{
		{hostscript.OSInfo{ID: "windows", Name: "Windows 11 Pro 24H2", Codename: "24H2", Variant: "workstation"}, "windows", "11-24h2-w"},
		{hostscript.OSInfo{ID: "windows", Name: "Windows 10 Enterprise 22H2", Codename: "22H2", Variant: "workstation"}, "windows", "10-22h2-e"},
		{hostscript.OSInfo{ID: "windows", Name: "Windows Server 2022 Standard 21H2", Codename: "21H2", Variant: "server"}, "windows-server", "2022"},
		{hostscript.OSInfo{ID: "windows", Name: "Windows Server 2012 R2 Datacenter", Variant: "server"}, "windows-server", "2012-r2"},
	}
	for _, c := range cases {
		if p, cy := OSProduct(c.o); p != c.prod || cy != c.cyc {
			t.Errorf("%s = %s %s", c.o.Name, p, cy)
		}
	}
	cycles := []EOLCycle{{Cycle: "11-24h2-w"}, {Cycle: "11-24h2-e"}, {Cycle: "2012-r2"}, {Cycle: "10-22h2"}, {Cycle: "12"}}
	for in, want := range map[string]string{"11-24h2-w": "11-24h2-w", "2012-r2": "2012-r2", "10-22h2-w": "10-22h2", "12.8": "12"} {
		if c, ok := MatchCycle(cycles, in); !ok || c.Cycle != want {
			t.Errorf("%s = %v %v", in, c.Cycle, ok)
		}
	}
	if _, ok := MatchCycle(cycles, "11-26h2-w"); ok {
		t.Error("unknown version matched")
	}
}
