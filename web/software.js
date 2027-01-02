// Software on the clients: important packages, vulnerabilities, containers, web applications and the
// package search.
"use strict";

// ---------- cells ----------
// swUpdate: the update of an installation. Without an installable update it is only current when apt holds nothing back
// (kept: its packages held back, holds: the packages on hold on the client).
const swUpdate = (e, kept, holds) => e.upgrade ? `${pill(e.security ? "Sicherheit" : "Update verfügbar", "yellow")}${line(e.upgrade, "pk-mono pa-full")}`
  : (kept || []).length ? `${tipped(pill("Zurückgehalten", "yellow"), `Es gibt ein Update für ${kept.join(", ")}, apt installiert es aber nicht.${(holds || []).length ? ` Auf dem Client gesperrt (apt-mark hold): ${holds.join(", ")}` : " Es braucht neue Abhängigkeiten oder eine Paketentfernung."}`)}${(holds || []).length ? line(`${holds.join(", ")} gesperrt`, "pa-full") : ""}`
  : '<span class="pk-muted">aktuell</span>';
const swVulnCell = (e, assessed) => e.id === "kernel" ? '<span class="pk-muted" data-pk-tip="Für den Kernel gibt es tausende Einträge. Maßgeblich sind seine Sicherheitsupdates.">über Kernel-Updates</span>'
  : e.category === "Web-Anwendung" ? '<span class="pk-muted" data-pk-tip="Für WordPress und Nextcloud fragt PK95 Patch keine Schwachstellen-Datenbank ab. Maßgeblich sind Version und Support.">nicht abgefragt</span>' : vulnCell({ vulns: swVulns(e), assessed });
const extLink = (url, text) => `<a class="pk-mono" href="${esc(url)}" target="_blank" rel="noopener noreferrer">${esc(text)}</a>`;

function riskNote(rk) {
  const parts = [];
  if (!rk.online) parts.push("Der Abgleich mit Schwachstellen-Datenbank und Support-Daten ist ausgeschaltet (Einstellungen).");
  else {
    if (rk.updated) parts.push(`Abgleich ${fmtAgo(rk.updated)} mit OSV.dev${rk.ecosystem ? ` (${esc(rk.ecosystem)})` : ""} und endoflife.date.`);
    if (rk.partial) parts.push("Noch nicht alle Einträge geladen, der Rest folgt beim nächsten Abgleich.");
    if (rk.error) parts.push(`Fehler: ${esc(rk.error)}`);
  }
  parts.push("Distributionen spielen Sicherheitsfixes oft in ältere Versionen zurück; maßgeblich ist die Paketversion der Distribution.");
  return parts.join(" ");
}
// fixText: the version with the fix, and whether this client gets it. f.why: why not (no source for security updates)
const fixText = (f) => f.fixed ? `<span class="pk-mono">${esc(f.fixed)}</span><small>${f.upgrade ? "Update bereit" : f.why ? esc(f.why) : "wird hier nicht angeboten"}</small>`
  : f.unoffered ? `<span class="pk-mono">${esc(f.unoffered)}</span><small>Altpaket, bekommt kein Update</small>` : '<span class="pk-muted">noch kein Fix</span>';
const vulnTable = (list) => tableWrap(sortTh("Lücke") + sortTh("Schwere") + sortTh("Software") + th("Behoben in"), list.map((f) => `<tr><td class="pk-break--any">${extLink(f.url, f.id)}<small>${esc(f.summary || "")}</small></td>
    <td data-label="Schwere" data-value="${9 - (SRANK[f.severity] || 0) - (Number(f.score) || 0) / 100}">${sevPill(f.severity, f.score)}</td>
    <td data-label="Software" class="pk-break--any">${esc(f.software || "")}<small class="pk-mono">${esc(f.pkg || "")}</small></td>
    <td data-label="Behoben in" class="pk-break--any">${fixText(f)}</td></tr>`).join(""));

// ---------- containers ----------
const CTSTATE = { __proto__: null, update: ["Neues Image", "yellow"], current: ["Aktuell", "green"], pinned: ["Per Digest fest", ""], private: ["Privat, nicht prüfbar", ""],
  local: ["Lokal gebaut", ""], unknown: ["Prüfung fehlgeschlagen", "red"], unchecked: ["Noch nicht geprüft", ""] };
const CTRUN = { __proto__: null, running: ["Läuft", "green"], restarting: ["Startet neu", "yellow"], paused: ["Pausiert", ""], exited: ["Gestoppt", ""], created: ["Gestoppt", ""], dead: ["Fehler", "red"] };
// ctVersions: from which version to which an update leads, by what the images say; without a version their build
// dates. A container that is up to date shows its version.
function ctVersions(v) {
  const day = (ts) => (ts ? fmtDay(ts) : "");
  if (v.update !== "update") return v.version || "";
  if (v.version && v.new_version) return v.version !== v.new_version ? `${v.version} → ${v.new_version}` : `${v.version}, neu gebaut${v.new_built ? ` am ${day(v.new_built)}` : ""}`;
  if (v.new_version) return `auf ${v.new_version}`;
  if (v.built && v.new_built) return `${day(v.built)} → ${day(v.new_built)}`;
  return v.new_built ? `neu vom ${day(v.new_built)}` : v.version || "";
}
// ctManual: a newer image, but only the person can install it: started with "docker run"
const ctManual = (v) => v.update === "update" && !v.target && !v.project && !/Nextcloud AIO/.test(v.detail || "");
// manualDialog: how to update such a container. The names come from the client: commands only with harmless ones.
function manualDialog(v) {
  const ok = /^[A-Za-z0-9][A-Za-z0-9_.-]*$/.test(v.name) && /^[A-Za-z0-9][A-Za-z0-9._/:-]*$/.test(v.image), off = v.state !== "running";
  openDialog(dialogHTML({
    title: `${v.name} von Hand aktualisieren`,
    body: `<div class="pk-stack"><p>Der Container wurde mit <code>docker run</code> gestartet. Seine Startoptionen stehen in keiner Datei, deshalb erstellt PK95 Patch ihn nicht selbst neu.${off ? " Er läuft zurzeit nicht. Brauchst du ihn nicht mehr, genügt Schritt 3." : ""}</p>
      ${ok ? `<div><b>1. Ports, Volumes und Variablen notieren</b></div>${codeBlock(`docker inspect ${v.name}`)}
      <div><b>2. Neues Image laden</b></div>${codeBlock(`docker pull ${v.image}`)}
      <div><b>3. Alten Container entfernen</b><p class="pk-muted">Benannte Volumes bleiben erhalten. Daten, die nur im Container selbst liegen, gehen verloren.</p></div>${codeBlock(`docker stop ${v.name} && docker rm ${v.name}`)}
      <div><b>4. Mit denselben Optionen wie vorher neu starten</b></div>` : "<p>Optionen notieren (docker inspect), Image neu laden (docker pull), Container entfernen und mit denselben Optionen neu starten.</p>"}
      <p class="pk-muted">Mit Docker Compose statt <code>docker run</code> geht es künftig hier per Klick.</p></div>`,
    foot: `<button class="pk-btn" type="button" data-pk-close>Schließen</button>`,
  }));
}
const ctKey = (v) => (v.host_id || "") + "|" + (v.target || "");
// containerTable: rows of containers; checkboxes for Compose services (pick: Set of "host|target")
function containerTable(list, pick, withHost) {
  return tableWrap(`<th class="pa-pick"><span class="pk-sr">Auswahl</span></th>` + sortTh("Container") + (withHost ? sortTh("Client") : "") + sortTh("Image-Stand") + sortTh("Zustand") + sortTh("Image", "pk-col-1280") + sortTh("Compose", "pk-col-1440"), list.map((v) => {
    const key = ctKey(v), compose = v.project ? `${esc(v.project)} / ${esc(v.service)}` : '<span class="pk-muted" data-pk-tip="Mit docker run gestartet, PK95 Patch kann ihn nicht neu erstellen">docker run</span>';
    return `<tr><td class="pa-pick">${v.target ? `<input type="checkbox" data-ct="${esc(key)}"${pick.has(key) ? " checked" : ""} aria-label="${esc(v.name)} auswählen">` : ""}</td>
      <td class="pk-break--any"><b>${esc(v.name)}</b><small class="pk-mono pk-alt-1280">${esc(v.image)}</small></td>
      ${withHost ? `<td data-label="Client" class="pk-break--any">${hostLink(v.host_id, v.host, "containers")}</td>` : ""}
      <td data-label="Image-Stand" class="pk-break--any">${tipped(pill(...(CTSTATE[v.update] || [v.update, ""])), v.detail)}${line(ctVersions(v), "pa-full")}${ctManual(v) ? `<button class="pk-link" type="button" data-cthow="${esc(`${v.host_id || ""}|${v.name}`)}">Nur von Hand</button>` : ""}</td>
      <td data-label="Zustand">${pill(...(CTRUN[v.state] || [v.state, ""]))}</td>
      <td data-label="Image" class="pk-mono pk-break--any pk-col-1280">${esc(v.image)}</td>
      <td data-label="Compose" class="pk-break--any pk-col-1440">${compose}</td></tr>`;
  }).join(""));
}
// bindContainers: the checkboxes of a container table and the button that updates the chosen ones
function bindContainers(root, pick, btn, off, list, after) {
  qsa("[data-cthow]", root).forEach((b) => b.onclick = () => { const v = list().find((x) => `${x.host_id || ""}|${x.name}` === b.dataset.cthow); if (v) manualDialog(v); });
  if (!btn) return;
  const sync = () => { btn.disabled = !pick.size || off; btn.innerHTML = `${icon("download")} Auswahl aktualisieren${pick.size ? ` (${pick.size})` : ""}`; };
  qsa("[data-ct]", root).forEach((c) => c.onchange = () => { c.checked ? pick.add(c.dataset.ct) : pick.delete(c.dataset.ct); sync(); });
  btn.onclick = () => updateContainers(list().filter((v) => v.target && pick.has(ctKey(v))), (ok) => { ok.forEach((v) => pick.delete(ctKey(v))); sync(); return after(); });
  sync();
}
// updateContainers: one docker job per client for the picked containers; after gets those that were ordered
async function updateContainers(list, after) {
  const services = [...new Map(list.map((v) => [ctKey(v), v])).values()], n = services.length;
  if (!n || !(await confirmDialog({ title: `${n === 1 ? services[0].name : n + " Container"} aktualisieren?`, text: `Betroffen: ${esc(nameList(services.map((v) => `${v.target} auf ${v.host}${ctVersions(v) ? ` (${ctVersions(v)})` : ""}`)))}. Je Dienst wird das neue Image geladen (docker compose pull) und der Container neu erstellt (docker compose up -d). Der Dienst ist dabei kurz nicht erreichbar. Daten in Volumes bleiben erhalten.`, button: "Aktualisieren", tone: "" }))) return;
  const ok = [], failed = [];
  for (const [id, vs] of groupBy(services, (v) => v.host_id)) {
    try { await POST(`/api/hosts/${enc(id)}/docker`, { targets: vs.map((v) => v.target) }); ok.push(...vs); }
    catch (e) { if (e.demo) return; failed.push(`${vs[0].host}: ${e.message}`); }
  }
  if (failed.length) toast(`${ok.length ? "Nicht überall beauftragt. " : ""}${failed.join("; ")}`, "error");
  else toast("Aktualisierung beauftragt.");
  if (ok.length && after) await after(ok);
}

// ---------- web applications (WordPress, Nextcloud, Nextcloud AIO) ----------
const APPKIND = { __proto__: null, wordpress: "WordPress", nextcloud: "Nextcloud", aio: "Nextcloud AIO" };
// appTargetLabel: "wordpress:/var/www/x" → "WordPress /var/www/x"
const appTargetLabel = (t) => { const i = t.indexOf(":"); return i < 0 ? (APPKIND[t] || t) : `${APPKIND[t.slice(0, i)] || t.slice(0, i)} ${t.slice(i + 1)}`; };
// appWhat: what an update would bring ("Version 7.1.5, 3 Plugins, 1 Theme")
function appWhat(a) {
  const parts = [];
  if (a.new) parts.push(`Version ${a.new}`);
  if (a.plugins > 0) parts.push(a.kind === "nextcloud" ? plural(a.plugins, "App", "Apps") : plural(a.plugins, "Plugin", "Plugins"));
  if (a.themes > 0) parts.push(plural(a.themes, "Theme", "Themes"));
  if (a.images > 0) parts.push(plural(a.images, "Container-Image", "Container-Images"));
  return parts.join(", ");
}
const appState = (a) => a.blocked ? tipped(pill("Blockiert", "red"), a.blocked) : a.update ? pill("Update verfügbar", "yellow")
  : a.plugins < 0 && a.kind === "wordpress" ? tipped(pill("Kern aktuell", "green"), a.hint) : pill("Aktuell", "green");
// appTable: the applications of one client (withHost: of all clients, links instead of buttons)
function appTable(list, busy, withHost) {
  return tableWrap(sortTh("Anwendung") + (withHost ? sortTh("Client") : "") + sortTh("Zustand") + sortTh("Version") + th("Neu", "pk-col-800") + sortTh("Support", "pk-col-1280") + (withHost ? "" : `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`), list.map((a) => `<tr>
    <td class="pk-break--any"><b>${esc(a.label)}</b>${a.name ? ` ${esc(a.name.replace(/^https?:\/\//, ""))}` : ""}${a.path ? `<small class="pk-mono">${esc(a.path)}</small>` : ""}${a.blocked ? `<small class="pa-red">${esc(a.blocked)}</small>` : a.hint ? `<small>${esc(a.hint)}</small>` : ""}</td>
    ${withHost ? `<td data-label="Client" class="pk-break--any">${hostLink(a.host_id, a.host, "apps")}</td>` : ""}
    <td data-label="Zustand">${appState(a)}</td>
    <td data-label="Version" class="pk-mono pk-break--any">${esc(a.version || "—")}${a.new || a.plugins > 0 || a.themes > 0 || a.images > 0 ? `<small class="pk-alt-800">neu: ${esc(appWhat(a))}</small>` : ""}</td>
    <td data-label="Neu" class="pk-col-800 pk-break--any">${esc(appWhat(a)) || NONE}</td>
    <td data-label="Support" class="pk-col-1280">${eolPill(a.eol)}${eolSub(a.eol)}</td>
    ${withHost ? "" : `<td class="pk-table__act">${act(`data-appupd="${esc(a.target)}"${a.blocked || busy ? " disabled" : ""}`, "download", `${a.label} aktualisieren`)}</td>`}</tr>`).join(""));
}
// appDialog: update one application (scope; Nextcloud AIO: its backup first)
function appDialog(host, a, after) {
  const what = { wordpress: ["Nur WordPress selbst", "WordPress mit Plugins, Themes und Übersetzungen"], nextcloud: ["Nur den Nextcloud-Server", "Server und Nextcloud-Apps"] }[a.kind];
  const how = {
    wordpress: "Vorher sichert PK95 Patch die Datenbank (wp db export, die letzten drei unter /var/backups/pk95patch). Dann WP-CLI als Eigentümer der Dateien: core update, update-db, auf Wunsch Plugins, Themes und Übersetzungen. Danach wird geprüft, ob die Seite noch lädt.",
    nextcloud: "Der Nextcloud-Updater (updater.phar) sichert den Code selbst, aktualisiert und ruft occ upgrade auf, eine Hauptversion nach der anderen. Nextcloud ist dabei im Wartungsmodus. Danach wird geprüft, ob Nextcloud betriebsbereit ist.",
    aio: "Der Mastercontainer aktualisiert alle Nextcloud-AIO-Container (daily-backup.sh mit AUTOMATIC_UPDATES), bei Bedarf auch sich selbst. Nextcloud ist dabei einige Minuten nicht erreichbar. Danach wird geprüft, ob der Nextcloud-Container läuft.",
  }[a.kind];
  const fields = [];
  if (what) fields.push({ name: "action", label: "Umfang", type: "radio", value: a.plugins > 0 || a.themes > 0 ? "all" : "core", options: [["core", what[0], a.new ? `Version ${a.version} auf ${a.new}` : "Version bleibt, wenn es keine neue gibt"], ["all", what[1], appWhat(a) || "nichts Neues bekannt"]] });
  if (a.kind === "aio") fields.push({ name: "backup", label: "Vorher die AIO-Sicherung (Borg) erstellen", type: "checkbox", wide: true, value: !!a.backup, hint: a.backup ? "Container werden dafür gestoppt; das dauert je nach Datenmenge." : "In Nextcloud AIO ist keine Sicherung eingerichtet." });
  formDialog({ title: `${a.label} auf ${host.name} aktualisieren?`, text: `${a.name || a.path ? `<b class="pk-break--any">${esc(a.name || a.path)}</b><br>` : ""}${esc(how)}`, button: "Aktualisieren", fields,
    onMount: (d) => { const cb = qs('[name="backup"]', d); if (cb && !a.backup) cb.disabled = true; },
    submit: async (v) => {
      await POST(`/api/hosts/${enc(host.id)}/app`, { targets: [a.target], action: v.action || "core", backup: !!v.backup });
      toast(`Aktualisierung von ${a.label} beauftragt.`);
      if (after) await after();
    } });
}

PAGES["/containers"] = async (el, token) => {
  let show = new URLSearchParams(location.search).get("show") === "all" ? "all" : "upd", data = null;
  const pick = new Set();
  const draw = () => {
    const all = show === "all", list = (data.containers || []).filter((v) => all || v.update === "update"), apps = (data.apps || []).filter((a) => all || a.update);
    prunePick(pick, list.map(ctKey)); // only what is listed can be updated
    redraw(el, pageHead("Container", "Docker-Container und Web-Anwendungen aller Clients und ob es Neues gibt.", segments("data-show", "Anzeigen", [["upd", "Mit Neuem"], ["all", "Alle"]], show))
      + panel("Docker-Container", list.length ? containerTable(list, pick, true) : empty(all ? "Keine Container" : "Alle Images aktuell", all ? "Auf keinem Client meldet Docker Container." : "Kein Container hat ein neueres Image, oder es ist nicht prüfbar (privat, lokal gebaut). „Alle“ zeigt jeden Container.", "", "apps"),
        { flush: true, count: list.length, actions: list.length ? `<button class="pk-btn pk-btn--small" type="button" data-upd disabled></button>` : "", foot: list.length ? "<span>Compose-Dienste lassen sich hier aktualisieren (pull und neu erstellen).</span>" : "" })
      + panel("Web-Anwendungen", apps.length ? appTable(apps, true, true) : empty(all ? "Keine Anwendungen" : "Alle Anwendungen aktuell", all ? "Auf keinem Client ist WordPress oder Nextcloud gefunden worden." : "„Alle“ zeigt auch die aktuellen.", "", "globe"),
        { flush: true, count: apps.length, foot: apps.length ? "<span>WordPress, Nextcloud und Nextcloud AIO werden auf der Seite des Clients unter „Anwendungen“ aktualisiert.</span>" : "" }));
    qsa("[data-show]", el).forEach((b) => b.onclick = () => { show = b.dataset.show; setQuery("/containers", { show: show === "all" ? "all" : "" }); draw(); });
    bindContainers(el, pick, qs("[data-upd]", el), false, () => list, load);
  };
  const load = async () => { const r = await GET("/api/containers"); if (token !== pageToken) return; data = r; draw(); };
  el.innerHTML = pageHead("Container") + loadingPanel();
  await load();
  every(30000, token, load);
};

// ---------- important software ----------
// support of an installation: eol, soon, ok, none (not known), the worst first
const swSup = (e) => !e.eol || !e.eol.state ? "none" : e.eol.state === "eol" ? "eol" : e.eol.state === "soon" ? "soon" : "ok";
const SWSUP = { __proto__: null, eol: [4, "Ohne Support", "red"], soon: [3, "Support endet bald", "yellow"], ok: [2, "Unterstützt", "green"], none: [1, "Unbekannt", ""] };
const swFix = (e) => int((e.fix_counts || {}).critical) + int((e.fix_counts || {}).high);
const swProblem = (e) => ["eol", "soon"].includes(swSup(e)) || swFix(e) > 0 || !!e.security;
const swVersion = (e) => e.upstream || e.version || "";
const byVersion = (a, b) => String(b).localeCompare(String(a), "de", { numeric: true });
// swOrigin: where the package comes from, the distribution or a third-party source
const swOrigin = (e) => !(e.packages || []).length || /^(Microsoft )?Windows/.test(e.host_os || "") || e.category === "Virtualisierung" ? "" : e.vendor ? "aus Fremdquelle" : `aus ${(e.host_os || "").replace(/ (GNU\/Linux )?\d.*$/, "") || "der Distribution"}`;
const swPkgs = (e) => { const p = e.packages || []; return p.slice(0, 2).join(", ") + (p.length > 2 ? ` und ${p.length - 2} weitere` : ""); };
// order of the categories in the index of programs, others follow by name
const SWCAT = ["Web-Anwendung", "Webserver", "Sprache", "Datenbank", "Sicherheit", "System", "Container", "Virtualisierung", "Mail", "Netzwerk", "Browser", "Werkzeug"];
// swVersions: the versions of one program, clients per version and support state (the same version may be
// supported through the distribution on one client and out of support on another)
const swVersions = (es) => groupBy(es, (e) => e.cycle + "\t" + swSup(e)).map(([, l]) => ({ cycle: l[0].cycle, n: l.length, sup: swSup(l[0]), until: (l.find((e) => e.eol && e.eol.eol) || { eol: {} }).eol.eol }))
  .sort((a, b) => byVersion(a.cycle, b.cycle) || SWSUP[b.sup][0] - SWSUP[a.sup][0]);
const swText = (v) => `${plural(v.n, "Client", "Clients")}, ${{ eol: "ohne Support", soon: "Support endet bald", ok: "unterstützt", none: "Support unbekannt" }[v.sup]}${v.until ? ` ${v.sup === "eol" ? "seit" : "bis"} ${fmtDate(v.until)}` : ""}`;
// versionBar: the versions as one bar, the width is the clients and the colour the support
const versionBar = (vers, large) => `<span class="pk-versions${large ? " pk-versions--large" : ""}" role="img" aria-label="${esc(vers.map((v) => `${v.cycle}: ${swText(v)}`).join("; "))}">${vers.map((v) => `<span class="${SWSUP[v.sup][2]}" style="--pk-n: ${v.n}" data-pk-tip="${esc(`${v.cycle}: ${swText(v)}`)}">${large ? esc(v.cycle) : ""}</span>`).join("")}</span>`;
const SWFILTERS = [["", "Alle"], ["problems", "Handlungsbedarf"], ["eol", "Support-Ende"]];

PAGES["/software"] = async (el, token) => {
  const qp = new URLSearchParams(location.search);
  let filter = qp.get("filter") === "eol" ? "eol" : ["vulns", "problems"].includes(qp.get("filter")) ? "problems" : "", sw = qp.get("sw") || "", q = qp.get("q") || "";
  let data = await GET("/api/software");
  if (token !== pageToken) return;
  const match = (e) => !filter || (filter === "eol" ? ["eol", "soon"].includes(swSup(e)) : swProblem(e));
  el.innerHTML = `<div class="pk-stack" data-top></div>` + panel("Installationen", `<div data-list></div>`, { flush: true, foot: "<span data-count></span>",
    actions: `<div class="pk-filters">${segments("data-sf", "Filter", SWFILTERS, filter)}${selectBox("data-sw", "Programm", [["", "Alle Programme"]], "")}${searchBox("data-q", q, "Client, Version oder Paket …")}</div>` })
    + `<details class="pk-more"><summary>${icon("chevron-down")} Wie wird der Support bewertet?</summary><p>Stammt ein Paket aus dem Archiv der Distribution, kommen die Sicherheitsfixes von der Distribution. Es gilt als unterstützt, solange die Distributionsversion Support hat, auch wenn der Upstream-Support schon endete („Über Distribution“). Bei Paketen aus Fremdquellen (z. B. deb.sury.org, nginx.org, MySQL-Repository) zählt das Upstream-Support-Ende laut endoflife.date.</p></details>`;
  // index: one card per program, grouped by category; a click shows its versions and only its installations
  const card = (id, es) => {
    const vers = swVersions(es), cycles = [...new Set(vers.map((v) => v.cycle))], bad = es.filter(swProblem).length;
    const t = es.some((e) => swSup(e) === "eol" || swFix(e) > 0) ? "red" : bad || es.some((e) => e.upgrade || (e.kept || []).length) ? "yellow" : "green";
    return `<li><button type="button" class="pk-index__card pk-index__card--${t}${es.some(match) ? "" : " pk-index__card--dim"}" data-prog="${esc(id)}" aria-pressed="${sw === id}"><b>${esc(es[0].name)}</b><span class="pk-count${bad ? (t === "yellow" ? " pk-count--yellow" : "") : " pk-count--plain"}">${bad || es.length}<span class="pk-sr"> ${bad ? "mit Handlungsbedarf" : es.length === 1 ? "Installation" : "Installationen"}</span></span><small>${esc(cycles.length > 1 ? `${cycles[cycles.length - 1]} – ${cycles[0]}` : cycles[0] || "")}</small>${versionBar(vers)}</button></li>`;
  };
  const index = (progs) => `<nav class="pk-index" aria-label="Programme">${groupBy(progs, ([, es]) => es[0].category).sort(([a], [b]) => (SWCAT.indexOf(a) + 1 || 99) - (SWCAT.indexOf(b) + 1 || 99) || a.localeCompare(b, "de"))
    .map(([cat, list]) => `<ul aria-label="${esc(cat)}">${list.map(([id, es]) => card(id, es)).join("")}</ul>`).join("")}</nav>`;
  // details of the chosen program
  const details = (es) => {
    const n = (fn) => es.filter(fn).length, vers = swVersions(es);
    const facts = [[n((e) => swSup(e) === "eol"), "ohne Support", "red"], [n((e) => swFix(e) > 0), "mit behebbaren hohen Lücken", "red"], [n((e) => swSup(e) === "soon"), "mit bald endendem Support", "yellow"],
      [n((e) => e.upgrade), "mit Update", "yellow"], [n((e) => !e.upgrade && (e.kept || []).length), "mit zurückgehaltenem Update", "yellow"]].filter(([x]) => x).map(([x, text, t]) => pill(`${x} ${text}`, t)).join("");
    return panel(es[0].name, `<div class="pk-stack">${facts ? `<div class="pa-badges">${facts}</div>` : ""}${versionBar(vers, true)}
      <ul class="pk-legend">${vers.map((v) => `<li style="--pk-series: var(--pk-${SWSUP[v.sup][2] || "faint"})"><span><b>${esc(v.cycle)}</b> ${esc(swText(v))}</span></li>`).join("")}</ul></div>`,
      { actions: `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-prog="">${icon("x")} Alle Programme</button>` });
  };
  const row = (e) => {
    const tab = e.path || e.id === "aio" ? "apps" : "software";
    return `<tr data-href="${esc(hostHref(e.host_id, tab))}"><td class="pk-break--any"><span class="pk-clamp pk-clamp--1 pa-full" data-pk-tip="${esc(e.host)}">${hostLink(e.host_id, e.host, tab)}</span>${line([osShort({ os: e.host_os }), e.path].filter(Boolean).join(" · "), "pa-full")}</td>
      ${sw ? "" : `<td data-label="Programm" class="pk-break--any"><a class="pk-clamp pa-full" href="/software?sw=${enc(e.id)}" data-go data-pk-tip="${esc(e.name)}">${esc(e.name)}</a></td>`}
      <td data-label="Version" class="pk-mono pk-break--any" data-pk-tip="Paket: ${esc(e.version)}${(e.packages || []).length ? ` (${esc(e.packages.join(", "))})` : ""}"><span class="pk-clamp pk-clamp--1 pa-full">${esc(swVersion(e))}</span>${sw ? line([swPkgs(e), swOrigin(e)].filter(Boolean).join(" · "), "pa-full") : ""}</td>
      <td data-label="Update" class="pk-break--any" data-value="${e.security ? 0 : e.upgrade ? 1 : (e.kept || []).length ? 2 : 3}">${swUpdate(e, e.kept, e.holds)}</td>
      <td data-label="Support" data-value="${9 - SWSUP[swSup(e)][0]}">${eolPill(e.eol)}${eolSub(e.eol)}</td>
      <td data-label="Lücken" class="pk-col-1280" data-value="${vulnSort(swVulns(e))}">${swVulnCell(e, e.assessed)}</td></tr>`;
  };
  const draw = () => {
    const all = data.entries || [], find = q.trim().toLowerCase();
    if (sw && !all.some((e) => e.id === sw)) sw = "";
    const progs = groupBy(all, (e) => e.id).sort(([, a], [, b]) => a[0].name.localeCompare(b[0].name, "de")), cur = sw ? all.filter((e) => e.id === sw) : null;
    redraw(qs("[data-top]", el), pageHead("Wichtige Pakete", "PHP, Datenbanken, Webserver, OpenSSL, OpenSSH, Kernel und mehr mit Version, Support-Ende und bekannten Lücken.",
      `<button class="pk-btn pk-btn--plain" type="button" data-refresh>${icon("refresh")} Jetzt abgleichen</button>`)
      + (data.online ? "" : callout("yellow", "Abgleich ausgeschaltet", 'Sicherheitslücken und Support-Daten werden nicht abgefragt. Einschalten unter <a href="/settings" data-go>Einstellungen</a>.'))
      + (all.length ? index(progs) : "") + (cur ? details(cur) : ""));
    qsa("[data-prog]", el).forEach((b) => b.onclick = () => { const was = sw; sw = b.dataset.prog === sw ? "" : b.dataset.prog; draw(); const x = qsa(".pk-index [data-prog]", el).find((c) => c.dataset.prog === (sw || was)); if (x) x.focus({ preventScroll: true }); });
    qs("[data-refresh]", el).onclick = (e) => run(e.currentTarget, async () => { await POST("/api/risk/refresh"); await new Promise((r) => setTimeout(r, 2500)); await load(); }, "Abgleich gestartet, Ergebnisse erscheinen nach und nach.");
    setOptions(qs("[data-sw]", el), [["", "Alle Programme"], ...progs.map(([id, es]) => [id, es[0].name])], sw);
    pressed(el, "data-sf", filter);
    setQuery("/software", { sw, filter, q: q.trim() });
    const base = all.filter((e) => !sw || e.id === sw), list = base.filter((e) => match(e) && (!find || [e.name, e.host, e.upstream, e.version, e.cycle, ...(e.packages || [])].join(" ").toLowerCase().includes(find)))
      .sort((a, b) => a.name.localeCompare(b.name, "de") || byVersion(swVersion(a), swVersion(b)) || a.host.localeCompare(b.host, "de", { numeric: true }));
    redraw(qs("[data-list]", el), !all.length ? empty("Noch nichts erkannt", "Sobald Clients geprüft sind, erscheinen hier PHP, MySQL, Nginx, Apache und mehr mit Version, Support-Ende und Sicherheitslücken.", "", "box")
      : !list.length ? (find ? empty("Keine Treffer", "Such nach etwas anderem oder ändere den Filter.", "", "search") : empty("Nichts zu tun", "Für diese Auswahl gibt es keinen Handlungsbedarf.", "", "check"))
        : tableWrap(sortTh("Client") + (sw ? "" : sortTh("Programm")) + sortTh("Version") + sortTh("Update") + sortTh("Support") + sortTh("Lücken", "pk-col-1280"), list.map(row).join(""), "pk-table--even pa-soft"));
    qs("[data-count]", el).textContent = `${list.length === base.length ? "" : `${list.length} von `}${plural(base.length, "Installation", "Installationen")}`;
  };
  const load = async () => { const r = await GET("/api/software"); if (token !== pageToken) return; data = r; draw(); };
  qsa("[data-sf]", el).forEach((b) => b.onclick = () => { filter = b.dataset.sf; draw(); });
  qs("[data-sw]", el).onchange = (e) => { sw = e.target.value; draw(); };
  qs("[data-q]", el).oninput = (e) => { q = e.target.value; draw(); };
  draw();
  every(60000, token, load);
};

// ---------- vulnerabilities ----------
// fixedCell: the fixed version is per distribution; with several, the hint lists them per client.
function fixedCell(v) {
  const hs = v.hosts || [], fixes = [...new Set(hs.map((h) => h.fixed).filter(Boolean))], open = hs.filter((h) => !h.fixed).length;
  if (!fixes.length) return hs.some((h) => h.unoffered) ? '<span class="pk-muted" data-pk-tip="Das Paket stammt aus einem früheren System und steckt in keiner Paketquelle mehr.">Altpaket, kein Update</span>' : '<span class="pk-muted">noch kein Fix</span>';
  const ready = hs.filter((h) => h.fixed && h.upgrade).length;
  const sub = line([ready ? `${ready} von ${hs.length} bereit` : "", open ? `${open} ohne Fix` : ""].filter(Boolean).join(", "), "pa-full");
  return (fixes.length === 1 ? `<span class="pk-mono pk-clamp pk-clamp--1 pa-full" data-pk-tip="${esc(fixes[0])}">${esc(fixes[0])}</span>` : tipped("je nach System", hs.map((h) => `${h.host}: ${h.fixed || "noch kein Fix"}`).join("\n"))) + sub;
}
const VULN_ROWS = 500, VULN_HOSTS = 3;

PAGES["/vulns"] = async (el, token) => {
  let sev = lsGet("pk95patch-vsev") || "high", fix = lsGet("pk95patch-vfix") !== "0" ? "1" : "0", q = new URLSearchParams(location.search).get("q") || "";
  const open = new Set(); // vulnerabilities whose clients are all shown
  let data = await GET("/api/vulns");
  if (!state.ov) await loadOverview().catch(() => {}); // tells which clients the lookup does not cover
  if (token !== pageToken) return;
  el.innerHTML = pageHead("Sicherheitslücken", "Bekannte Schwachstellen (CVE) in den wichtigen Paketen aller Clients, schlimmste zuerst.", `<button class="pk-btn pk-btn--plain" type="button" data-refresh>${icon("refresh")} Jetzt abgleichen</button>`)
    + `<div class="pk-stack" data-stats></div>` + panel("Lücken", `<div data-list></div>`, { flush: true, foot: "<span data-count></span>",
      actions: `<div class="pk-filters">${segments("data-sev", "Schwere", [["critical", "Kritisch"], ["high", "Kritisch und hoch"], ["all", "Alle"]], sev)}${selectBox("data-fix", "Fix", [["1", "Per Update behebbar"], ["0", "Auch ohne Fix"]], fix)}${searchBox("data-q", q, "CVE, Software oder Client …")}</div>` });
  const chip = (h) => `<a href="${esc(hostHref(h.host_id, "vulns"))}" data-go data-pk-tip="${esc(`${h.package} ${h.version}${h.fixed ? `, behoben in ${h.fixed}` : ""}${h.upgrade ? ", Update bereit" : ""}`)}">${esc(h.host)}</a>`;
  const draw = () => {
    const all = data.vulns || [], find = q.trim().toLowerCase(), n = (s) => all.filter((v) => v.severity === s && v.fixed).length, noFix = all.filter((v) => !v.fixed && SRANK[v.severity] >= 4).length;
    const un = data.online ? ((state.ov || {}).hosts || []).filter(unassessed).map((h) => h.name) : [];
    const list = all.filter((v) => (sev === "all" || SRANK[v.severity] >= (sev === "critical" ? 5 : 4)) && (fix === "0" || v.fixed)
      && (!find || [v.id, v.summary, v.software, ...(v.hosts || []).map((h) => h.host)].join(" ").toLowerCase().includes(find)));
    qs("[data-stats]", el).innerHTML = (data.online ? "" : callout("yellow", "Abgleich ausgeschaltet", 'Sicherheitslücken werden nicht abgefragt. Einschalten unter <a href="/settings" data-go>Einstellungen</a>.'))
      + (un.length ? callout("yellow", `${plural(un.length, "Client", "Clients")} nicht vollständig abgeglichen`, `Hier können Lücken fehlen: ${esc(nameList(un))}.`) : "")
      + `<div class="pk-grid pa-tiles">${tile("warn", n("critical") ? "red" : "green", n("critical"), "kritische, per Update behebbar")}${tile("warn", n("high") ? "red" : "green", n("high"), "hohe, per Update behebbar")}
        ${tile("shield", "", n("medium") + n("low") + n("unknown"), `mittlere, niedrige und unbewertete, behebbar`)}${tile("clock", "", noFix, "kritische und hohe ohne Fix der Distribution")}</div>`;
    pressed(el, "data-sev", sev);
    redraw(qs("[data-list]", el), !all.length ? empty(!data.online ? "Abgleich ausgeschaltet" : un.length ? "Noch keine Lücken bekannt" : "Keine bekannten Lücken", data.online ? "Für die wichtigen Pakete auf deinen Clients sind keine Sicherheitslücken bekannt, oder der Abgleich läuft noch." : "Nach dem Einschalten erscheinen hier die Lücken aller Clients.", "", "shield")
      : !list.length ? empty("Keine Treffer", "Such nach etwas anderem oder ändere den Filter.", "", "search")
        : tableWrap(sortTh("Lücke") + sortTh("Schwere") + sortTh("Software") + sortTh("Betroffene Clients") + th("Behoben in", "pk-col-800"), list.slice(0, VULN_ROWS).map((v) => {
          const hs = v.hosts || [], more = !open.has(v.id) && hs.length > VULN_HOSTS + 1;
          return `<tr><td class="pk-break--any">${extLink(v.url, v.id)}${line(v.summary, "pa-full")}</td>
            <td data-label="Schwere" data-value="${9 - (SRANK[v.severity] || 0) - (Number(v.score) || 0) / 100}">${sevPill(v.severity, v.score)}</td>
            <td data-label="Software"><span class="pk-clamp pa-full" data-pk-tip="${esc(v.software)}">${esc(v.software)}</span></td>
            <td data-label="Clients" class="pk-break--any" data-value="${9999 - hs.length}">${(more ? hs.slice(0, VULN_HOSTS) : hs).map(chip).join(", ")}${more ? ` <button class="pk-link" type="button" data-more="${esc(v.id)}">und ${hs.length - VULN_HOSTS} weitere</button>` : ""}</td>
            <td data-label="Behoben in" class="pk-break--any pk-col-800">${fixedCell(v)}</td></tr>`;
        }).join(""), "pk-table--even pa-vulns"));
    qsa("[data-more]", el).forEach((b) => b.onclick = () => { open.add(b.dataset.more); draw(); });
    qs("[data-count]", el).textContent = `${list.length > VULN_ROWS ? `Die ersten ${VULN_ROWS} von ${list.length}` : plural(list.length, "Lücke", "Lücken")}. Quelle: OSV.dev (Debian Security Tracker, Ubuntu CVE Tracker, Rocky- und Alma-Advisories), Schwere nach CVSS v3, sonst v4.`;
  };
  const load = async () => { const r = await GET("/api/vulns"); if (token !== pageToken) return; data = r; draw(); };
  qsa("[data-sev]", el).forEach((b) => b.onclick = () => { sev = b.dataset.sev; lsSet("pk95patch-vsev", sev); draw(); });
  qs("[data-fix]", el).onchange = (e) => { fix = e.target.value; lsSet("pk95patch-vfix", fix); draw(); };
  qs("[data-q]", el).oninput = (e) => { q = e.target.value; draw(); };
  qs("[data-refresh]", el).onclick = (e) => run(e.currentTarget, async () => { await POST("/api/risk/refresh"); await new Promise((r) => setTimeout(r, 2500)); await load(); }, "Abgleich gestartet.");
  draw();
  every(60000, token, load);
};

// ---------- package search ----------
PAGES["/packages"] = async (el, token) => {
  let q = new URLSearchParams(location.search).get("q") || "", timer = null, seq = 0;
  el.innerHTML = pageHead("Paketsuche", "Welche Clients haben ein bestimmtes Paket installiert und in welcher Version? Zum Beispiel xz-utils, log4j, openssl oder php.")
    + panel("Installierte Pakete", `<div data-list></div>`, { flush: true, foot: "<span data-count></span>", actions: `<div class="pk-filters">${searchBox("data-q", q, "Paketname …")}</div>` });
  const box = qs("[data-list]", el), count = qs("[data-count]", el), inp = qs("[data-q]", el);
  const search = async () => {
    const mine = ++seq;
    if (q.length < 2) { count.textContent = ""; box.innerHTML = empty("Paket suchen", "Gib mindestens zwei Zeichen ein.", "", "search"); return; }
    let r;
    try { r = await GET(`/api/packages?q=${enc(q)}`); } catch (e) { if (mine === seq) toastErr(e); return; }
    if (token !== pageToken || mine !== seq) return; // a newer search is on its way
    const hits = r.hits || [];
    count.textContent = hits.length ? `${plural(hits.length, "Treffer", "Treffer")} auf ${plural(new Set(hits.map((h) => h.host_id)).size, "Client", "Clients")}${r.more ? ". Nur die ersten 500, Suche eingrenzen." : ""}` : "";
    redraw(box, !hits.length ? empty("Nicht gefunden", `Kein installiertes Paket enthält „${esc(q)}“.`, "", "search")
      : tableWrap(sortTh("Paket") + sortTh("Client") + th("Version") + sortTh("Update"), hits.map((h) => `<tr data-href="${esc(hostHref(h.host_id, "packages"))}"><td class="pk-mono pk-break--any"><b>${esc(h.name)}</b></td><td data-label="Client" class="pk-break--any">${hostLink(h.host_id, h.host)}</td>
        <td data-label="Version" class="pk-mono pk-break--any">${esc(h.version)}</td><td data-label="Update" class="pk-break--any" data-value="${h.upgrade ? (h.security ? 0 : 1) : 2}">${h.upgrade ? `${pill(h.security ? "Sicherheit" : "Update verfügbar", "yellow")}<small class="pk-mono">${esc(h.upgrade)}</small>` : NONE}</td></tr>`).join("")));
  };
  inp.oninput = () => {
    q = inp.value.trim(); clearTimeout(timer);
    timer = setTimeout(() => { if (token !== pageToken) return; setQuery("/packages", { q }); search(); }, 250);
  };
  inp.focus(); inp.setSelectionRange(q.length, q.length);
  await search();
};
