package vuln

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"pk95patch/internal/hostscript"
)

// Software is one entry of the catalog of important software ("Wichtige Pakete").
type Software struct {
	ID       string // stable key, e.g. "php"
	Name     string // display name
	Category string // Webserver, Datenbank, Sprache, Sicherheit, System, Mail, Container, Virtualisierung
	EOL      string // endoflife.date product ("" = none)
	pkgs     *regexp.Regexp
	// Product: the software is a product of its own vendor (Proxmox): its own end of life
	// counts, not the distribution's.
	Product bool
	// MajorOnly: the release cycle is the major version (PostgreSQL ≥ 10, systemd).
	MajorOnly bool
}

func sw(id, name, cat, eol, pattern string) Software {
	return Software{ID: id, Name: name, Category: cat, EOL: eol, pkgs: regexp.MustCompile(pattern)}
}

func (s Software) product() Software   { s.Product = true; return s }
func (s Software) majorOnly() Software { s.MajorOnly = true; return s }

// vendorPkg and vendorVer recognize packages from third-party repositories (deb.sury.org,
// nginx.org, MySQL/MariaDB/Redis/Docker/MongoDB/NodeSource/PGDG/Remi repositories, PPAs). Their
// upstream end of life counts; packages from the distribution's own archive get security
// fixes from the distribution as long as the distribution release is supported.
var (
	vendorPkg = regexp.MustCompile(`^(mysql-community-server|MariaDB-server|docker-ce|mongodb-org-server|php\d\d-php-.*)$`)
	vendorVer = regexp.MustCompile(`(?i)sury|ppa|pgdg|remi|\.gbp|nodesource|nodistro|` +
		`\+maria~|\.ngx$|~(bookworm|bullseye|buster|trixie|forky|jammy|focal|noble|bionic|oracular|plucky|questing|resolute)\d*$|debian\.?\d{1,2}\b|ubuntu\.?\d\d\.\d\d`)
)

// IsVendor reports whether a package comes from a third-party repository.
func IsVendor(name, version string) bool {
	return vendorPkg.MatchString(name) || vendorVer.MatchString(version)
}

var debRelRe = regexp.MustCompile(`[~+]deb(\d+)u\d`)

// Covered reports whether an empty answer of OSV for eco means "no known vulnerabilities". The
// distributions only judge their own packages: a package from elsewhere, or one left from the
// release before (…~deb12u1 on Debian 13), is unknown there – that must not look like a clean one.
func Covered(eco string, f Found) bool {
	if f.Vendor {
		return false
	}
	m := debRelRe.FindStringSubmatch(f.SourceVersion)
	return m == nil || !strings.HasPrefix(eco, "Debian:") || eco == "Debian:"+m[1]
}

// Catalog lists the software PK95 Patch looks for, in display order. The patterns match the
// binary package names of Debian/Ubuntu and RHEL-like distributions (incl. common vendor
// repositories such as deb.sury.org, Remi, MySQL, MariaDB, nginx.org, Docker).
var Catalog = []Software{
	sw("nginx", "Nginx", "Webserver", "nginx", `^nginx(-core|-full|-light|-extras)?$`),
	sw("apache", "Apache HTTP Server", "Webserver", "apache-http-server", `^(apache2|httpd)$`),
	sw("php", "PHP", "Sprache", "php", `^(php\d+\.\d+-(fpm|cli|common)|php-(common|cli|fpm)|php\d\d-php-(common|cli|fpm))$`),
	sw("mysql", "MySQL", "Datenbank", "mysql", `^(mysql-server(-core)?(-\d+\.\d+)?|mysql-community-server)$`),
	sw("mariadb", "MariaDB", "Datenbank", "mariadb", `^(mariadb-server(-core)?(-\d+\.\d+)?|MariaDB-server)$`),
	sw("postgresql", "PostgreSQL", "Datenbank", "postgresql", `^(postgresql-\d+|postgresql\d*-server)$`).majorOnly(),
	sw("redis", "Redis / Valkey", "Datenbank", "redis", `^(redis(-server)?|valkey(-server)?)$`),
	sw("mongodb", "MongoDB", "Datenbank", "mongodb", `^mongodb-org-server$`),
	sw("openssl", "OpenSSL", "Sicherheit", "openssl", `^(openssl-libs|libssl(3|3t64|1\.1))$`),
	sw("openssh", "OpenSSH-Server", "Sicherheit", "", `^openssh-server$`),
	sw("sudo", "sudo", "Sicherheit", "", `^sudo$`),
	sw("glibc", "GNU C Library", "System", "", `^(libc6|glibc)$`),
	sw("systemd", "systemd", "System", "", `^systemd$`).majorOnly(),
	sw("nodejs", "Node.js", "Sprache", "nodejs", `^nodejs$`),
	sw("python", "Python", "Sprache", "python", `^(python3\.\d+|python3)$`),
	sw("java", "Java (OpenJDK)", "Sprache", "", `^(openjdk-\d+-jre-headless|java-\d+(\.\d+)*-openjdk-headless)$`),
	sw("tomcat", "Apache Tomcat", "Webserver", "tomcat", `^tomcat\d*$`),
	sw("haproxy", "HAProxy", "Webserver", "haproxy", `^haproxy$`),
	sw("docker", "Docker Engine", "Container", "docker-engine", `^(docker-ce|docker\.io|moby-engine)$`),
	sw("podman", "Podman", "Container", "", `^podman$`),
	sw("postfix", "Postfix", "Mail", "", `^postfix$`),
	sw("exim", "Exim", "Mail", "", `^(exim4-daemon-(light|heavy)|exim)$`),
	sw("dovecot", "Dovecot", "Mail", "", `^(dovecot-core|dovecot)$`),
	sw("bind", "BIND (DNS)", "Netzwerk", "", `^(bind9|bind)$`),
	sw("samba", "Samba", "Netzwerk", "samba", `^samba$`),
	sw("proxmox", "Proxmox VE", "Virtualisierung", "proxmox-ve", `^pve-manager$`).product(),
	sw("pbs", "Proxmox Backup Server", "Virtualisierung", "proxmox-backup", `^proxmox-backup-server$`).product(),
}

// CatalogByID returns a catalog entry.
func CatalogByID(id string) (Software, bool) {
	for _, s := range Catalog {
		if s.ID == id {
			return s, true
		}
	}
	return Software{}, false
}

// Found is one piece of important software on a host (one per version line, so PHP 7.4 and
// PHP 8.2 side by side are two entries).
type Found struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	Version       string   `json:"version"`  // package version of the main package
	Upstream      string   `json:"upstream"` // e.g. 8.2.20
	Cycle         string   `json:"cycle"`    // e.g. 8.2 (major.minor; the EOL cycle when known)
	Packages      []string `json:"packages"` // matching binary packages
	Source        string   `json:"source"`   // source package (for OSV)
	SourceVersion string   `json:"source_version"`
	EOLProduct    string   `json:"eol_product,omitempty"`
	// Vendor: from a third-party repository or a vendor product – its upstream end of life
	// counts. Otherwise the distribution maintains it.
	Vendor bool `json:"vendor,omitempty"`
	// Upgrade is the new version when one of the packages can be updated.
	Upgrade  string `json:"upgrade,omitempty"`
	Security bool   `json:"security,omitempty"`
	// NoSource: no package source offers these packages any more (left over from an older release):
	// they get no updates, whatever the distribution has fixed.
	NoSource bool `json:"no_source,omitempty"`
	// Path: the installation of a web application (WordPress, Nextcloud; not a package).
	Path string `json:"path,omitempty"`
}

// AppCategory is the category of web applications (WordPress, Nextcloud).
const AppCategory = "Web-Anwendung"

// DetectApps: the web applications of a scan; their vendor's support counts (not the
// distribution's). Nextcloud AIO counts as Nextcloud.
func DetectApps(inv hostscript.Inventory) []Found {
	out := []Found{}
	for _, a := range inv.Apps {
		if !upstreamRe.MatchString(a.Version) {
			continue
		}
		f := Found{ID: a.Kind, Category: AppCategory, Version: a.Version, Upstream: a.Version, Path: a.Path, Vendor: true, Upgrade: a.New}
		switch a.Kind {
		case hostscript.AppWordPress:
			f.Name, f.EOLProduct, f.Cycle = "WordPress", "wordpress", cycleOf(a.Version)
		case hostscript.AppNextcloud, hostscript.AppAIO:
			f.Name, f.EOLProduct, f.Cycle = "Nextcloud", "nextcloud", strings.Split(a.Version, ".")[0]
			if a.Kind == hostscript.AppAIO {
				f.Name = "Nextcloud AIO"
			}
		default:
			continue
		}
		out = append(out, f)
	}
	return out
}

var upstreamRe = regexp.MustCompile(`^\d+(\.\d+)*`)

// Upstream extracts the upstream version: "1:9.2p1-2+deb12u2" → "9.2p1",
// "8.2.20-1~deb12u1" → "8.2.20", "1:3.0.7-27.el9" → "3.0.7".
func Upstream(v string) string {
	if i := strings.Index(v, ":"); i >= 0 && i < 4 {
		v = v[i+1:]
	}
	if i := strings.LastIndex(v, "-"); i > 0 {
		v = v[:i]
	}
	for _, sep := range []string{"+", "~"} {
		if i := strings.Index(v, sep); i > 0 {
			v = v[:i]
		}
	}
	return v
}

// cycleOf is major.minor of an upstream version ("8.2.20" → "8.2", "9.2p1" → "9.2", "15" → "15").
func cycleOf(up string) string {
	m := upstreamRe.FindString(up)
	parts := strings.Split(m, ".")
	if len(parts) >= 2 {
		return parts[0] + "." + parts[1]
	}
	return m
}

// Detect finds the catalog software in an inventory.
func Detect(inv hostscript.Inventory) []Found {
	if inv.OS.ID == "windows" {
		return detectWindows(inv)
	}
	upg := map[string]hostscript.Upgrade{}
	for _, u := range inv.Upgradable {
		upg[u.Name] = u
	}
	out := []Found{}
	for _, s := range Catalog {
		byCycle := map[string]*Found{}
		var order []string
		for _, p := range inv.Installed {
			if !s.pkgs.MatchString(p.Name) {
				continue
			}
			up := Upstream(p.Version)
			if !upstreamRe.MatchString(up) || !strings.Contains(up, ".") && !s.MajorOnly {
				continue // metapackages like Debian's php-common 2:93
			}
			cyc := cycleOf(up)
			if s.MajorOnly {
				cyc = strings.Split(upstreamRe.FindString(up), ".")[0]
			}
			f := byCycle[cyc]
			if f == nil {
				f = &Found{ID: s.ID, Name: s.Name, Category: s.Category, Cycle: cyc, EOLProduct: s.EOL, Vendor: s.Product}
				byCycle[cyc] = f
				order = append(order, cyc)
			}
			f.Packages = append(f.Packages, p.Name)
			if IsVendor(p.Name, p.Version) {
				f.Vendor = true
			}
			if f.Version == "" || preferMain(p.Name, f.Packages[0]) {
				f.Version, f.Upstream = p.Version, up
				f.Source, f.SourceVersion = p.Source, p.SourceVersion
				if f.Source == "" {
					f.Source = p.Name
				}
				if f.SourceVersion == "" {
					f.SourceVersion = p.Version
				}
			}
			if u, ok := upg[p.Name]; ok {
				f.Upgrade = u.New
				f.Security = f.Security || u.Security
			}
		}
		for _, c := range order {
			f := byCycle[c]
			sort.Strings(f.Packages)
			f.NoSource = !slices.ContainsFunc(f.Packages, func(n string) bool { return !slices.Contains(inv.Orphans, n) })
			out = append(out, *f)
		}
	}
	// the running kernel and the operating system
	// a container (LXC …) runs on the kernel of its host: nothing to judge here
	if inv.Kernel != "" && inv.Container == "" {
		up := upstreamRe.FindString(inv.Kernel)
		f := Found{ID: "kernel", Name: "Linux-Kernel", Category: "System", Version: inv.Kernel, Upstream: up, Cycle: cycleOf(up), EOLProduct: "linux"}
		for _, u := range inv.Upgradable {
			if strings.HasPrefix(u.Name, "linux-image") || u.Name == "kernel" || u.Name == "kernel-core" {
				f.Upgrade = u.New
				f.Security = f.Security || u.Security
			}
		}
		out = append(out, f)
	}
	return append(out, DetectApps(inv)...)
}

// preferMain: the -common/-server/-core package carries the version people talk about.
func preferMain(name, current string) bool {
	return strings.HasSuffix(name, "-common") && !strings.HasSuffix(current, "-common")
}

// OSProduct maps os-release to an endoflife.date product and cycle.
func OSProduct(o hostscript.OSInfo) (product, cycle string) {
	major := strings.Split(o.VersionID, ".")[0]
	switch o.ID {
	case "debian":
		return "debian", major
	case "ubuntu":
		return "ubuntu", o.VersionID
	case "rhel":
		return "rhel", major
	case "rocky":
		return "rocky-linux", major
	case "almalinux":
		return "almalinux", major
	case "ol":
		return "oracle-linux", major
	case "centos":
		return "centos", major
	case "fedora":
		return "fedora", major
	case "opensuse-leap":
		return "opensuse", o.VersionID
	case "sles":
		return "sles", o.VersionID
	case "windows":
		return windowsCycle(o)
	}
	return "", ""
}

var winServerRe = regexp.MustCompile(`Server (\d{4})( R2)?`)
var winMajorRe = regexp.MustCompile(`Windows (\d+)`)

// windowsCycle maps a Windows version to endoflife.date: "windows-server" "2022" / "2012-r2",
// "windows" "11-24h2-w" (Home, Pro) or "11-24h2-e" (Enterprise, Education).
func windowsCycle(o hostscript.OSInfo) (string, string) {
	if m := winServerRe.FindStringSubmatch(o.Name); m != nil || o.Variant == "server" {
		if m == nil {
			return "", ""
		}
		c := m[1]
		if m[2] != "" {
			c += "-r2"
		}
		return "windows-server", c
	}
	m := winMajorRe.FindStringSubmatch(o.Name)
	if m == nil || o.Codename == "" {
		return "", ""
	}
	ed := "w"
	if strings.Contains(o.Name, "Enterprise") || strings.Contains(o.Name, "Education") {
		ed = "e"
	}
	return "windows", m[1] + "-" + strings.ToLower(o.Codename) + "-" + ed
}

// Ecosystem returns the OSV ecosystem of a host ("" = not supported by OSV lookups).
func Ecosystem(o hostscript.OSInfo) string {
	major := strings.Split(o.VersionID, ".")[0]
	switch o.ID {
	case "debian":
		if major != "" {
			return "Debian:" + major
		}
	case "ubuntu":
		if o.VersionID == "" {
			return ""
		}
		// LTS releases are YY.04 with an even year
		if strings.HasSuffix(o.VersionID, ".04") && len(major) == 2 && (major[1]-'0')%2 == 0 {
			return "Ubuntu:" + o.VersionID + ":LTS"
		}
		return "Ubuntu:" + o.VersionID
	case "rocky":
		if major != "" {
			return "Rocky Linux:" + major
		}
	case "almalinux":
		if major != "" {
			return "AlmaLinux:" + major
		}
	}
	return ""
}

// UsesSourceNames reports whether the OSV ecosystem lists source packages (Debian, Ubuntu)
// instead of binary packages (Rocky, Alma).
func UsesSourceNames(eco string) bool {
	return strings.HasPrefix(eco, "Debian:") || strings.HasPrefix(eco, "Ubuntu:")
}

// winSoftware: important Windows programs, found by their name in "Programme und Features"
// (registry) and matched with the winget package for updates.
type winSoftware struct {
	ID, Name, Category string
	pattern            *regexp.Regexp
	winget             string // winget id or id prefix (ends with ".")
	eol                string // endoflife.date product
}

func ws(id, name, cat, pattern, winget, eol string) winSoftware {
	return winSoftware{ID: id, Name: name, Category: cat, pattern: regexp.MustCompile(pattern), winget: winget, eol: eol}
}

// WinCatalog lists the Windows programs shown under "Wichtige Pakete".
var WinCatalog = []winSoftware{
	ws("chrome", "Google Chrome", "Browser", `^Google Chrome$`, "Google.Chrome", ""),
	ws("firefox", "Mozilla Firefox", "Browser", `^Mozilla Firefox( ESR)?\b`, "Mozilla.Firefox", "firefox"),
	ws("edge", "Microsoft Edge", "Browser", `^Microsoft Edge$`, "Microsoft.Edge", ""),
	ws("7zip", "7-Zip", "Werkzeug", `^7-Zip\b`, "7zip.7zip", ""),
	ws("notepadpp", "Notepad++", "Werkzeug", `^Notepad\+\+\b`, "Notepad++.Notepad++", ""),
	ws("acrobat", "Adobe Acrobat (Reader)", "Office", `^Adobe Acrobat\b`, "Adobe.Acrobat.", ""),
	ws("office", "Microsoft Office / 365", "Office", `^Microsoft (365|Office)\b`, "", ""),
	ws("vlc", "VLC media player", "Werkzeug", `^VLC media player$`, "VideoLAN.VLC", ""),
	ws("java", "Java", "Sprache", `^(Java \d+|Java\(TM\)|Eclipse Temurin|Microsoft Build of OpenJDK)\b`, "EclipseAdoptium.Temurin.", ""),
	ws("python", "Python", "Sprache", `^Python \d+\.\d+\.\d+`, "Python.Python.", "python"),
	ws("nodejs", "Node.js", "Sprache", `^Node\.js$`, "OpenJS.NodeJS", "nodejs"),
	ws("putty", "PuTTY", "Fernzugriff", `^PuTTY release`, "PuTTY.PuTTY", ""),
	ws("winscp", "WinSCP", "Fernzugriff", `^WinSCP\b`, "WinSCP.WinSCP", ""),
	ws("teamviewer", "TeamViewer", "Fernzugriff", `^TeamViewer\b`, "TeamViewer.TeamViewer", ""),
	ws("anydesk", "AnyDesk", "Fernzugriff", `^AnyDesk$`, "AnyDeskSoftwareGmbH.AnyDesk", ""),
	ws("zoom", "Zoom", "Kommunikation", `^Zoom( Workplace)?\b`, "Zoom.Zoom", ""),
	ws("teams", "Microsoft Teams", "Kommunikation", `^Microsoft Teams\b`, "Microsoft.Teams", ""),
	ws("openvpn", "OpenVPN", "Fernzugriff", `^OpenVPN\b`, "OpenVPNTechnologies.OpenVPN", ""),
	ws("wireguard", "WireGuard", "Fernzugriff", `^WireGuard$`, "WireGuard.WireGuard", ""),
	ws("veeam", "Veeam Agent", "Sicherung", `^Veeam Agent for Microsoft Windows`, "", ""),
}

// detectWindows: the system (Windows itself) and the catalog programs.
func detectWindows(inv hostscript.Inventory) []Found {
	out := []Found{}
	// Windows itself: pending updates of Windows Update count as its update
	sys := Found{ID: "windows", Name: firstWord(inv.OS.Name, "Windows"), Category: "System", Version: inv.Kernel, Upstream: inv.Kernel,
		Cycle: inv.OS.Codename, Vendor: true}
	for _, u := range inv.Upgradable {
		if u.Origin == "Windows Update" && (sys.Upgrade == "" || u.Security) {
			sys.Upgrade = u.Advisory
			if sys.Upgrade == "" {
				sys.Upgrade = u.Name
			}
			sys.Security = sys.Security || u.Security
		}
	}
	out = append(out, sys)
	for _, s := range WinCatalog {
		var f *Found
		for _, p := range inv.Installed {
			if !s.pattern.MatchString(p.Name) {
				continue
			}
			up := upstreamRe.FindString(p.Version)
			if f == nil {
				f = &Found{ID: s.ID, Name: s.Name, Category: s.Category, Version: p.Version, Upstream: up, Cycle: cycleOf(up), EOLProduct: s.eol, Vendor: true}
			}
			f.Packages = append(f.Packages, p.Name)
		}
		if f == nil {
			continue
		}
		if s.winget != "" {
			for _, u := range inv.Upgradable {
				id := strings.TrimPrefix(u.Name, "winget:")
				if id != u.Name && (id == s.winget || strings.HasSuffix(s.winget, ".") && strings.HasPrefix(id, s.winget)) {
					f.Upgrade = u.New
				}
			}
		}
		sort.Strings(f.Packages)
		out = append(out, *f)
	}
	return out
}

// firstWord: "Windows 11 Pro 24H2" stays, an empty name becomes def.
func firstWord(name, def string) string {
	if strings.TrimSpace(name) == "" {
		return def
	}
	return name
}
