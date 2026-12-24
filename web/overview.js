// The overview: what needs attention first, then the key figures, then what is open, planned and done.
"use strict";

const DASH_ROWS = 6; // jobs and events shown before "Alle …"
const OPEN_ROWS = 15; // clients in "Offene Punkte"
// updClass: what a client has to install ("" = not checked yet). Containers and web applications count too.
const updClass = (h) => h.security ? "security" : h.updates || h.docker_updates || h.app_updates ? "updates" : h.scanned ? "ok" : "";
// last_error: the last check failed, whatever the state says; open security updates outrank it there
const isDown = (h) => h.state === "error" || h.state === "offline" || !!h.last_error;
const unassessed = (h) => !h.disabled && !!h.scanned && (!h.assessed || !!h.incomplete); // its vulnerabilities are not (all) known
// what is open on a client, by urgency; it gets the badge of the first one that fits
const OPEN = [
  [isDown, (h) => (h.state === "offline" ? ["Offline", "red"] : ["Fehler", "red"])],
  [(h) => h.security > 0, () => ["Sicherheitsupdates", "yellow"]],
  [(h) => h.eol === "eol", () => ["Ohne Support", "red"]],
  [(h) => int(h.vulns.critical) > 0, () => ["Kritische Lücken", "red"]],
  [(h) => h.reboot, () => ["Neustart nötig", "yellow"]],
  [(h) => updClass(h) === "updates", () => ["Updates offen", "yellow"]],
];
const openRank = (h) => OPEN.findIndex(([fits]) => fits(h));
const OPEN_FILTERS = [["", "Alle"], ["down", "Fehler"], ["security", "Sicherheit"], ["updates", "Updates"]];
const openMatch = { "": () => true, down: isDown, security: (h) => updClass(h) === "security", updates: (h) => updClass(h) === "updates" };

// openReasons lists what is open on a client, the most important first.
function openReasons(h) {
  const r = [], crit = int(h.vulns.critical);
  if (h.state === "offline") r.push(`kein Kontakt ${fmtSince(h.last_seen)}`.trim());
  else if (isDown(h)) r.push("Prüfung fehlgeschlagen");
  if (h.security) r.push(plural(h.security, "Sicherheitsupdate", "Sicherheitsupdates"));
  if ((h.eol_items || []).length) r.push(`ohne Support: ${h.eol_items.join(", ")}`);
  if (crit) r.push(plural(crit, "kritische Lücke", "kritische Lücken"));
  if (h.rebooting) r.push("Neustart läuft");
  else if (h.reboot) r.push("Neustart erforderlich");
  if (h.updates > h.security) r.push(h.security ? plural(h.updates - h.security, "weiteres Update", "weitere Updates") : plural(h.updates, "Update", "Updates"));
  if (h.docker_updates) r.push(`${h.docker_updates} Container mit neuem Image`);
  if (h.app_updates) r.push(`${plural(h.app_updates, "Anwendung", "Anwendungen")} mit Update`);
  if (!h.reboot && h.restart) r.push(`${plural(h.restart, "Dienst", "Dienste")} neu starten`);
  if ((h.soon_items || []).length) r.push(`Support endet bald: ${h.soon_items.join(", ")}`);
  return r.map((x) => x[0].toUpperCase() + x.slice(1));
}

// openNotice: the worst thing on top, with the names and the button that leads to the fix.
function openNotice(on) {
  const names = (l) => l.map((h) => `<a href="${esc(hostHref(h.id))}" data-go>${esc(h.name)}</a>`);
  const some = (l) => { const n = names(l); return n.length <= 7 ? n.join(", ") : `${n.slice(0, 6).join(", ")} und ${n.length - 6} weitere`; };
  const down = on.filter(isDown), sec = on.filter((h) => h.security > 0), eol = on.filter((h) => h.eol === "eol"), crit = on.filter((h) => int(h.vulns.critical) > 0);
  const boot = on.filter((h) => h.reboot && !h.rebooting), upd = on.filter((h) => updClass(h) === "updates");
  const lines = [], line = (l, text) => { if (l.length) lines.push(`${text}: ${some(l)}`); };
  line(down, "Nicht erreichbar oder Prüfung fehlgeschlagen");
  line(sec, "Sicherheitsupdates offen");
  line(crit.filter((h) => !h.security), "Kritische Lücken");
  line(eol, "Betriebssystem oder Software ohne Support");
  if (!lines.length) line(boot, "Neustart nötig, damit Updates wirken");
  const btn = (href, label) => `<a class="pk-btn pk-btn--plain" href="${href}" data-go>${label}</a>`;
  if (!lines.length) {
    if (upd.length) return callout("yellow", `${plural(upd.length, "Client", "Clients")} mit Updates`, "Sicherheitsupdates sind keine dabei.", btn("/hosts?filter=updates", "Updates ansehen"));
    return on.some((h) => h.scanned) ? callout("green", "Alles aktuell", "Kein Client hat offene Updates, keiner braucht einen Neustart.") : callout("", "Die erste Prüfung läuft oder wartet noch", "Danach steht hier, was zu tun ist.");
  }
  const bad = new Set([...down, ...sec, ...crit, ...eol]);
  return callout(down.length || crit.length || eol.length ? "red" : "yellow", bad.size ? (bad.size === 1 ? "1 Client braucht Aufmerksamkeit" : `${bad.size} Clients brauchen Aufmerksamkeit`) : `${plural(boot.length, "Client wartet", "Clients warten")} auf einen Neustart`, bullets(lines),
    !bad.size ? btn("/hosts?filter=reboot", "Clients ansehen") : sec.length ? btn("/hosts?filter=security", "Sicherheitsupdates ansehen") : btn("/hosts?filter=todo", "Clients ansehen"));
}

// openTiles: the key figures, each a link to its page.
function openTiles(o, on) {
  const t = o.totals || {}, v = t.vulns || {}, up = o.upcoming || [], n = (fn) => on.filter(fn).length;
  const crit = int(v.critical), high = int(v.high), noFix = int(v.open_critical) + int(v.open_high), un = n(unassessed);
  const eol = n((h) => h.eol === "eol"), soon = n((h) => h.eol === "soon"), boot = n((h) => h.reboot), down = n(isDown), sec = n((h) => h.security > 0), upd = n((h) => updClass(h) === "updates");
  const next = up.filter((u) => u.start === up[0].start), pk = next.reduce((a, u) => a + int(u.packages), 0), fresh = n((h) => h.state === "new");
  const notChecked = un ? `, ${plural(un, "Client", "Clients")} nicht abgeglichen` : "";
  return `<nav class="pk-grid pa-tiles" aria-label="Kennzahlen">
    ${tile("server", down ? "red" : "green", `${on.length - down - fresh} von ${on.length}`, "Clients erreichbar", down ? "/hosts?filter=error" : "/hosts")}
    ${tile("shield", sec ? "yellow" : "green", sec, int(t.sec_pkgs) ? `mit Sicherheitsupdates, ${plural(int(t.sec_pkgs), "Paket", "Pakete")}` : "mit Sicherheitsupdates", "/hosts?filter=security")}
    ${tile("download", upd ? "yellow" : "green", upd, "mit anderen Updates", "/hosts?filter=updates")}
    ${tile("check", "green", n((h) => updClass(h) === "ok"), "aktuell", "/hosts?filter=ok")}
    ${tile("warn", crit || high ? "red" : un ? "" : "green", crit + high, crit + high ? `${[crit ? `${crit} kritische` : "", high ? `${high} hohe` : ""].filter(Boolean).join(", ")} Lücken behebbar${notChecked}` : `Lücken behebbar${notChecked || (noFix ? `, ${noFix} ohne Fix` : "")}`, "/vulns")}
    ${tile("power", boot ? "yellow" : "", boot, boot === 1 ? "wartet auf einen Neustart" : "warten auf einen Neustart", "/hosts?filter=reboot")}
    ${tile("clock", eol ? "red" : soon ? "yellow" : "", eol || soon, eol ? `ohne Support${soon ? `, bei ${soon} endet er bald` : ""}` : soon ? "Support endet bald" : "ohne Support", "/hosts?filter=eol")}
    ${tile("calendar", "", up.length ? fmtNext(up[0].start) : "Nichts geplant", up.length ? `nächste Installation: ${plural(pk, "Paket", "Pakete")} auf ${plural(next.length, "Client", "Clients")}` : int(t.auto) ? "keine Installation fällig" : "alle auf „Nur melden“", "/calendar")}</nav>`;
}

PAGES["/"] = async (el, token) => {
  let only = "", evFilter = lsGet("pk95patch-dash-ev") === "warn" ? "warn" : "all";
  const load = async (fresh) => {
    if (fresh || !state.ov || Date.now() - state.ovAt > 5000) await loadOverview();
    if (token === pageToken) draw();
  };
  const openLine = (h) => {
    const [first = "", ...rest] = openReasons(h), info = [h.last_error, ...rest].filter(Boolean).join(" · ");
    const when = h.job ? pill(`${KIND[h.job.kind] || h.job.kind} ${h.job.state === "running" ? "läuft" : "wartet"}`, h.job.state === "running" ? "blue" : "", h.job.state === "running")
      : h.state === "offline" ? "wenn erreichbar" : h.frozen ? `Sperrzeit bis ${esc(h.frozen)}` : h.next_window ? `<span class="pk-nowrap">${esc(fmtNext(h.next_window))}</span>` : "von Hand";
    const btn = h.job || h.state === "offline" ? "" : h.security && !isDown(h) ? act(`data-sec="${esc(h.id)}"`, "download", `Sicherheitsupdates auf ${h.name} installieren`)
      : isDown(h) ? act(`data-scan="${esc(h.id)}"`, "refresh", `${h.name} erneut prüfen`) : "";
    return `<tr data-href="${esc(hostHref(h.id))}"><td class="pk-break--any">${hostLink(h.id, h.name)}<small>${esc(osShort(h))}</small></td>
      <td data-label="Zustand" data-value="${openRank(h)}">${pill(...OPEN[openRank(h)][1](h))}</td>
      <td data-label="Offen" class="pk-break--any">${esc(first)}${info ? `<small class="pa-clamp">${esc(info)}</small>` : ""}</td>
      <td data-label="Nächster Lauf" data-value="${h.next_window ? int(h.next_window) : 9e9}" class="pk-col-800"><span data-pk-tip="Richtlinie ${esc(h.group_name)}: ${esc(MODES[h.group_mode] || MODES.off)}">${when}</span></td>
      <td class="pk-table__act">${btn}</td></tr>`;
  };
  const byUrgency = (a, b) => openRank(a) - openRank(b) || int(b.security) - int(a.security) || int(b.vulns.critical) - int(a.vulns.critical) || int(b.updates) - int(a.updates) || byName(a, b);
  const view = (o) => {
    const hosts = o.hosts || [], on = hosts.filter((h) => !h.disabled), t = o.totals || {};
    if (!hosts.length) return pageHead("Übersicht", "Noch keine Clients", `<button class="pk-btn" type="button" data-add>${icon("plus")} Client hinzufügen</button>`)
      + empty("Noch keine Clients", "Melde deine Clients (Linux und Windows) mit dem Agent an oder trage sie mit SSH-Zugang ein. Unterstützt werden Debian, Ubuntu, Proxmox VE, Windows und RHEL-artige Systeme wie Rocky, AlmaLinux und Fedora.",
        `<div class="pk-actions"><a class="pk-btn" href="/agents" data-go>${icon("download")} Agent installieren</a><button class="pk-btn pk-btn--plain" type="button" data-add>${icon("plus")} Per SSH hinzufügen</button></div>`, "server")
      + panel("So geht’s los", `<ol class="pa-steps">
          <li><b>Clients anmelden</b> Unter <a href="/agents" data-go>Agents & SSH</a> den Befehl kopieren und auf dem Client als root ausführen. Oder per SSH mit dem Schlüssel von PK95 Patch.</li>
          <li><b>Prüfen</b> PK95 Patch liest installierte Pakete und verfügbare Updates, erkennt PHP, MySQL, Nginx, Apache & Co. und gleicht sie mit bekannten Sicherheitslücken und Support-Enden ab.</li>
          <li><b>Automatisch installieren</b> Unter <a href="/policies" data-go>Update-Richtlinien</a> festlegen, wann welche Clients Sicherheits- oder alle Updates bekommen und ob sie danach neu starten dürfen.</li></ol>`);
    const open = on.filter((h) => openRank(h) >= 0), shown = open.filter(openMatch[only]).sort(byUrgency);
    const wait = hosts.filter((h) => !h.disabled && h.state === "new").length, off = hosts.length - on.length;
    const sub = [`<span data-pk-tip="${esc(fmtTime(t.last_scan, true))}">Zuletzt geprüft ${esc(fmtAgo(t.last_scan))}</span>`, wait ? `${plural(wait, "Client", "Clients")} noch nicht geprüft` : "", off ? `${plural(off, "Client", "Clients")} deaktiviert` : ""].filter(Boolean).join(" · ");
    // planned: one line per maintenance window and policy
    const wins = groupBy(o.upcoming || [], (u) => `${u.start}|${u.group}`);
    const jobs = [...(o.running || []), ...(o.recent || [])].slice(0, DASH_ROWS);
    const idOf = new Map(hosts.map((h) => [h.name, h.id])), all = o.events || [], evs = all.filter((ev) => evFilter === "all" || ev.severity !== "info");
    return pageHead("Übersicht", sub, `<button class="pk-btn pk-btn--plain" type="button" data-scanall>${icon("refresh")} Alle prüfen</button><button class="pk-btn" type="button" data-add>${icon("plus")} Client hinzufügen</button>`)
      + openNotice(on) + openTiles(o, on)
      + (open.length ? panel("Offene Punkte", shown.length ? tableWrap(sortTh("Client") + sortTh("Zustand") + sortTh("Offen") + sortTh("Nächster Lauf", "pk-col-800") + `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`, shown.slice(0, OPEN_ROWS).map(openLine).join("")) : nothing("Dafür ist gerade nichts offen."),
        { flush: true, count: shown.length, actions: segments("data-only", "Offene Punkte filtern", OPEN_FILTERS, only), foot: `<span>${shown.length > OPEN_ROWS ? `Die ersten ${OPEN_ROWS} von ${shown.length}` : ""}</span>${allLink("/hosts", "Alle Clients")}` }) : "")
      + (wins.length ? panel("Geplante Installationen", tableWrap(sortTh("Wann") + sortTh("Richtlinie") + sortTh("Umfang") + th("Clients", "pk-col-1280") + sortTh("Neustart"), wins.map(([, l]) => `<tr>
          <td class="pk-nowrap" data-value="${int(l[0].start)}">${esc(fmtNext(l[0].start))}</td><td data-label="Richtlinie" class="pk-break--any"><b>${esc(l[0].group)}</b></td>
          <td data-label="Umfang">${plural(l.reduce((n, u) => n + int(u.packages), 0), "Paket", "Pakete")} auf ${plural(l.length, "Client", "Clients")}<small class="pk-alt-1280 pk-break--any">${esc(nameList(l.map((u) => u.host), 4))}</small></td>
          <td data-label="Clients" class="pk-col-1280 pk-break--any">${esc(nameList(l.map((u) => u.host)))}</td><td data-label="Neustart">${l.some((u) => u.reboot) ? "falls nötig" : "nein"}</td></tr>`).join("")),
        { flush: true, count: wins.length, actions: allLink("/calendar", "Wartungskalender") }) : "")
      + `<div class="pk-grid pk-grid--l">${panel("Letzte Aufträge", jobs.length ? `<ul class="pk-list">${jobs.map((j) => jobRow(j)).join("")}</ul>` : nothing("Noch keine Installationen oder Neustarts."), { flush: true, actions: allLink("/jobs", "Alle Aufträge") })}
        ${panel("Letzte 24 Stunden", evs.length ? `<ul class="pk-list">${evs.slice(0, DASH_ROWS).map((ev) => eventRow(ev, idOf.get(ev.source))).join("")}</ul>` : nothing(all.length ? "Keine Warnungen oder Fehler in den letzten 24 Stunden." : "In den letzten 24 Stunden ist nichts passiert."),
    { flush: true, count: evs.length, actions: segments("data-evf", "Ereignisse filtern", [["all", "Alle"], ["warn", "Nur Probleme"]], evFilter), foot: `<span></span>${allLink("/events", "Alle Ereignisse")}` })}</div>`;
  };
  const draw = () => {
    const o = state.ov, hosts = o.hosts || [];
    redraw(el, view(o));
    qsa("[data-add]", el).forEach((b) => b.onclick = addHost);
    qsa("[data-only]", el).forEach((b) => b.onclick = () => { only = b.dataset.only; draw(); });
    qsa("[data-evf]", el).forEach((b) => b.onclick = () => { evFilter = b.dataset.evf; lsSet("pk95patch-dash-ev", evFilter); draw(); });
    const all = qs("[data-scanall]", el);
    if (all) all.onclick = () => run(all, async () => {
      const r = await POST("/api/hosts/bulk", { ids: hosts.filter((h) => !h.disabled).map((h) => h.id), action: "scan" });
      toast(`${plural(r.queued, "Prüfung", "Prüfungen")} gestartet.`);
      await load(true);
    });
    qsa("[data-scan]", el).forEach((b) => b.onclick = () => run(b, async () => { await POST("/api/hosts/bulk", { ids: [b.dataset.scan], action: "scan" }); await load(true); }, "Prüfung gestartet."));
    qsa("[data-sec]", el).forEach((b) => b.onclick = async () => {
      const h = hosts.find((x) => x.id === b.dataset.sec);
      if (!(await confirmDialog({ title: `Sicherheitsupdates auf ${h.name} installieren?`, text: `${plural(int(h.security), "Paket", "Pakete")} laut letzter Prüfung. Ausschlüsse der Richtlinie gelten, es wird nicht neu gestartet.`, button: "Installieren", tone: "" }))) return;
      run(b, async () => { await POST(`/api/hosts/${enc(h.id)}/upgrade`, { mode: "security", reboot: false }); await load(true); }, `Sicherheitsupdates für ${h.name} beauftragt.`);
    });
  };
  el.innerHTML = pageHead("Übersicht") + loadingPanel();
  await load(false);
  every(15000, token, () => load(false));
};
