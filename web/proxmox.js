// Proxmox patch plans: update and restart the nodes of a cluster one after another.
"use strict";

const PLANST = { __proto__: null, running: ["Wird ausgeführt", "blue"], paused: ["Angehalten", "yellow"], done: ["Erfolgreich", "green"], canceled: ["Abgebrochen", "yellow"] };
const PSTEP = { __proto__: null, scan: "Prüfen", upgrade: "Updates", noout: "Ceph noout", evacuate: "Gäste verschieben", reboot: "Neustart", back: "Zurück und gesund", return: "Gäste zurück", unnoout: "noout aus", done: "Fertig" };
const TOPO = { __proto__: null, standalone: "Einzelknoten", two: "2-Knoten-Cluster", cluster: "Cluster" };
const planPill = (s) => pill(...(PLANST[s] || [s, ""]), s === "running");
const planOpen = (p) => p.state === "running" || p.state === "paused";
const gLabel = (g) => `${g.type === "lxc" ? "CT" : "VM"} ${int(g.id)}${g.name ? ` (${g.name})` : ""}`;
// nodeState: how far a node is, as badge
function nodeState(p, n, i) {
  if (n.state === "done") return pill("Fertig", "green");
  if (n.state === "pending") return pill("Wartet");
  const step = PSTEP[n.step] || n.step;
  return i === p.current && p.state === "running" ? pill(step, "blue", true) : i === p.current && p.state === "paused" ? pill(step, "yellow") : pill(step);
}
const guestList = (moves) => `<small class="pk-break--any">${moves.map((m) => `${esc(gLabel(m))} nach ${esc(m.to)}${m.back ? ", zurück" : m.pending ? ", läuft" : ""}`).join("; ")}</small>`;

PAGES["/proxmox"] = async (el, token) => {
  const id = new URLSearchParams(location.search).get("plan");
  if (id) return planPage(el, token, id);
  let active = false;
  const load = async () => {
    const r = await GET("/api/pveplans");
    if (token !== pageToken) return;
    const targets = r.targets || [], plans = r.plans || [];
    active = plans.some((p) => p.state === "running");
    redraw(el, pageHead("Proxmox-Patchplan", "Proxmox-VE-Knoten einen nach dem anderen aktualisieren und neu starten, mit Verschieben der Gäste auf andere Knoten oder ohne.")
      + (!targets.length ? panel("", empty("Keine Proxmox-VE-Knoten", "Sobald ein Proxmox-VE-Knoten geprüft ist (Agent oder SSH), erscheint er hier, Knoten eines Clusters zusammengefasst.", "", "server"))
        : panel("Knoten und Cluster", tableWrap(sortTh("Name") + sortTh("Art") + sortTh("Knoten", "pk-table__num") + `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`, targets.map((x) => `<tr><td class="pk-break--any"><b>${esc(x.title)}</b></td>
            <td data-label="Art">${esc(TOPO[x.kind] || x.kind)}${x.ceph ? ` ${tag("Ceph")}` : ""}</td><td data-label="Knoten" class="pk-table__num">${x.kind === "standalone" ? "1" : `${int(x.nodes)}<small>${int(x.hosts)} in PK95 Patch</small>`}</td>
            <td class="pk-table__act">${x.active ? `<a class="pk-btn pk-btn--plain pk-btn--small" href="/proxmox?plan=${enc(x.active)}" data-go>Laufenden Plan ansehen</a>` : `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-plan="${esc(x.key)}">Patchplan erstellen</button>`}</td></tr>`).join("")), { flush: true, count: targets.length }))
      + panel("Pläne", !plans.length ? empty("Noch keine Patchpläne", "Ein Plan aktualisiert die Knoten nacheinander und hält an, wenn etwas nicht stimmt.", "", "list")
        : tableWrap(sortTh("Plan") + sortTh("Zustand") + th("Knoten", "pk-col-800") + sortTh("Gestartet"), plans.map((p) => `<tr data-href="/proxmox?plan=${enc(p.id)}"><td class="pk-break--any"><a href="/proxmox?plan=${enc(p.id)}" data-go><b>${esc(p.title)}</b></a><small>${p.mode === "migrate" ? "Gäste verschieben" : "ohne Verschieben"}</small>${p.message ? `<small>${esc(p.message)}</small>` : ""}</td>
          <td data-label="Zustand">${planPill(p.state)}</td><td data-label="Knoten" class="pk-col-800"><span class="pa-badges">${(p.nodes || []).map((n, i) => `<span class="pa-node"><span class="pk-break--any">${esc(n.name)}</span> ${nodeState(p, n, i)}</span>`).join("")}</span></td>
          <td data-label="Gestartet" data-value="${int(p.created)}"><span class="pk-nowrap">${esc(fmtTime(p.created, true))}</span><small class="pk-break--any">${esc(p.by)}</small></td></tr>`).join("")), { flush: true, count: plans.length }));
    qsa("[data-plan]", el).forEach((b) => b.onclick = () => planDialog(targets.find((x) => x.key === b.dataset.plan)));
  };
  el.innerHTML = pageHead("Proxmox-Patchplan") + loadingPanel();
  await load();
  every(() => (active ? 4000 : 20000), token, load);
};

async function planPage(el, token, id) {
  let p = null;
  const steps = () => ["scan", "upgrade", "noout", "evacuate", "reboot", "back", "return", "unnoout"].filter((s) => (s !== "noout" && s !== "unnoout") || p.ceph).filter((s) => (s !== "evacuate" && s !== "return") || p.mode === "migrate");
  const LEVEL = { __proto__: null, error: "red", warn: "yellow", warning: "yellow" };
  const load = async () => {
    const now = await GET(`/api/pveplans/${enc(id)}`);
    if (token !== pageToken) return;
    p = now;
    setTitle(p.title);
    const all = steps(), nodes = p.nodes || [];
    const ctrl = `${planOpen(p) ? `<button class="pk-btn pk-btn--plain" type="button" data-pa="cancel">${icon("stop")} Plan abbrechen</button>` : ""}`;
    redraw(el, pageHead(`<span class="pa-title"><span class="pk-break--any">${esc(p.title)}</span> ${planPill(p.state)}</span>`, `${p.mode === "migrate" ? "Gäste verschieben" : "Ohne Verschieben"}${p.always ? ", immer neu starten" : ""} · gestartet ${esc(fmtTime(p.created, true))} von ${esc(p.by)}`, ctrl, ["/proxmox", "Proxmox-Patchplan"])
      + (p.state === "paused" ? callout("yellow", "Plan angehalten", `${esc(p.message)}<br>Ursache beheben, dann „Fortsetzen“ (wiederholt den Schritt) oder den Schritt überspringen, wenn er von Hand erledigt ist.`, `<button class="pk-btn" type="button" data-pa="resume">${icon("play")} Fortsetzen</button><button class="pk-btn pk-btn--plain" type="button" data-pa="skip">Schritt überspringen</button>`) : "")
      + (p.state === "canceled" && p.message ? callout("yellow", "Abgebrochen", esc(p.message)) : "")
      + panel("Knoten", tableWrap(th("Knoten") + th("Zustand") + th("Schritt") + th("Ergebnis"), nodes.map((n, i) => {
        const at = all.indexOf(n.step), done = n.state === "done" ? all.length : n.state === "pending" ? 0 : Math.max(0, at);
        return `<tr><td class="pk-break--any"><b>${esc(n.name)}</b></td><td data-label="Zustand">${nodeState(p, n, i)}</td>
          <td data-label="Schritt"><span data-pk-tip="${esc(all.map((s) => PSTEP[s]).join(", "))}">${done === all.length ? "alle erledigt" : `${done} von ${all.length} erledigt`}</span>${n.state !== "done" && n.state !== "pending" && all[at + 1] ? `<small>danach ${esc(all.slice(at + 1).map((s) => PSTEP[s]).join(", "))}</small>` : ""}</td>
          <td data-label="Ergebnis" class="pk-break--any">${esc(n.result || "") || ((n.moves || []).length ? "" : NONE)}${(n.moves || []).length ? guestList(n.moves) : ""}</td></tr>`;
      }).join("")), { flush: true, count: nodes.length })
      + panel("Protokoll", (p.log || []).length ? `<ul class="pk-list">${[...p.log].reverse().map((l) => `<li><time data-pk-tip="${esc(fmtTime(l.time, true))}">${esc(fmtTime(l.time))}</time>${LEVEL[l.level] ? pill(l.level === "error" ? "Fehler" : "Warnung", LEVEL[l.level]) : ""}<div class="pk-break--any">${l.node ? `<b class="pa-inline">${esc(l.node)}:</b> ` : ""}${esc(l.text)}</div></li>`).join("")}</ul>` : nothing("Noch keine Einträge."), { flush: true }));
    qsa("[data-pa]", el).forEach((b) => b.onclick = async () => {
      const a = b.dataset.pa;
      if (a === "cancel" && !(await confirmDialog({ title: `${p.title} abbrechen?`, text: "Ein laufender Auftrag läuft noch zu Ende, danach folgt kein weiterer Schritt. Bereits verschobene Gäste bleiben, wo sie sind.", button: "Plan abbrechen", tone: "" }))) return;
      if (a === "skip" && !(await confirmDialog({ title: "Schritt überspringen?", text: `PK95 Patch macht mit dem nächsten Schritt weiter (${esc((p.nodes[p.current] || {}).name || "")}). Nur wenn der Schritt von Hand erledigt ist.`, button: "Überspringen", tone: "" }))) return;
      run(b, async () => { await POST(`/api/pveplans/${enc(id)}/${a}`); await load(); });
    });
  };
  el.innerHTML = loadingPanel();
  await load();
  every(() => (p && p.state === "running" ? 3000 : 15000), token, load);
}

// planDialog: preview of a plan (mode, nodes and their order, migrations, what stands against it), then start.
function planDialog(t) {
  let mode = t.kind === "standalone" ? "inplace" : "migrate", always = false, pv = null, order = null, seq = 0;
  const pick = new Set();
  const d = openDialog(`<form method="dialog" novalidate>${dialogHTML({
    title: `Patchplan für ${t.title}`, body: `${formError()}<div class="pk-stack" data-pv>${spin("Vorschau wird erstellt")}</div>`,
    foot: `<button class="pk-btn pk-btn--plain" type="button" data-pk-close>Abbrechen</button><button class="pk-btn" type="submit" data-start disabled>${icon("play")} Plan starten</button>`,
  })}</form>`, "pk-dialog--wide");
  const box = qs("[data-pv]", d), startBtn = qs("[data-start]", d);
  const draw = () => {
    const byId = Object.fromEntries(pv.nodes.filter((n) => n.host_id).map((n) => [n.host_id, n])), others = pv.nodes.filter((n) => !n.host_id), blockers = pv.blockers || [], notes = pv.notes || [];
    const rows = order.map((hid, i) => {
      const n = byId[hid], run = (n.guests || []).filter((g) => g.status === "running");
      return `<li><span class="pk-order__pos">${i + 1}</span><div class="pk-break--any pa-grow"><label class="pk-check"><input type="checkbox" data-pick="${esc(hid)}"${pick.has(hid) ? " checked" : ""}${n.problem ? " disabled" : ""}><span><b>${esc(n.name)}</b>${n.node !== n.name ? ` (${esc(n.node)})` : ""}
          <small>PVE ${esc(n.version || "unbekannt")} · ${plural(int(n.updates), "Update", "Updates")}${int(n.security) ? `, davon ${int(n.security)} Sicherheit` : ""}${n.reboot ? " · Neustart nötig" : ""} · ${run.length ? `${plural(run.length, "Gast läuft", "Gäste laufen")}` : "keine laufenden Gäste"}</small>
          ${n.problem ? `<small class="pa-red">${esc(n.problem)}</small>` : ""}${mode === "migrate" && (n.moves || []).length ? guestList(n.moves) : ""}</span></label></div>
        <span class="pk-actions">${act(`data-up="${i}"${i ? "" : " disabled"}`, "chevron-up", `${n.name} nach oben`)}${act(`data-down="${i}"${i < order.length - 1 ? "" : " disabled"}`, "chevron-down", `${n.name} nach unten`)}</span></li>`;
    }).join("");
    keepView(box, () => { box.innerHTML = `<p>${esc(pv.topology)}</p>${segments("data-mode", "Ablauf", [["migrate", "Gäste verschieben"], ["inplace", "Ohne Verschieben"]], mode)}
      ${blockers.map((b) => callout("red", "Geht so nicht", esc(b))).join("")}${(pv.warnings || []).map((w) => callout("yellow", "Hinweis", esc(w))).join("")}
      <div><b>Knoten in dieser Reihenfolge</b><ol class="pk-order">${rows}</ol></div>
      <label class="pk-check"><input type="checkbox" data-always${always ? " checked" : ""}><span>Auch neu starten, wenn nicht nötig</span></label>
      ${others.length ? `<p class="pk-muted">Nicht in PK95 Patch: ${others.map((n) => esc(n.name) + (n.online ? "" : " (offline)")).join(", ")}. Sie werden nicht aktualisiert${mode === "migrate" ? ", können aber Gäste aufnehmen" : ""}.</p>` : ""}
      ${notes.length ? bullets(notes.map(esc)) : ""}`; });
    startBtn.disabled = blockers.length > 0 || !order.some((h) => pick.has(h));
    qsa("[data-mode]", box).forEach((b) => b.onclick = () => { if (b.dataset.mode !== mode) { mode = b.dataset.mode; load(); } });
    qs("[data-always]", box).onchange = (e) => { always = e.target.checked; };
    qsa("[data-pick]", box).forEach((c) => c.onchange = () => { c.checked ? pick.add(c.dataset.pick) : pick.delete(c.dataset.pick); startBtn.disabled = blockers.length > 0 || !order.some((h) => pick.has(h)); });
    const swap = (i, j) => { [order[i], order[j]] = [order[j], order[i]]; draw(); d.dataset.dirty = "1"; };
    qsa("[data-up]", box).forEach((b) => b.onclick = () => swap(Number(b.dataset.up), Number(b.dataset.up) - 1));
    qsa("[data-down]", box).forEach((b) => b.onclick = () => swap(Number(b.dataset.down), Number(b.dataset.down) + 1));
  };
  const load = async () => {
    const mine = ++seq;
    let r;
    startBtn.disabled = true;
    try { r = await GET(`/api/pveplans/preview?key=${enc(t.key)}&mode=${mode}`); } catch (e) { if (mine === seq) box.innerHTML = callout("red", "Vorschau nicht möglich", esc(e.message)); return; }
    if (mine !== seq || !d.open) return;
    pv = r;
    if (!order) {
      // nodes without running guests first: less to move, fewer moves back and forth
      const n = (x) => (x.guests || []).filter((g) => g.status === "running").length;
      order = pv.nodes.filter((x) => x.host_id).sort((a, b) => n(a) - n(b)).map((x) => x.host_id);
      pv.nodes.forEach((x) => { if (x.host_id && !x.problem) pick.add(x.host_id); });
    }
    draw();
  };
  qs("form", d).onsubmit = async (e) => {
    e.preventDefault();
    const hosts = order.filter((h) => pick.has(h)), names = hosts.map((h) => pv.nodes.find((n) => n.host_id === h).name);
    if (!(await confirmDialog({ title: `Patchplan für ${t.title} starten?`, text: `Betroffen: ${esc(names.join(", "))}. ${hosts.length === 1 ? "Der Knoten wird" : "Die Knoten werden nacheinander"} aktualisiert und bei Bedarf neu gestartet. ${mode === "migrate" ? "Die Gäste werden vorher verschoben." : "Die Gäste starten dabei neu."}`, button: "Plan starten", tone: "" }))) return;
    try {
      const p = await busy(startBtn, () => POST("/api/pveplans", { key: t.key, mode, always, hosts }));
      d.close();
      go(`/proxmox?plan=${enc(p.id)}`);
    } catch (err) { showErrors(d, err); }
  };
  load();
}
