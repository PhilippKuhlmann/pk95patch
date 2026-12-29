package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/core"
	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/notify"
	"pk95patch/internal/selfupdate"
	"pk95patch/internal/sshx"
	"pk95patch/internal/store"
)

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	o := s.C.Overview()
	evs, _ := s.C.St.Events(r.Context(), "", 0, 100)
	since := time.Now().Add(-24 * time.Hour).Unix()
	o.Events = slices.DeleteFunc(evs, func(e store.Event) bool { return e.TS < since })
	writeJSON(w, http.StatusOK, o)
}

// ---- hosts ----

func (s *Server) listHosts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"hosts": s.C.Rows(), "groups": s.C.Groups(), "sites": s.C.Sites()})
}

func (s *Server) getHost(w http.ResponseWriter, r *http.Request) {
	d, err := s.C.Detail(r.PathValue("id"), sshx.Fingerprint)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"detail": d, "groups": s.C.Groups(), "public_key": s.publicKey()})
}

func (s *Server) hostPackages(w http.ResponseWriter, r *http.Request) {
	if _, err := s.C.Host(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": s.C.Installed(r.PathValue("id"))})
}

// hostChanges: the package history (?q= name, ?by=own|other, ?before=<ts>.<id> next page).
func (s *Server) hostChanges(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.PkgFilter{HostID: r.PathValue("id"), Query: strings.TrimSpace(q.Get("q")), By: q.Get("by")}
	ts, id, _ := strings.Cut(q.Get("before"), ".")
	f.BeforeTS, _ = strconv.ParseInt(ts, 10, 64)
	f.BeforeID, _ = strconv.ParseInt(id, 10, 64)
	h, err := s.C.PkgHistory(f)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) saveHost(w http.ResponseWriter, r *http.Request) {
	h := model.Host{Port: 22} // not sent: the usual one
	if !decode(w, r, &h) {
		return
	}
	isNew := r.PathValue("id") == ""
	if !isNew {
		h.ID = r.PathValue("id")
	} else {
		h.ID = ""
	}
	saved, errs, err := s.C.SaveHost(h)
	if err != nil {
		fail(w, err)
		return
	}
	if fieldErrs(w, errs) {
		return
	}
	if isNew {
		s.C.Event("info", saved.Name, "Client hinzugefügt", "Über SSH ("+saved.User+"@"+saved.Address+").")
		_, _ = s.C.Enqueue(saved.ID, model.JobScan, model.JobParams{}, currentUser(r).Username)
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteHost(w http.ResponseWriter, r *http.Request) {
	if err := s.C.DeleteHost(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) setGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs     []string `json:"ids"`
		GroupID string   `json:"group_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.C.SetGroup(req.IDs, req.GroupID); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) sites(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sites": s.C.Sites()})
}

func (s *Server) setSite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs  []string `json:"ids"`
		Site string   `json:"site"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.C.SetSite(req.IDs, req.Site); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w)
}

func (s *Server) resetHostKey(w http.ResponseWriter, r *http.Request) {
	if err := s.C.ResetHostKey(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// resetAgent revokes the access of a client's agent so that it can register again.
func (s *Server) resetAgent(w http.ResponseWriter, r *http.Request) {
	if err := s.C.ResetAgent(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

type actionReq struct {
	Mode     string   `json:"mode"`
	Packages []string `json:"packages"`
	Remove   []string `json:"remove"` // mode full: removals the user allowed
	Reboot   bool     `json:"reboot"`
	Restart  bool     `json:"restart"` // upgrade: restart affected services afterwards
	Units    []string `json:"units"`   // restart: the services
	Disable  []string `json:"disable"` // release: sources to disable
	Action   string   `json:"action"`  // hold: hold or unhold
	Targets  []string `json:"targets"` // docker: Compose services "project/service"; app: applications
	Backup   bool     `json:"backup"`  // app: Nextcloud AIO backup first
}

// params builds the job parameters of a manual action; manual upgrades respect the group's
// exclusions unless explicit packages are given.
func (s *Server) params(hostID, kind string, req actionReq) (model.JobParams, error) {
	p := model.JobParams{}
	if kind == model.JobRestart {
		p.Units = req.Units
		return p, hostscript.Validate(kind, p)
	}
	if kind == model.JobDocker {
		return s.C.DockerParams(hostID, req.Targets)
	}
	if kind == model.JobApp {
		return s.C.AppParams(hostID, req.Targets, req.Action, req.Backup)
	}
	if kind == model.JobHold {
		p.Action, p.Packages = req.Action, req.Packages
		return p, hostscript.Validate(kind, p)
	}
	if kind == model.JobReleaseCheck {
		return s.C.ReleaseCheckParams(hostID)
	}
	if kind == model.JobRelease {
		return s.C.ReleaseParams(hostID, req.Disable, req.Reboot)
	}
	if kind != model.JobUpgrade {
		return p, nil
	}
	h, err := s.C.Host(hostID)
	if err != nil {
		return p, err
	}
	p.Mode, p.Reboot, p.Restart = req.Mode, req.Reboot, req.Restart
	switch req.Mode {
	case model.ModeSecurity, model.ModeAll:
		if g, err := s.C.Group(h.GroupID); err == nil {
			p.Exclude = core.PkgExcludes(g.Exclude)
		}
	case model.ModePackages:
		p.Packages = req.Packages
	case model.ModeFull:
		if st := s.C.State(hostID); st.Inv.PkgMgr != "apt" {
			return p, errors.New("Full-Upgrade gibt es nur für apt (Debian/Ubuntu).")
		}
		if g, err := s.C.Group(h.GroupID); err == nil {
			p.Exclude = core.PkgExcludes(g.Exclude)
		}
		p.Remove = req.Remove
	default:
		return p, errors.New("Bitte „Sicherheitsupdates“, „Alle Updates“ oder einzelne Pakete wählen.")
	}
	if err := s.C.BlockParams(hostID, &p); err != nil {
		return p, err
	}
	return p, hostscript.Validate(kind, p)
}

func (s *Server) action(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req actionReq
		if r.ContentLength != 0 && !decode(w, r, &req) {
			return
		}
		id := r.PathValue("id")
		p, err := s.params(id, kind, req)
		if err != nil {
			fail(w, err)
			return
		}
		j, err := s.C.Enqueue(id, kind, p, currentUser(r).Username)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, j)
	}
}

func (s *Server) bulk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"` // scan, upgrade, reboot
		actionReq
	}
	if !decode(w, r, &req) {
		return
	}
	switch req.Action {
	case model.JobScan, model.JobUpgrade, model.JobReboot:
	default:
		writeErr(w, http.StatusBadRequest, "Unbekannte Aktion.")
		return
	}
	if req.Mode == model.ModeFull {
		writeErr(w, http.StatusBadRequest, "Full-Upgrade nur einzeln pro Client (Vorschau prüfen).")
		return
	}
	n, skipped := 0, []string{}
	for _, id := range req.IDs {
		p, err := s.params(id, req.Action, req.actionReq)
		if err == nil && req.Action == model.JobReboot {
			err = s.bulkReboot(id, &p)
		}
		if err == nil {
			_, err = s.C.Enqueue(id, req.Action, p, currentUser(r).Username)
		}
		if err != nil {
			if h, herr := s.C.Host(id); herr == nil {
				skipped = append(skipped, h.Name+": "+err.Error())
			}
			continue
		}
		n++
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": n, "skipped": skipped})
}

// bulkReboot applies the rules of automatic reboots to a reboot of many clients at once: nobody
// looked at each of them, and all nodes of a Proxmox cluster together would take it down. The host
// checks guests and tasks again (Guard). A single reboot stays the user's decision.
func (s *Server) bulkReboot(id string, p *model.JobParams) error {
	h, err := s.C.Host(id)
	if err != nil {
		return err
	}
	g, _ := s.C.Group(h.GroupID) // manual: the policy's own switch does not matter
	if hold := s.C.RebootHold(h, g, true); hold != "" {
		return errors.New(hold)
	}
	p.Guard = true
	return nil
}

// testSSH tries the connection with the form values (before or after saving).
func (s *Server) testSSH(w http.ResponseWriter, r *http.Request) {
	h := model.Host{Port: 22}
	if !decode(w, r, &h) {
		return
	}
	key := ""
	if h.ID != "" {
		if old, err := s.C.Host(h.ID); err == nil && old.Address == strings.TrimSpace(h.Address) && old.Port == h.Port {
			key = old.HostKey
		}
	}
	errs := map[string]string{}
	if strings.TrimSpace(h.Address) == "" {
		errs["address"] = "Hostname oder IP-Adresse."
	}
	if h.Port < 1 || h.Port > 65535 {
		errs["port"] = "1 bis 65535."
	}
	if fieldErrs(w, errs) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	t := sshx.Target{Address: strings.TrimSpace(h.Address), Port: h.Port, User: strings.TrimSpace(h.User), Sudo: h.Sudo, HostKey: key}
	res, err := sshx.Run(ctx, s.C.Keys, t, sshx.ProbeScript, 30*time.Second)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "fingerprint": sshx.Fingerprint(res.HostKey)})
		return
	}
	lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	resp := map[string]any{"ok": res.Exit == 0, "fingerprint": sshx.Fingerprint(res.HostKey), "output": res.Stdout}
	if len(lines) >= 2 && strings.TrimSpace(lines[1]) != "0" {
		resp["ok"] = false
		resp["error"] = "Angemeldet als „" + strings.TrimSpace(lines[0]) + "“, aber ohne root-Rechte. Benutzer root verwenden oder „sudo ohne Passwort“ einschalten."
	}
	if res.Exit != 0 && resp["error"] == nil {
		resp["error"] = strings.TrimSpace(firstNonEmpty(res.Stderr, "Exit-Code "+strconv.Itoa(res.Exit)))
	}
	if len(lines) >= 4 {
		resp["system"] = strings.TrimSpace(lines[3])
	}
	writeJSON(w, http.StatusOK, resp)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// ---- groups ----

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	rows := s.C.Rows()
	type gview struct {
		model.Group
		Hosts      int   `json:"hosts"`
		Next       int64 `json:"next,omitempty"`
		DockerNext int64 `json:"docker_next,omitempty"`
		AppsNext   int64 `json:"apps_next,omitempty"`
	}
	out := []gview{}
	now := time.Now()
	for _, g := range s.C.Groups() {
		v := gview{Group: g}
		for _, h := range rows {
			if h.GroupID == g.ID {
				v.Hosts++
			}
		}
		if t := core.NextWindow(g, now); !t.IsZero() {
			v.Next = t.Unix()
		}
		if dw, ok := core.OwnWindow(g, "docker"); ok {
			if t := core.NextWindow(dw, now); !t.IsZero() {
				v.DockerNext = t.Unix()
			}
		}
		if aw, ok := core.OwnWindow(g, "apps"); ok {
			if t := core.NextWindow(aw, now); !t.IsZero() {
				v.AppsNext = t.Unix()
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": out, "hosts": rows})
}

func (s *Server) saveGroup(w http.ResponseWriter, r *http.Request) {
	var g model.Group
	if !decode(w, r, &g) {
		return
	}
	g.ID = r.PathValue("id")
	saved, errs, err := s.C.SaveGroup(g)
	if err != nil {
		fail(w, err)
		return
	}
	if fieldErrs(w, errs) {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) blocks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"blocks": s.C.BlockViews()})
}

func (s *Server) saveBlock(w http.ResponseWriter, r *http.Request) {
	var b model.Block
	if !decode(w, r, &b) {
		return
	}
	saved, errs, err := s.C.SaveBlock(b, currentUser(r).Username)
	if err != nil {
		fail(w, err)
		return
	}
	if fieldErrs(w, errs) {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) releaseBlock(w http.ResponseWriter, r *http.Request) {
	if err := s.C.ReleaseBlock(r.PathValue("id"), currentUser(r).Username); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) containers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"containers": s.C.Containers(), "apps": s.C.Apps()})
}

func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	writeJSON(w, http.StatusOK, map[string]any{"days": s.C.Calendar(days)})
}

func (s *Server) freezes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"freezes": s.C.FreezeViews()})
}

func (s *Server) saveFreeze(w http.ResponseWriter, r *http.Request) {
	var f model.Freeze
	if !decode(w, r, &f) {
		return
	}
	saved, errs, err := s.C.SaveFreeze(f, currentUser(r).Username)
	if err != nil {
		fail(w, err)
		return
	}
	if fieldErrs(w, errs) {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteFreeze(w http.ResponseWriter, r *http.Request) {
	if err := s.C.DeleteFreeze(r.PathValue("id"), currentUser(r).Username); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.C.DeleteGroup(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---- jobs ----

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	f := store.JobFilter{HostID: q.Get("host"), Before: before, Limit: 50}
	if q.Get("kind") == "changes" {
		f.Kinds = []string{model.JobUpgrade, model.JobReboot, model.JobRestart, model.JobRelease, model.JobDocker, model.JobApp, model.JobHold}
	}
	switch q.Get("state") {
	case "active":
		f.States = []string{model.JobQueued, model.JobRunning}
	case "failed":
		f.States = []string{model.JobFailed}
	}
	list, err := s.C.St.Jobs(f)
	if err != nil {
		internalErr(w, "jobs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": list, "more": len(list) >= 50})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	j, err := s.C.JobView(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.C.CancelJob(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusConflict, "Der Auftrag läuft bereits oder ist beendet.")
			return
		}
		fail(w, err)
		return
	}
	ok(w)
}

// ---- software, vulnerabilities, packages ----

func (s *Server) software(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"entries": s.C.SoftwareList(), "online": s.C.Settings().Online})
}

func (s *Server) vulns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"vulns": s.C.Vulns(), "online": s.C.Settings().Online})
}

func (s *Server) refreshRisk(w http.ResponseWriter, r *http.Request) {
	s.C.RefreshRisk()
	ok(w)
}

func (s *Server) searchPackages(w http.ResponseWriter, r *http.Request) {
	hits, more := s.C.SearchPackages(r.URL.Query().Get("q"), 500)
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "more": more})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	list, err := s.C.St.Events(r.Context(), q.Get("severity"), before, 50)
	if err != nil {
		internalErr(w, "events", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": list, "more": len(list) >= 50})
}

// ---- settings ----

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	set := s.C.Settings()
	set.EnrollKey = ""
	n := set.Notify
	has := map[string]bool{"smtp_password": n.SMTPPass != "", "hook_token": n.HookToken != "", "telegram_token": n.TelegramToken != ""}
	set.Notify.SMTPPass, set.Notify.HookToken, set.Notify.TelegramToken = "", "", ""
	kinds := map[string]bool{}
	for _, k := range core.AlertKinds {
		kinds[k.Key] = n.Wants(k.Key)
	}
	set.Notify.Kinds = kinds
	host, _ := os.Hostname()
	dataDir := s.C.Opt.DataDir
	if s.C.Opt.Public { // nothing about the machine the demo runs on
		host, dataDir = demoHost, "/data"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": set, "env_public_url": s.C.Opt.PublicURL, "env_instance": s.C.Opt.Instance,
		"alert_kinds": core.AlertKinds, "has": has,
		"sessions": s.C.Sessions(), "session_choices": map[string]any{"idle_minutes": core.SessionIdleChoices, "max_hours": core.SessionMaxChoices},
		"public_key": s.publicKey(), "key_fingerprint": sshx.Fingerprint(s.publicKey()),
		"system": map[string]any{"version": s.C.Opt.Version, "data_dir": dataDir, "hostname": host,
			"fingerprint": s.Opt.Fingerprint, "tls": s.Opt.Secure, "cert_untrusted": s.Opt.CustomPinned, "demo": s.C.Opt.Demo, "time_zone": time.Now().Format("MST -07:00")},
	})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var set core.Settings
	if !decode(w, r, &set) {
		return
	}
	before := s.C.Settings().Online
	errs, err := s.C.SaveSettings(set)
	if err != nil {
		internalErr(w, "settings", err)
		return
	}
	if fieldErrs(w, errs) {
		return
	}
	if s.C.Settings().Online != before {
		s.C.RefreshRisk()
	}
	ok(w)
}

// ---- agents ----

// serverURL is the address agents use: the public URL, else derived from the request.
func (s *Server) serverURL(public string, r *http.Request) string {
	if public = strings.TrimRight(strings.TrimSpace(public), "/"); public != "" {
		return public
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	proxied := s.fromProxy(r)
	if p := strings.ToLower(firstValue(r.Header.Get("X-Forwarded-Proto"))); proxied && (p == "http" || p == "https") {
		scheme = p
	}
	host := ""
	if proxied {
		host = firstValue(r.Header.Get("X-Forwarded-Host"))
	}
	if !validHost(host) {
		host = r.Host
	}
	if !validHost(host) {
		return ""
	}
	return scheme + "://" + host
}

func validHost(h string) bool {
	if h == "" || len(h) > 255 {
		return false
	}
	for _, c := range h {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".-:[]_", c)) {
			return false
		}
	}
	return true
}

func (s *Server) distParams(r *http.Request) agentdist.Params {
	p := agentdist.Params{ServerURL: s.serverURL(s.C.PublicURL(), r), Version: s.Agents.Version()}
	if s.Opt.Pinned {
		p.Fingerprint, p.PubKeyPin = s.Opt.Fingerprint, s.Opt.PubKeyPin
	}
	return p
}

func (s *Server) agents(w http.ResponseWriter, r *http.Request) {
	bins := s.Agents.Binaries()
	p := s.distParams(r)
	key := s.C.Settings().EnrollKey
	list := []core.HostRow{}
	for _, h := range s.C.Rows() {
		if h.Transport == model.TransportAgent {
			list = append(list, h)
		}
	}
	if s.C.Opt.Public { // no keys, hence no commands either: nobody can connect a client here
		list = s.C.Rows() // the simulated clients stand for agents
		for i := range list {
			list[i].AgentVersion, list[i].LastSeen = s.Agents.Version(), time.Now().Unix()
		}
		writeJSON(w, http.StatusOK, map[string]any{"server_url": p.ServerURL, "version": s.Agents.Version(), "binaries": bins, "agents": list, "auto_update": true,
			"uninstall": agentdist.UninstallCommand, "uninstall_windows": agentdist.UninstallCommandWindows})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enroll_key": key, "server_url": p.ServerURL, "fingerprint": s.Opt.Fingerprint, "version": s.Agents.Version(),
		"command": agentdist.Command(p, key, bins), "command_windows": agentdist.CommandWindows(p, key, bins), "binaries": bins, "agents": list,
		"uninstall": agentdist.UninstallCommand, "uninstall_windows": agentdist.UninstallCommandWindows,
		"insecure_url": p.ServerURL != "" && !model.SecureServer(p.ServerURL), // no install command without HTTPS
		"auto_update":  !s.C.Settings().NoAgentUpdate,
		"public_key":   s.C.Keys.Public, "key_fingerprint": sshx.Fingerprint(s.C.Keys.Public),
	})
}

func (s *Server) rotateKey(w http.ResponseWriter, r *http.Request) {
	key, err := s.C.RotateEnrollKey()
	if err != nil {
		internalErr(w, "enroll key", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enroll_key": key})
}

func (s *Server) installScript(w http.ResponseWriter, r *http.Request) {
	b, err := agentdist.InstallScript(s.distParams(r))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("echo 'Fehler: " + strings.ReplaceAll(err.Error(), "'", "") + "' >&2; exit 1\n"))
		return
	}
	_, _ = w.Write(b)
}

func (s *Server) installScriptPS(w http.ResponseWriter, r *http.Request) {
	b, err := agentdist.InstallScriptPS(s.distParams(r))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("throw 'Fehler: " + strings.ReplaceAll(err.Error(), "'", "") + "'\n"))
		return
	}
	_, _ = w.Write(b)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	b, path, ok := s.Agents.Lookup(r.PathValue("os"), r.PathValue("arch"))
	if !ok {
		writeErr(w, http.StatusNotFound, "Für dieses System gibt es keinen Agent auf dem Server.")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Agent-Datei nicht lesbar.")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+b.File+`"`)
	w.Header().Set("X-Checksum-SHA256", b.SHA256)
	http.ServeContent(w, r, b.File, time.Time{}, f)
}

// Successful registrations per hour (in all: Server.regs). A rollout of some hundred clients behind
// one address fits in.
const (
	regPerIP    = 300
	regPerAgent = 5
)

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.limited(ip) {
		writeErr(w, http.StatusTooManyRequests, tooMany)
		return
	}
	var req model.AgentRegister
	if !decodeLimit(w, r, &req, 64<<10) {
		return
	}
	// The key is known to everybody who installs agents. The same machine again and again is no
	// installation either; every time writes an event and queues a scan.
	machine := strings.TrimSpace(req.AgentID)
	if m := []rune(machine); len(m) > 128 { // as RegisterAgent shortens it
		machine = string(m[:128])
	}
	undo, free := s.regs.take(time.Now(), quotaKey{"ip:" + limKey(ip), regPerIP}, quotaKey{"agent:" + machine, regPerAgent})
	if !free {
		w.Header().Set("Retry-After", "3600")
		writeErr(w, http.StatusTooManyRequests, "Zu viele Anmeldungen von Clients in der letzten Stunde. Bitte später erneut versuchen.")
		return
	}
	res, err := s.C.RegisterAgent(req)
	if err != nil {
		undo()
	}
	if errors.Is(err, core.ErrBadKey) {
		s.failed(ip)
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	if errors.Is(err, core.ErrKnownAgent) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type hostKey struct{}

// agentAuth checks the bearer token of an agent.
func (s *Server) agentAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !found {
			writeErr(w, http.StatusUnauthorized, "Token fehlt.")
			return
		}
		id, err := s.C.St.AgentHost(strings.TrimSpace(tok))
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusUnauthorized, "Token ungültig.")
			return
		}
		if err != nil {
			unavailable(w, "agent token", err)
			return
		}
		release, ok := s.agentTake(id)
		if !ok {
			w.Header().Set("Retry-After", "10")
			writeErr(w, http.StatusTooManyRequests, "Zu viele Anfragen dieses Agents.")
			return
		}
		defer release()
		next(w, r.WithContext(context.WithValue(r.Context(), hostKey{}, id)))
	}
}

// An agent polls, sends its log every 4 s and posts a result: a few requests at a time and about
// one a second are plenty. More would only let one client keep the database busy for all.
const (
	agentBurst    = 30 // requests in a row
	agentRefill   = 1  // per second
	agentInFlight = 4  // at the same time (poll, progress, result; an old poll ending)
)

type agentRate struct {
	tokens   float64
	last     time.Time
	inFlight int
}

// agentTake admits a request of an agent host; release ends it.
func (s *Server) agentTake(id string) (release func(), ok bool) {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	now := time.Now()
	a := s.agentLim[id]
	if a == nil {
		a = &agentRate{tokens: agentBurst, last: now}
		s.agentLim[id] = a
	}
	a.tokens = min(agentBurst, a.tokens+now.Sub(a.last).Seconds()*agentRefill)
	a.last = now
	if a.tokens < 1 || a.inFlight >= agentInFlight {
		return nil, false
	}
	a.tokens--
	a.inFlight++
	return func() {
		s.agentMu.Lock()
		defer s.agentMu.Unlock()
		a.inFlight--
	}, true
}

func (s *Server) poll(w http.ResponseWriter, r *http.Request) {
	id, _ := r.Context().Value(hostKey{}).(string)
	var req model.AgentPoll
	if !decodeLimit(w, r, &req, 16<<10) {
		return
	}
	s.C.AgentSeen(id, req.Version)
	if req.UpdateError != "" {
		s.C.AgentUpdateFailed(id, req.UpdateError)
	}
	// an available update ends the long poll at once: an idle agent installs it right away
	upd := s.agentUpdate(req)
	wait := 25 * time.Second
	if upd != nil {
		wait = 0
	}
	job, err := s.C.AgentPoll(r.Context(), id, wait)
	if err != nil {
		fail(w, err)
		return
	}
	job.Update = upd
	writeJSON(w, http.StatusOK, job)
}

// agentUpdate offers the server's agent build when the agent runs an older version. Development
// builds ("dev") are never replaced or offered.
func (s *Server) agentUpdate(req model.AgentPoll) *model.AgentUpdate {
	want := s.Agents.Version()
	if s.C.Settings().NoAgentUpdate || req.Arch == "" || req.Version == "" || !selfupdate.Newer(want, req.Version) ||
		strings.HasPrefix(want, "dev") || strings.HasPrefix(req.Version, "dev") {
		return nil
	}
	goos := firstNonEmpty(req.OS, "linux")
	b, _, ok := s.Agents.Lookup(goos, req.Arch)
	if !ok {
		return nil
	}
	m, sig := s.Agents.Release()
	return &model.AgentUpdate{Version: want, Path: "/agent/download/" + goos + "/" + req.Arch, SHA256: b.SHA256, Manifest: m, Signature: sig}
}

func (s *Server) result(w http.ResponseWriter, r *http.Request) {
	id, _ := r.Context().Value(hostKey{}).(string)
	var res model.AgentResult
	if !decodeLimit(w, r, &res, 34<<20) {
		return
	}
	s.C.AgentSeen(id, "")
	if err := s.C.AgentResult(id, res); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// progress stores the log of a running job.
func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	id, _ := r.Context().Value(hostKey{}).(string)
	var p model.AgentProgress
	if !decodeLimit(w, r, &p, 1<<20) {
		return
	}
	s.C.AgentSeen(id, "")
	if err := s.C.JobProgress(id, p); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---- notifications ----

func (s *Server) putNotify(w http.ResponseWriter, r *http.Request) {
	var n core.NotifySettings
	if !decode(w, r, &n) {
		return
	}
	errs, err := s.C.SaveNotify(n)
	if err != nil {
		internalErr(w, "notify settings", err)
		return
	}
	if fieldErrs(w, errs) {
		return
	}
	ok(w)
}

// testNotify sends a test message with the unsaved form values (empty secrets: stored ones).
func (s *Server) testNotify(w http.ResponseWriter, r *http.Request) {
	var n notify.Settings
	if !decode(w, r, &n) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if err := s.C.TestNotify(ctx, n); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	ok(w)
}

// telegramChats lists the chats that wrote to the bot, to pick the chat id.
func (s *Server) telegramChats(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !notify.TelegramCodeOK(req.Code) {
		writeErr(w, http.StatusBadRequest, "Code fehlt – Seite neu laden.")
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		token = s.C.Settings().Notify.TelegramToken
	}
	if !notify.ValidTelegramToken(token) {
		fieldErrs(w, map[string]string{"telegram_token": "Zuerst den Bot-Token von @BotFather eintragen."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	chats, err := notify.TelegramChatsWith(ctx, token, req.Code)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if chats == nil {
		chats = []notify.TelegramChat{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"chats": chats})
}

func digestDays(r *http.Request) int {
	if r.URL.Query().Get("period") == "weekly" {
		return 7
	}
	return 1
}

// digestPreview shows the report as the mail would look.
func (s *Server) digestPreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	_, _ = w.Write([]byte(notify.HTMLPreview(s.C.Digest(digestDays(r)))))
}

func (s *Server) digestSend(w http.ResponseWriter, r *http.Request) {
	n := s.C.Settings().Notify
	if !n.MailEnabled && !n.HookEnabled && !n.TelegramEnabled {
		writeErr(w, http.StatusBadRequest, "Kein Benachrichtigungsweg eingeschaltet.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if err := s.C.Send(ctx, n.Settings, s.C.Digest(digestDays(r))); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	ok(w)
}

// reportPDF downloads the patch report of a month (?month=2026-11, default the current one).
func (s *Server) reportPDF(w http.ResponseWriter, r *http.Request) {
	data, name, err := s.C.ReportPDF(r.URL.Query().Get("month"), r.URL.Query().Get("site"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// reportSend sends the patch report of a month now ({"month": "2026-11"}).
func (s *Server) reportSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Month string `json:"month"`
	}
	if r.ContentLength != 0 && !decode(w, r, &req) {
		return
	}
	n := s.C.Settings().Notify
	if !n.MailEnabled && !n.HookEnabled && !n.TelegramEnabled {
		writeErr(w, http.StatusBadRequest, "Kein Benachrichtigungsweg eingeschaltet.")
		return
	}
	m, err := s.C.ReportMessage(req.Month)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ns := n.Settings
	ns.MinSeverity = "info" // asked for: whatever the minimum severity is
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if err := s.C.Send(ctx, ns, m); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	ok(w)
}

// ---- Proxmox patch plans ----

func (s *Server) pvePlans(w http.ResponseWriter, r *http.Request) {
	plans := s.C.Plans()
	for i := range plans {
		if len(plans[i].Log) > 3 { // the list shows the latest lines only
			plans[i].Log = plans[i].Log[len(plans[i].Log)-3:]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": s.C.PlanTargets(), "plans": plans})
}

func (s *Server) pvePreview(w http.ResponseWriter, r *http.Request) {
	pv, err := s.C.PlanPreview(r.URL.Query().Get("key"), r.URL.Query().Get("mode"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (s *Server) pveStart(w http.ResponseWriter, r *http.Request) {
	var req core.PlanRequest
	if !decode(w, r, &req) {
		return
	}
	p, err := s.C.StartPlan(req, currentUser(r).Username)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) pvePlan(w http.ResponseWriter, r *http.Request) {
	p, err := s.C.GetPlan(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) pveAction(w http.ResponseWriter, r *http.Request) {
	p, err := s.C.PlanAction(r.PathValue("id"), r.PathValue("action"), currentUser(r).Username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(w, err)
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}
