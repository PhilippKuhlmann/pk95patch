// What happened and what is planned: jobs, events, the maintenance calendar, update blocks and freeze periods.
"use strict";

// ---------- jobs ----------
const JOB_FILTERS = [["", "Alle"], ["active", "Laufend"], ["changes", "Installationen und Neustarts"], ["failed", "Fehlgeschlagen"]];
PAGES["/jobs"] = async (el, token) => {
  const qp = new URLSearchParams(location.search);
  let st = JOB_FILTERS.some(([k]) => k === qp.get("state")) ? qp.get("state") : "", list = [], seq = 0;
  el.innerHTML = pageHead("Aufträge", "Prüfungen, Installationen und Neustarts, von Hand, nach Zeitplan oder durch eine Richtlinie.", `<button class="pk-btn pk-btn--plain" type="button" data-report>${icon("download")} Patch-Bericht (PDF)</button>`)
    + panel("Aufträge", `<div data-list><p class="pk-pad">${spin("Wird geladen")}</p></div>`, { flush: true, actions: segments("data-st", "Filter", JOB_FILTERS, st), foot: `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-more>Ältere laden</button>` });
  const more = qs("[data-more]", el);
  more.parentElement.hidden = true;
  const load = async (append) => {
    const mine = ++seq, before = append && list.length ? list[list.length - 1].id : 0;
    const r = await GET(`/api/jobs?${st === "changes" ? "kind=changes" : `state=${enc(st)}`}&before=${before}`);
    if (token !== pageToken || mine !== seq) return;
    list = append ? list.concat(r.jobs || []) : r.jobs || [];
    more.parentElement.hidden = !r.more;
    redraw(qs("[data-list]", el), !list.length ? empty("Keine Aufträge", st === "active" ? "Gerade läuft nichts." : st ? "Dafür gibt es keinen Eintrag." : "Hier stehen Prüfungen, Installationen und Neustarts, sobald es Clients gibt.", "", "list")
      : tableWrap(sortTh("Auftrag") + sortTh("Client") + sortTh("Zustand") + sortTh("Auslöser", "pk-col-1280") + sortTh("Zeit") + sortTh("Dauer", "pk-table__num pk-col-800"), list.map((j) => `<tr data-job="${int(j.id)}">
        <td class="pk-break--any"><button class="pk-link" type="button" data-job="${int(j.id)}">${esc(KIND[j.kind] || j.kind)}</button><small>${esc(j.summary || "")}</small><small class="pk-alt-1280">${esc(j.trigger || "")}</small></td>
        <td data-label="Client" class="pk-break--any">${hostLink(j.host_id, j.host_name, "jobs")}</td>
        <td data-label="Zustand">${jobPill(j.state)}</td>
        <td data-label="Auslöser" class="pk-col-1280 pk-break--any">${esc(j.trigger || "—")}</td>
        <td data-label="Zeit" class="pk-nowrap" data-value="${int(j.started || j.created)}"><span data-pk-tip="Erstellt ${esc(fmtTime(j.created, true))}">${esc(fmtTime(j.started || j.created, true))}</span></td>
        <td data-label="Dauer" class="pk-table__num pk-nowrap pk-col-800" data-value="${j.started ? int(j.ended || nowSec()) - int(j.started) : -1}">${esc(fmtDur(j.started, j.ended || (j.state === "running" ? nowSec() : 0)) || "—")}</td></tr>`).join("")));
  };
  more.onclick = () => run(more, () => load(true));
  qsa("[data-st]", el).forEach((b) => b.onclick = () => { st = b.dataset.st; setQuery("/jobs", { state: st }); load(false).catch(toastErr); });
  qs("[data-report]", el).onclick = () => reportDialog();
  await load(false);
  every(() => (list.some((j) => j.state === "running" || j.state === "queued") ? 3000 : 20000), token, () => (list.length <= 50 ? load(false) : null));
};

// ---------- events ----------
PAGES["/events"] = async (el, token) => {
  const qp = new URLSearchParams(location.search), levels = [["", "Alle"], ["warning", "Ab Warnung"], ["critical", "Nur Kritisch"]];
  let sev = levels.some(([k]) => k === qp.get("severity")) ? qp.get("severity") : "", list = [], seq = 0;
  el.innerHTML = pageHead("Ereignisse", "Was PK95 Patch beobachtet und getan hat: neue Sicherheitsupdates, Installationen, Neustarts, Fehler und neue Clients.")
    + panel("Ereignisse", `<div data-list><p class="pk-pad">${spin("Wird geladen")}</p></div>`, { flush: true, actions: segments("data-sev", "Stufe", levels, sev), foot: `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-more>Ältere laden</button>` });
  const more = qs("[data-more]", el);
  more.parentElement.hidden = true;
  if (!state.ov) await loadOverview().catch(() => {}); // the names of the clients become links
  const load = async (append) => {
    const mine = ++seq, before = append && list.length ? list[list.length - 1].id : 0;
    const r = await GET(`/api/events?severity=${enc(sev)}&before=${before}`);
    if (token !== pageToken || mine !== seq) return;
    list = append ? list.concat(r.events || []) : r.events || [];
    more.parentElement.hidden = !r.more;
    const idOf = new Map(((state.ov || {}).hosts || []).map((h) => [h.name, h.id]));
    redraw(qs("[data-list]", el), list.length ? `<ul class="pk-list">${list.map((ev) => eventRow(ev, idOf.get(ev.source))).join("")}</ul>` : empty("Keine Ereignisse", sev ? "In dieser Stufe ist nichts passiert." : "Sobald PK95 Patch etwas beobachtet oder tut, steht es hier.", "", "bell"));
  };
  more.onclick = () => run(more, () => load(true));
  qsa("[data-sev]", el).forEach((b) => b.onclick = () => { sev = b.dataset.sev; setQuery("/events", { severity: sev }); load(false).catch(toastErr); });
  await load(false);
  every(30000, token, () => (list.length <= 50 ? load(false) : null));
};

// ---------- update blocks ----------
// noEpoch: "1:8.4.24-1+deb12u1" → "8.4.24-1+deb12u1" (the exact build; shortening it to 8.4.24
// blocks every build of that release – distributions ship security fixes as new builds)
const noEpoch = (v) => String(v || "").replace(/^\d+:/, "");
// blockVersion: the version a block of this package names. Windows updates have none, their KB number is
// one certain update. A block knows no "_" or "^" (el9_4): it ends before
// (and never inside a number, which would match nothing).
const blockVersion = (name, v) => (/^(KB\d+$|upd-)/.test(name) ? "" : (noEpoch(v).match(/^[0-9A-Za-z][0-9A-Za-z.+~-]{0,63}(?![0-9])/) || [""])[0].replace(/[.+~-]+$/, ""));
// canBlock: may an installed package be blocked by the name it has in the history? Programs on Windows mostly
// have another name there than as an open update.
const canBlock = (name, win) => (win ? /^(KB\d+$|winget:|upd-)/ : /^[A-Za-z0-9][A-Za-z0-9.+_:~-]{0,127}$/).test(name);
// installedBlockBtn: the lock (or release) button of an installed update; b = its block (scope, id), if any
const installedBlockBtn = (key, name, b) => (b && b.scope === "all" ? act(`data-hunblock="${esc(b.id)}" data-name="${esc(name)}"`, "check", `Sperre von ${name} aufheben`) : act(`data-hblock="${esc(key)}"`, "lock", `${name} sperren`));
const installedBlockNote = (b) => (b ? `<small data-pk-tip="${esc(b.text)}">gesperrt: ${esc(b.scope_name)}</small>` : "");
// blockInstalled: block an update that turned out bad after it was installed, by default for all clients.
const blockInstalled = (name, version, hostName, after) => blockDialog({ pattern: name, version: blockVersion(name, version), scope: "all", installedOn: hostName }, after);

// blockRev counts the blocks set and released here: a loaded history has to be read again then
let blockRev = 0;
// blockDialog: block an update (one version or all), for one client, a policy or all clients.
async function blockDialog(pre, after = refreshPage) {
  let groups = [], hosts = [];
  try { [groups, hosts] = await Promise.all([GET("/api/groups"), GET("/api/hosts")]); groups = groups.groups || groups; hosts = hosts.hosts || hosts; } catch (e) { /* the preset still works */ }
  const opts = [["all", "Alle Clients"]];
  if (pre.groupId && !groups.some((x) => x.id === pre.groupId)) opts.push(["group:" + pre.groupId, `Richtlinie ${pre.groupName}`]);
  groups.forEach((x) => opts.push(["group:" + x.id, `Richtlinie ${x.name}`]));
  if (pre.scope && pre.scope.startsWith("host:") && !hosts.some((x) => "host:" + x.id === pre.scope)) opts.push([pre.scope, `Nur ${pre.hostName}`]);
  hosts.forEach((x) => opts.push(["host:" + x.id, `Nur ${x.name}`]));
  formDialog({
    title: "Update sperren",
    text: pre.installedOn ? `Auf ${pre.installedOn} ist das Update schon installiert und bleibt es auch. Die Sperre hält es von weiteren Clients fern, auch wenn deren Auftrag schon wartet. Freigeben geht jederzeit unter „Update-Sperren“.`
      : "Gesperrte Updates installiert PK95 Patch nicht: weder per Richtlinie noch über „Updates installieren“ oder den Patchplan, auch nicht als Abhängigkeit eines anderen Pakets. Freigeben geht jederzeit unter „Update-Sperren“.",
    fields: [
      { name: "pattern", label: "Paket", value: pre.pattern || "", mono: true, required: true, hint: "Name oder Muster mit *, z. B. php8.4-* für alle PHP-8.4-Pakete." },
      { name: "version", label: "Version", value: pre.version || "", mono: true, placeholder: "leer = alle Versionen", hint: "Genau dieser Build. Gekürzt auf z. B. 8.4.24 sperrt es alle Builds davon (auch spätere Sicherheitsfixes der Distribution), nicht aber 8.4.25." },
      { name: "where", label: "Gilt für", type: "select", value: pre.scope || "all", options: opts },
      { name: "until", label: "Automatisch freigeben am", type: "date", value: "", hint: "Leer = bis du sie von Hand freigibst." },
      { name: "reason", label: "Grund", type: "textarea", rows: 2, wide: true, value: "", placeholder: "z. B. Regression in 8.4.24, warten auf 8.4.25" },
    ],
    button: "Sperren",
    submit: async (v) => {
      const [scope, target] = v.where === "all" ? ["all", ""] : v.where.split(":");
      const until = v.until ? Math.floor(new Date(v.until + "T00:00:00").getTime() / 1000) : 0;
      await POST("/api/blocks", { pattern: v.pattern.trim(), version: v.version.trim(), scope, target, reason: v.reason, until });
      blockRev++;
      toast(`${v.pattern.trim()} gesperrt.`);
      await after();
    },
  });
}
async function releaseBlock(id, after = refreshPage, name = "") {
  if (!(await confirmDialog({ title: name ? `Sperre von ${name} aufheben?` : "Sperre aufheben?", text: "Das Update kann danach wieder installiert werden, im nächsten Wartungsfenster der Richtlinie oder von Hand.", button: "Freigeben", tone: "" }))) return;
  try { await DEL(`/api/blocks/${enc(id)}`); blockRev++; toast("Sperre aufgehoben."); await after(); } catch (e) { toastErr(e); }
}

const FREEZEST = { __proto__: null, active: ["Aktiv", "yellow"], coming: ["Eingeplant", ""], ended: ["Vorbei", ""] };
PAGES["/blocks"] = async (el, token) => {
  const actCol = `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`;
  el.innerHTML = pageHead("Update-Sperren", "Welche Updates PK95 Patch nicht installiert und an welchen Tagen es nichts automatisch tut.", `<button class="pk-btn pk-btn--plain" type="button" data-fnew>${icon("plus")} Sperrzeit eintragen</button><button class="pk-btn" type="button" data-new>${icon("plus")} Update sperren</button>`)
    + `<div class="pk-stack" data-body>${loadingPanel()}</div>`;
  const load = async () => {
    const [rb, rf] = await Promise.all([GET("/api/blocks"), GET("/api/freezes")]);
    if (token !== pageToken) return;
    const blocks = rb.blocks || [], freezes = rf.freezes || [], box = qs("[data-body]", el);
    redraw(box, panel("Gesperrte Updates", !blocks.length ? empty("Keine Sperren", "Alle Updates dürfen installiert werden. Sperren lassen sich auch in der Update-Liste und im Verlauf eines Clients setzen (Schloss-Symbol).", "", "lock")
      : tableWrap(sortTh("Paket") + sortTh("Version") + sortTh("Gilt für") + th("Hält zurück", "pk-col-1280") + sortTh("Gesperrt seit", "pk-col-800") + sortTh("Bis") + actCol, blocks.map((b) => `<tr><td class="pk-break--any"><b class="pk-mono">${esc(b.pattern)}</b>${b.reason ? `<small>${esc(b.reason)}</small>` : ""}</td>
        <td data-label="Version" class="pk-mono pk-break--any">${b.version ? esc(b.version) : '<span class="pk-muted">alle</span>'}</td>
        <td data-label="Gilt für" class="pk-break--any">${esc(b.scope_name)}</td>
        <td data-label="Hält zurück" class="pk-col-1280 pk-break--any">${(b.holds || []).length ? esc(nameList(b.holds, 4)) : '<span class="pk-muted">derzeit nichts</span>'}</td>
        <td data-label="Gesperrt seit" class="pk-col-800" data-value="${int(b.created)}"><span class="pk-nowrap">${esc(fmtTime(b.created, true))}</span><small class="pk-break--any">${esc(b.by)}</small></td>
        <td data-label="Bis" class="pk-nowrap" data-value="${int(b.until) || 9e9}">${b.until ? esc(fmtDay(b.until)) : "von Hand"}</td>
        <td class="pk-table__act">${act(`data-rel="${esc(b.id)}"`, "check", `${b.pattern} freigeben`)}</td></tr>`).join("")), { flush: true, count: blocks.length })
      + panel("Sperrzeiten", `<p class="pk-pad">Tage ohne automatische Updates und Neustarts (z. B. Feiertage, Projekte). Prüfungen laufen weiter, von Hand installieren geht.</p>${!freezes.length ? empty("Keine Sperrzeiten", "Die Richtlinien installieren in jedem Wartungsfenster.", "", "calendar")
        : tableWrap(sortTh("Zeitraum") + sortTh("Zustand") + sortTh("Gilt für") + th("Grund") + sortTh("Eingetragen", "pk-col-1280") + actCol, freezes.map((f) => `<tr${f.state === "ended" ? ' class="pk-table__off"' : ""}><td data-value="${esc(f.from)}"><b><span class="pk-nowrap">${esc(fmtDate(f.from))}</span> bis <span class="pk-nowrap">${esc(fmtDate(f.to))}</span></b></td>
          <td data-label="Zustand">${pill(...(FREEZEST[f.state] || [f.state, ""]))}</td><td data-label="Gilt für" class="pk-break--any">${esc(f.scope_name)}</td><td data-label="Grund" class="pk-break--any">${esc(f.reason || "—")}</td>
          <td data-label="Eingetragen" class="pk-col-1280" data-value="${int(f.created)}"><span class="pk-nowrap">${esc(fmtTime(f.created, true))}</span><small class="pk-break--any">${esc(f.by)}</small></td>
          <td class="pk-table__act">${act(`data-fdel="${esc(f.id)}"`, "trash", `Sperrzeit ab ${fmtDate(f.from)} ${f.state === "ended" ? "entfernen" : "aufheben"}`, "pk-iconbtn--red")}</td></tr>`).join(""))}`, { flush: true, count: freezes.length }));
    qsa("[data-rel]", box).forEach((b) => b.onclick = () => releaseBlock(b.dataset.rel, load, blocks.find((x) => x.id === b.dataset.rel).pattern));
    qsa("[data-fdel]", box).forEach((b) => b.onclick = async () => {
      const f = freezes.find((x) => x.id === b.dataset.fdel), ended = f.state === "ended", span = `${fmtDate(f.from)} bis ${fmtDate(f.to)}`;
      if (!(await confirmDialog({ title: `Sperrzeit ${span} ${ended ? "entfernen" : "aufheben"}?`, text: ended ? "Der Zeitraum ist vorbei, es ändert sich nichts." : `Die Richtlinien installieren dann wieder in ihren Wartungsfenstern. Gilt für: ${esc(f.scope_name)}.`, button: ended ? "Entfernen" : "Aufheben", tone: "red" }))) return;
      try { await DEL(`/api/freezes/${enc(f.id)}`); toast(ended ? "Sperrzeit entfernt." : "Sperrzeit aufgehoben."); await load(); } catch (e) { toastErr(e); }
    });
  };
  qs("[data-new]", el).onclick = () => blockDialog({}, load);
  qs("[data-fnew]", el).onclick = () => freezeDialog(load);
  await load();
  every(60000, token, load);
};

async function freezeDialog(after = refreshPage) {
  let groups = [];
  try { const r = await GET("/api/groups"); groups = r.groups || r; } catch (e) { /* all clients still works */ }
  const today = new Date().toLocaleDateString("sv-SE"); // YYYY-MM-DD of the local day (toISOString is UTC)
  formDialog({
    title: "Sperrzeit eintragen",
    text: "In diesem Zeitraum installieren die Richtlinien nichts und starten nichts neu. Die Clients werden weiter geprüft; Meldungen zu neuen Sicherheitsupdates kommen wie gewohnt.",
    fields: [
      { name: "from", label: "Von", type: "date", value: today, required: true },
      { name: "to", label: "Bis einschließlich", type: "date", value: "", required: true },
      { name: "where", label: "Gilt für", type: "select", wide: true, value: "all", options: [["all", "Alle Richtlinien"], ...groups.map((g) => ["group:" + g.id, `Richtlinie ${g.name}`])] },
      { name: "reason", label: "Grund", wide: true, value: "", placeholder: "z. B. Weihnachten, Jahresabschluss" },
    ],
    button: "Eintragen",
    submit: async (v) => {
      const [scope, target] = v.where === "all" ? ["all", ""] : v.where.split(":");
      await POST("/api/freezes", { from: v.from, to: v.to, scope, target, reason: v.reason });
      toast("Sperrzeit eingetragen.");
      await after();
    },
  });
}

// ---------- maintenance calendar ----------
// The windows of the next days per policy and what they would do.
PAGES["/calendar"] = async (el, token) => {
  const spans = [["7", "7 Tage"], ["14", "14 Tage"], ["31", "31 Tage"]];
  let days = spans.some(([k]) => k === new URLSearchParams(location.search).get("days")) ? new URLSearchParams(location.search).get("days") : "14";
  el.innerHTML = pageHead("Wartungskalender", "Wann welche Update-Richtlinie auf welchen Clients installiert. Die Zahl der Updates gilt für das jeweils nächste Fenster (Stand der letzten Prüfung).", segments("data-d", "Zeitraum", spans, days))
    + `<div class="pk-stack" data-list>${loadingPanel()}</div>`;
  const hm = (ts) => { const d = new Date(ts * 1000); return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`; };
  const client = (h, kind) => {
    const own = kind === "docker" || kind === "apps", t = [];
    if (h.done) t.push("erledigt");
    else if (!(own && !h.docker && !h.apps) && h.updates >= 0) t.push(h.updates ? plural(h.updates, "Update", "Updates") : "nichts");
    if (h.waiting) t.push(`${h.waiting} wartet auf Ring`);
    if (h.docker && !h.done) t.push(plural(h.docker, "Container", "Container"));
    if (h.apps && !h.done) t.push(plural(h.apps, "Anwendung", "Anwendungen"));
    if (h.offline) t.push("offline");
    if (h.reboot) t.push("Neustart nötig");
    return `<li><a href="${esc(hostHref(h.id))}" data-go>${esc(h.name)}</a>${t.length ? ` <span class="pk-muted">${esc(t.join(", "))}</span>` : ""}</li>`;
  };
  const entry = (e) => `<li><time>${hm(e.start)}–${hm(e.end)}</time><div class="pk-break--any"><span class="pa-group__row"><a href="/policies" data-go><b>${esc(e.group)}</b></a>${e.kind === "docker" ? tag("Docker-Container") : e.kind === "apps" ? tag("Web-Anwendungen") : modeTag(e.mode)}${e.reboot ? tag("Neustart erlaubt") : ""}${e.ring ? tag(`Ring nach ${e.ring}`) : ""}${e.frozen ? pill("Gesperrt", "yellow") : ""}</span>
      ${e.frozen ? `<small>${esc(e.frozen)}: In diesem Fenster passiert nichts.</small>` : ""}<ul class="pa-clients">${e.hosts.map((h) => client(h, e.kind)).join("")}</ul></div></li>`;
  const load = async () => {
    const mine = days, r = await GET(`/api/calendar?days=${days}`);
    if (token !== pageToken || mine !== days) return;
    const list = (r.days || []).filter((d) => d.entries.length || d.frozen.length);
    keepView(qs("[data-list]", el), () => { qs("[data-list]", el).innerHTML = !list.some((d) => d.entries.length) && !list.some((d) => d.frozen.length) ? panel("", empty("Keine Wartungsfenster", "Keine Richtlinie mit Clients installiert in diesem Zeitraum automatisch.", `<a class="pk-btn" href="/policies" data-go>Richtlinien ansehen</a>`, "calendar"))
      : list.map((d) => {
        const dt = new Date(d.day + "T12:00:00"), near = /^(heute|morgen)/.exec(fmtNext(dt.getTime() / 1000));
        return panel(`${DAYS[dt.getDay()]} ${dt.toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit", year: "numeric" })}${near ? `, ${near[0]}` : ""}`, `${d.frozen.length ? `<p class="pk-pad pk-break--any">Sperrzeit: ${d.frozen.map(esc).join(", ")}</p>` : ""}${d.entries.length ? `<ul class="pk-list">${d.entries.map(entry).join("")}</ul>` : nothing("Keine Fenster an diesem Tag.")}`,
          { flush: true, actions: d.frozen.length ? pill("Sperrzeit", "yellow") : "" });
      }).join(""); });
  };
  qsa("[data-d]", el).forEach((b) => b.onclick = () => { days = b.dataset.d; setQuery("/calendar", { days: days === "14" ? "" : days }); load().catch(toastErr); });
  await load();
  every(60000, token, load);
};
