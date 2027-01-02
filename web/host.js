// One client: what is wrong, its facts, and tabs for updates, software, vulnerabilities, containers,
// applications, history and packages.
"use strict";

const HTABS = [["updates", "Updates"], ["software", "Wichtige Pakete"], ["vulns", "Sicherheitslücken"], ["containers", "Container"], ["apps", "Anwendungen"], ["history", "Verlauf"], ["packages", "Alle Pakete"]];
const PL_ROWS = 10, PKG_ROWS = 800;

// ---------- package history ----------
// plWho: who made the changes of a block. PK95 Patch only when the server has the job (job_id); else what the client's logs tell
function plWho(e) {
  if (e.job_id) return `Auslöser: ${esc(e.trigger || "—")}`;
  if (/unattended-upgrade/.test(e.command || "")) return "unattended-upgrades (automatische Updates des Systems)";
  if (e.source === "apt") return `${e.command ? `<code>${esc(e.command)}</code>` : "apt"}, ${e.user ? `Benutzer ${esc(e.user)}` : "als root"}`;
  if (e.source === "windows") return `Windows Update${e.command ? ` (${esc(e.command)})` : ""}`;
  return { dpkg: "ohne apt-Protokoll (z. B. dpkg oder Grundinstallation)", rpm: "mit dnf oder rpm", scan: "beim Vergleich zweier Prüfungen bemerkt" }[e.source] || "";
}
// plBlocks: one block per job or transaction, in the order of the list (newest first)
const plBlocks = (list) => groupBy(list, (e) => (e.job_id ? "j" + e.job_id : [e.source, e.group, e.since || 0].join(".")));
function plTable(list, open, blocked, win) {
  const clock = (ts) => new Date(ts * 1000).toLocaleTimeString("de-DE");
  const row = (e) => `<tr><td class="pk-break--any"><span class="pk-mono">${esc(e.name)}</span>${e.title && e.title !== e.name ? `<small>${esc(e.title)}</small>` : ""}</td>
    <td data-label="Version" class="pk-mono pk-break--any">${e.action === "remove" ? esc(e.from || "—") : e.from ? `<span class="pk-muted">${esc(e.from)} →</span> ${esc(e.to)}` : esc(e.to || "—")}</td>
    <td data-label="Änderung">${{ install: "neu installiert", remove: "entfernt", set: "installiert" }[e.action] || "aktualisiert"}${installedBlockNote(blocked[e.id])}</td>
    <td data-label="Uhrzeit" class="pk-nowrap">${e.since ? NONE : esc(clock(e.ts))}</td>
    <td class="pk-table__act">${e.action !== "remove" && canBlock(e.name, win) ? installedBlockBtn(e.id, e.name, blocked[e.id]) : ""}</td></tr>`;
  return `<div class="pk-tablewrap"><table class="pk-table pk-table--stack"><thead><tr>${th("Paket") + th("Version") + th("Änderung") + th("Uhrzeit")}<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th></tr></thead>${plBlocks(list).map(([k, es]) => {
    const e = es[0], first = es[es.length - 1], all = open.has(k) || es.length <= PL_ROWS + 2;
    const when = e.since && !e.job_id ? `zwischen ${fmtTime(e.since, true)} und ${fmtTime(e.ts, true)}` : fmtTime(first.ts, true);
    return `<tbody><tr class="pa-group pk-table__folder"><td colspan="5"><span class="pa-group__row"><b>${esc(when)}</b>${tag(e.job_id ? "PK95 Patch" : "Extern")}<span class="pk-muted pk-break--any">${plWho(e)}</span>
      <span class="pk-muted">${plural(es.length, "Paket", "Pakete")}</span>${e.job_id ? `<button type="button" class="pk-link" data-job="${int(e.job_id)}">Protokoll</button>` : ""}</span></td></tr>
      ${(all ? es : es.slice(0, PL_ROWS)).map(row).join("")}${all ? "" : `<tr><td colspan="5"><button type="button" class="pk-link" data-plopen="${esc(k)}">${es.length - PL_ROWS} weitere anzeigen</button></td></tr>`}</tbody>`;
  }).join("")}</table></div>`;
}

// ---------- notes on top ----------
// hostNotes: what is wrong or running on this client, each with the button that solves it.
function hostNotes(d, live, done) {
  const h = d.host, row = d.row, inv = d.inv || {}, g = d.group || {}, rk = d.risk || {}, pve = inv.pve, jb = row.job;
  const notes = [], add = (...x) => notes.push(callout(...x));
  const btn = (attr, ic, label) => `<button class="pk-btn pk-btn--plain" type="button" ${attr}>${icon(ic)} ${label}</button>`;
  const names = (l) => esc(l.join(", ")), units = (l) => esc(l.map((x) => x.unit.replace(/\.service$/, "")).join(", "));
  if (jb) {
    const j = live && live.id === jb.id ? live : null, what = KIND[jb.kind] || jb.kind;
    const tail = j && j.output ? j.output.trimEnd().split("\n").slice(-14).join("\n") : "";
    notes.push(panel("", `<div class="pk-stack"><div class="pa-group__row"><b>${esc(what)}</b>${jobPill(jb.state)}${jb.state === "running" && jb.started ? `<span class="pk-muted">seit ${esc(fmtDur(jb.started, nowSec()))}</span>` : ""}<button class="pk-link" type="button" data-job="${int(jb.id)}">Ganzes Protokoll</button></div>
      ${tail ? `<pre class="pa-log pa-log--tail">${esc(tail)}</pre>` : `<p class="pk-muted">${jb.state === "queued" ? (h.transport === "agent" ? "Der Agent holt den Auftrag beim nächsten Kontakt ab, meist innerhalb weniger Sekunden." : "Der Auftrag startet gleich.") : `Noch keine Ausgabe. ${h.transport === "agent" ? "Ältere Agents melden das Protokoll erst am Ende." : "Gleich geht es los."}`}</p>`}</div>`));
  } else if (done && ["ok", "failed", "canceled"].includes(done.state)) {
    add(done.state === "ok" ? "green" : done.state === "failed" ? "red" : "yellow", `${KIND[done.kind] || done.kind} ${{ ok: "abgeschlossen", failed: "fehlgeschlagen", canceled: "abgebrochen" }[done.state]}`, esc(done.summary || ""),
      `<button class="pk-btn pk-btn--plain" type="button" data-job="${int(done.id)}">Protokoll</button>${act("data-donex", "x", "Ausblenden")}`);
  }
  if (inv.no_security && /^Keine Paketquelle/.test(row.last_error || "")) add("red", "Keine Paketquelle für Sicherheitsupdates", `Auf dem Client ist keine Quelle für die Sicherheitsupdates von ${esc((inv.os || {}).name || "Debian oder Ubuntu")} eingerichtet. Er bekommt deshalb keine, auch wenn hier keine Updates offen sind. Quelle eintragen (<code>/etc/apt/sources.list.d/</code>), danach „Jetzt prüfen“.`);
  else if (row.last_error) add("red", "Letzte Prüfung fehlgeschlagen", esc(row.last_error), /Host-Schlüssel/.test(row.last_error) ? btn("data-resetkey", "key", "Schlüssel zurücksetzen") : "");
  const seen = `Letzter Kontakt: ${esc(fmtTime(row.last_seen, true))}.`;
  if (row.away) add("", "Zurzeit offline", `${seen} PK95 Patch meldet es erst, wenn es länger dauert (<a href="/settings" data-go>Einstellungen</a>).${g.mode && g.mode !== "off" ? " Kommt der Client im Wartungsfenster zurück, holt die Richtlinie die Updates nach, sonst im nächsten." : ""}`);
  else if (row.state === "offline") add("red", "Agent ohne Kontakt", `${seen} Läuft der Dienst? <code>systemctl status pk95patch-agent</code>`);
  if (rk.os && rk.os.state === "eol") add("red", "Betriebssystem ohne Support", `${esc(inv.os.name)} bekommt ${rk.os.eol ? `seit ${esc(fmtDate(rk.os.eol))} ` : ""}keine Sicherheitsupdates mehr. Ein Upgrade auf eine aktuelle Version ist nötig.`, d.release && !h.disabled && !jb ? btn("data-release", "rocket", `Auf ${esc(d.release.to_name)} upgraden`) : "");
  if (rk.os && rk.os.state === "soon") add("yellow", "Support des Betriebssystems endet bald", `${esc(inv.os.name)} bekommt nur noch bis ${esc(fmtDate(rk.os.eol))} Sicherheitsupdates. Upgrade einplanen.`);
  if (row.rebooting) add("", "Neustart läuft", `Ausgelöst ${esc(fmtTime(row.rebooting, true))}. Sobald der Client wieder erreichbar ist, prüft PK95 Patch ihn neu (nach etwa einer Minute). Dann verschwinden die Hinweise zu Neustart und alten Diensten.`);
  else if (row.reboot) add("yellow", "Neustart nötig", `Seit dem letzten Update braucht der Client einen Neustart${(inv.reboot_pkgs || []).length ? ` (wegen ${names(inv.reboot_pkgs)})` : inv.reboot === "kernel" ? ", ein neuerer Kernel ist installiert" : ""}.`
    + (d.reboot_hold ? ` <b class="pa-inline">Automatisch nicht:</b> ${esc(d.reboot_hold)}` : g.reboot === "needed" && g.mode !== "off" ? " Die Richtlinie startet ihn im nächsten Wartungsfenster neu." : ""), h.disabled || jb ? "" : btn("data-reboot", "power", "Neu starten"));
  const left = (rk.software || []).filter((s) => s.no_source && (s.vulns || []).some((f) => f.unoffered));
  if (left.length) {
    const vs = left.flatMap((s) => s.vulns.filter((f) => f.unoffered)), bad = vs.filter((f) => SRANK[f.severity] >= 4).length, pk = left.flatMap((s) => s.packages || []);
    add("yellow", "Altes Paket ohne Updates", `${esc(left.map((s) => `${s.name} ${s.upstream || s.version}`).join(", "))} (<code>${names(pk)}</code>) steckt in keiner Paketquelle mehr, meist ist es der Rest eines früheren Systems. Es bekommt keine Updates, bekannt sind ${plural(vs.length, "Lücke", "Lücken")}${bad ? `, davon ${bad} kritisch oder hoch` : ""}. Braucht es nichts mehr, kann es weg. Die Vorschau zeigt, was mit entfernt würde: <code>apt-get -s remove ${esc(pk.join(" "))}</code>`);
  }
  if ((inv.kept_back || []).length) {
    const fp = inv.full_plan, can = fp && fp.install.length > 0, heldKept = inv.kept_back.filter((n) => (inv.held || []).includes(n)), others = inv.kept_back.filter((n) => !heldKept.includes(n));
    const text = heldKept.length
      ? `${names(heldKept)} ${heldKept.length === 1 ? "ist" : "sind"} auf dem Client gesperrt (<code>apt-mark hold</code>)${others.length ? `, deshalb bleibt auch ${names(others)} zurück (braucht die neue Version davon)` : ""}. Wurde die Sperre absichtlich gesetzt, etwa weil eine neue Version Probleme macht, so lassen. Sonst die Sperre aufheben; danach gibt es hier die Vorschau für das Full-Upgrade.`
      : `${names(inv.kept_back)}: brauchen neue Abhängigkeiten oder eine Paketentfernung (<code>apt full-upgrade</code>) und werden deshalb nicht automatisch installiert.`
        + (can ? ` Full-Upgrade laut Vorschau: ${plural(fp.install.length, "Paket", "Pakete")} installieren, ${(fp.remove || []).length ? `<b class="pa-inline">${plural(fp.remove.length, "Paket", "Pakete")} entfernen</b> (${names(fp.remove)})` : "nichts entfernen"}.`
          : fp ? " Auch ein full-upgrade installiert sie derzeit nicht, meist fehlt in den Paketquellen eine passende Version." : " Nach der nächsten Prüfung gibt es hier eine Vorschau.")
        + (!can ? "" : d.policy && d.policy.full ? " Die Richtlinie installiert sie im nächsten Fenster mit." : g.mode === "all" ? ` Automatisch: Richtlinie <a href="/policies" data-go>${esc(g.name)}</a>, „Zurückgehaltene Pakete“.` : "");
    add("yellow", "Zurückgehaltene Updates", text, h.disabled || jb ? "" : heldKept.length ? btn("data-unhold", "lock", "Sperre aufheben") : can ? btn("data-full", "download", "Full-Upgrade") : "");
  }
  const rs = row.rebooting ? [] : inv.restart || []; // a restart is underway: they come back fresh
  if (rs.length) {
    const free = rs.filter((x) => !x.protected), prot = rs.filter((x) => x.protected);
    add("yellow", "Dienste laufen mit altem Code", (free.length ? `${units(free)} ${free.length === 1 ? "nutzt" : "nutzen"} noch ersetzte Bibliotheken oder Programme. Erst nach einem Neustart des Dienstes wirken die Updates.` : "")
      + (prot.length ? ` ${free.length ? "Außerdem" : "Betroffen sind"} ${units(prot)} (geschützt, ${row.reboot ? "der anstehende Neustart erledigt das" : "per Neustart oder von Hand"}).` : ""), free.length && !h.disabled ? btn("data-restart", "refresh", "Dienste neu starten") : "");
  }
  const issues = inv.repo_issues || [], dead = issues.filter((x) => x.startsWith("fetch-failed:")).map((x) => x.slice(13));
  if (issues.includes("enterprise-unauthorized")) add("yellow", "Proxmox-Enterprise-Repository ohne Abo", "<code>apt update</code> bekommt von enterprise.proxmox.com „401 Unauthorized“, Updates aus diesem Repository fehlen. Entweder ein Abo eintragen oder das Enterprise-Repo deaktivieren und <code>pve-no-subscription</code> aktivieren (Knoten, Updates, Repositories).");
  if (dead.length) add("yellow", dead.length > 1 ? "Paketquellen nicht erreichbar" : "Paketquelle nicht erreichbar", `${names(dead)}: Dafür gilt der letzte bekannte Stand, neue Updates von dort fehlen.`);
  if (pve && pve.product === "pve" && g.mode === "security") add("yellow", "„Sicherheitsupdates“ auf einem Proxmox-Knoten", "Die Proxmox-Paketquellen haben keine eigene Security-Quelle. Pakete wie pve-manager, qemu-server oder der Kernel werden so nie installiert. Für Proxmox-Knoten die Richtlinie „Alle Updates“ (full-upgrade) verwenden.");
  if ((inv.removals || []).length) add("yellow", "Das Upgrade entfernt Pakete", `full-upgrade würde ${names(inv.removals)} entfernen (meist ersetzte Pakete). Proxmox-Kernpakete entfernt PK95 Patch nie, dann bricht es ab.`);
  if ((inv.auto || []).length && g.mode !== "off") add("yellow", "Zweite Update-Automatik aktiv", `Auf dem Client ist zusätzlich ${names(inv.auto)} eingeschaltet. Beides gleichzeitig kann sich in die Quere kommen (Paketsperre).`);
  return notes.join("");
}

// ---------- facts ----------
function hostFacts(d) {
  const h = d.host, row = d.row, inv = d.inv || {}, g = d.group || {}, rk = d.risk || {}, pve = inv.pve, isWin = (inv.os || {}).id === "windows";
  const hooks = HOOKPH.map(([ph, l]) => { const hs = (inv.hooks || []).filter((x) => x.phase === ph); return hs.length ? `<div>${l}: ${hs.map((x) => `<code>${esc(x.name)}</code>${x.state === "unsafe" ? ` ${tipped(pill("Unsicher", "red"), "Gehört nicht root oder ist für andere änderbar, wird nicht ausgeführt")}` : ""}`).join(", ")}</div>` : ""; }).join("");
  const when = (ts) => (ts ? `${esc(fmtTime(ts, true))} <span class="pk-muted">(${esc(fmtAgo(ts))})</span>` : "—");
  const left = kv([
    ["Betriebssystem", `${esc((inv.os && inv.os.name) || "—")} ${rk.os ? eolPill(rk.os) : ""}${rk.os && rk.os.eol && rk.os.state !== "eol" ? ` <span class="pk-muted">bis ${esc(fmtDate(rk.os.eol))}</span>` : ""}`],
    [isWin ? "Build" : "Kernel", `<span class="pk-mono">${esc(`${inv.kernel || "—"} ${inv.arch || ""}`.trim())}</span>${inv.container ? ` <span class="pk-muted">vom Host, ${esc(virtLabel(inv))} ohne eigenen Kernel</span>` : inv.vm ? ` <span class="pk-muted">${esc(virtLabel(inv))}</span>` : ""}`],
    ["Laufzeit", inv.uptime ? esc(fmtUptime(inv.uptime)) : "—"],
    ["Paketverwaltung", inv.pkgmgr === "winupdate" ? `Windows Update${(inv.upgradable || []).some((u) => u.origin === "winget") ? " und winget" : ""}` : esc(inv.pkgmgr || "—")],
    (inv.held || []).length ? ["Gesperrte Pakete", `${esc(inv.held.join(", "))}${h.disabled || row.job ? "" : ' <button class="pk-link" type="button" data-unhold>Sperre aufheben</button>'}`] : null,
    hooks ? ["Skripte", hooks] : null,
    pve ? ["Proxmox", `${esc(pveLabel(pve))}${pve.product === "pve" ? `<div class="pk-muted">${pve.cluster ? `Quorum: ${pve.quorate === "yes" ? "ja" : pve.quorate === "no" ? '<b class="pa-red pa-inline">nein</b>' : "unbekannt"} · ` : ""}${pve.unknown ? "Gäste unbekannt" : `${esc(pveGuests(pve) || "keine Gäste")} laufen`}${pve.ceph ? " · Ceph" : ""}${pve.pbs ? " · mit Backup Server" : ""}</div>` : ""}
      <div class="pk-muted">${esc(pve.unknown ? "Proxmox antwortet nicht, Gäste und Aufgaben unbekannt" : pveTasks(pve) || "keine laufenden Proxmox-Aufgaben")} (Stand letzte Prüfung)</div>`] : null,
  ]);
  const right = kv([
    ["Richtlinie", `<a href="/policies" data-go>${esc(g.name || "—")}</a> ${modeTag(g.mode)}<div class="pk-muted">${g.mode && g.mode !== "off" ? esc(windowText(g)) + (row.next_window ? `, nächstes Fenster ${esc(fmtNext(row.next_window))}` : "") : "Updates nur von Hand"}</div>`],
    ["Letzte Prüfung", when(row.scanned)], ["Letzte Installation", when(row.last_upgrade)],
    ["Verbindung", h.transport === "ssh" ? `<span class="pk-mono">${esc(h.user)}@${esc(h.address)}:${int(h.port || 22)}</span>${h.sudo ? " (sudo)" : ""}<div class="pk-muted${d.fingerprint ? " pk-mono" : ""}">${d.fingerprint ? esc(d.fingerprint) : "Host-Schlüssel wird beim ersten Kontakt gespeichert"}</div>`
      : h.transport === "agent" ? `Agent ${esc(h.agent_version || "")}<div class="pk-muted">letzter Kontakt ${esc(fmtAgo(row.last_seen))}</div>` : "Simulierter Client (Demo)"],
    h.site ? ["Standort", `<a href="/hosts?site=${enc(h.site)}" data-go>${esc(h.site)}</a>`] : null,
    h.notes ? ["Notizen", `<span class="pa-pre">${esc(h.notes)}</span>`] : null,
  ]);
  return `<div class="pk-grid pk-grid--l">${panel("System", left)}${panel("Betreuung", right)}</div>`;
}

PAGES["/hosts/:id"] = async (el, token) => {
  const id = decodeURIComponent(location.pathname.split("/")[2]), base = `/api/hosts/${enc(id)}`;
  let tab = HTABS.some(([k]) => k === location.hash.slice(1)) ? location.hash.slice(1) : "updates";
  // the history has two views: package changes (#history) and the jobs of PK95 Patch (#jobs)
  let hist = "packages";
  if (location.hash === "#jobs") { tab = "history"; hist = "jobs"; }
  let plog = null, plBy = "", plQ = "", plSeq = 0, plTimer = 0, plRev = blockRev; // the loaded package changes, their filter
  let pkgs = null, pkgQ = "", vulnShow = "fix"; // fix | high | all
  let live = null, done = null; // the running job (with its log so far), the one that just ended
  const plOpen = new Set(), pick = new Set(), ctPick = new Set();
  el.innerHTML = loadingPanel();
  let r = await GET(base);
  if (token !== pageToken) return;
  const loadLog = async (more) => {
    const seq = ++plSeq, last = more && plog && plog.events[plog.events.length - 1];
    const n = await GET(`${base}/changes?by=${plBy}&q=${enc(plQ.trim())}${last ? `&before=${last.ts}.${last.id}` : ""}`);
    if (token !== pageToken || seq !== plSeq) return;
    plog = last ? { ...n, events: [...plog.events, ...n.events], blocked: { ...plog.blocked, ...n.blocked } } : n;
    if (tab === "history" && hist === "packages") draw();
  };
  // relog: the same pages again, after a block was set or released
  const relog = async () => {
    const want = plog ? plog.events.length : 0;
    await loadLog();
    while (token === pageToken && plog.more && plog.events.length < want) await loadLog(true);
  };
  // need loads what the open tab shows and the client's record does not carry
  const need = async () => {
    if (tab === "history" && hist === "packages" && !plog) await loadLog();
    if (tab === "packages" && !pkgs) { const p = await GET(`${base}/packages`); pkgs = p.packages || []; if (token === pageToken && tab === "packages") draw(); }
  };
  // syncJob loads the running job, or the result of the one that ran before (prev: its brief)
  const syncJob = async (prev) => {
    const jb = r.detail.row.job;
    try {
      if (jb) { live = await GET(`/api/jobs/${enc(jb.id)}`); done = null; }
      else if (live || prev) { done = await GET(`/api/jobs/${enc((live && live.id) || prev.id)}`); live = null; }
    } catch (e) { /* keep the last view */ }
  };
  const blockedOf = (d) => d.blocked || {};
  const cts = (d) => (d.containers || []).map((v) => ({ ...v, host_id: id, host: d.host.name })); // ctKey needs the client

  const tabBody = {
    updates: (d) => {
      const { row, host: h } = d, inv = d.inv || {}, g = d.group || {}, p = d.policy, up = inv.upgradable || [], blocked = blockedOf(d), isWin = (inv.os || {}).id === "windows";
      if (!row.scanned) return panel("", empty("Noch nicht geprüft", "Die erste Prüfung läuft oder wartet auf den Agent.", "", "clock"));
      const plan = p && g.mode !== "off" ? `Richtlinie <b>${esc(g.name)}</b> (${esc(MODES[g.mode] || MODES.off)}): ${row.frozen ? `Sperrzeit bis ${esc(row.frozen)}, bis dahin nichts automatisch; danach ` : ""}${p.next ? `im nächsten Fenster <b>${esc(fmtNext(p.next))}</b> ` : ""}${p.packages.length ? `${plural(p.packages.length, "Paket", "Pakete")} installieren${p.full ? ` (full-upgrade${(p.remove || []).length ? `, entfernt ${esc(p.remove.join(", "))}` : ""})` : ""}` : "nichts zu installieren"}${p.held.length ? `, ausgeschlossen: ${esc(p.held.join(", "))}` : ""}${(p.docker || []).length && !p.docker_next ? `; Container aktualisieren: ${esc(p.docker.join(", "))}` : ""}${(p.apps || []).length && !p.apps_next ? `; Anwendungen aktualisieren: ${esc(p.apps.map(appTargetLabel).join(", "))}` : ""}.`
        + (p.ring ? (p.ring.paused ? ` <b class="pa-yellow">Rollout angehalten:</b> ${esc(p.ring.paused)}` : p.ring.waiting.length ? ` Rollout nach <b>${esc(p.ring.after)}</b>: ${plural(p.ring.waiting.length, "Update wartet", "Updates warten")} noch (${esc(nameList(p.ring.waiting, 6))}).` : "") : "")
        : `Richtlinie <b>${esc(g.name)}</b>: nur melden, Updates werden nicht automatisch installiert. <a href="/policies" data-go>Richtlinie ändern</a>`;
      const intro = `<p class="pk-pad">${plan}</p>`;
      if (!up.length) return panel("Updates", intro + empty("Alles aktuell", `Keine Updates verfügbar (Stand ${esc(fmtTime(row.scanned, true))}).`, "", "check"), { flush: true });
      const rows = [...up].sort((a, b) => (b.security - a.security) || a.name.localeCompare(b.name)).map((u) => {
        const bl = blocked[u.name];
        return `<tr><td class="pa-pick"><input type="checkbox" data-pick="${esc(u.name)}"${pick.has(u.name) ? " checked" : ""}${bl ? " disabled" : ""} aria-label="${esc(u.name)} auswählen"></td>
          <td class="pk-break--any"><b class="pk-mono">${esc(u.name)}</b>${u.title && u.title !== u.name ? `<small>${esc(u.title)}</small>` : ""}${(inv.held || []).includes(u.name) ? ` ${tag("apt-mark hold")}` : ""}${bl ? `<small>${pill("Gesperrt")} ${esc(bl.text)}${bl.until ? `, bis ${esc(fmtDay(bl.until))}` : ""}</small>` : ""}</td>
          <td data-label="Art" data-value="${u.security ? 0 : 1}">${u.security ? `${pill("Sicherheit", "yellow")}${u.advisory ? `<small class="pk-break--any">${esc([u.advisory, u.severity].filter(Boolean).join(" · "))}</small>` : ""}` : '<span class="pk-muted">Reguläres Update</span>'}</td>
          <td data-label="Neu" class="pk-mono pk-break--any">${esc(u.new)}<small class="pk-alt-1280">${esc(u.current ? "statt " + u.current : isWin ? "" : "neues Paket")}</small></td>
          <td data-label="Installiert" class="pk-mono pk-break--any pk-col-1280">${esc(u.current || (isWin ? "—" : "neu"))}</td>
          <td data-label="Quelle" class="pk-break--any pk-col-1440">${esc(u.origin || "—")}</td>
          <td class="pk-table__act">${bl ? act(`data-unblock="${esc(bl.id)}"`, "check", `Sperre von ${u.name} aufheben`) : act(`data-block="${esc(u.name)}"`, "lock", `${u.name} sperren`)}</td></tr>`;
      }).join("");
      return panel("Updates", intro + tableWrap(`<th class="pa-pick"><span class="pk-sr">Auswahl</span></th>` + sortTh("Paket") + sortTh("Art") + th("Neu") + th("Installiert", "pk-col-1280") + sortTh("Quelle", "pk-col-1440") + `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`, rows),
        { flush: true, count: `${up.length}, davon ${up.filter((u) => u.security).length} Sicherheit`, actions: `<div class="pk-actions"><button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-pick-sec>Sicherheitsupdates auswählen</button><button class="pk-btn pk-btn--small" type="button" data-install-sel${h.disabled || row.job ? " data-off" : ""}></button></div>` });
    },
    software: (d) => {
      const inv = d.inv || {}, rk = d.risk || {}, sws = rk.software || [], kept = inv.kept_back || [], held = inv.held || [];
      if (!sws.length) return panel("", empty(d.row.scanned ? "Keine bekannte Software erkannt" : "Noch nicht geprüft", "PK95 Patch erkennt unter anderem PHP, MySQL, MariaDB, PostgreSQL, Nginx, Apache, OpenSSL, OpenSSH, Redis, Node.js, Docker und den Kernel.", "", "box"));
      return panel("Wichtige Pakete", tableWrap(sortTh("Software") + th("Version") + sortTh("Update") + sortTh("Support") + sortTh("Lücken") + th("Pakete", "pk-col-1440"), sws.map((s) => `<tr><td class="pk-break--any"><b>${esc(s.name)} ${esc(s.cycle)}</b><small>${esc(s.category)}</small></td>
          <td data-label="Version" class="pk-mono pk-break--any">${esc(s.upstream)}<small>${esc(s.version)}</small></td>
          <td data-label="Update" class="pk-break--any">${swUpdate(s, (s.packages || []).filter((n) => kept.includes(n)), kept.filter((n) => held.includes(n)))}</td>
          <td data-label="Support">${eolPill(s.eol)}${eolSub(s.eol)}</td>
          <td data-label="Lücken" data-value="${vulnSort(swVulns(s))}">${swVulnCell(s, s.checked)}</td>
          <td data-label="Pakete" class="pk-mono pk-break--any pk-col-1440">${esc((s.packages || []).join(", "))}</td></tr>`).join("")), { flush: true, count: sws.length, foot: `<span>${riskNote(rk)}</span>` });
    },
    vulns: (d, findings) => {
      const { row } = d, inv = d.inv || {}, rk = d.risk || {}, box = (title, text) => panel("", empty(title, text, "", "shield"));
      if (rk.updated && !rk.online) return box("Abgleich ausgeschaltet", 'Sicherheitslücken werden nicht abgefragt. Einschalten unter <a href="/settings" data-go>Einstellungen</a>.');
      if (!rk.updated) return box("Noch nicht abgeglichen", rk.error ? riskNote({ ...rk, online: true }) : "Nach der ersten Prüfung gleicht PK95 Patch die wichtigen Pakete mit der Schwachstellen-Datenbank OSV ab.");
      if (!rk.ecosystem) return box("Für dieses System nicht verfügbar", `Die Schwachstellen-Datenbank kennt ${esc((inv.os && inv.os.name) || "dieses System")} nicht. Sicherheitsupdates erkennt PK95 Patch trotzdem über den Paketmanager.`);
      if (!row.assessed && !findings.length) return box("Nicht abgeglichen", riskNote(rk));
      const shown = findings.filter((f) => vulnShow === "all" || (vulnShow === "high" ? SRANK[f.severity] >= 4 : !!f.fixed)), noFix = findings.filter((f) => !f.fixed).length;
      return (row.assessed && !row.incomplete ? "" : callout("yellow", "Nicht vollständig abgeglichen", "Hier stehen nur die bisher bekannten Lücken, es können welche fehlen."))
        + panel("Bekannte Lücken", shown.length ? vulnTable(shown.map((f) => ({ ...f, software: f.sw.name, pkg: f.sw.source, upgrade: f.sw.upgrade, why: inv.no_security ? "Paketquelle fehlt" : "" })))
          : empty(vulnShow === "fix" ? "Nichts per Update zu beheben" : "Keine kritischen oder hohen Lücken", noFix ? `${plural(noFix, "Lücke lässt", "Lücken lassen")} sich nicht per Update beheben: Es gibt noch keinen Fix der Distribution, oder das Paket bekommt keine Updates mehr. Unter „Alle“ sind sie zu sehen.` : "Für die erkannten Pakete sind keine Lücken bekannt.", "", "check"),
        { flush: true, count: `${findings.length}, davon ${findings.length - noFix} per Update behebbar`, actions: segments("data-va", "Lücken filtern", [["fix", "Per Update behebbar"], ["high", "Kritisch und hoch"], ["all", "Alle"]], vulnShow), foot: `<span>${riskNote(rk)}</span>` });
    },
    containers: (d) => {
      const list = cts(d), g = d.group || {}, p = d.policy || {}, ups = list.filter((v) => v.update === "update").length;
      if (!list.length) return panel("", empty("Keine Container", "Auf diesem Client läuft kein Docker, oder es meldet keine Container.", "", "apps"));
      return panel("Container", `<p class="pk-pad">Richtlinie <a href="/policies" data-go>${esc(g.name)}</a>: ${!g.docker ? "aktualisiert Container nicht automatisch." : `${p.docker_next ? `eigenes Docker-Fenster, nächstes <b>${esc(fmtNext(p.docker_next))}</b>` : p.next ? `im Paket-Fenster <b>${esc(fmtNext(p.next))}</b>, nach den Updates` : "im Paket-Fenster"}, ${(p.docker || []).length ? `aktualisiert ${esc(p.docker.join(", "))}` : "derzeit nichts zu aktualisieren"}.`}</p>${containerTable(list, ctPick, false)}`,
        { flush: true, count: `${list.length}, ${ups ? `davon ${ups} mit neuem Image${list.some(ctManual) ? ` (${list.filter(ctManual).length} nur von Hand)` : ""}` : "alle Images aktuell oder nicht prüfbar"}`, actions: `<button class="pk-btn pk-btn--small" type="button" data-ctupd disabled></button>`,
          foot: "<span>Ob ein neues Image vorliegt, fragt PK95 Patch die Registry (Docker Hub, ghcr.io …) nach dem Stand des Tags. Aktualisieren geht für Compose-Dienste; mit <code>docker run</code> gestartete Container bitte von Hand neu erstellen.</span>" });
    },
    apps: (d) => {
      const list = d.apps || [], g = d.group || {}, p = d.policy || {}, pol = p.apps || [], ups = list.filter((a) => a.update).length;
      if (!list.length) return panel("", empty("Keine Anwendungen", "Gesucht wird nach WordPress und Nextcloud unter /var/www, /srv, /home, /usr/share/nginx und /opt sowie nach Nextcloud AIO.", "", "globe"));
      return panel("Anwendungen", `<p class="pk-pad">Richtlinie <a href="/policies" data-go>${esc(g.name)}</a>: ${!g.apps ? "aktualisiert Anwendungen nicht automatisch." : `${p.apps_next ? `eigenes Fenster, nächstes <b>${esc(fmtNext(p.apps_next))}</b>` : p.next ? `im Paket-Fenster <b>${esc(fmtNext(p.next))}</b>, nach den Updates` : "im Paket-Fenster"}, ${pol.length ? `aktualisiert ${esc(pol.map(appTargetLabel).join(", "))}` : "derzeit nichts zu aktualisieren"}${g.apps === "all" ? " (mit Plugins, Themes und Apps)" : ""}.`}</p>${appTable(list, !!d.row.job || d.host.disabled)}`,
        { flush: true, count: `${list.length}, ${ups ? `davon ${ups} mit Update` : "alles aktuell oder nicht prüfbar"}` });
    },
    history: (d) => {
      const views = segments("data-hist", "Verlauf", [["packages", "Pakete"], ["jobs", "Prüfungen und Aufträge"]], hist), jobs = d.jobs || [], inv = d.inv || {};
      if (hist === "jobs") return panel("Verlauf", jobs.length ? tableWrap(sortTh("Auftrag") + sortTh("Zustand") + sortTh("Auslöser", "pk-col-800") + sortTh("Zeit") + th("Dauer", "pk-table__num"), jobs.map((j) => `<tr data-job="${int(j.id)}"><td class="pk-break--any"><button class="pk-link" type="button" data-job="${int(j.id)}">${esc(KIND[j.kind] || j.kind)}</button><small>${esc(j.summary || "")}</small></td>
          <td data-label="Zustand">${jobPill(j.state)}</td><td data-label="Auslöser" class="pk-col-800 pk-break--any">${esc(j.trigger || "")}</td><td data-label="Zeit" class="pk-nowrap" data-value="${int(j.started || j.created)}">${esc(fmtTime(j.started || j.created, true))}</td><td data-label="Dauer" class="pk-table__num pk-nowrap">${esc(fmtDur(j.started, j.ended) || "—")}</td></tr>`).join(""))
        : empty("Noch keine Aufträge", "Hier stehen Prüfungen, Installationen und Neustarts dieses Clients.", "", "list"), { flush: true, actions: views });
      const n = (c) => (plog ? ` (${int(c)})` : "");
      const filters = `<div class="pk-filters">${views}${segments("data-plby", "Von wem", [["", "Alle" + n(plog && plog.own + plog.other)], ["own", "PK95 Patch" + n(plog && plog.own)], ["other", "Extern" + n(plog && plog.other)]], plBy)}${searchBox("data-plq", plQ, "Paket suchen …")}</div>`;
      const how = (inv.os || {}).id === "windows" ? "Windows-Updates stammen aus dem Update-Verlauf von Windows (ohne die täglichen Defender-Signaturen). Programme führen kein solches Protokoll: PK95 Patch vergleicht zwei Prüfungen und nennt deshalb nur den Zeitraum."
        : inv.pkgmgr === "apt" ? "Zeitpunkt und Version stammen aus dem Protokoll des Clients (dpkg.log), Befehl und Benutzer aus dem apt-Verlauf." : "Der Zeitpunkt stammt aus der Paketdatenbank des Clients (rpm), die vorherige Version aus dem Vergleich zweier Prüfungen.";
      return panel("Verlauf", !plog ? `<p class="pk-pad">${spin("Wird geladen")}</p>` : !plog.events.length
        ? (plQ || plBy ? empty("Keine Treffer", plQ ? "Suche oder Filter ändern." : plBy === "own" ? "PK95 Patch hat auf diesem Client noch nichts installiert." : "Alle bekannten Änderungen stammen von PK95 Patch.", "", "search") : empty("Noch kein Paketverlauf", "Er entsteht mit der nächsten Prüfung, auch rückwirkend, soweit die Protokolle des Clients reichen.", "", "list"))
        : plTable(plog.events, plOpen, plog.blocked || {}, (inv.os || {}).id === "windows"), { flush: true, actions: filters, foot: plog && plog.more ? `<button type="button" class="pk-btn pk-btn--plain pk-btn--small" data-plnext>Ältere laden</button>` : "" })
        + `<details class="pk-more" data-keep="how"><summary>${icon("chevron-down")} Woher kommen diese Angaben?</summary><p>${how} Als „PK95 Patch“ gilt eine Änderung nur, wenn sie zu einem Auftrag dieses Servers gehört. Alles andere ist „Extern“. Der Verlauf reicht höchstens zwei Jahre zurück.${(inv.os || {}).id === "windows" ? " Sperren lassen sich hier nur Updates mit KB-Nummer, Programme in der Update-Liste." : ""}</p></details>`;
    },
    packages: (d) => {
      if (!pkgs) return loadingPanel();
      const find = pkgQ.trim().toLowerCase(), list = pkgs.filter((p) => !find || p.name.toLowerCase().includes(find)), upm = new Map(((d.inv || {}).upgradable || []).map((u) => [u.name, u]));
      return panel("Installierte Pakete", !pkgs.length ? empty("Noch keine Paketliste", "Sie entsteht mit der ersten Prüfung.", "", "archive") : !list.length ? empty("Keine Treffer", "Such nach einem anderen Paket.", "", "search")
        : tableWrap(sortTh("Paket") + th("Version") + sortTh("Quellpaket", "pk-col-1280") + sortTh("Update"), list.slice(0, PKG_ROWS).map((p) => { const u = upm.get(p.name); return `<tr><td class="pk-mono pk-break--any">${esc(p.name)}</td><td data-label="Version" class="pk-mono pk-break--any">${esc(p.version)}</td><td data-label="Quellpaket" class="pk-mono pk-break--any pk-col-1280">${esc(p.source || "—")}</td>
          <td data-label="Update" class="pk-mono pk-break--any" data-value="${u ? (u.security ? 0 : 1) : 2}">${u ? `${esc(u.new)} ${pill(u.security ? "Sicherheit" : "Update verfügbar", "yellow")}` : NONE}</td></tr>`; }).join("")),
      { flush: true, count: pkgs.length, actions: `<div class="pk-filters">${searchBox("data-pq", pkgQ, "Paket suchen …")}</div>`, foot: list.length > PKG_ROWS ? `<span>Die ersten ${PKG_ROWS} von ${list.length}, Suche eingrenzen.</span>` : "" });
    },
  };

  const draw = () => {
    const d = r.detail, h = d.host, row = d.row, inv = d.inv || {}, rk = d.risk || {}, up = inv.upgradable || [], off = h.disabled || row.job ? " disabled" : "";
    prunePick(pick, up.filter((u) => !blockedOf(d)[u.name]).map((u) => u.name)); // installed or blocked meanwhile
    prunePick(ctPick, cts(d).map(ctKey));
    const findings = [];
    for (const sw of rk.software || []) for (const f of sw.vulns || []) findings.push({ ...f, sw });
    const urgent = findings.filter((f) => f.fixed && SRANK[f.severity] >= 4).length;
    const tabs = HTABS.filter(([k]) => (k !== "containers" || (d.containers || []).length) && (k !== "apps" || (d.apps || []).length));
    if (!tabs.some(([k]) => k === tab)) tab = "updates";
    const n = { updates: up.length, vulns: urgent, containers: int(row.docker_updates), apps: int(row.app_updates) };
    const sub = [inv.os && inv.os.name, virtLabel(inv), h.site].filter(Boolean).map(esc).join(" · ");
    const actions = `<button class="pk-btn pk-btn--plain pa-even" type="button" data-scan${off}>${icon("refresh")} Jetzt prüfen</button><button class="pk-btn pa-even" type="button" data-upgrade${up.length ? off : " disabled"}>${icon("download")} Updates installieren</button>
      <details class="pk-menu"><summary class="pk-btn pk-btn--plain">Mehr ${icon("chevron-down")}</summary><div class="pk-menu__box">
        ${inv.pve && inv.pve.product === "pve" ? `<a href="/proxmox" data-go>${icon("sync")} Proxmox-Patchplan</a>` : ""}${d.release && !h.disabled ? `<button type="button" data-release${off}>${icon("rocket")} Auf ${esc(d.release.to_name)} upgraden</button>` : ""}
        <button type="button" data-reboot${h.disabled ? " disabled" : ""}>${icon("power")} Neu starten</button><button type="button" data-edit>${icon("pencil")} Bearbeiten</button><hr><button type="button" class="red" data-del>${icon("trash")} Client entfernen</button></div></details>`;
    setTitle(h.name);
    const menu = qs(".pk-pagehead .pk-menu", el), wasOpen = menu && menu.open;
    const log = qs(".pa-log--tail", el), up0 = log && !atEnd(log) ? log.scrollTop : -1; // somebody reads further up
    redraw(el, pageHead(`<span class="pa-title"><span class="pk-break--any">${esc(h.name)}</span> ${hostPill(h.disabled ? "disabled" : row.state, row.away)}</span>`, sub, actions, ["/hosts", "Clients"]) + hostNotes(d, live, done) + hostFacts(d)
      + tabBar("Ansichten", tabs, tab, (k) => (n[k] ? ` <span class="pk-count${k === "vulns" ? "" : " pa-count--yellow"}">${n[k]}</span>` : "")) + tabBody[tab](d, findings));
    if (wasOpen) qs(".pk-pagehead .pk-menu", el).open = true;
    const tail = qs(".pa-log--tail", el);
    if (tail) tail.scrollTop = up0 < 0 ? tail.scrollHeight : up0;
    bind(d);
  };

  const bind = (d) => {
    const h = d.host, row = d.row, inv = d.inv || {}, g = d.group || {}, up = inv.upgradable || [], me = { id, name: h.name };
    const on = (sel, fn) => qsa(sel, el).forEach((b) => b.onclick = () => fn(b));
    bindTabs(el, (k) => { tab = k; hist = "packages"; history.replaceState({}, "", `#${tab}`); draw(); need().catch(toastErr); });
    on("[data-scan]", (b) => scanHost(id, b, reload));
    on("[data-upgrade]", () => upgradeDialog(me, inv, [], reload));
    on("[data-reboot]", () => rebootHost({ ...me, pve: inv.pve, os: inv.os }, reload));
    on("[data-release]", () => releaseDialog(me, reload));
    on("[data-unhold]", () => unholdDialog(me, inv, reload));
    on("[data-restart]", () => restartDialog(me, inv, reload));
    on("[data-full]", () => fullUpgradeDialog(me, inv, g, reload));
    on("[data-edit]", () => hostDialog(h, r.groups, r.public_key, reload));
    on("[data-donex]", () => { done = null; draw(); });
    on("[data-del]", async () => {
      const agent = h.transport === "agent" ? " Deinstalliere danach auch den Agent auf dem Client, den Befehl zeigt die Seite „Agents & SSH“. Er läuft sonst weiter, sein Zugang ist aber ungültig." : "";
      if (!(await confirmDialog({ title: `${h.name} entfernen?`, text: `Zustand, Verlauf und Zugangsdaten des Clients werden gelöscht. Auf dem Client selbst ändert sich nichts.${agent}`, button: "Entfernen", tone: "red" }))) return;
      try { await DEL(base); toast(`${h.name} entfernt.`); go("/hosts"); } catch (e) { toastErr(e); }
    });
    on("[data-resetkey]", async (b) => {
      if (await confirmDialog({ title: `Host-Schlüssel von ${h.name} zurücksetzen?`, text: "Nur wenn der Client wirklich neu installiert wurde. Beim nächsten Kontakt merkt sich PK95 Patch den neuen Schlüssel.", button: "Zurücksetzen", tone: "" }))
        run(b, async () => { await POST(`${base}/hostkey/reset`); await POST(`${base}/scan`); await reload(); }, "Schlüssel zurückgesetzt, Prüfung gestartet.");
    });
    // updates
    on("[data-block]", (b) => { const u = up.find((x) => x.name === b.dataset.block); blockDialog({ pattern: u.name, version: blockVersion(u.name, u.new), scope: "host:" + id, hostName: h.name, groupId: g.id, groupName: g.name }, reload); });
    on("[data-unblock]", (b) => releaseBlock(b.dataset.unblock, reload));
    const ins = qs("[data-install-sel]", el);
    const sync = () => { if (ins) { ins.disabled = !pick.size || ins.hasAttribute("data-off"); ins.innerHTML = `${icon("download")} Auswahl installieren${pick.size ? ` (${pick.size})` : ""}`; } };
    qsa("[data-pick]", el).forEach((c) => c.onchange = () => { c.checked ? pick.add(c.dataset.pick) : pick.delete(c.dataset.pick); sync(); });
    on("[data-pick-sec]", () => { pick.clear(); up.filter((u) => u.security && !blockedOf(d)[u.name]).forEach((u) => pick.add(u.name)); qsa("[data-pick]", el).forEach((c) => { c.checked = pick.has(c.dataset.pick); }); sync(); });
    on("[data-install-sel]", () => upgradeDialog(me, inv, [...pick], () => { pick.clear(); return reload(); }));
    sync();
    // vulnerabilities, containers, applications
    on("[data-va]", (b) => { vulnShow = b.dataset.va; draw(); });
    bindContainers(el, ctPick, qs("[data-ctupd]", el), !!row.job || h.disabled, () => cts(d), reload);
    on("[data-appupd]", (b) => appDialog(me, d.apps.find((a) => a.target === b.dataset.appupd), reload));
    // history and packages
    on("[data-hist]", (b) => { hist = b.dataset.hist; history.replaceState({}, "", hist === "jobs" ? "#jobs" : "#history"); draw(); need().catch(toastErr); });
    on("[data-plby]", (b) => { plBy = b.dataset.plby; loadLog().catch(toastErr); });
    on("[data-plopen]", (b) => { plOpen.add(b.dataset.plopen); draw(); });
    on("[data-hblock]", (b) => { const e = plog.events.find((x) => String(x.id) === b.dataset.hblock); blockInstalled(e.name, e.to, h.name, reload); });
    on("[data-hunblock]", (b) => releaseBlock(b.dataset.hunblock, reload, b.dataset.name));
    on("[data-plnext]", (b) => run(b, () => loadLog(true)));
    const plq = qs("[data-plq]", el), pq = qs("[data-pq]", el);
    if (plq) plq.oninput = () => { plQ = plq.value; clearTimeout(plTimer); plTimer = setTimeout(() => loadLog().catch(toastErr), 250); };
    if (pq) pq.oninput = () => { pkgQ = pq.value; draw(); };
  };

  let fast = false; // the page refreshes quickly because it saw a job
  const reload = async () => {
    const prev = r.detail.row.job, now = await GET(base);
    if (token !== pageToken) return;
    r = now;
    await syncJob(prev);
    if (token !== pageToken) return;
    if (prev && !r.detail.row.job) { pkgs = null; plog = null; } // the job may have changed packages
    draw();
    if (plRev !== blockRev) { plRev = blockRev; if (plog) relog().catch(toastErr); }
    need().catch(() => {});
    // an action just queued a job: switch to the fast refresh now, not after the slow interval
    if (r.detail.row.job && !fast) { fast = true; poll(); }
    fast = !!r.detail.row.job;
  };
  const poll = () => every(() => (r.detail.row.job || r.detail.row.rebooting ? 3000 : 30000), token, reload);
  await syncJob(null);
  if (token !== pageToken) return;
  draw();
  fast = !!r.detail.row.job;
  poll();
  await need();
};
