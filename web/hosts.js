// The list of clients: filter, group, sort, choose several and do something with them.
"use strict";

const HFILTERS = [["all", "Alle Zustände"], ["todo", "Handlungsbedarf"], ["security", "Sicherheitsupdates"], ["updates", "Mit Updates"], ["ok", "Aktuell"], ["vulns", "Kritische und hohe Lücken"], ["eol", "Support-Ende"], ["reboot", "Neustart nötig"], ["error", "Fehler oder offline"]];
const needsAttention = (h) => !h.disabled && (isDown(h) || ["security", "eol"].includes(h.state) || h.reboot || h.eol === "eol" || int(h.vulns.critical) > 0);
const hostMatches = (h, f) => f === "all" || (f === "todo" ? needsAttention(h) :
  f === "security" ? h.security > 0 : f === "updates" ? h.updates > 0 : f === "ok" ? !h.disabled && updClass(h) === "ok" : f === "reboot" ? h.reboot : f === "error" ? !h.disabled && isDown(h) :
  f === "vulns" ? int(h.vulns.critical) + int(h.vulns.high) > 0 : f === "eol" ? !!h.eol : true);
const hRank = (h) => h.disabled ? HRANK.disabled : isDown(h) ? HRANK.error : HRANK[h.state] || 0;
const hostOrder = (a, b) => hRank(b) - hRank(a) || int(b.vulns.critical) - int(a.vulns.critical) || int(b.vulns.high) - int(a.vulns.high) || byName(a, b);

const GROUPBY = [["", "Nicht gruppieren"], ["site", "Nach Standort"], ["group", "Nach Richtlinie"], ["state", "Nach Zustand"], ["os", "Nach System"]];
const HSORT = {
  __proto__: null,
  urgency: hostOrder,
  name: byName,
  updates: (a, b) => int(b.security) - int(a.security) || int(b.updates) - int(a.updates) || byName(a, b),
  vulns: (a, b) => int(b.vulns.critical) - int(a.vulns.critical) || int(b.vulns.high) - int(a.vulns.high) || byName(a, b),
  scanned: (a, b) => int(a.scanned) - int(b.scanned) || byName(a, b),
};
// osShort: "Debian GNU/Linux 12 (bookworm)" → "Debian 12", "Ubuntu 22.04.4 LTS" → "Ubuntu 22.04 LTS"
const osShort = (h) => (h.os || "").replace(" GNU/Linux", "").replace(/\s*\([^)]*\)\s*$/, "").replace(/(\d+\.\d+)\.\d+/, "$1");
// prunePick drops from a selection what is not on the page any more: nobody sees that it is still chosen
const prunePick = (set, keys) => { const on = new Set(keys); for (const k of [...set]) if (!on.has(k)) set.delete(k); };

function groupHosts(list, by) {
  const name = (h) => by === "site" ? h.site || "" : by === "group" ? h.group_name : by === "state" ? (HSTATE[h.disabled ? "disabled" : h.state] || HSTATE.new)[0] : osShort(h) || "Unbekannt";
  const worst = (hs) => Math.max(...hs.map(hRank));
  return groupBy(list, name).map(([k, hs]) => ({ key: k || "-", name: k || (by === "site" ? "Ohne Standort" : "—"), hosts: hs, rank: worst(hs) }))
    .sort((a, b) => (a.key === "-") - (b.key === "-") || b.rank - a.rank || a.name.localeCompare(b.name, "de"));
}
function groupHead(g, open, sel) {
  const n = (fn) => g.hosts.filter(fn).length, chosen = n((h) => sel.has(h.id));
  const bad = n((h) => !h.disabled && isDown(h)), eol = n((h) => !h.disabled && !isDown(h) && h.eol === "eol"), sec = n((h) => h.security > 0), upd = n((h) => !h.disabled && updClass(h) === "updates"), boot = n((h) => h.reboot);
  const notes = [bad ? pill(`${bad} mit Fehler`, "red") : "", eol ? pill(`${eol} ohne Support`, "red") : "", sec ? pill(`${sec} mit Sicherheitsupdates`, "yellow") : "", upd ? pill(`${upd} mit Updates`, "yellow") : "", boot ? pill(`${boot} Neustart nötig`, "yellow") : ""].filter(Boolean);
  return `<tr class="pa-group"><td class="pa-pick"><input type="checkbox" data-gsel="${esc(g.key)}" aria-label="Alle in ${esc(g.name)} auswählen"></td>
    <td colspan="7"><span class="pa-group__row"><button type="button" class="pk-link" data-gtog="${esc(g.key)}" aria-expanded="${open}">${icon(open ? "chevron-down" : "chevron-right")}<b class="pk-break--any">${esc(g.name)}</b></button>
      <span class="pk-muted">${!open && chosen ? `${chosen} von ${g.hosts.length} ausgewählt` : g.hosts.length}</span>${notes.join("") || (n((h) => updClass(h) === "ok") ? pill("Alles aktuell", "green") : "")}</span></td></tr>`;
}
const supportCell = (h) => !h.eol ? (h.scanned ? '<span class="pk-muted">in Ordnung</span>' : NONE)
  : `${pill(h.eol === "eol" ? "Ohne Support" : "Endet bald", h.eol === "eol" ? "red" : "yellow")}<small class="pk-break--any pa-clamp">${esc([...(h.eol_items || []), ...(h.soon_items || [])].join(", "))}</small>`;
const updatesCell = (h) => !h.scanned ? NONE : h.updates ? `<b>${int(h.updates)}</b>${h.security ? `<small>${int(h.security)} Sicherheit</small>` : ""}` : "0";
// a running job says what is done; otherwise the state, and that a restart is waiting
const hostState = (h) => `<span class="pa-badges">${h.job ? pill(`${KIND[h.job.kind] || h.job.kind} ${h.job.state === "running" ? "läuft" : "wartet"}`, h.job.state === "running" ? "blue" : "", h.job.state === "running")
  : h.rebooting ? pill("Neustart läuft", "blue", true) : !h.disabled && h.last_error && h.state !== "offline" ? pill("Fehler", "red") + (h.state === "error" ? "" : hostPill(h.state)) : hostPill(h.disabled ? "disabled" : h.state)}${h.reboot && !h.rebooting ? pill("Neustart nötig", "yellow") : ""}</span>`;
function hostLine(h, by, sel) {
  const info = [osShort(h) || (h.state === "new" ? "noch nicht geprüft" : ""), by !== "site" ? h.site : ""].filter(Boolean).join(" · ");
  const more = [h.address, TRANSPORT[h.transport], virtLabel(h), h.pve ? [pveLabel(h.pve), h.pve.unknown ? "Gäste und Aufgaben unbekannt" : h.pve.product === "pve" ? pveGuests(h.pve) : "", pveTasks(h.pve)].filter(Boolean).join(", ") : ""].filter(Boolean).join(" · ");
  const policy = [MODES[h.group_mode] || MODES.off, h.frozen ? `Sperrzeit bis ${h.frozen}` : h.next_window ? fmtNext(h.next_window) : ""].filter(Boolean).join(", ");
  return `<tr data-href="${esc(hostHref(h.id))}"${h.disabled ? ' class="pk-table__off"' : ""}>
    <td class="pa-pick"><input type="checkbox" data-sel="${esc(h.id)}"${sel.has(h.id) ? " checked" : ""} aria-label="${esc(h.name)} auswählen"></td>
    <td class="pk-break--any" data-pk-tip="${esc(more)}">${hostLink(h.id, h.name)}<small>${esc(info)}</small>${!h.disabled && h.last_error ? `<small class="pa-red pa-clamp">${esc(h.last_error)}</small>` : ""}</td>
    <td data-label="Zustand">${hostState(h)}</td>
    <td data-label="Richtlinie" class="pk-col-1280 pk-break--any pa-wide">${esc(h.group_name)}<small>${esc(policy)}</small></td>
    <td data-label="Updates" class="pk-table__num">${updatesCell(h)}</td>
    <td data-label="Lücken" class="pk-col-800 pa-wide">${!h.scanned ? NONE : vulnInfo(h.vulns, h.assessed)}</td>
    <td data-label="Support" class="pk-col-1280">${supportCell(h)}</td>
    <td data-label="Geprüft" class="pk-col-1440">${ago(h.scanned)}${h.last_upgrade ? `<small>Updates ${esc(fmtAgo(h.last_upgrade))}</small>` : ""}</td></tr>`;
}

PAGES["/hosts"] = async (el, token) => {
  const qp = new URLSearchParams(location.search), linked = qp.has("filter") || qp.has("site");
  const known = (k) => HFILTERS.some(([x]) => x === k);
  let filter = known(qp.get("filter")) ? qp.get("filter") : linked ? "all" : known(lsGet("pk95patch-hf")) ? lsGet("pk95patch-hf") : "all";
  let q = qp.get("q") || "", group = qp.get("group") || "", site = qp.get("site") || (linked ? "" : lsGet("pk95patch-site")) || ""; // a link to a filter means all sites
  let by = lsGet("pk95patch-hby"), sort = HSORT[lsGet("pk95patch-hsort")] ? lsGet("pk95patch-hsort") : "urgency";
  let coll = new Set();
  try { coll = new Set(JSON.parse(lsGet("pk95patch-hcoll") || "[]")); } catch (e) { /* start with all open */ }
  const sel = new Set();
  let data = await GET("/api/hosts");
  if (token !== pageToken) return;
  if (by === null || !GROUPBY.some(([k]) => k === by)) by = (data.sites || []).length > 1 ? "site" : ""; // one site: grouping by it shows nothing
  el.innerHTML = pageHead("Clients", "Server, PCs, VMs und Container mit ihrem Update-Stand.",
    `<a class="pk-btn pk-btn--plain" href="/agents" data-go>${icon("download")} Agent installieren</a><button class="pk-btn" type="button" data-add>${icon("plus")} Per SSH hinzufügen</button>`)
    + `<div data-bulk hidden></div>` + panel("Alle Clients", `<div data-list></div>`, { flush: true, foot: `<span data-count></span><button type="button" class="pk-link" data-collall></button>`,
      actions: `<div class="pk-filters">${selectBox("data-f", "Zustand", HFILTERS, filter)}${selectBox("data-group", "Richtlinie", [["", "Alle Richtlinien"]], "")}${selectBox("data-site", "Standort", [["", "Alle Standorte"]], "")}${selectBox("data-by", "Gruppieren", GROUPBY, by)}${searchBox("data-q", q)}</div>` });
  const box = qs("[data-list]", el), bar = qs("[data-bulk]", el);
  qs("[data-add]", el).onclick = addHost;
  qs("[data-f]", el).onchange = (e) => { filter = e.target.value; lsSet("pk95patch-hf", filter); draw(); };
  qs("[data-by]", el).onchange = (e) => { by = e.target.value; lsSet("pk95patch-hby", by); draw(); };
  qs("[data-group]", el).onchange = (e) => { group = e.target.value; draw(); };
  qs("[data-site]", el).onchange = (e) => { site = e.target.value; lsSet("pk95patch-site", site); draw(); };
  qs("[data-q]", el).oninput = (e) => { q = e.target.value; draw(); };
  const reload = async () => { data = await GET("/api/hosts"); if (token === pageToken) draw(); };
  const poll = () => every(() => ((data.hosts || []).some((h) => h.job) ? 4000 : 20000), token, reload);
  const refresh = async () => { await reload(); poll(); }; // after an action: fast refresh at once
  const saveColl = () => { lsSet("pk95patch-hcoll", JSON.stringify([...coll])); draw(); };

  const draw = () => {
    const hosts = data.hosts || [], sites = data.sites || [], find = q.trim().toLowerCase();
    if (site && site !== "-" && !sites.includes(site)) site = "";
    if (group && !(data.groups || []).some((g) => g.id === group)) group = "";
    setOptions(qs("[data-f]", el), HFILTERS.map(([k, l]) => [k, `${l} (${hosts.filter((h) => hostMatches(h, k)).length})`]), filter);
    setOptions(qs("[data-group]", el), [["", "Alle Richtlinien"], ...(data.groups || []).map((g) => [g.id, g.name])], group);
    setOptions(qs("[data-site]", el), [["", "Alle Standorte"], ...sites.map((c) => [c, c]), ["-", "Ohne Standort"]], site);
    setQuery("/hosts", { filter: filter === "all" ? "" : filter, group, site, q: q.trim() });
    const list = hosts.filter((h) => hostMatches(h, filter) && (!group || h.group_id === group)
      && (!site || (site === "-" ? !h.site : (h.site || "").toLowerCase() === site.toLowerCase()))
      && (!find || [h.name, h.address, h.os, h.group_name, h.site, ...(h.software || [])].join(" ").toLowerCase().includes(find))).sort(HSORT[sort]);
    prunePick(sel, list.map((h) => h.id)); // actions hit only what the filters show (a closed group tells how many are chosen)
    const groups = by ? groupHosts(list, by) : [{ key: "", name: "", hosts: list }], shut = (g) => by && coll.has(by + ":" + g.key);
    const allShut = groups.every(shut), ca = qs("[data-collall]", el);
    qs("[data-count]", el).textContent = hosts.length ? `${list.length === hosts.length ? "" : `${list.length} von `}${plural(hosts.length, "Client", "Clients")}` : "";
    ca.hidden = !by || !list.length;
    ca.textContent = allShut ? "Alle Gruppen aufklappen" : "Alle Gruppen einklappen";
    ca.onclick = () => { groups.forEach((g) => (allShut ? coll.delete(by + ":" + g.key) : coll.add(by + ":" + g.key))); saveColl(); };
    const head = (k, label, cls = "") => `<th class="${cls}"${sort === k ? ` aria-sort="${k === "name" || k === "scanned" ? "ascending" : "descending"}"` : ""}><button type="button" data-pk-remote data-sort="${k}">${label}</button></th>`;
    keepView(box, () => {
      box.innerHTML = !hosts.length ? empty("Noch keine Clients", "Installiere den Agent oder füge einen Client per SSH hinzu.", `<a class="pk-btn" href="/agents" data-go>${icon("download")} Agent installieren</a>`, "server")
        : !list.length ? empty("Keine Treffer", "Such nach etwas anderem oder ändere den Filter.", "", "search")
          : `<div class="pk-tablewrap"><table class="pk-table pk-table--stack"><thead><tr><th class="pa-pick"><input type="checkbox" data-all aria-label="Alle auswählen"></th>${head("name", "Client")}${head("urgency", "Zustand")}<th class="pk-col-1280">Richtlinie</th>${head("updates", "Updates", "pk-table__num")}${head("vulns", "Lücken", "pk-col-800")}<th class="pk-col-1280">Support</th>${head("scanned", "Geprüft", "pk-col-1440")}</tr></thead>
            ${groups.map((g) => `<tbody>${by ? groupHead(g, !shut(g), sel) : ""}${shut(g) ? "" : g.hosts.map((h) => hostLine(h, by, sel)).join("")}</tbody>`).join("")}</table></div>`;
    });
    if (!list.length) { drawBulk(); return; }
    const all = qs("[data-all]", box);
    // marks sets the boxes of all and of the groups: checked, or half when only some are chosen
    const marks = () => [[all, list], ...qsa("[data-gsel]", box).map((c) => [c, groups.find((x) => x.key === c.dataset.gsel).hosts])].forEach(([c, hs]) => {
      const n = hs.filter((h) => sel.has(h.id)).length;
      c.checked = n === hs.length; c.indeterminate = n > 0 && n < hs.length;
    });
    const set = (hs, on) => { hs.forEach((h) => (on ? sel.add(h.id) : sel.delete(h.id))); draw(); };
    marks();
    all.onchange = () => set(list, all.checked);
    qsa("[data-sel]", box).forEach((c) => c.onchange = () => { c.checked ? sel.add(c.dataset.sel) : sel.delete(c.dataset.sel); marks(); drawBulk(); });
    qsa("[data-gsel]", box).forEach((c) => c.onchange = () => set(groups.find((x) => x.key === c.dataset.gsel).hosts, c.checked));
    qsa("[data-gtog]", box).forEach((b) => b.onclick = () => { const k = by + ":" + b.dataset.gtog; coll.has(k) ? coll.delete(k) : coll.add(k); saveColl(); });
    qsa("[data-sort]", box).forEach((b) => b.onclick = () => { sort = b.dataset.sort; lsSet("pk95patch-hsort", sort); draw(); });
    drawBulk();
  };
  const drawBulk = () => {
    bar.hidden = !sel.size;
    if (!sel.size) { bar.innerHTML = ""; return; }
    const btn = (k, ic, label) => `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-b="${k}">${icon(ic)} ${label}</button>`;
    keepView(bar, () => { bar.innerHTML = `<div class="pk-panel pa-bulk"><b role="status">${plural(sel.size, "Client", "Clients")} ausgewählt</b><div class="pk-actions">${btn("scan", "refresh", "Prüfen")}${btn("security", "shield", "Sicherheitsupdates")}${btn("all", "download", "Alle Updates")}${btn("reboot", "power", "Neu starten")}${btn("group", "clock", "Richtlinie")}${btn("site", "folder", "Standort")}${btn("none", "x", "Auswahl aufheben")}</div></div>`; });
    qsa("[data-b]", bar).forEach((b) => b.onclick = () => bulkAction(b, b.dataset.b).catch(toastErr));
  };
  const bulkAction = async (btn, a) => {
    const hosts = (data.hosts || []).filter((h) => sel.has(h.id)), ids = hosts.map((h) => h.id), n = plural(ids.length, "Client", "Clients"), names = nameList(hosts.map((h) => h.name));
    if (a === "none") { sel.clear(); draw(); return; }
    if (a === "group") {
      formDialog({ title: `Richtlinie von ${n} ändern`, text: `Betroffen: ${esc(names)}.`, button: "Speichern",
        fields: [{ name: "group_id", label: "Update-Richtlinie", type: "select", wide: true, options: (data.groups || []).map((g) => [g.id, `${g.name} (${MODES[g.mode] || MODES.off})`]) }],
        submit: async (v) => { await POST("/api/hosts/group", { ids, group_id: v.group_id }); toast("Richtlinie geändert."); await refresh(); } });
      return;
    }
    if (a === "site") {
      formDialog({ title: `Standort von ${n} setzen`, text: `Betroffen: ${esc(names)}. Leer lassen entfernt den Standort.`, button: "Speichern",
        fields: [{ name: "site", label: "Standort", list: "dl-site", wide: true }],
        extra: `<datalist id="dl-site">${(data.sites || []).map((c) => `<option value="${esc(c)}">`).join("")}</datalist>`,
        submit: async (v) => { await POST("/api/hosts/site", { ids, site: v.site }); toast("Gespeichert."); await refresh(); } });
      return;
    }
    if (a === "reboot" && !(await confirmDialog({ title: `${n} neu starten?`, text: esc(bulkRebootText(hosts)), button: "Neu starten", tone: "" }))) return;
    if ((a === "security" || a === "all") && !(await confirmDialog({ title: `${a === "security" ? "Sicherheitsupdates" : "Alle Updates"} auf ${n} installieren?`, text: `Betroffen: ${esc(names)}. Ausschlüsse der jeweiligen Richtlinie gelten. Es wird nicht neu gestartet.`, button: "Installieren", tone: "" }))) return;
    const body = a === "scan" || a === "reboot" ? { ids, action: a } : { ids, action: "upgrade", mode: a, reboot: false };
    await run(btn, async () => {
      const r = await POST("/api/hosts/bulk", body), skipped = r.skipped || [];
      toast(`${plural(r.queued, "Auftrag", "Aufträge")} erstellt.${skipped.length ? " Übersprungen: " + skipped.join("; ") : ""}`, skipped.length ? "error" : "ok");
      sel.clear();
      await refresh();
    });
  };
  draw();
  poll();
};
