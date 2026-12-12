package core

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"sort"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// A patch plan updates the Proxmox VE nodes of a cluster (or a single node) one after the
// other: scan, install, (Ceph noout), migrate the running guests away or leave them to Proxmox,
// restart, wait until the node is back with quorum and healthy Ceph, migrate the guests back.
// It is started by hand after a preview and pauses on every problem.

const kindPlan = "pveplan"

// Plan modes.
const (
	PlanMigrate = "migrate" // move running guests to other nodes and back afterwards
	PlanInPlace = "inplace" // restart with the guests on the node (Proxmox stops and starts them)
)

// Plan states.
const (
	PlanRunning  = "running"
	PlanPaused   = "paused"
	PlanDone     = "done"
	PlanCanceled = "canceled"
)

// Steps of a node.
const (
	stepScan     = "scan"
	stepUpgrade  = "upgrade"
	stepNoout    = "noout"
	stepEvacuate = "evacuate"
	stepReboot   = "reboot"
	stepBack     = "back"
	stepReturn   = "return"
	stepUnnoout  = "unnoout"
	stepDone     = "done"
)

var stepOrder = []string{stepScan, stepUpgrade, stepNoout, stepEvacuate, stepReboot, stepBack, stepReturn, stepUnnoout, stepDone}

const (
	backTimeout  = 30 * time.Minute // node back with quorum and healthy Ceph
	waitTasks    = 30 * time.Minute // running Proxmox tasks before a restart
	planKeep     = 30               // finished plans kept
	planRescanIn = 30               // seconds between scans while waiting for a node
)

// Plan is a patch plan (stored as object "pveplan").
type Plan struct {
	ID      string     `json:"id"`
	Key     string     `json:"key"`   // cluster name or "host:<id>"
	Title   string     `json:"title"` // "Cluster „pvec01“"
	Mode    string     `json:"mode"`
	Always  bool       `json:"always"` // restart even without a required restart
	Ceph    bool       `json:"ceph"`
	State   string     `json:"state"`
	Message string     `json:"message,omitempty"` // why it paused or how it ended
	Nodes   []PlanNode `json:"nodes"`
	Current int        `json:"current"`
	Created int64      `json:"created"`
	Ended   int64      `json:"ended,omitempty"`
	By      string     `json:"by"`
	Log     []PlanLog  `json:"log"`
}

// PlanNode is one node of a plan.
type PlanNode struct {
	HostID  string     `json:"host_id"`
	Name    string     `json:"name"` // host name in PK95 Patch
	Node    string     `json:"node"` // Proxmox node name
	Step    string     `json:"step"`
	State   string     `json:"state"` // pending, running, done
	Job     int64      `json:"job,omitempty"`
	Since   int64      `json:"since,omitempty"` // start of the current step
	Tries   int        `json:"tries,omitempty"`
	Moves   []PlanMove `json:"moves,omitempty"`
	CephSet bool       `json:"ceph_set,omitempty"` // noout set for this node
	Result  string     `json:"result,omitempty"`
}

// PlanMove is a guest migrated away from the node.
type PlanMove struct {
	Type string `json:"type"`
	ID   int    `json:"id"`
	Name string `json:"name"`
	To   string `json:"to"`
	Back bool   `json:"back"`
	// Pending: the migration away runs (unconfirmed).
	Pending bool `json:"pending,omitempty"`
}

// PlanLog is a line of the plan's protocol.
type PlanLog struct {
	Time  int64  `json:"time"`
	Node  string `json:"node,omitempty"`
	Text  string `json:"text"`
	Level string `json:"level"` // info, warn, error
}

func guestLabel(t string, id int, name string) string {
	w := "VM"
	if t == "lxc" {
		w = "CT"
	}
	if name != "" {
		return fmt.Sprintf("%s %d (%s)", w, id, name)
	}
	return fmt.Sprintf("%s %d", w, id)
}

// ---- preview ----

// PlanTarget is a cluster (or standalone node) that can get a plan.
type PlanTarget struct {
	Key   string `json:"key"`   // cluster name or "host:<id>"
	Title string `json:"title"` // "Cluster „pvec01“" / "Einzelknoten pve01"
	Kind  string `json:"kind"`  // standalone, two, cluster
	Ceph  bool   `json:"ceph"`
	Hosts int    `json:"hosts"` // nodes in PK95 Patch
	Nodes int    `json:"nodes"` // nodes of the cluster
	// Active: id of a running or paused plan.
	Active string `json:"active,omitempty"`
}

// PreviewNode is a node in the preview.
type PreviewNode struct {
	HostID   string             `json:"host_id,omitempty"` // "" = not in PK95 Patch
	Name     string             `json:"name"`
	Node     string             `json:"node"`
	Online   bool               `json:"online"`
	Updates  int                `json:"updates"`
	Security int                `json:"security"`
	Reboot   bool               `json:"reboot"`
	Version  string             `json:"version,omitempty"`
	Guests   []hostscript.Guest `json:"guests"`
	Moves    []PlanMove         `json:"moves"`
	Problem  string             `json:"problem,omitempty"` // this node cannot be patched now
}

// Preview is what a plan would do.
type Preview struct {
	Target   PlanTarget    `json:"target"`
	Mode     string        `json:"mode"`
	Topology string        `json:"topology"`
	Nodes    []PreviewNode `json:"nodes"`
	Notes    []string      `json:"notes"`
	Warnings []string      `json:"warnings"`
	Blockers []string      `json:"blockers"`
}

type pveMember struct {
	h  model.Host
	st HostState
}

// pveMembers returns the PK95 hosts of a target (cluster name or "host:<id>").
func (c *Core) pveMembers(key string) ([]pveMember, error) {
	var out []pveMember
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		st := c.State(h.ID)
		p := st.Inv.PVE
		if p == nil || p.Product != "pve" {
			continue
		}
		if key == "host:"+h.ID || (p.Cluster != "" && p.Cluster == key) {
			out = append(out, pveMember{h, st})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Kein Proxmox-VE-Knoten dazu gefunden.")
	}
	sort.Slice(out, func(i, j int) bool { return nodeName(out[i]) < nodeName(out[j]) })
	return out, nil
}

func nodeName(m pveMember) string {
	if p := m.st.Inv.PVE; p != nil && p.Node != "" {
		return p.Node
	}
	name, _, _ := strings.Cut(m.st.Inv.Hostname, ".")
	return firstNonEmpty(name, m.h.Name)
}

// PlanTargets lists the clusters and standalone nodes of Proxmox VE.
func (c *Core) PlanTargets() []PlanTarget {
	byKey := map[string]*PlanTarget{}
	var keys []string
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		p := c.State(h.ID).Inv.PVE
		if p == nil || p.Product != "pve" {
			continue
		}
		key, title := p.Cluster, "Cluster „"+p.Cluster+"“"
		if key == "" {
			key, title = "host:"+h.ID, "Einzelknoten "+h.Name
		}
		t, ok := byKey[key]
		if !ok {
			t = &PlanTarget{Key: key, Title: title}
			byKey[key] = t
			keys = append(keys, key)
		}
		t.Hosts++
		t.Ceph = t.Ceph || p.Ceph
		t.Nodes = max(t.Nodes, len(p.Nodes), 1)
	}
	sort.Strings(keys)
	out := []PlanTarget{}
	active := c.Plans()
	for _, k := range keys {
		t := byKey[k]
		t.Nodes = max(t.Nodes, t.Hosts)
		t.Kind = topoKind(t.Nodes, strings.HasPrefix(k, "host:"))
		for _, p := range active {
			if p.Key == k && (p.State == PlanRunning || p.State == PlanPaused) {
				t.Active = p.ID
			}
		}
		out = append(out, *t)
	}
	return out
}

func topoKind(nodes int, standalone bool) string {
	switch {
	case standalone:
		return "standalone"
	case nodes == 2:
		return "two"
	}
	return "cluster"
}

// assignTargets spreads the running guests round-robin over the online nodes, starting with
// those that run the fewest guests (as far as known).
func assignTargets(self string, guests []hostscript.Guest, nodes []hostscript.PVENode, load map[string]int) []PlanMove {
	var cands []string
	for _, n := range nodes {
		if n.Online && n.Name != self {
			cands = append(cands, n.Name)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool { return load[cands[i]] < load[cands[j]] })
	var out []PlanMove
	for _, g := range running(guests) {
		out = append(out, PlanMove{Type: g.Type, ID: g.ID, Name: g.Name, To: cands[len(out)%len(cands)]})
	}
	return out
}

func running(gs []hostscript.Guest) []hostscript.Guest {
	var out []hostscript.Guest
	for _, g := range gs {
		if g.Status == "running" {
			out = append(out, g)
		}
	}
	return out
}

// PlanPreview shows what a plan of the target would do and what stands against it.
func (c *Core) PlanPreview(key, mode string) (Preview, error) {
	if mode != PlanMigrate && mode != PlanInPlace {
		mode = PlanMigrate
	}
	members, err := c.pveMembers(key)
	if err != nil {
		return Preview{}, err
	}
	pv := Preview{Mode: mode, Nodes: []PreviewNode{}, Notes: []string{}, Warnings: []string{}, Blockers: []string{}}
	for _, t := range c.PlanTargets() {
		if t.Key == key {
			pv.Target = t
		}
	}
	// the cluster as the members see it
	var nodes []hostscript.PVENode
	quorate, qdevice, ceph, cephHealth, ha, repl := "", false, false, "", 0, 0
	load := map[string]int{}
	// The cluster name is what each client says about itself: the facts are combined so that a
	// client cannot make the plan less careful – the node lists must agree, a node counts as
	// online and the QDevice as present only when every member says so.
	disagree := false
	for i, m := range members {
		p := m.st.Inv.PVE
		if i == 0 {
			nodes = slices.Clone(p.Nodes)
			qdevice = p.QDevice
		} else {
			if !sameNodes(nodes, p.Nodes) {
				disagree = true
			}
			for k := range nodes {
				if j := slices.IndexFunc(p.Nodes, func(x hostscript.PVENode) bool { return x.Name == nodes[k].Name }); j < 0 || !p.Nodes[j].Online {
					nodes[k].Online = false
				}
			}
			qdevice = qdevice && p.QDevice
		}
		if quorate == "" || p.Quorate != "yes" {
			quorate = p.Quorate
		}
		ceph = ceph || p.Ceph
		if p.CephHealth != "" && (cephHealth == "" || cephHealth == "ok" || cephHealth == "noout") && cephHealth != p.CephHealth {
			if cephHealth != "noout" || p.CephHealth != "ok" {
				cephHealth = p.CephHealth
			}
		}
		ha, repl = max(ha, p.HA), max(repl, p.Replication)
		load[nodeName(m)] = len(running(p.GuestList))
	}
	standalone := strings.HasPrefix(key, "host:")
	stale := false
	if standalone {
		nodes = []hostscript.PVENode{{Name: nodeName(members[0]), Online: true}}
	} else if len(nodes) == 0 {
		// scanned by an older agent: no cluster data yet
		stale = true
		for _, m := range members {
			nodes = append(nodes, hostscript.PVENode{Name: nodeName(m), Online: true})
		}
	}
	if !standalone && !stale {
		for _, m := range members {
			if !slices.ContainsFunc(nodes, func(x hostscript.PVENode) bool { return x.Name == nodeName(m) }) {
				disagree = true
			}
		}
	}
	n := len(nodes)
	switch topoKind(n, standalone) {
	case "standalone":
		pv.Topology = "Einzelknoten"
	case "two":
		pv.Topology = "2-Knoten-Cluster"
		if qdevice {
			pv.Topology += " mit QDevice"
		}
		if repl > 0 {
			pv.Topology += ", Replikation"
		}
	default:
		pv.Topology = fmt.Sprintf("Cluster mit %d Knoten", n)
		if ceph {
			pv.Topology += " und Ceph"
		}
	}
	inPK := map[string]pveMember{}
	for _, m := range members {
		inPK[nodeName(m)] = m
	}
	online := 0
	for _, nd := range nodes {
		if nd.Online {
			online++
		}
	}
	for _, nd := range nodes {
		pn := PreviewNode{Name: nd.Name, Node: nd.Name, Online: nd.Online, Guests: []hostscript.Guest{}, Moves: []PlanMove{}}
		m, ok := inPK[nd.Name]
		if !ok {
			pn.Problem = "nicht in PK95 Patch – wird nicht aktualisiert, dient nur als Ziel"
			pv.Nodes = append(pv.Nodes, pn)
			continue
		}
		r, _ := c.Row(m.h.ID)
		pn.HostID, pn.Name, pn.Updates, pn.Security, pn.Reboot = m.h.ID, m.h.Name, r.Updates, r.Security, r.Reboot
		pn.Version = m.st.Inv.PVE.Version
		pn.Guests = append(pn.Guests, m.st.Inv.PVE.GuestList...)
		switch {
		case r.State == StateOffline:
			pn.Problem = "Agent ohne Kontakt"
		case r.State == StateError:
			pn.Problem = "letzte Prüfung fehlgeschlagen"
		case !nd.Online && n > 1:
			pn.Problem = "laut Cluster offline"
		}
		if mode == PlanMigrate {
			if mv := assignTargets(nd.Name, pn.Guests, nodes, load); mv != nil {
				pn.Moves = mv
			}
		}
		pv.Nodes = append(pv.Nodes, pn)
	}
	// blockers and warnings
	if stale {
		pv.Blockers = append(pv.Blockers, "Für die Knoten fehlen die Cluster-Daten (Knotenliste, Gäste) – erst die Knoten neu prüfen (Agent ab Version 0.1.8).")
	}
	if disagree {
		pv.Blockers = append(pv.Blockers, "Die Knoten melden verschiedene Cluster-Daten (Knotenliste) – erst alle Knoten neu prüfen. Steht ein Client fälschlich im Cluster, ihn aus PK95 Patch entfernen.")
	}
	if mode == PlanMigrate && standalone {
		pv.Blockers = append(pv.Blockers, "Einzelknoten: Die Gäste können nirgendwohin verschoben werden – „Ohne Verschieben“ wählen.")
	}
	if n > 1 && quorate != "yes" {
		pv.Blockers = append(pv.Blockers, "Der Cluster hat laut letzter Prüfung kein Quorum.")
	}
	if n == 2 && !qdevice {
		if ha > 0 {
			pv.Blockers = append(pv.Blockers, "2-Knoten-Cluster ohne QDevice mit HA-Gästen: Startet ein Knoten neu, verliert der andere das Quorum und HA schaltet ihn ab (Fencing). Erst ein QDevice einrichten (pvecm qdevice setup).")
		} else {
			pv.Warnings = append(pv.Warnings, "2-Knoten-Cluster ohne QDevice: Während ein Knoten neu startet, hat der andere kein Quorum. Gäste laufen weiter, aber Starten, Migrieren und Konfigurieren geht in dieser Zeit nicht.")
		}
	}
	if n > 2 {
		votes, after := n, online-1
		if qdevice {
			votes, after = votes+1, after+1
		}
		if after < votes/2+1 {
			pv.Blockers = append(pv.Blockers, fmt.Sprintf("Nur %d von %d Knoten online – ein weiterer Neustart würde das Quorum kosten.", online, n))
		} else if online < n {
			pv.Warnings = append(pv.Warnings, fmt.Sprintf("%d von %d Knoten online – weniger Ziele für die Gäste.", online, n))
		}
	}
	if ceph {
		switch cephHealth {
		case "ok":
		case "noout":
			pv.Warnings = append(pv.Warnings, "Ceph: Das Flag noout ist bereits gesetzt. Der Plan setzt es für jeden Neustart und hebt es danach auf.")
		case "", "unknown":
			pv.Warnings = append(pv.Warnings, "Ceph-Zustand unbekannt – nach der nächsten Prüfung erneut ansehen.")
		default:
			pv.Blockers = append(pv.Blockers, "Ceph ist nicht gesund ("+cephHealth+") – erst „ceph health detail“ prüfen.")
		}
		pv.Notes = append(pv.Notes, "Ceph: Vor jedem Neustart wird „ceph osd set noout“ gesetzt; weiter geht es erst, wenn Ceph danach wieder gesund ist. Dann wird noout aufgehoben.")
	}
	if mode == PlanMigrate {
		pv.Notes = append(pv.Notes, "Laufende VMs werden live migriert, laufende Container mit kurzem Neustart (restart mode). Nach dem Neustart des Knotens kommen alle Gäste auf ihren Knoten zurück.")
		if ha > 0 {
			pv.Notes = append(pv.Notes, "HA-Gäste werden über den HA-Manager verschoben.")
		}
		if repl > 0 {
			pv.Notes = append(pv.Notes, "Replizierte Gäste (ZFS) übertragen nur die Änderungen seit der letzten Replikation.")
		}
		if !ceph {
			pv.Notes = append(pv.Notes, "Gäste mit lokalen Datenträgern ohne Replikation werden vollständig kopiert – das kann dauern.")
		}
	} else {
		pv.Notes = append(pv.Notes, "Ohne Verschieben: Beim Neustart fährt Proxmox die Gäste herunter und startet die mit „Beim Booten starten“ wieder (Startreihenfolge laut Konfiguration). Laufende Aufgaben wie Sicherungen werden vorher abgewartet.")
	}
	steps := "prüfen → Updates (full-upgrade) → "
	if ceph {
		steps += "Ceph noout → "
	}
	if mode == PlanMigrate {
		steps += "Gäste wegmigrieren → "
	}
	steps += "Neustart (nur wenn nötig) → warten auf Quorum"
	if ceph {
		steps += " und gesundes Ceph"
	}
	if mode == PlanMigrate {
		steps += " → Gäste zurück"
	}
	pv.Notes = append(pv.Notes, "Ablauf je Knoten, einer nach dem anderen: "+steps+". Bei jedem Problem hält der Plan an.")
	if pv.Target.Active != "" {
		pv.Blockers = append(pv.Blockers, "Für diesen Cluster läuft bereits ein Patchplan.")
	}
	return pv, nil
}

// ---- start and control ----

// PlanRequest starts a plan.
type PlanRequest struct {
	Key    string   `json:"key"`
	Mode   string   `json:"mode"`
	Always bool     `json:"always"`
	Hosts  []string `json:"hosts"` // host ids in order
}

// StartPlan checks the preview and starts the plan.
func (c *Core) StartPlan(req PlanRequest, by string) (Plan, error) {
	c.planMu.Lock()
	defer c.planMu.Unlock()
	pv, err := c.PlanPreview(req.Key, req.Mode)
	if err != nil {
		return Plan{}, err
	}
	if len(pv.Blockers) > 0 {
		return Plan{}, errors.New(pv.Blockers[0])
	}
	byID := map[string]PreviewNode{}
	for _, n := range pv.Nodes {
		if n.HostID != "" {
			byID[n.HostID] = n
		}
	}
	now := c.now()
	p := Plan{ID: NewID(), Key: req.Key, Title: pv.Target.Title, Mode: pv.Mode, Always: req.Always, Ceph: pv.Target.Ceph,
		State: PlanRunning, Created: now.Unix(), By: by, Log: []PlanLog{}}
	for _, id := range req.Hosts {
		n, ok := byID[id]
		if !ok {
			return Plan{}, errors.New("Unbekannter Knoten im Plan.")
		}
		if n.Problem != "" {
			return Plan{}, fmt.Errorf("%s: %s", n.Name, n.Problem)
		}
		if slices.ContainsFunc(p.Nodes, func(x PlanNode) bool { return x.HostID == id }) {
			continue
		}
		p.Nodes = append(p.Nodes, PlanNode{HostID: id, Name: n.Name, Node: n.Node, Step: stepScan, State: "pending"})
	}
	if len(p.Nodes) == 0 {
		return Plan{}, errors.New("Bitte mindestens einen Knoten wählen.")
	}
	p.Nodes[0].State, p.Nodes[0].Since = "running", now.Unix()
	modeText := map[string]string{PlanMigrate: "Gäste verschieben", PlanInPlace: "ohne Verschieben"}[p.Mode]
	p.log("", "info", fmt.Sprintf("Patchplan gestartet von %s – %s, %s: %s", by, pv.Topology, modeText, planNodeNames(p.Nodes)), now)
	if err := c.St.Put(kindPlan, p.ID, p); err != nil {
		return Plan{}, err
	}
	go c.AdvancePlans()
	return p, nil
}

func planNodeNames(ns []PlanNode) string {
	var s []string
	for _, n := range ns {
		s = append(s, n.Name)
	}
	return strings.Join(s, " → ")
}

func (p *Plan) log(node, level, text string, now time.Time) {
	p.Log = append(p.Log, PlanLog{Time: now.Unix(), Node: node, Text: text, Level: level})
	if len(p.Log) > 500 {
		p.Log = p.Log[len(p.Log)-500:]
	}
}

// Plans lists the plans, newest first.
func (c *Core) Plans() []Plan {
	list, err := store.List[Plan](c.St, kindPlan)
	if err != nil {
		log.Printf("plans: %v", err)
	}
	slices.Reverse(list)
	return list
}

// GetPlan loads one plan.
func (c *Core) GetPlan(id string) (Plan, error) {
	var p Plan
	err := c.St.Get(kindPlan, id, &p)
	return p, err
}

// planHost reports whether an unfinished plan still has to handle the host (the policy and the
// scheduler leave it alone meanwhile).
func (c *Core) planHost(hostID string) bool {
	for _, p := range c.Plans() {
		if p.State != PlanRunning && p.State != PlanPaused {
			continue
		}
		for _, n := range p.Nodes {
			if n.HostID == hostID && n.State != "done" {
				return true
			}
		}
	}
	return false
}

// planCluster reports whether a plan of the cluster is unfinished (no other reboots meanwhile).
func (c *Core) planCluster(cluster string) bool {
	if cluster == "" {
		return false
	}
	for _, p := range c.Plans() {
		if p.Key == cluster && (p.State == PlanRunning || p.State == PlanPaused) {
			return true
		}
	}
	return false
}

// PlanAction: resume, skip (the current step), cancel.
func (c *Core) PlanAction(id, action, by string) (Plan, error) {
	c.planMu.Lock()
	defer c.planMu.Unlock()
	p, err := c.GetPlan(id)
	if err != nil {
		return p, err
	}
	now := c.now()
	if p.State != PlanRunning && p.State != PlanPaused {
		return p, errors.New("Der Plan ist bereits beendet.")
	}
	n := &p.Nodes[p.Current]
	switch action {
	case "resume":
		if p.State != PlanPaused {
			return p, errors.New("Der Plan läuft bereits.")
		}
		p.State, p.Message = PlanRunning, ""
		n.Job, n.Tries, n.Since = 0, 0, now.Unix()
		p.log(n.Name, "info", "Fortgesetzt von "+by, now)
	case "skip":
		if p.State != PlanPaused {
			return p, errors.New("Nur ein angehaltener Plan kann einen Schritt überspringen.")
		}
		p.log(n.Name, "warn", "Schritt „"+stepText[n.Step]+"“ übersprungen von "+by, now)
		p.State, p.Message = PlanRunning, ""
		if n.Step == stepEvacuate || n.Step == stepReturn {
			// what could not be moved stays where it is
			for i := range n.Moves {
				n.Moves[i].Back = n.Moves[i].Back || n.Step == stepReturn
			}
		}
		nextStep(n, now)
	case "cancel":
		p.State, p.Ended = PlanCanceled, now.Unix()
		msg := "Abgebrochen von " + by + "."
		for _, x := range p.Nodes {
			if x.CephSet {
				msg += " Achtung: Das Ceph-Flag noout ist noch gesetzt („ceph osd unset noout“)."
				break
			}
		}
		var away []string
		for _, x := range p.Nodes {
			for _, m := range x.Moves {
				if !m.Back {
					away = append(away, guestLabel(m.Type, m.ID, m.Name)+" auf "+m.To)
				}
			}
		}
		if len(away) > 0 {
			msg += " Nicht zurückmigriert: " + strings.Join(away, ", ") + "."
		}
		p.Message = msg
		p.log(n.Name, "warn", msg, now)
	default:
		return p, errors.New("Unbekannte Aktion.")
	}
	if err := c.St.Put(kindPlan, p.ID, p); err != nil {
		return p, err
	}
	go c.AdvancePlans()
	return p, nil
}

var stepText = map[string]string{stepScan: "Prüfen", stepUpgrade: "Updates installieren", stepNoout: "Ceph: noout setzen",
	stepEvacuate: "Gäste wegmigrieren", stepReboot: "Neu starten", stepBack: "Warten, bis der Knoten zurück ist",
	stepReturn: "Gäste zurückmigrieren", stepUnnoout: "Ceph: noout aufheben", stepDone: "Fertig"}

// ---- driving ----

// AdvancePlans moves every running plan on as far as it can (scheduler tick and job ends).
func (c *Core) AdvancePlans() {
	c.planMu.Lock()
	defer c.planMu.Unlock()
	for _, p := range c.Plans() {
		if p.State != PlanRunning {
			continue
		}
		for range 20 { // several steps may complete at once
			if !c.advance(&p) {
				break
			}
		}
		if err := c.St.Put(kindPlan, p.ID, p); err != nil {
			log.Printf("plan %s: %v", p.ID, err)
		}
	}
	done := 0
	for _, p := range c.Plans() {
		if p.State == PlanDone || p.State == PlanCanceled {
			if done++; done > planKeep {
				_ = c.St.Delete(kindPlan, p.ID)
			}
		}
	}
}

func (c *Core) pause(p *Plan, n *PlanNode, msg string) {
	p.State, p.Message = PlanPaused, n.Name+": "+msg
	p.log(n.Name, "error", "Angehalten: "+msg, c.now())
	c.Alert("upgrade_failed", "warning", n.Name, "Patchplan angehalten", p.Title+": "+msg)
}

func nextStep(n *PlanNode, now time.Time) {
	i := slices.Index(stepOrder, n.Step)
	n.Step = stepOrder[min(i+1, len(stepOrder)-1)]
	n.Job, n.Tries, n.Since = 0, 0, now.Unix()
}

func (c *Core) finishNode(p *Plan, n *PlanNode, now time.Time) {
	n.Step, n.State, n.Job = stepDone, "done", 0
	p.log(n.Name, "info", "Knoten fertig: "+n.Result, now)
	if p.Current+1 >= len(p.Nodes) {
		p.State, p.Ended = PlanDone, now.Unix()
		p.log("", "info", "Patchplan abgeschlossen", now)
		c.Alert("upgrade_ok", "info", p.Title, "Patchplan abgeschlossen", planNodeNames(p.Nodes))
		return
	}
	p.Current++
	nx := &p.Nodes[p.Current]
	nx.State, nx.Step, nx.Since = "running", stepScan, now.Unix()
}

// jobOf returns the job of the step and whether it has ended.
func (c *Core) jobOf(n *PlanNode) (model.Job, bool) {
	if n.Job == 0 {
		return model.Job{}, false
	}
	j, err := c.St.Job(n.Job)
	if err != nil {
		n.Job = 0
		return model.Job{}, false
	}
	return j, j.State != model.JobQueued && j.State != model.JobRunning
}

// start enqueues the job of the step (false: nothing more to do until it ends).
func (c *Core) start(p *Plan, n *PlanNode, kind string, params model.JobParams) {
	j, err := c.EnqueueUntil(n.HostID, kind, params, "Patchplan "+p.Title, 0)
	if err != nil {
		c.pause(p, n, "Auftrag nicht angelegt: "+err.Error())
		return
	}
	n.Job = j.ID
}

// advance works on the current node; true when the next step can follow right away.
func (c *Core) advance(p *Plan) bool {
	if p.State != PlanRunning || p.Current >= len(p.Nodes) {
		return false
	}
	now := c.now()
	n := &p.Nodes[p.Current]
	h, err := c.Host(n.HostID)
	if err != nil {
		c.pause(p, n, "Client nicht mehr vorhanden")
		return false
	}
	st := c.State(h.ID)
	switch n.Step {
	case stepScan:
		if n.Job == 0 {
			p.log(n.Name, "info", "Prüfe den Knoten", now)
			c.start(p, n, model.JobScan, model.JobParams{})
			return false
		}
		j, done := c.jobOf(n)
		if !done || !c.caught(st, j) {
			return false
		}
		if j.State != model.JobOK {
			c.pause(p, n, "Prüfung fehlgeschlagen: "+j.Summary)
			return false
		}
		if pp := st.Inv.PVE; pp != nil && pp.Cluster != "" && pp.Quorate != "yes" {
			c.pause(p, n, "Cluster ohne Quorum")
			return false
		}
		nextStep(n, now)
		return true

	case stepUpgrade:
		if n.Job == 0 {
			g, _ := c.Group(h.GroupID)
			p.log(n.Name, "info", "Installiere die Updates", now)
			c.start(p, n, model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Exclude: PkgExcludes(g.Exclude), Block: blockSpecs(c.blocksFor(h))})
			return false
		}
		j, done := c.jobOf(n)
		if !done || !c.caught(st, j) {
			return false
		}
		if j.State != model.JobOK {
			c.pause(p, n, "Installation fehlgeschlagen: "+j.Summary)
			return false
		}
		p.log(n.Name, "info", j.Summary, now)
		n.Result = strings.TrimSuffix(j.Summary, " · Neustart erforderlich")
		if !st.Inv.RebootRequired() && !p.Always {
			n.Result += " · kein Neustart nötig"
			c.finishNode(p, n, now)
			return true
		}
		nextStep(n, now)
		return true

	case stepNoout, stepUnnoout:
		set := n.Step == stepNoout
		if !p.Ceph || (!set && !n.CephSet) {
			nextStep(n, now)
			return true
		}
		if n.Job == 0 {
			action := model.PVENooutSet
			if !set {
				action = model.PVENooutUnset
			}
			c.start(p, n, model.JobPVE, model.JobParams{Action: action})
			return false
		}
		j, done := c.jobOf(n)
		if !done || !c.caught(st, j) {
			return false
		}
		if j.State != model.JobOK {
			c.pause(p, n, j.Summary)
			return false
		}
		p.log(n.Name, "info", j.Summary, now)
		n.CephSet = set
		nextStep(n, now)
		return true

	case stepEvacuate:
		if p.Mode != PlanMigrate {
			nextStep(n, now)
			return true
		}
		if n.Job == 0 {
			pp := st.Inv.PVE
			if pp == nil {
				c.pause(p, n, "keine Proxmox-Daten")
				return false
			}
			guests := running(pp.GuestList)
			if len(guests) == 0 {
				nextStep(n, now)
				return true
			}
			if n.Tries >= 3 {
				c.pause(p, n, fmt.Sprintf("nach 3 Durchgängen laufen noch %s auf dem Knoten", plural(len(guests), "Gast", "Gäste")))
				return false
			}
			load := map[string]int{}
			for _, o := range p.Nodes {
				if ps := c.State(o.HostID).Inv.PVE; ps != nil && o.HostID != n.HostID {
					load[o.Node] = len(running(ps.GuestList))
				}
			}
			moves := assignTargets(n.Node, guests, pp.Nodes, load)
			if len(moves) == 0 {
				c.pause(p, n, "kein anderer Knoten online, auf den die Gäste können")
				return false
			}
			var spec []string
			for _, m := range moves {
				spec = append(spec, fmt.Sprintf("%s:%d:%s:%s", m.Type, m.ID, n.Node, m.To))
			}
			n.Tries++
			p.log(n.Name, "info", fmt.Sprintf("Migriere %s weg", plural(len(moves), "Gast", "Gäste")), now)
			for _, m := range moves {
				m.Pending = true
				n.Moves = append(n.Moves, m)
			}
			c.start(p, n, model.JobPVE, model.JobParams{Action: model.PVEMigrate, Moves: spec})
			return false
		}
		j, done := c.jobOf(n)
		if !done || !c.caught(st, j) {
			return false
		}
		var failed []string
		results := map[string]hostscript.Moved{}
		if st.PVEJob == j.ID {
			for _, m := range st.PVEMoved {
				results[fmt.Sprintf("%s:%d", m.Type, m.ID)] = m
			}
		}
		kept := n.Moves[:0]
		for _, m := range n.Moves {
			if !m.Pending {
				kept = append(kept, m)
				continue
			}
			r, ok := results[fmt.Sprintf("%s:%d", m.Type, m.ID)]
			switch {
			case ok && r.OK:
				m.Pending = false
				kept = append(kept, m)
				p.log(n.Name, "info", guestLabel(m.Type, m.ID, m.Name)+" → "+m.To, now)
			case ok:
				failed = append(failed, guestLabel(m.Type, m.ID, m.Name)+": "+firstNonEmpty(r.Detail, "fehlgeschlagen"))
			default:
				failed = append(failed, guestLabel(m.Type, m.ID, m.Name)+": kein Ergebnis")
			}
		}
		n.Moves = kept
		n.Job = 0
		if j.State != model.JobOK {
			if len(failed) == 0 {
				failed = append(failed, j.Summary)
			}
			c.pause(p, n, "Migration fehlgeschlagen – "+strings.Join(failed, " · "))
			return false
		}
		return true // look again: guests started meanwhile go as well

	case stepReboot:
		if n.Job == 0 {
			if pp := st.Inv.PVE; pp != nil && pp.Tasks > 0 {
				if now.Sub(time.Unix(n.Since, 0)) > waitTasks {
					c.pause(p, n, fmt.Sprintf("seit 30 Minuten laufen Proxmox-Aufgaben (%d)", pp.Tasks))
					return false
				}
				if last, ok := c.lastScanJob(h.ID); !ok || now.Unix()-last > 60 {
					_, _ = c.EnqueueUntil(h.ID, model.JobScan, model.JobParams{}, "Patchplan "+p.Title, 0)
				}
				return false
			}
			p.log(n.Name, "info", "Starte den Knoten neu", now)
			c.start(p, n, model.JobReboot, model.JobParams{Guard: p.Mode == PlanMigrate})
			return false
		}
		j, done := c.jobOf(n)
		if !done || !c.caught(st, j) {
			return false
		}
		switch {
		case j.State == model.JobOK:
			nextStep(n, now)
			return true
		case j.State == model.JobCanceled && n.Tries < 10:
			// the guard on the host saw guests or tasks: look again (evacuate once more)
			n.Tries++
			p.log(n.Name, "warn", j.Summary, now)
			n.Job = 0
			if p.Mode == PlanMigrate {
				n.Step = stepEvacuate
			}
			return false
		default:
			c.pause(p, n, "Neustart: "+j.Summary)
			return false
		}

	case stepBack:
		j, done := c.jobOf(n)
		if n.Job != 0 && !done {
			if now.Sub(time.Unix(n.Since, 0)) > backTimeout {
				c.pause(p, n, "seit 30 Minuten nicht zurück")
			}
			return false
		}
		rebooted := st.Inv.Uptime > 0 && st.Inv.Uptime <= now.Unix()-n.Since+120
		pp := st.Inv.PVE
		if n.Job != 0 && j.State == model.JobOK && c.caught(st, j) && rebooted && pp != nil {
			healthy := (pp.Cluster == "" || pp.Quorate == "yes") && (!p.Ceph || pp.CephHealth == "ok" || pp.CephHealth == "noout")
			if healthy {
				p.log(n.Name, "info", fmt.Sprintf("Wieder da nach %s", time.Duration(now.Unix()-n.Since)*time.Second), now)
				nextStep(n, now)
				return true
			}
		}
		if now.Sub(time.Unix(n.Since, 0)) > backTimeout {
			why := "seit 30 Minuten nicht zurück"
			if rebooted && pp != nil {
				why = "nach dem Neustart nicht gesund (Quorum " + firstNonEmpty(pp.Quorate, "—") + ", Ceph " + firstNonEmpty(pp.CephHealth, "—") + ")"
			}
			c.pause(p, n, why)
			return false
		}
		if n.Job == 0 || now.Unix()-j.Ended >= planRescanIn {
			c.start(p, n, model.JobScan, model.JobParams{})
		}
		return false

	case stepReturn:
		if p.Mode != PlanMigrate {
			nextStep(n, now)
			return true
		}
		if n.Job == 0 {
			var spec []string
			for _, m := range n.Moves {
				if !m.Back {
					spec = append(spec, fmt.Sprintf("%s:%d:%s:%s", m.Type, m.ID, m.To, n.Node))
				}
			}
			if len(spec) == 0 {
				nextStep(n, now)
				return true
			}
			p.log(n.Name, "info", fmt.Sprintf("Migriere %s zurück", plural(len(spec), "Gast", "Gäste")), now)
			c.start(p, n, model.JobPVE, model.JobParams{Action: model.PVEMigrate, Moves: spec})
			return false
		}
		j, done := c.jobOf(n)
		if !done || !c.caught(st, j) {
			return false
		}
		var failed []string
		if st.PVEJob == j.ID {
			for _, r := range st.PVEMoved {
				for i := range n.Moves {
					m := &n.Moves[i]
					if m.Type != r.Type || m.ID != r.ID || m.Back {
						continue
					}
					if r.OK {
						m.Back = true
						p.log(n.Name, "info", guestLabel(m.Type, m.ID, m.Name)+" zurück", now)
					} else {
						failed = append(failed, guestLabel(m.Type, m.ID, m.Name)+": "+firstNonEmpty(r.Detail, "fehlgeschlagen"))
					}
				}
			}
		}
		n.Job = 0
		if j.State != model.JobOK {
			if len(failed) == 0 {
				failed = append(failed, j.Summary)
			}
			c.pause(p, n, "Rückmigration fehlgeschlagen – "+strings.Join(failed, " · "))
			return false
		}
		nextStep(n, now)
		return true

	case stepDone:
		res := "neu gestartet"
		if len(n.Moves) > 0 {
			res += fmt.Sprintf(", %s weg- und zurückmigriert", plural(len(n.Moves), "Gast", "Gäste"))
		}
		if n.Result != "" {
			res = n.Result + " · " + res
		}
		n.Result = res
		c.finishNode(p, n, now)
		return true
	}
	return false
}

// caught: the host state already has the results of the finished job (Complete ends the job
// first and writes its side effects afterwards).
func (c *Core) caught(st HostState, j model.Job) bool {
	switch {
	case j.State != model.JobOK:
		// a failed Proxmox job reports its migrations too (unless it timed out: no report)
		return j.Kind != model.JobPVE || st.PVEJob == j.ID || c.now().Unix()-j.Ended > 10
	case j.Kind == model.JobScan || j.Kind == model.JobUpgrade:
		return st.InvJob >= j.ID
	case j.Kind == model.JobPVE:
		return st.PVEJob == j.ID
	}
	return true
}

// lastScanJob: when the newest scan job of the host was created.
func (c *Core) lastScanJob(hostID string) (int64, bool) {
	jobs, err := c.St.Jobs(store.JobFilter{HostID: hostID, Kinds: []string{model.JobScan}, Limit: 1})
	if err != nil || len(jobs) == 0 {
		return 0, false
	}
	return jobs[0].Created, true
}

// sameNodes: the same node names (order and online state aside).
func sameNodes(a, b []hostscript.PVENode) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !slices.ContainsFunc(b, func(y hostscript.PVENode) bool { return y.Name == x.Name }) {
			return false
		}
	}
	return true
}
