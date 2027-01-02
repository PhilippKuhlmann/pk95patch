// What several pages use: labels, badges, lists of jobs and events, and the dialogs that do something
// with a client (check, install, restart, upgrade, edit). Before anything is installed or restarted
// the dialog names the clients; red is only for what is deleted.
"use strict";

// ---------- labels ----------
const HSTATE = {
  __proto__: null, ok: ["Aktuell", "green"], updates: ["Updates offen", "yellow"], security: ["Sicherheitsupdates", "yellow"],
  error: ["Fehler", "red"], offline: ["Offline", "red"], new: ["Noch nicht geprüft", ""], disabled: ["Deaktiviert", ""], eol: ["Ohne Support", "red"],
};
const HRANK = { __proto__: null, error: 5, offline: 5, security: 4, eol: 3, updates: 2, new: 1, ok: 0, disabled: -1 };
const HOOKPH = [["pre-upgrade", "Vor Installation"], ["post-upgrade", "Nach Installation"], ["pre-reboot", "Vor Neustart"]];
const MODES = { __proto__: null, off: "Nur melden", security: "Sicherheitsupdates", all: "Alle Updates" };
const KIND = { __proto__: null, scan: "Prüfung", upgrade: "Installation", reboot: "Neustart", restart: "Dienste neu starten", pve: "Proxmox", "release-check": "Upgrade-Prüfung", release: "Versions-Upgrade", hold: "Paketsperre", docker: "Container-Update", app: "Anwendungs-Update" };
const JSTATE = { __proto__: null, queued: ["Wartet", ""], running: ["Wird ausgeführt", "blue"], ok: ["Erfolgreich", "green"], failed: ["Fehlgeschlagen", "red"], canceled: ["Abgebrochen", "yellow"] };
const SEVL = { __proto__: null, critical: ["Kritisch", "red"], high: ["Hoch", "red"], medium: ["Mittel", "yellow"], low: ["Niedrig", ""], unknown: ["Unbewertet", ""] };
const SRANK = { __proto__: null, critical: 5, high: 4, medium: 3, low: 2, unknown: 1 };
const EOLS = { __proto__: null, supported: ["Unterstützt", "green"], security: ["Nur noch Sicherheitsfixes", ""], soon: ["Support endet bald", "yellow"], eol: ["Ohne Support", "red"], distro: ["Über Distribution", "green"] };
const EVSEV = { __proto__: null, info: ["Info", ""], warning: ["Warnung", "yellow"], critical: ["Kritisch", "red"] };
const TRANSPORT = { __proto__: null, agent: "Agent", ssh: "SSH", demo: "Demo" };
const DAYS = ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"];
const DAY_ORDER = [1, 2, 3, 4, 5, 6, 0];
const VIRT = { __proto__: null, lxc: "LXC-Container", docker: "Docker-Container", podman: "Podman-Container", "systemd-nspawn": "nspawn-Container", openvz: "OpenVZ-Container",
  kvm: "VM (KVM)", qemu: "VM (QEMU)", vmware: "VM (VMware)", microsoft: "VM (Hyper-V)", oracle: "VM (VirtualBox)", xen: "VM (Xen)" };
const virtLabel = (x) => (x.container ? VIRT[x.container] || `Container (${x.container})` : x.vm ? VIRT[x.vm] || `VM (${x.vm})` : "");

const tag = (text, title = "") => `<span class="pk-tag"${title ? ` data-pk-tip="${esc(title)}"` : ""}>${esc(text)}</span>`;
const tipped = (html, text) => (text ? `<span data-pk-tip="${esc(text)}">${html}</span>` : html);
// away: offline, but not long enough to be a problem (Settings.OfflineAfter)
const hostPill = (s, away) => away ? pill(HSTATE.offline[0]) : pill(...(HSTATE[s] || HSTATE.new));
const jobPill = (s) => pill(...(JSTATE[s] || [s, ""]), s === "running");
const sevPill = (s, score) => { const [l, t] = SEVL[s] || SEVL.unknown; return tipped(pill(score ? `${l} ${fmtNum(score)}` : l, t), score ? `CVSS ${fmtNum(score)}` : ""); };
const modeTag = (m) => tag(MODES[m] || MODES.off);

// ---------- times ----------
const fmtDate = (s) => { const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(s || "")); return m ? `${m[3]}.${m[2]}.${m[1]}` : String(s || ""); };
const fmtDay = (ts) => new Date(ts * 1000).toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit", year: "numeric" });
// ago: how long since, the exact time as a hint; it never breaks
const ago = (ts) => (ts ? `<span class="pk-nowrap" data-pk-tip="${esc(fmtTime(ts, true))}">${esc(fmtAgo(ts))}</span>` : NONE);
function addMin(hhmm, min) { const [h, m] = String(hhmm || "0:0").split(":").map(Number); const t = (h * 60 + m + min) % 1440; return `${String(Math.floor(t / 60)).padStart(2, "0")}:${String(t % 60).padStart(2, "0")}`; }
function windowText(g) {
  const days = !g.days || !g.days.length ? "täglich" : DAY_ORDER.filter((d) => g.days.includes(d)).map((d) => DAYS[d]).join(", ");
  return `${days} ${g.start}–${addMin(g.start, g.duration)} Uhr`;
}
function fmtNext(ts) {
  if (!ts) return "—";
  const d = new Date(ts * 1000), now = new Date();
  const p = (x) => String(x).padStart(2, "0");
  const same = (a, b) => a.toDateString() === b.toDateString();
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  const day = same(d, now) ? "heute" : same(d, tomorrow) ? "morgen" : `${DAYS[d.getDay()]} ${p(d.getDate())}.${p(d.getMonth() + 1)}.`;
  return `${day} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
// nameList: "a, b, c und 4 weitere" for the dialogs of bulk actions (plain text; never "und 1 weitere")
const nameList = (names, max = 8) => names.length <= max + 1 ? names.join(", ") : `${names.slice(0, max).join(", ")} und ${names.length - max} weitere`;

// ---------- end of support ----------
function eolTip(e) {
  const up = e.upstream_eol === "true" ? "Upstream-Support ist beendet." : e.upstream_eol ? `Upstream-Support ${e.upstream_state === "eol" ? "endete" : "endet"} am ${fmtDate(e.upstream_eol)}.` : "";
  if (e.via === "os") return `Ohne Support, weil das Betriebssystem keinen mehr hat${e.eol ? ` (seit ${fmtDate(e.eol)})` : ""}. ${up}`;
  if (e.via === "distro") return `Paket aus dem Archiv der Distribution: Sicherheitsfixes kommen von der Distribution${e.eol ? ` bis ${fmtDate(e.eol)}` : ""}. ${up}`;
  if (e.state === "eol") return `Support endete ${e.eol ? "am " + fmtDate(e.eol) : ""} (Upstream, Paket aus Fremdquelle).`;
  return e.eol ? `Support bis ${fmtDate(e.eol)} (Upstream${e.via === "upstream" ? ", Paket aus Fremdquelle" : ""}).` : "";
}
const eolPill = (e) => (!e || !EOLS[e.state] ? NONE : tipped(pill(...EOLS[e.state]), eolTip(e)));
const eolSub = (e) => (!e ? "" : e.state === "eol" ? (e.eol ? line(`seit ${fmtDate(e.eol)}${e.via === "os" ? " (mit dem OS)" : ""}`, "pa-full") : "")
  : `${e.eol || (e.via === "distro" && e.upstream_state === "eol") ? line([e.eol ? `bis ${fmtDate(e.eol)}` : "", e.via === "distro" && e.upstream_state === "eol" ? "Upstream beendet" : ""].filter(Boolean).join(", "), "pa-full") : ""}`);

// ---------- vulnerabilities ----------
// vulnBadge: the counts are the fixable findings (an update closes them); findings without a fix
// follow muted ("7 ohne Fix"), they do not make a patched client look unpatched.
function vulnBadge(v) {
  if (!v) return NONE;
  const rest = int(v.medium) + int(v.low) + int(v.unknown), open = int(v.open_critical) + int(v.open_high);
  const parts = [v.critical ? pill(`${int(v.critical)} kritisch`, "red") : "", v.high ? pill(`${int(v.high)} hoch`, "red") : "", rest ? pill(`${v.critical || v.high ? "+" : ""}${rest} ${v.critical || v.high ? "weitere" : "niedriger"}`) : ""].filter(Boolean);
  return `<span class="pa-badges" data-pk-tip="${esc(vulnTip(v))}">${parts.join("") || '<span class="pk-muted">keine behebbaren</span>'}${open ? `<small>${open} ohne Fix</small>` : ""}</span>`;
}
// vulnTip: all counts in words
const vulnTip = (v) => `Per Update behebbar: ${int(v.critical)} kritisch, ${int(v.high)} hoch, ${int(v.medium)} mittel, ${int(v.low)} niedrig, ${int(v.unknown)} unbewertet.`
    + ` Ohne Fix: ${int(v.open)}, davon ${int(v.open_critical)} kritisch und ${int(v.open_high)} hoch (die Distribution hat noch keinen Fix oder stuft sie als unwichtig ein).`;
// vulnInfo: without a complete lookup "none" would be wrong; earlier findings stay visible beside the note
const vulnInfo = (v, assessed) => assessed ? vulnBadge(v) : `${v && int(v.critical) + int(v.high) + int(v.medium) + int(v.low) + int(v.unknown) ? vulnBadge(v) + " " : ""}<span class="pk-muted" data-pk-tip="Abgleich ausgeschaltet, noch nicht gelaufen, unvollständig oder für dieses System nicht verfügbar">nicht abgeglichen</span>`;
const vulnSort = (v) => (v ? int(v.critical) * 1e6 + int(v.high) * 1e3 + int(v.medium) + int(v.low) + int(v.unknown) : -1);
// swVulns turns the per-severity counts of a software entry into the shape vulnBadge reads.
const swVulns = (s) => {
  const all = s.counts || {}, fix = s.fix_counts || {};
  return { critical: int(fix.critical), high: int(fix.high), medium: int(fix.medium), low: int(fix.low), unknown: int(fix.unknown),
    open: Object.values(all).reduce((a, b) => a + int(b), 0) - Object.values(fix).reduce((a, b) => a + int(b), 0),
    open_critical: int(all.critical) - int(fix.critical), open_high: int(all.high) - int(fix.high) };
};

// ---------- small blocks ----------
const hostHref = (id, tab = "") => `/hosts/${enc(id)}${tab ? "#" + tab : ""}`;
const hostLink = (id, name, tab = "") => `<a class="pk-break--any" href="${esc(hostHref(id, tab))}" data-go><b>${esc(name)}</b></a>`;
const allLink = (href, label = "Alle anzeigen") => `<a class="pk-btn pk-btn--plain pk-btn--small" href="${href}" data-go>${esc(label)}</a>`;
const nothing = (text) => `<p class="pk-pad pk-muted">${esc(text)}</p>`;
const spin = (text) => `<div class="pk-actions" role="status"><span class="pk-spinner"></span> ${esc(text)}</div>`;
const act = (attr, ic, text, cls = "") => `<button class="pk-iconbtn${cls ? " " + cls : ""}" type="button" ${attr} ${tip(text)}>${icon(ic)}</button>`;
const segments = (attr, label, list, cur) => `<div class="pk-segments" role="group" aria-label="${esc(label)}">${list.map(([k, l]) => `<button type="button" ${attr}="${esc(k)}" aria-pressed="${k === cur}">${esc(l)}</button>`).join("")}</div>`;
const pressed = (root, attr, cur) => qsa(`[${attr}]`, root).forEach((b) => b.setAttribute("aria-pressed", String(b.getAttribute(attr) === cur)));
const tile = (ic, t, value, label, href) => { const inner = `<span class="${tone("pk-tile__icon", t)}">${icon(ic)}</span><span><b>${esc(value)}</b><small>${esc(label)}</small></span>`; return href ? `<a class="pk-tile" href="${href}" data-go>${inner}</a>` : `<div class="pk-tile">${inner}</div>`; };
const bullets = (list) => `<ul class="pk-bullets">${list.map((x) => `<li>${x}</li>`).join("")}</ul>`;

function eventRow(ev, id) {
  return `<li><time data-pk-tip="${esc(fmtTime(ev.ts, true))}">${esc(fmtTime(ev.ts))}</time>${pill(...(EVSEV[ev.severity] || EVSEV.info))}<div class="pk-break--any">${id ? hostLink(id, ev.source) : `<b>${esc(ev.source)}</b>`}: ${esc(ev.title)}${ev.body ? `<small>${esc(ev.body)}</small>` : ""}</div></li>`;
}
function jobRow(j, withHost = true) {
  return `<li><time data-pk-tip="${esc(fmtTime(j.ended || j.started || j.created, true))}">${esc(fmtAgo(j.ended || j.started || j.created))}</time>${jobPill(j.state)}<div class="pk-break--any"><button class="pk-link" type="button" data-job="${int(j.id)}">${esc(KIND[j.kind] || j.kind)}</button>${withHost ? ` auf ${hostLink(j.host_id, j.host_name)}` : ""}
    <small>${esc([j.summary, j.trigger].filter(Boolean).join(" · "))}</small></div></li>`;
}
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-job]"), inner = e.target.closest("a, button, input, label");
  if (!b || (inner && inner !== b && !inner.hasAttribute("data-job")) || String(getSelection())) return;
  jobDialog(Number(b.dataset.job));
});

// ---------- a job with its log ----------
function jobScope(j) {
  const p = j.params || {};
  switch (j.kind) {
    case "upgrade": return (p.mode === "packages" ? `Pakete: ${(p.packages || []).join(", ")}` : p.mode === "full" ? `Full-Upgrade${(p.remove || []).length ? `, entfernt ${p.remove.join(", ")}` : ""}` : MODES[p.mode] || p.mode || "")
      + (p.exclude && p.exclude.length ? ` · ohne ${p.exclude.join(", ")}` : "") + (p.restart ? " · Dienste neu starten" : "") + (p.reboot ? " · Neustart falls nötig" : "");
    case "restart": return (p.units || []).join(", ");
    case "docker": return (p.targets || []).join(", ");
    case "app": return `${(p.targets || []).map(appTargetLabel).join(", ")} · ${p.action === "all" ? "mit Plugins, Themes und Apps" : "nur die Anwendung selbst"}${p.backup ? " · AIO-Sicherung vorher" : ""}`;
    case "hold": return `${p.action === "unhold" ? "Sperre aufheben" : "Sperren"}: ${(p.packages || []).join(", ")}`;
    case "release": case "release-check": return `${p.from} → ${p.to}${(p.disable || []).length ? ` · deaktiviert ${p.disable.join(", ")}` : ""}${p.reboot ? " · Neustart danach" : ""}`;
    default: return "";
  }
}
// atEnd: a log is scrolled to its end, so it follows what comes
const atEnd = (log) => log.scrollTop + log.clientHeight >= log.scrollHeight - 20;
// jobDialog shows a job with its log and changes; it refreshes while the job runs.
async function jobDialog(id, after = refreshPage) {
  const d = openDialog(dialogHTML({
    title: `Auftrag ${int(id)}`,
    body: `<div class="pk-stack" data-jb>${spin("Wird geladen")}</div><div class="pk-stack" data-jl hidden><h3 class="pk-panel__title">Protokoll</h3><pre class="pa-log" tabindex="0"></pre></div>`,
    foot: `<button class="pk-btn pk-btn--plain mo-foot-left" type="button" data-cancel-job hidden>Auftrag abbrechen</button><button class="pk-btn" type="button" data-pk-close>Schließen</button>`,
  }), "pk-dialog--wide");
  let timer = null, wasActive = false;
  d.addEventListener("close", () => { clearTimeout(timer); if (wasActive) after(); });
  const box = qs("[data-jb]", d), log = qs(".pa-log", d), cb = qs("[data-cancel-job]", d);
  const load = async () => {
    let j;
    clearTimeout(timer);
    try { j = await GET(`/api/jobs/${enc(id)}`); } catch (e) {
      if (!d.open) return;
      const again = e.network || e.status >= 500; // a restart of the server or its proxy: the job goes on
      if (!qs("dl", box) || !again) box.innerHTML = callout("red", "Der Auftrag lässt sich nicht laden", esc(e.message + (again ? " Neuer Versuch in wenigen Sekunden." : "")));
      if (again) timer = setTimeout(load, 5000);
      return;
    }
    if (!d.open) return;
    const active = j.state === "queued" || j.state === "running", app = j.kind === "app", ch = j.changes || [], scope = jobScope(j), blocked = j.blocked || {}, locks = j.kind === "upgrade" || j.kind === "release";
    wasActive = wasActive || active;
    qs(".pk-dialog__title", d).innerHTML = `<span class="pa-title"><span class="pk-break--any">${esc(KIND[j.kind] || j.kind)}: ${esc(j.host_name)}</span> ${jobPill(j.state)}</span>`;
    const follow = wasActive && atEnd(log); // also for the last lines, when the job has just ended
    keepView(box, () => { box.innerHTML = (j.summary || active ? `<p class="pk-break--any">${esc(j.summary || (j.state === "queued" ? "Der Auftrag wartet." : "Der Auftrag wird ausgeführt."))}</p>` : "") + kv([
      ["Auslöser", esc(j.trigger || "—")],
      scope ? ["Umfang", esc(scope)] : null,
      ["Erstellt", esc(fmtTime(j.created, true))],
      ["Gestartet", j.started ? esc(fmtTime(j.started, true)) : `<span class="pk-muted">wartet${j.state === "queued" ? ". SSH-Aufträge starten sofort, Agents holen ihn beim nächsten Kontakt ab." : ""}</span>`],
      j.ended ? ["Beendet", `${esc(fmtTime(j.ended, true))} <span class="pk-muted">(${esc(fmtDur(j.started || j.created, j.ended))})</span>`] : null,
    ]) + (ch.length ? `<details class="pk-more" data-keep="changes" open><summary>${icon("chevron-down")} ${app ? plural(ch.length, "Anwendung", "Anwendungen") : plural(ch.length, "Paket", "Pakete")} geändert</summary><div>${tableWrap(th(app ? "Anwendung" : "Paket") + th("Vorher") + th("Nachher") + (locks ? `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>` : ""),
      ch.map((c) => `<tr><td class="pk-mono pk-break--any">${esc(app ? appTargetLabel(c.name) : c.name)}</td><td class="pk-mono pk-break--any" data-label="Vorher">${esc(c.from || "neu")}</td><td class="pk-mono pk-break--any" data-label="Nachher">${esc(c.to)}${installedBlockNote(blocked[c.name])}</td>${locks ? `<td class="pk-table__act">${c.to && canBlock(c.name, j.windows) ? installedBlockBtn(c.name, c.name, blocked[c.name]) : ""}</td>` : ""}</tr>`).join(""))}</div></details>` : ""); });
    const again = () => { wasActive = true; return load(); }; // the page behind shows the blocks too
    qsa("[data-hblock]", box).forEach((b) => b.onclick = () => blockInstalled(b.dataset.hblock, ch.find((c) => c.name === b.dataset.hblock).to, j.host_name, again));
    qsa("[data-hunblock]", box).forEach((b) => b.onclick = () => releaseBlock(b.dataset.hunblock, again, b.dataset.name));
    qs("[data-jl]", d).hidden = false;
    log.textContent = j.output || (active ? "Noch keine Ausgabe. Sie erscheint, sobald der Client etwas meldet." : "Keine Ausgabe.");
    if (follow) log.scrollTop = log.scrollHeight;
    cb.hidden = j.state !== "queued";
    if (active) timer = setTimeout(load, 2000);
  };
  cb.onclick = () => run(cb, async () => { await POST(`/api/jobs/${enc(id)}/cancel`); await load(); }, "Auftrag abgebrochen.");
  await load();
}

// ---------- check and restart ----------
const scanHost = (id, btn, after = refreshPage) => run(btn, async () => { await POST(`/api/hosts/${enc(id)}/scan`); await after(); }, "Prüfung gestartet.");

const PVE_NAMES = { pve: "Proxmox VE", pbs: "Proxmox Backup Server" };
const pveGuests = (p) => [p.vms ? plural(p.vms, "VM", "VMs") : "", p.cts ? plural(p.cts, "Container", "Container") : ""].filter(Boolean).join(" und ");
const pveTasks = (p) => (p.tasks ? plural(p.tasks, "Aufgabe läuft", "Aufgaben laufen") : "");
// pveLabel: "Proxmox VE 8.2.7 · Cluster prod" for lists
const pveLabel = (p) => (!p ? "" : [`${PVE_NAMES[p.product] || "Proxmox"} ${p.version || ""}`.trim(), p.cluster ? `Cluster ${p.cluster}` : p.product === "pve" ? "Einzelknoten" : ""].filter(Boolean).join(" · "));
async function rebootHost(h, after = refreshPage) {
  const p = h.pve, os = h.os || {};
  // Windows warns signed-in users first (windowsCountdown on the server)
  let text = (os.id !== "windows" ? `${h.name} startet in wenigen Sekunden neu.` : os.variant === "workstation" ? "Angemeldete Benutzer bekommen eine Meldung, nach 5 Minuten startet der PC neu." : "Windows startet nach einer Minute Vorwarnung neu.") + " Danach prüft PK95 Patch den Client erneut.";
  if (p && p.unknown) {
    text = "Proxmox hat bei der letzten Prüfung nicht geantwortet. Ob Gäste oder Aufgaben laufen, ist unbekannt; der Neustart würde sie beenden. Sieh vorher auf dem Knoten nach." + (p.cluster ? " Nicht mehrere Knoten gleichzeitig neu starten (Quorum)." : "");
  } else if (p && p.product === "pbs") {
    text = "Proxmox Backup Server. " + (p.tasks ? `Achtung: Laut letzter Prüfung ${p.tasks === 1 ? "läuft 1 Aufgabe" : `laufen ${int(p.tasks)} Aufgaben`} (Sicherung, Verify, Sync …). Sie werden abgebrochen und die betroffenen Sicherungen schlagen fehl. ` : "Laut letzter Prüfung laufen keine Aufgaben. ") + "Am besten außerhalb der Sicherungszeiten neu starten.";
  } else if (p && p.product === "pve") {
    text = `Proxmox-Knoten${p.cluster ? ` im Cluster „${p.cluster}“` : ""}. `
      + (p.vms + p.cts ? `Achtung: Auf dem Knoten laufen ${pveGuests(p)} (Stand letzte Prüfung). Sie werden beim Neustart heruntergefahren oder per HA verschoben. Besser vorher migrieren. ` : "Laut letzter Prüfung laufen keine Gäste. ")
      + (p.cluster ? "Nicht mehrere Knoten gleichzeitig neu starten (Quorum)." : "");
  }
  if (!(await confirmDialog({ title: `${h.name} neu starten?`, text: esc(text), button: "Neu starten", tone: "" }))) return;
  try { await POST(`/api/hosts/${enc(h.id)}/reboot`); toast(`Neustart von ${h.name} beauftragt.`); await after(); } catch (e) { toastErr(e); }
}
// bulkRebootText: who restarts, and what stands against it on Proxmox (the server skips those nodes).
function bulkRebootText(hosts) {
  const win = hosts.filter((h) => h.os_id === "windows").length, pve = hosts.filter((h) => h.pve);
  const load = (h) => [h.pve.product === "pve" ? pveGuests(h.pve) : "", h.pve.tasks ? plural(h.pve.tasks, "Aufgabe", "Aufgaben") : ""].filter(Boolean).join(", ");
  return `Betroffen: ${nameList(hosts.map((h) => h.name))}. `
    + [win < hosts.length ? "Der Neustart beginnt in wenigen Sekunden." : "", win ? "Windows warnt angemeldete Benutzer vorher: PCs 5 Minuten, Windows Server eine Minute." : ""].filter(Boolean).join(" ")
    + (pve.length ? ` Proxmox: ${nameList(pve.map((h) => `${h.name} (${h.pve.unknown ? "Gäste und Aufgaben unbekannt" : load(h) ? "laufend: " + load(h) : "nichts läuft"})`))}, Stand letzte Prüfung. `
      + "PK95 Patch überspringt Knoten, auf denen Gäste oder Aufgaben laufen (oder das unbekannt ist), die zu Ceph gehören, deren Cluster kein Quorum hat oder in deren Cluster gerade ein anderer Knoten neu startet oder ein Patchplan läuft. Den Grund nennt die Meldung danach. Für ganze Cluster gibt es den Proxmox-Patchplan." : "");
}

// ---------- install ----------
// upgradeDialog: security, all or the chosen packages, on request with a restart afterwards.
function upgradeDialog(h, inv, selected, after = refreshPage) {
  const up = (inv && inv.upgradable) || [], picked = selected && selected.length ? selected : null;
  const isPve = inv && inv.pve, isWin = inv && inv.os && inv.os.id === "windows";
  const sw = isWin ? up.filter((u) => u.origin !== "Treiber" && u.origin !== "Feature-Upgrade") : up;
  const sec = sw.filter((u) => u.security).length, n = (x) => isWin ? plural(x, "Update", "Updates") : plural(x, "Paket", "Pakete");
  const opts = isWin ? [["security", "Sicherheitsupdates", `${n(sec)}: Sicherheits-, kritische und Defender-Updates`],
    ["all", "Alle Updates", `${n(sw.length)}: auch .NET, optionale Qualitätsupdates und Programme über winget`]]
    : [["security", "Nur Sicherheitsupdates", isPve ? "Nur Debian-Pakete, Proxmox-Pakete haben keine Security-Quelle" : `${n(sec)} laut letzter Prüfung`],
      ["all", isPve ? "Alle Updates (full-upgrade)" : "Alle Updates", isPve ? `${n(up.length)}, wie von Proxmox vorgeschrieben; bricht ab, wenn Proxmox-Pakete entfernt würden` : `${n(up.length)} laut letzter Prüfung`]];
  if (picked) opts.push(["packages", "Nur die Auswahl", picked.join(", ")]);
  const fields = [{ name: "mode", type: "radio", label: `Was soll auf ${h.name} installiert werden?`, value: picked ? "packages" : isWin || sec ? "security" : "all", options: opts }];
  if (!isWin) fields.push({ name: "restart", type: "checkbox", wide: true, label: "Danach betroffene Dienste neu starten", value: !!(inv && inv.pkgmgr), hint: "Dienste, die noch die alten Bibliotheken nutzen (z. B. nginx nach einem OpenSSL-Update). Geschützte Dienste wie dbus oder Docker nie." });
  fields.push({ name: "reboot", type: "checkbox", wide: true, label: "Danach neu starten, wenn erforderlich", hint: !isWin ? "Etwa nach einem neuen Kernel oder neuer C-Bibliothek." : inv.os.variant === "workstation" ? "Angemeldete Benutzer bekommen eine Meldung und 5 Minuten Zeit." : "Nach einer Minute Vorwarnung." });
  formDialog({
    title: `Updates auf ${h.name} installieren?`,
    text: isWin ? "Windows Update sucht vorher neu. Treiber und Feature-Upgrades (neue Windows-Version) nur, wenn du sie in der Liste auswählst. Ausschlüsse der Richtlinie gelten auch hier (außer bei „Nur die Auswahl“)."
      : "Die Paketlisten werden vorher aktualisiert. Ausschlüsse der Richtlinie gelten auch hier (außer bei „Nur die Auswahl“). Lokale Konfigurationsdateien bleiben erhalten.",
    fields, button: "Installieren",
    submit: async (v) => {
      await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: v.mode, packages: v.mode === "packages" ? picked : [], reboot: v.reboot, ...(isWin ? {} : { restart: v.restart }) });
      toast(`Installation auf ${h.name} beauftragt.`);
      await after();
    },
  });
}

function unholdDialog(h, inv, after = refreshPage) {
  const held = inv.held || [], kept = inv.kept_back || [];
  formDialog({
    title: `Sperre auf ${h.name} aufheben`,
    text: "Gesperrte Pakete (<code>apt-mark hold</code>) aktualisiert weder apt noch PK95 Patch. Oft wurde die Sperre absichtlich gesetzt, weil eine neue Version Probleme macht, dann besser lassen. Nach dem Aufheben prüft PK95 Patch den Client neu; installiert wird erst, wenn du es auslöst oder die Richtlinie es tut.",
    fields: held.map((n, i) => ({ name: "p_" + i, type: "checkbox", wide: true, label: n, value: kept.includes(n) || held.length === 1, hint: kept.includes(n) ? "Hält ein Update zurück" : "" })),
    button: "Sperre aufheben",
    submit: async (v) => {
      const packages = held.filter((n, i) => v["p_" + i]);
      if (!packages.length) throw new Error("Bitte mindestens ein Paket wählen.");
      await POST(`/api/hosts/${enc(h.id)}/hold`, { action: "unhold", packages });
      toast("Sperre wird aufgehoben, danach wird neu geprüft.");
      await after();
    },
  });
}

// restartDialog: restart the services that still run replaced code (protected ones are not offered).
function restartDialog(h, inv, after = refreshPage) {
  const free = (inv.restart || []).filter((x) => !x.protected).map((x) => x.unit);
  formDialog({
    title: `Dienste auf ${h.name} neu starten?`,
    text: "Die ausgewählten Dienste werden nacheinander mit <code>systemctl restart</code> neu gestartet. Verbindungen zu ihnen brechen kurz ab (z. B. laufende Datenbankabfragen).",
    fields: free.map((u, i) => ({ name: "u_" + i, type: "checkbox", wide: true, label: u, value: true })),
    button: "Neu starten",
    submit: async (v) => {
      const units = free.filter((u, i) => v["u_" + i]);
      if (!units.length) throw new Error("Bitte mindestens einen Dienst wählen.");
      await POST(`/api/hosts/${enc(h.id)}/restart`, { units });
      toast(units.length === 1 ? `Neustart von ${units[0]} beauftragt.` : `Neustart von ${units.length} Diensten beauftragt.`);
      await after();
    },
  });
}

// fullUpgradeDialog: apt full-upgrade incl. the held-back packages; the removals of the preview
// are the only ones allowed (the client refuses if apt wants to remove anything else).
function fullUpgradeDialog(h, inv, g, after = refreshPage) {
  const fp = inv.full_plan || { install: [], remove: [] }, kept = new Set(inv.kept_back || []), ex = g.exclude || [];
  const globRe = (pat) => new RegExp("^" + pat.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, ".") + "$");
  const exRes = ex.map(globRe), excluded = (n) => exRes.some((re) => re.test(n));
  const install = fp.install || [], remove = fp.remove || [];
  const list = (title, names) => names.length ? `<div><b>${esc(title)}</b><p class="pk-mono pk-break--any">${names.map(esc).join(", ")}</p></div>` : "";
  formDialog({
    title: `Full-Upgrade auf ${h.name}?`,
    text: "Installiert alle Updates einschließlich der zurückgehaltenen (<code>apt full-upgrade</code>, Stand letzte Prüfung).",
    extra: `<div class="pk-stack">${list(`${plural(remove.length, "Paket wird", "Pakete werden")} entfernt`, remove)}
      ${list("Bisher zurückgehalten, wird jetzt installiert", install.filter((n) => kept.has(n) && !excluded(n)))}
      ${list("Außerdem installiert oder aktualisiert", install.filter((n) => !kept.has(n) && !excluded(n)))}
      ${list(`Bleibt gesperrt (Ausschlüsse der Richtlinie: ${ex.join(", ")})`, install.filter(excluded))}
      ${callout(remove.length ? "yellow" : "", "", remove.length ? "Nur diese Pakete dürfen entfernt werden. Will apt mehr entfernen, weil sich die Paketquellen geändert haben, bricht der Auftrag ab." : "Es wird nichts entfernt. Ändert sich das bis zur Installation, bricht der Auftrag ab.")}</div>`,
    fields: [{ name: "restart", type: "checkbox", wide: true, label: "Danach betroffene Dienste neu starten", value: true },
      { name: "reboot", type: "checkbox", wide: true, label: "Danach neu starten, wenn erforderlich" }],
    button: remove.length ? "Installieren und entfernen" : "Installieren",
    submit: async (v) => {
      await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: "full", remove: fp.remove, reboot: v.reboot, restart: v.restart });
      toast(`Full-Upgrade auf ${h.name} beauftragt.`);
      await after();
    },
  });
}

// ---------- a new version of the operating system ----------
// releaseDialog: check first (read-only), then the upgrade with the failing third-party sources
// disabled. The server checks everything again.
function releaseDialog(h, after = refreshPage) {
  const d = openDialog(`<form method="dialog" novalidate>${dialogHTML({
    title: `Versions-Upgrade: ${h.name}`,
    body: `${formError()}<div class="pk-stack" data-rb>${spin("Wird geladen")}</div>`,
    foot: `<button class="pk-btn pk-btn--plain mo-foot-left" type="button" data-recheck hidden>${icon("refresh")} Neu prüfen</button><button class="pk-btn pk-btn--plain" type="button" data-pk-close>Schließen</button><button class="pk-btn" type="submit" data-go-rel disabled>${icon("rocket")} Upgrade starten</button>`,
  })}</form>`, "pk-dialog--wide");
  const box = qs("[data-rb]", d), goBtn = qs("[data-go-rel]", d), reBtn = qs("[data-recheck]", d);
  let o = null, waiting = 0;
  const gb = (mb) => `${fmtNum(int(mb) / 1024)}${NNBSP}GB`;
  const steps = (list, note) => `<div><b>Ablauf</b><ol class="pa-steps">${list.map((x) => `<li>${x}</li>`).join("")}</ol><p class="pk-muted">${note}</p></div>`;
  const draw = () => {
    const c = o.check, ubu = ["focal", "jammy", "noble"].includes(o.from), win = o.from.startsWith("win"), info = (c && c.info) || {};
    const blocked = (o.blockers || []).length > 0;
    qs(".pk-dialog__title", d).textContent = `${win ? "Windows-Feature-Upgrade" : "Distributions-Upgrade"}: ${h.name}`;
    goBtn.disabled = true;
    const intro = `<p><b class="pk-break--any">${esc(h.name)}</b> von ${esc(o.from_name)} auf <b>${esc(o.to_name)}</b></p>` + (win
      ? steps([`Zielversion ${esc(o.to_name)} über die Windows-Update-Richtlinie <code>TargetReleaseVersion</code> einstellen`, "Feature-Update von Windows Update laden und installieren (meist 30–90 Minuten)", "Neustart mit Countdown für angemeldete Benutzer"], "Programme, Dateien und Einstellungen bleiben erhalten. Windows kann innerhalb von 10 Tagen zurück zur alten Version (Einstellungen, System, Wiederherstellung).")
      : ubu ? steps(["Paketquellen sichern", `Alle Updates für ${esc(o.from_name)}`, "<code>do-release-upgrade</code>, das Werkzeug von Ubuntu, ohne Rückfragen", "Bei Bedarf Neustart"], "Lokale Konfigurationsdateien bleiben erhalten. Fremdquellen (PPAs) schaltet Ubuntu dabei ab.")
        : steps(["Paketquellen sichern", `Alle Updates für ${esc(o.from_name)}`, `Quellen auf ${esc(o.to)} umstellen`, "<code>apt upgrade --without-new-pkgs</code>, dann <code>apt full-upgrade</code>", "Bei Bedarf Neustart"], "Lokale Konfigurationsdateien bleiben erhalten. Bricht ab und stellt die Quellen zurück, wenn Paketlisten fehlen oder wichtige Pakete wie openssh-server entfernt würden."));
    if (waiting) { box.innerHTML = intro + spin("Der Client wird geprüft, dabei ändert sich nichts"); return; }
    if (!c) {
      box.innerHTML = intro + callout("", "Zuerst prüfen", `${win ? "Platz, Arbeitsspeicher, TPM, Secure Boot, die Einschätzung von Windows selbst und ob Windows Update die Version anbietet." : `Platz, Paketzustand und ob jede Paketquelle ${esc(o.to)} anbietet.`} Die Prüfung ändert nichts am ${win ? "PC" : "Client"}.`, `<button class="pk-btn" type="button" data-check>${icon("search")} Jetzt prüfen</button>`);
      qs("[data-check]", box).onclick = () => check();
      return;
    }
    const free = Object.entries(info.free || {}).map(([m, v]) => `${esc(m)}: ${gb(v)}`).join(", ") || "—";
    const src = (info.sources || []).map((x) => `<tr><td class="pk-mono pk-break--any">${esc(x.file)}<small>${x.official ? "Debian" : "Fremdquelle"}</small></td>
      <td data-label="${esc(o.to)}">${x.ok ? pill("Vorhanden", "green") : pill("Fehlt", x.official ? "red" : "yellow")}${x.detail ? `<small class="pk-break--any">${esc(x.detail)}</small>` : ""}</td>
      <td data-label="Beim Upgrade">${x.ok ? "wird umgestellt" : x.official ? NONE : "wird deaktiviert"}</td></tr>`).join("");
    box.innerHTML = intro + (o.blockers || []).map((b) => callout("red", "Geht so nicht", esc(b))).join("") + (o.warnings || []).map((w) => callout("yellow", "Hinweis", esc(w))).join("")
      + (o.disable.length ? callout("yellow", "Fremdquellen ohne " + o.to, `${esc(o.disable.join(", "))} gibt es für ${esc(o.to_name)} (noch) nicht. Sie werden deaktiviert (die Datei bekommt die Endung <code>.pk95-disabled</code>). Die Pakete daraus bleiben installiert, bekommen aber keine Updates mehr, bis die Quelle von Hand wieder aktiviert ist.`) : "")
      + kv([["Geprüft", esc(fmtTime(c.at, true))], ["Freier Platz", free],
        ...(win ? [["Arbeitsspeicher", info.ram ? gb(info.ram) : "—"], ["TPM", esc(info.tpm && info.tpm !== "none" ? info.tpm : "keins gefunden")],
          ["Secure Boot", esc({ on: "eingeschaltet", off: "ausgeschaltet", unsupported: "nicht unterstützt (kein UEFI)" }[info.secureboot] || "—")],
          ["Einschätzung von Windows", (info.compat ? pill({ Green: "Kompatibel", Yellow: "Mit Hinweisen", Red: "Nicht kompatibel" }[info.compat] || info.compat, { Green: "green", Yellow: "yellow", Red: "red" }[info.compat] || "") : '<span class="pk-muted">noch keine</span>') + (info.reason ? ` <small>${esc(info.reason)}</small>` : "")],
          ["Windows Update", info.offer === "yes" ? pill(`Bietet ${o.to_name} an`, "green") : pill("Noch nicht angeboten", "yellow")]]
          : [["Paketzustand (dpkg)", info.audit === "ok" ? "in Ordnung" : pill("Mit Fehlern", "red")]])])
      + (win ? "" : tableWrap(th("Quelle") + th(esc(o.to)) + th("Beim Upgrade"), src))
      + `<div class="pk-form">
        ${field({ name: "backup", type: "checkbox", wide: true, label: `Ich habe eine aktuelle Sicherung oder einen Snapshot dieses ${win ? "PCs" : "Clients"}`, hint: win ? "Windows behält die alte Version 10 Tage zum Zurückgehen, eine Sicherung ersetzt das nicht." : "Ein Distributions-Upgrade lässt sich nicht rückgängig machen. Bei Proxmox-Gästen vorher einen Snapshot anlegen." })}
        ${field({ name: "reboot", type: "checkbox", wide: true, value: true, label: "Danach neu starten", hint: win ? "Nötig, erst der Neustart schließt das Upgrade ab (5 Minuten Countdown)." : "Empfohlen wegen neuem Kernel und neuer C-Bibliothek." })}</div>`;
    const bk = qs('[name="backup"]', box);
    bk.onchange = () => { goBtn.disabled = blocked || !bk.checked; };
  };
  const load = async () => {
    o = (await GET(`/api/hosts/${enc(h.id)}`)).detail.release;
    reBtn.hidden = !o || !o.check;
    if (!o) { box.innerHTML = callout("green", "Kein Upgrade nötig", "Der Client läuft bereits mit der neuesten unterstützten Version."); goBtn.disabled = true; return; }
    draw();
  };
  // check runs the read-only check and waits for it
  const check = async () => {
    try {
      showErrors(d, null);
      const j = await POST(`/api/hosts/${enc(h.id)}/release-check`);
      waiting = j.id; draw();
      for (let i = 0; i < 200 && d.open; i++) {
        await new Promise((res) => setTimeout(res, 2000));
        let jj;
        try { jj = await GET(`/api/jobs/${enc(j.id)}`); } catch (e) { if (e.network || e.status >= 500) continue; throw e; } // the server is away for a moment
        if (jj.state !== "queued" && jj.state !== "running") {
          waiting = 0;
          if (jj.state !== "ok") showErrors(d, new Error("Prüfung fehlgeschlagen: " + (jj.summary || jj.state)));
          await load();
          return;
        }
      }
      if (d.open) throw new Error("Der Client hat die Prüfung noch nicht abgeschlossen. Sie steht unter „Aufträge“; öffne diesen Dialog danach noch einmal.");
    } catch (e) { waiting = 0; if (d.open) { draw(); showErrors(d, e); } }
  };
  reBtn.onclick = () => check();
  qs("form", d).onsubmit = async (e) => {
    e.preventDefault();
    const reboot = qs('[name="reboot"]', box).checked, win = o.from.startsWith("win");
    if (!(await confirmDialog({ title: `${h.name} auf ${o.to_name} upgraden?`, button: "Upgrade starten", tone: "",
      text: win ? `Download und Installation dauern meist 30–90 Minuten${reboot ? ", danach startet der PC mit Countdown neu (der Neustart selbst dauert länger als sonst)" : ""}. Angemeldete Benutzer können weiterarbeiten, bis der Countdown erscheint.`
        : `Das dauert je nach Client 10 bis 60 Minuten${reboot ? ", danach startet er neu" : ""}. Dienste können währenddessen kurz ausfallen. Rückgängig machen lässt sich das nur über die Sicherung.` }))) return;
    try {
      await busy(goBtn, () => POST(`/api/hosts/${enc(h.id)}/release`, { disable: o.disable, reboot }));
      d.close();
      toast(`${win ? "Feature-Upgrade" : "Distributions-Upgrade"} von ${h.name} gestartet. Den Fortschritt zeigt die Seite des Clients.`);
      await after();
    } catch (err) { showErrors(d, err); }
  };
  load().catch((e) => { box.innerHTML = callout("red", "Das lässt sich gerade nicht laden", esc(e.message)); });
}

// ---------- patch report ----------
async function reportDialog() {
  const sites = ((await GET("/api/sites").catch(() => ({}))).sites) || [];
  const now = new Date();
  const months = [...Array(13).keys()].map((i) => {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    return [`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`, d.toLocaleDateString("de-DE", { month: "long", year: "numeric" }) + (i === 0 ? " (bis heute)" : "")];
  });
  formDialog({
    title: "Patch-Bericht",
    text: "Installationen, aktualisierte Pakete pro Client, Neustarts und offene Punkte eines Monats als PDF, etwa als Nachweis für die Geschäftsführung oder Prüfungen. Der Stand der Clients (offene Updates, Lücken) ist der von jetzt.",
    fields: [{ name: "month", label: "Monat", type: "select", value: months[now.getDate() < 8 ? 1 : 0][0], options: months, wide: sites.length < 2 },
      ...(sites.length > 1 ? [{ name: "site", label: "Standort", type: "select", value: "", options: [["", "Alle Clients"], ...sites.map((c) => [c, c])], hint: "„Jetzt verschicken“ sendet immer den Gesamtbericht." }] : [])],
    button: "PDF herunterladen",
    extraButtons: `<button class="pk-btn pk-btn--plain" type="button" data-rsend>${icon("bell")} Jetzt verschicken</button>`,
    onMount: (dlg) => {
      qs("[data-rsend]", dlg).onclick = (e) => run(e.currentTarget, () => POST("/api/report/send", { month: qs('[name="month"]', dlg).value }), "Patch-Bericht verschickt.");
    },
    submit: async (v) => {
      const a = document.createElement("a");
      a.href = `/api/report.pdf?month=${enc(v.month)}${v.site ? `&site=${enc(v.site)}` : ""}`;
      a.download = ""; // the name comes from the server; no question about leaving the page
      document.body.append(a); a.click(); a.remove();
    },
  });
}

// ---------- add / edit a client ----------
const sshCommand = (key) => `mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo '${key}' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys`;
function hostDialog(h, groups, publicKey, done) {
  const isNew = !h;
  h = h || { transport: "ssh", port: 22, user: "root", group_id: "default" };
  const ssh = h.transport === "ssh";
  const fields = [];
  if (ssh) fields.push(
    { name: "address", label: "Hostname oder IP-Adresse", value: h.address || "", required: true, mono: true, placeholder: "z. B. 192.0.2.10" },
    { name: "port", label: "SSH-Port", type: "number", value: h.port || 22, min: 1, max: 65535 },
    { name: "user", label: "Benutzer", value: h.user || "root", mono: true },
    { name: "sudo", type: "checkbox", label: "sudo ohne Passwort verwenden", value: !!h.sudo, hint: "Nur nötig, wenn der Benutzer nicht root ist (NOPASSWD in /etc/sudoers.d)." },
  );
  fields.push(
    { name: "name", label: "Name", value: h.name || "", placeholder: ssh ? "z. B. web01" : "", hint: isNew ? "Leer = Hostname." : "" },
    { name: "group_id", label: "Update-Richtlinie", type: "select", value: h.group_id, options: (groups || []).map((g) => [g.id, `${g.name} (${MODES[g.mode] || MODES.off})`]) },
    { name: "site", label: "Standort", value: h.site || "", list: "dl-site", placeholder: "z. B. Rechenzentrum, Büro Köln", hint: "Optional. Gruppiert Clients und ergibt einen Bericht je Standort.", wide: true },
    { name: "notes", label: "Notizen", type: "textarea", value: h.notes || "", wide: true },
  );
  if (!isNew) fields.push({ name: "disabled", type: "checkbox", label: "Deaktiviert", value: !!h.disabled, hint: "Keine Prüfungen und keine automatischen Updates.", wide: true });
  return formDialog({
    title: isNew ? "Client per SSH hinzufügen" : `${h.name} bearbeiten`,
    text: isNew ? 'PK95 Patch meldet sich mit seinem eigenen Schlüssel an und führt die Prüfungen und Updates als root aus. Den Host-Schlüssel des Clients merkt es sich beim ersten Kontakt. Clients hinter einer Firewall meldest du besser mit dem <a href="/agents" target="_blank">Agent</a> an.' : "",
    extra: `<datalist id="dl-site"></datalist>${ssh ? `<div class="pk-stack"><p class="pk-muted">Öffentlichen Schlüssel von PK95 Patch auf dem Client hinterlegen (als der Benutzer oben):</p>${publicKey ? codeBlock(sshCommand(publicKey)) : "<p>In der Demo nicht sichtbar.</p>"}<div data-test hidden></div></div>` : ""}`,
    fields, button: isNew ? "Hinzufügen" : "Speichern",
    extraButtons: ssh ? `<button class="pk-btn pk-btn--plain" type="button" data-try>${icon("terminal")} Verbindung testen</button>`
      : !isNew && h.transport === "agent" ? `<button class="pk-btn pk-btn--plain" type="button" data-agentreset>${icon("key")} Agent-Zugang zurücksetzen</button>` : "",
    submit: async (v) => {
      const body = { ...h, ...v, transport: h.transport };
      const r = isNew ? await POST("/api/hosts", body) : await PUT(`/api/hosts/${enc(h.id)}`, body);
      toast(isNew ? "Client hinzugefügt, die erste Prüfung läuft." : "Gespeichert.");
      if (done) setTimeout(() => done(r)); // after the dialog has closed: done may open another page
    },
    onMount: (dlg) => {
      GET("/api/sites").then((r) => { qs("#dl-site", dlg).innerHTML = (r.sites || []).map((c) => `<option value="${esc(c)}">`).join(""); }).catch(() => {});
      const ar = qs("[data-agentreset]", dlg);
      if (ar) ar.onclick = async () => {
        if (await confirmDialog({ title: `Agent-Zugang von ${h.name} zurücksetzen?`, text: "Der bisherige Agent dieses Clients verliert den Zugang. Danach den Installationsbefehl von der Seite „Agents & SSH“ auf dem Client ausführen. Verlauf und Einstellungen bleiben erhalten.", button: "Zurücksetzen", tone: "" }))
          run(ar, async () => { await POST(`/api/hosts/${enc(h.id)}/agent/reset`); dlg.close(); }, "Agent-Zugang zurückgesetzt.");
      };
      const t = qs("[data-try]", dlg);
      if (t) t.onclick = () => run(t, async () => {
        const form = qs("form", dlg), v = formValues(form), box = qs("[data-test]", dlg);
        showErrors(form, null);
        let r;
        try { r = await POST("/api/test/ssh", { id: h.id || "", address: v.address, port: v.port, user: v.user, sudo: v.sudo }); }
        catch (err) { if (!err.fields) throw err; showErrors(form, err); return; }
        box.hidden = false;
        box.innerHTML = r.ok ? callout("green", "Verbindung in Ordnung", `${esc(r.system || "")}${r.fingerprint ? `<br>Host-Schlüssel ${esc(r.fingerprint)}` : ""}`)
          : callout("red", "Verbindung fehlgeschlagen", esc(r.error || "Unbekannter Fehler"));
        box.scrollIntoView({ block: "nearest" });
      });
    },
  });
}
async function addHost() {
  try {
    const [g, s] = await Promise.all([GET("/api/groups"), GET("/api/settings")]);
    hostDialog(null, g.groups, s.public_key, (h) => go(hostHref(h.id)));
  } catch (e) { toastErr(e); }
}
