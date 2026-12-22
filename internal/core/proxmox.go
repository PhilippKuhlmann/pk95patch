package core

import (
	"fmt"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// peerRebootGrace: a cluster peer that was restarted within this time (or has not reported
// since) blocks the reboot of another node.
const peerRebootGrace = 10 * time.Minute

func guestsText(p *hostscript.PVEInfo) string {
	var parts []string
	if p.VMs > 0 {
		parts = append(parts, plural(p.VMs, "VM", "VMs"))
	}
	if p.CTs > 0 {
		parts = append(parts, plural(p.CTs, "Container", "Container"))
	}
	return strings.Join(parts, " und ")
}

// pveSilent: the host script could not ask Proxmox (PVEInfo.Unknown).
const pveSilent = "Proxmox antwortet nicht – ob Gäste oder Aufgaben laufen, ist unbekannt."

// verbTasks: "läuft 1 Aufgabe" / "laufen 3 Aufgaben".
func verbTasks(n int) string {
	if n == 1 {
		return "läuft 1 Aufgabe"
	}
	return "laufen " + plural(n, "Aufgabe", "Aufgaben")
}

// RebootHold tells why a host must not be restarted automatically now ("" = it may).
//
// Only Proxmox hosts have rules, and the policy must allow them (unless manual: a user asked
// for the reboot with an upgrade). Proxmox Backup Server: no running task (backup, restore,
// verify, sync, prune, garbage collection). Proxmox VE: no Ceph, no running guests or tasks
// (e.g. a backup of a stopped guest), the cluster has quorum, and no other node of the cluster
// is restarting or unreachable – so at most one node per cluster restarts at a time.
func (c *Core) RebootHold(h model.Host, g model.Group, manual bool) string {
	st := c.State(h.ID)
	p := st.Inv.PVE
	if p == nil {
		return ""
	}
	if !manual && !g.RebootPVE {
		if p.Product == "pbs" {
			return "Die Richtlinie startet Proxmox-Server nicht automatisch neu."
		}
		return "Die Richtlinie startet Proxmox-Knoten nicht automatisch neu."
	}
	if p.Unknown {
		return pveSilent
	}
	if p.Product == "pbs" {
		if p.Tasks > 0 {
			return "Auf dem Backup-Server " + verbTasks(p.Tasks) + " (Sicherung, Verify, Sync, Garbage Collection …) – der Neustart wartet, bis sie fertig sind."
		}
		return ""
	}
	if p.Ceph {
		return "Ceph-Knoten werden nicht automatisch neu gestartet – vorher „ceph osd set noout“ setzen und die Knoten einzeln neu starten."
	}
	if p.Guests() > 0 {
		return "Auf dem Knoten laufen " + guestsText(p) + " – erst migrieren oder herunterfahren."
	}
	if p.Tasks > 0 {
		what := "z. B. Sicherung, Migration, Replikation"
		if p.PBS {
			what += " oder Aufgaben des Backup-Servers"
		}
		return "Auf dem Knoten " + verbTasks(p.Tasks) + " (" + what + ") – der Neustart wartet, bis sie fertig sind."
	}
	if p.Cluster == "" {
		return ""
	}
	if c.planCluster(p.Cluster) {
		return "Für den Cluster „" + p.Cluster + "“ läuft ein Patchplan – er startet die Knoten selbst neu."
	}
	if p.Quorate != "yes" {
		return "Der Cluster „" + p.Cluster + "“ hat kein Quorum."
	}
	now := c.now()
	for _, peer := range c.Hosts() {
		if peer.ID == h.ID || peer.Disabled {
			continue
		}
		ps := c.State(peer.ID)
		if ps.Inv.PVE == nil || ps.Inv.PVE.Cluster != p.Cluster {
			continue
		}
		jobs, _ := c.St.Jobs(store.JobFilter{HostID: peer.ID, Kinds: []string{model.JobReboot}, Limit: 1})
		if len(jobs) > 0 {
			j := jobs[0]
			switch {
			case j.State == model.JobQueued || j.State == model.JobRunning:
				return fmt.Sprintf("Knoten %s des Clusters startet gerade neu.", peer.Name)
			case j.State == model.JobOK && (ps.Scanned < j.Ended || now.Sub(time.Unix(j.Ended, 0)) < peerRebootGrace):
				return fmt.Sprintf("Knoten %s des Clusters wurde gerade neu gestartet – warten, bis er wieder vollständig da ist.", peer.Name)
			}
		}
		if peer.Transport == model.TransportAgent && now.Unix()-c.lastSeen(peer) > 600 {
			return fmt.Sprintf("Knoten %s des Clusters ist nicht erreichbar.", peer.Name)
		}
		if ps.LastErrorAt > ps.Scanned {
			return fmt.Sprintf("Knoten %s des Clusters meldet einen Fehler (%s).", peer.Name, ps.LastError)
		}
	}
	return ""
}

// queueReboot queues an automatic restart unless RebootHold stands against it (hold). Both
// happen under one lock: two nodes of a cluster whose upgrades end at the same moment would
// otherwise not see each other's restart.
func (c *Core) queueReboot(h model.Host, g model.Group, trigger string, until int64, manual bool) (hold string, err error) {
	c.rebootMu.Lock()
	defer c.rebootMu.Unlock()
	if hold = c.RebootHold(h, g, manual); hold != "" {
		return hold, nil
	}
	_, err = c.EnqueueUntil(h.ID, model.JobReboot, model.JobParams{Guard: true}, trigger, until)
	return "", err
}

// pendingReboot runs in an already handled maintenance window: a host that still needs a
// restart (held back earlier, e.g. while another cluster node rebooted) gets it as soon as
// the rules allow, once per window.
func (c *Core) pendingReboot(h model.Host, g model.Group, st HostState, now time.Time, start time.Time, end int64) bool {
	// ScanAt: a scan is due (e.g. after a refused reboot) – fresh facts first
	if g.Reboot != model.RebootNeeded || !st.Inv.RebootRequired() || st.RebootTried == start.Unix() || st.ScanAt > 0 {
		return false
	}
	trigger := "Richtlinie „" + g.Name + "“"
	hold, err := c.queueReboot(h, g, trigger, end, false)
	if hold != "" {
		if st.RebootHeld != start.Unix() {
			c.updateState(h.ID, func(s *HostState) { s.RebootHeld = start.Unix() })
			c.Alert("reboot_failed", "warning", h.Name, "Neustart zurückgestellt", hold)
		}
		// guests may have been migrated, tasks finished meanwhile: look again every 15 minutes
		if p := st.Inv.PVE; p != nil && (p.Unknown || p.Guests()+p.Tasks > 0) && now.Sub(time.Unix(st.Scanned, 0)) > 15*time.Minute {
			_, err := c.EnqueueUntil(h.ID, model.JobScan, model.JobParams{}, trigger, end)
			return err == nil
		}
		return false
	}
	if err != nil {
		return false
	}
	c.updateState(h.ID, func(s *HostState) { s.RebootTried = start.Unix() })
	return true
}
