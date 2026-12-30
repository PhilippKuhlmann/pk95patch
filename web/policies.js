// Update policies (when which clients get what) and the ways to connect a client: agent or SSH.
"use strict";

// dayBoxes: the days of the week as checkboxes; none chosen in the data means every day.
const dayBoxes = (name, label, days, attr, hint = "") => `<fieldset class="pk-group"><legend class="pk-label">${esc(label)}</legend><div class="pa-days">${DAY_ORDER.map((d) => `<label class="pk-check"><input type="checkbox" ${attr} value="${d}"${!days.length || days.includes(d) ? " checked" : ""}><span>${DAYS[d]}</span></label>`).join("")}</div>${hint ? `<span class="pk-help">${esc(hint)}</span>` : ""}<span class="pk-error" data-error="${name}" hidden></span></fieldset>`;
const formSection = (title, text) => `<div class="pa-section"><h3 class="pk-panel__title">${esc(title)}</h3><p class="pk-muted">${esc(text)}</p></div>`;

function groupDialog(g, hosts, done, groups = []) {
  const isNew = !g || !g.id;
  g = g || { mode: "security", days: [], start: "03:00", duration: 120, reboot: "never", exclude: [], delay: 0 };
  const members = new Set(hosts.filter((h) => h.group_id === g.id).map((h) => h.id));
  const html = (name, body) => ({ name, type: "html", wide: true, html: body });
  // own windows of the container and the application updates ("docker_…", "apps_…")
  const laneFields = (k, what) => [
    { name: `${k}_own`, label: `Wann (${what})`, type: "select", wide: true, value: g[k] && !g[`${k}_own`] ? "" : "own", options: [["own", "Eigenes Zeitfenster, unabhängig von den Paket-Updates"], ["", "Im Wartungsfenster der Pakete, nach den Updates"]] },
    html(`html_${k}days`, dayBoxes(`${k}_days`, `Wochentage (${what})`, g[`${k}_days`] || [], `data-lday="${k}"`)),
    { name: `${k}_start`, label: `Beginn (${what})`, type: "time", value: g[`${k}_start`] || (k === "apps" ? "05:00" : "04:00") },
    { name: `${k}_duration`, label: `Dauer in Minuten (${what})`, type: "number", value: g[`${k}_duration`] || 60, min: 15, max: 720, hint: "Gilt auch bei „Nur melden“ für die Pakete." },
  ];
  const hostBoxes = hosts.length ? `<fieldset class="pk-group"><legend class="pk-label">Clients in dieser Richtlinie</legend><div class="pa-boxes">${[...hosts].sort(byName).map((h) => `<label class="pk-check"><input type="checkbox" data-member="${esc(h.id)}"${members.has(h.id) ? " checked" : ""}><span class="pk-break--any">${esc(h.name)}${h.group_id === g.id ? "" : `<small>jetzt: ${esc(h.group_name)}</small>`}</span></label>`).join("")}</div>
    <span class="pk-help">${g.id === "default" ? "Clients verlassen die Standard-Richtlinie, indem du sie einer anderen Richtlinie zuordnest." : "Abgewählte Clients kommen in die Standard-Richtlinie."}</span></fieldset>` : "";
  formDialog({
    title: isNew ? "Update-Richtlinie anlegen" : `Richtlinie ${g.name} bearbeiten`,
    text: "Im Wartungsfenster aktualisiert PK95 Patch zuerst die Paketlisten und installiert dann die passenden Updates, pro Fenster einmal.",
    fields: [
      { name: "name", label: "Name", value: g.name || "", required: true, placeholder: "z. B. Webserver", wide: true },
      ...(hostBoxes ? [html("html_hosts", hostBoxes)] : []),
      html("html_ksec", formSection("Pakete", "Was im Wartungsfenster installiert wird und was danach passiert.")),
      { name: "mode", type: "radio", label: "Automatisch installieren", value: g.mode, options: [["off", "Nur melden", "Nichts automatisch installieren"], ["security", "Sicherheitsupdates", "Nur Updates aus den Security-Quellen"], ["all", "Alle Updates", "Auch Fehlerbehebungen und neue Versionen"]] },
      html("html_days", dayBoxes("days", "Wochentage", g.days || [], "data-day", "Alle angehakt = täglich.")),
      { name: "start", label: "Beginn", type: "time", value: g.start },
      { name: "duration", label: "Dauer in Minuten", type: "number", value: g.duration, min: 15, max: 720, hint: "Nur in diesem Zeitraum werden Installationen gestartet." },
      { name: "reboot", label: "Neustart", type: "select", wide: true, value: g.reboot, options: [["never", "Nie automatisch"], ["needed", "Wenn erforderlich, im Wartungsfenster"]] },
      { name: "reboot_pve", type: "checkbox", wide: true, label: "Auch Proxmox-Server (VE und Backup Server) automatisch neu starten", value: !!g.reboot_pve,
        hint: "Proxmox VE: nur ohne laufende VMs, Container und Aufgaben, mit Quorum und höchstens ein Knoten pro Cluster; Ceph-Knoten nie. Backup Server: nur wenn keine Sicherung, kein Verify, Sync oder Garbage Collection läuft. Direkt vor dem Neustart prüft der Client das noch einmal selbst." },
      { name: "restart_services", type: "checkbox", wide: true, label: "Nach den Updates betroffene Dienste neu starten", value: !!g.restart_services,
        hint: "Dienste, die noch alte Bibliotheken nutzen (z. B. nginx und PHP-FPM nach einem OpenSSL-Update), laufen sonst mit dem alten, unsicheren Code weiter. Geschützt und nie neu gestartet: dbus, Anmeldung, Netzwerk, Docker/containerd, Proxmox-Cluster, der Agent." },
      { name: "full_upgrade", label: "Zurückgehaltene Pakete", type: "select", wide: true, value: g.full_upgrade || "", options: [["", "Nicht automatisch, nur von Hand (Full-Upgrade auf der Client-Seite)"], ["safe", "Automatisch, wenn dabei nichts entfernt wird"], ["remove", "Automatisch, auch mit Entfernungen laut Vorschau (höchstens 10)"]],
        hint: "Pakete, die apt zurückhält, weil sie neue Abhängigkeiten oder eine Paketentfernung brauchen (z. B. jellyfin-ffmpeg7 auf 8). Nur bei „Alle Updates“ ohne Zurückhalten, nicht auf Proxmox-Knoten. Entfernt wird nur, was die letzte Prüfung als Vorschau zeigte, sonst installiert der Lauf den Rest ohne Entfernungen." },
      { name: "winget", label: "Windows: Programme über winget", type: "select", wide: true, value: g.winget || "", options: [["", "Mit „Alle Updates“ installieren"], ["always", "Auch bei „Sicherheitsupdates“ installieren"], ["never", "Nie automatisch"]],
        hint: "Chrome, Firefox, 7-Zip und andere. Einzelne Programme lassen sich unter „Nie automatisch installieren“ ausnehmen, z. B. winget:Mozilla.Firefox." },
      { name: "drivers", type: "checkbox", wide: true, label: "Windows: Treiber mitinstallieren (nur bei „Alle Updates“)", value: !!g.drivers, hint: "Sonst nur von Hand über die Auswahl in der Update-Liste. Feature-Upgrades (neue Windows-Version) installiert keine Richtlinie, dafür gibt es auf der PC-Seite das geprüfte Upgrade." },
      html("html_dsec", formSection("Container", "Docker-Compose-Dienste mit neuem Image, am besten in einem eigenen Zeitfenster.")),
      { name: "docker", label: "Container automatisch aktualisieren", type: "select", wide: true, value: g.docker || "", options: [["", "Nein, nur von Hand (Container)"], ["update", "Ja, Compose-Dienste mit neuem Image aktualisieren"]],
        hint: "docker compose pull und up -d für jeden Dienst, dessen Image-Tag ein neueres Image hat. Ausnehmen unter „Nie automatisch installieren“ mit docker:projekt/dienst oder docker:image (z. B. docker:postgres*). Verzögerung und Rollout-Ringe gelten nur für Pakete." },
      ...laneFields("docker", "Container"),
      html("html_asec", formSection("Web-Anwendungen", "WordPress, Nextcloud und Nextcloud AIO, getrennt von Paketen und Containern, mit eigenem Zeitplan.")),
      { name: "apps", label: "Web-Anwendungen automatisch aktualisieren", type: "select", wide: true, value: g.apps || "", options: [["", "Nein, nur von Hand"], ["core", "Ja, WordPress, Nextcloud und Nextcloud AIO selbst"], ["all", "Ja, auch Plugins, Themes und Nextcloud-Apps"]],
        hint: "WordPress: vorher Datenbank-Sicherung; Nextcloud AIO: mit seiner Sicherung, wenn eingerichtet. Ausnehmen mit app:wordpress, app:nextcloud, app:aio oder app:wordpress:/var/www/pfad." },
      ...laneFields("apps", "Anwendungen"),
      html("html_psec", formSection("Regeln", "Zurückhalten, Rollout-Ringe und Ausnahmen.")),
      { name: "delay", label: "Updates zurückhalten (Tage)", type: "number", wide: true, value: g.delay || 0, min: 0, max: 60, hint: "0 = sofort. Sonst nur Updates, die seit so vielen Tagen bekannt sind." },
      { name: "after", label: "Rollout: kommt nach Richtlinie", type: "select", value: g.after || "", options: [["", "Keine, sofort"], ...groups.filter((x) => x.id !== g.id).map((x) => [x.id, x.name])],
        hint: "Rollout-Ring: ein Update erst installieren, wenn genau diese Version auf den Clients der gewählten Richtlinie erfolgreich lief. Schlägt dort eine Installation fehl, wartet dieser Ring." },
      { name: "after_days", label: "Frühestens nach (Tagen)", type: "number", value: g.after_days || 3, min: 1, max: 60, hint: "Pakete, die es dort nicht gibt, warten so viele Tage, nachdem sie erschienen sind." },
      { name: "exclude", label: "Nie automatisch installieren", type: "textarea", value: (g.exclude || []).join("\n"), mono: true, wide: true, rows: 3, placeholder: "mysql-*\nlinux-image-*", hint: "Ein Paketname oder Muster mit * pro Zeile. Gilt auch für „Sicherheitsupdates installieren“ von Hand." },
      { name: "notes", label: "Notizen", type: "textarea", value: g.notes || "", wide: true, rows: 2 },
    ],
    onMount: (dlg) => {
      const sel = (n) => qs(`[name="${n}"]`, dlg), box = (n) => qs(`[data-field="${n}"]`, dlg);
      const sync = () => ["docker", "apps"].forEach((k) => {
        const on = !!sel(k).value, own = on && sel(`${k}_own`).value === "own";
        box(`${k}_own`).hidden = !on;
        [`html_${k}days`, `${k}_start`, `${k}_duration`].forEach((n) => { box(n).hidden = !own; });
      });
      ["docker", "apps", "docker_own", "apps_own"].forEach((n) => sel(n).addEventListener("change", sync));
      sync();
    },
    submit: async (v, dlg) => {
      const chosenDays = (attr) => qsa(attr, dlg).filter((c) => c.checked).map((c) => Number(c.value));
      const days = chosenDays("[data-day]");
      if (!days.length) throw Object.assign(new Error("Bitte mindestens einen Wochentag wählen."), { fields: { days: "Bitte mindestens einen Wochentag wählen." } });
      const lanes = {};
      for (const [k, what] of [["docker", "Container"], ["apps", "Anwendungen"]]) {
        const own = !!v[k] && v[`${k}_own`] === "own", ds = chosenDays(`[data-lday="${k}"]`), text = `Bitte mindestens einen Wochentag für die ${what} wählen.`;
        if (own && !ds.length) throw Object.assign(new Error(text), { fields: { [`${k}_days`]: text } });
        Object.assign(lanes, { [`${k}_own`]: own, [`${k}_days`]: own && ds.length < 7 ? ds : [], [`${k}_start`]: own ? v[`${k}_start`] : "", [`${k}_duration`]: own ? Number(v[`${k}_duration`]) : 0 });
      }
      const body = { ...g, name: v.name, mode: v.mode, days: days.length === 7 ? [] : days, start: v.start, duration: Number(v.duration), reboot: v.reboot, reboot_pve: !!v.reboot_pve, restart_services: !!v.restart_services, full_upgrade: v.full_upgrade || "", docker: v.docker || "", apps: v.apps || "", ...lanes, winget: v.winget || "", drivers: !!v.drivers, delay: Number(v.delay), after: v.after || "", after_days: v.after ? Number(v.after_days) : 0, exclude: String(v.exclude).split(/[\s,]+/).filter(Boolean), notes: v.notes };
      const now = isNew ? await POST("/api/groups", body) : await PUT(`/api/groups/${enc(g.id)}`, body);
      if (hostBoxes) {
        const chosen = qsa("[data-member]", dlg).filter((c) => c.checked).map((c) => c.dataset.member), removed = [...members].filter((id) => !chosen.includes(id));
        if (chosen.length) await POST("/api/hosts/group", { ids: chosen, group_id: now.id });
        if (removed.length && now.id !== "default") await POST("/api/hosts/group", { ids: removed, group_id: "default" });
      }
      toast("Richtlinie gespeichert.");
      if (done) await done();
    },
  });
}

PAGES["/policies"] = async (el, token) => {
  const load = async () => {
    const r = await GET("/api/groups");
    if (token !== pageToken) return;
    const hosts = r.hosts || [], groups = r.groups || [];
    const card = (g) => {
      const members = hosts.filter((h) => h.group_id === g.id).sort(byName), nameOf = (id) => ((groups.find((x) => x.id === id) || {}).name || "?");
      const next = (ts) => (ts ? ` <span class="pk-muted">nächstes ${esc(fmtNext(ts))}</span>` : "");
      const lane = (k) => !g[k] ? "nur von Hand" : g[`${k}_own`] ? `${esc(windowText({ days: g[`${k}_days`] || [], start: g[`${k}_start`], duration: g[`${k}_duration`] }))}${next(g[`${k}_next`])}` : "im Paket-Fenster, nach den Updates";
      return panel("", `<div class="pk-panel__head"><h2 class="pk-panel__title pa-title"><span class="pk-break--any">${esc(g.name)}</span> ${modeTag(g.mode)}${g.builtin && g.name !== "Standard" ? tag("Standard") : ""}</h2>
          <div class="pk-actions">${act(`data-edit="${esc(g.id)}"`, "pencil", `Richtlinie ${g.name} bearbeiten`)}${g.builtin ? "" : act(`data-del="${esc(g.id)}"`, "trash", `Richtlinie ${g.name} löschen`, "pk-iconbtn--red")}</div></div>
        ${kv([
    ["Pakete", g.mode === "off" ? "nur melden, kein Wartungsfenster" : esc(windowText(g)) + next(g.next)],
    ["Container", lane("docker")],
    ["Web-Anwendungen", lane("apps") + (g.apps === "all" ? " (mit Plugins, Themes und Apps)" : "")],
    ["Neustart", g.reboot === "needed" ? `wenn erforderlich${g.reboot_pve ? ", auch Proxmox einzeln" : ""}` : "nie automatisch"],
    ["Dienste", g.restart_services ? "betroffene neu starten" : "nicht neu starten"],
    g.mode === "all" && !g.delay && g.full_upgrade ? ["Zurückgehaltene Pakete", g.full_upgrade === "remove" ? "automatisch, auch mit Entfernungen" : "automatisch, ohne Entfernungen"] : null,
    g.delay ? ["Zurückhalten", plural(g.delay, "Tag", "Tage")] : null,
    g.after ? ["Rollout nach", `${esc(nameOf(g.after))}, ${plural(g.after_days, "Tag", "Tage")}`] : null,
    g.winget || g.drivers ? ["Windows", `winget ${{ "": "mit „Alle Updates“", always: "auch bei „Sicherheitsupdates“", never: "nie" }[g.winget || ""]}${g.drivers ? ", Treiber" : ""}`] : null,
    (g.exclude || []).length ? ["Ausgeschlossen", g.exclude.map((x) => `<code>${esc(x)}</code>`).join(" ")] : null,
    ["Clients", members.length ? `${members.length}: ${members.map((h) => `<a href="${esc(hostHref(h.id))}" data-go>${esc(h.name)}</a>`).join(", ")}` : "keine"],
    g.notes ? ["Notizen", `<span class="pa-pre">${esc(g.notes)}</span>`] : null,
  ])}`);
    };
    redraw(el, pageHead("Update-Richtlinien", "Jeder Client gehört zu genau einer Richtlinie. Sie legt fest, ob und wann Updates automatisch installiert werden und ob der Client danach neu starten darf.",
      `<button class="pk-btn" type="button" data-new>${icon("plus")} Richtlinie anlegen</button>`) + `<div class="pk-grid pk-grid--l">${groups.map(card).join("")}</div>`);
    qs("[data-new]", el).onclick = () => groupDialog(null, hosts, load, groups);
    qsa("[data-edit]", el).forEach((b) => b.onclick = () => groupDialog(groups.find((g) => g.id === b.dataset.edit), hosts, load, groups));
    qsa("[data-del]", el).forEach((b) => b.onclick = async () => {
      const g = groups.find((x) => x.id === b.dataset.del), names = hosts.filter((h) => h.group_id === g.id).map((h) => h.name);
      if (await confirmDialog({ title: `Richtlinie ${g.name} löschen?`, text: names.length ? `Ihre Clients kommen in die Standard-Richtlinie: ${esc(nameList(names))}.` : "Kein Client gehört zu ihr.", button: "Löschen", tone: "red" }))
        run(b, async () => { await DEL(`/api/groups/${enc(g.id)}`); await load(); }, `Richtlinie ${g.name} gelöscht.`);
    });
  };
  el.innerHTML = pageHead("Update-Richtlinien") + loadingPanel();
  await load();
  every(60000, token, load);
};

// ---------- agents & SSH ----------
const ARCH_LABELS = { __proto__: null, amd64: "x86-64 (amd64)", arm64: "ARM64" };
PAGES["/agents"] = async (el, token) => {
  const agentPanel = (r) => {
    const agents = [...(r.agents || [])].sort(byName);
    return panel("Angemeldete Agents", agents.length ? tableWrap(sortTh("Client") + sortTh("Zustand") + sortTh("Betriebssystem", "pk-col-800") + sortTh("Agent") + sortTh("Letzter Kontakt"), agents.map((h) => `<tr data-href="${esc(hostHref(h.id))}"><td class="pk-break--any">${hostLink(h.id, h.name)}</td>
        <td data-label="Zustand">${hostPill(h.state, h.away)}</td><td data-label="System" class="pk-col-800 pk-break--any">${esc(h.os || "—")}</td>
        <td data-label="Agent" class="pk-break--any">${esc(h.agent_version || "—")}${h.agent_version && r.version && h.agent_version !== r.version ? ` ${r.auto_update ? pill("Wird aktualisiert", "blue", true) : pill("Andere Version", "yellow")}` : ""}</td>
        <td data-label="Letzter Kontakt" data-value="${int(h.last_seen)}">${ago(h.last_seen)}</td></tr>`).join("")) : empty("Noch kein Agent angemeldet", "Führe den Befehl oben auf einem Client aus, er erscheint hier nach wenigen Sekunden.", "", "desktop"), { flush: true, count: agents.length });
  };
  const locked = (text) => callout("", "In der Demo nicht zu sehen", text);
  const load = async () => {
    const r = await GET("/api/agents");
    if (token !== pageToken) return;
    const bins = r.binaries || [];
    const insecure = r.insecure_url && callout("yellow", "HTTPS-Adresse fehlt", 'Agents verbinden sich nur über HTTPS. Unter <a href="/settings" data-go>Einstellungen</a> die https://-Adresse dieses Servers eintragen.');
    const command = (cmd) => state.locked ? locked("Hier steht sonst der fertige Befehl mit Serveradresse und Anmeldeschlüssel zum Kopieren.") : cmd ? codeBlock(cmd)
      : insecure || callout("yellow", "Agent-Dateien fehlen", "Im Docker-Image liegen sie unter /opt/pk95patch/agents. Ohne Image: <code>make agents</code>.");
    // one card per system: the way in and the way out again
    const system = (title, how, install, cmd, remove, uninstall) => panel(title, `<div class="pk-stack"><h3><b>Installieren</b></h3><p>${install}</p>${command(cmd)}
        <div class="pa-section pk-stack"><h3><b>Deinstallieren</b></h3><p>${remove} Danach in PK95 Patch den Client öffnen und unter „Mehr“ entfernen.</p>${codeBlock(uninstall)}</div></div>`, { actions: tag(how) });
    el.innerHTML = pageHead("Agents & SSH", "Der Agent ist der empfohlene Weg: Er meldet sich selbst per HTTPS, auch hinter Firewall und NAT. Linux-Clients gehen auch ohne Agent per SSH.")
      + `<div class="pk-grid pk-grid--l">${system("Agent für Linux", "im Terminal als root", "Für Debian, Ubuntu, Proxmox, Rocky, Alma, RHEL und Fedora mit systemd. Der Befehl richtet den Dienst <code>pk95patch-agent</code> ein, der Client erscheint nach wenigen Sekunden unten in der Liste.", r.command,
        "Entfernt Dienst, Programm und Zugangsdaten. Eigene Skripte unter <code>/etc/pk95patch/hooks</code> bleiben liegen.", r.uninstall)}
        ${system("Agent für Windows", "in PowerShell als Administrator", "Für Windows 10 und 11 sowie Server 2016 und neuer. Der Agent läuft danach als Dienst. Windows Update lädt nur noch herunter, installiert wird über PK95 Patch.", r.command_windows,
        "Entfernt Dienst, Programm und Zugangsdaten, auch eigene Skripte unter <code>C:\\ProgramData\\PK95Patch\\hooks</code>. Windows Update installiert dann wieder selbst.", r.uninstall_windows)}</div>
      ${panel("Ohne Agent per SSH", `<div class="pk-stack"><p>Öffentlichen Schlüssel von PK95 Patch beim Benutzer root (oder einem Benutzer mit sudo ohne Passwort) hinterlegen, dann den Client hinzufügen.</p>
          ${state.locked ? locked("Hier steht sonst der Befehl, der den öffentlichen Schlüssel auf dem Client hinterlegt.") : `${codeBlock(sshCommand(r.public_key))}<p class="pk-muted">Fingerabdruck des Schlüssels: <span class="pk-mono pk-break--any">${esc(r.key_fingerprint)}</span>. Den Host-Schlüssel jedes Clients merkt sich PK95 Patch beim ersten Kontakt.</p>`}
          <p class="pk-muted">Wieder trennen: den Client in PK95 Patch entfernen und die Zeile mit dem Schlüssel auf dem Client aus <code>~/.ssh/authorized_keys</code> löschen.</p>
          <div class="pk-actions"><button class="pk-btn pk-btn--plain" type="button" data-add>${icon("plus")} Client per SSH hinzufügen</button></div></div>`, { actions: tag("nur Linux") })}
      <div class="pk-stack" data-agents>${agentPanel(r)}</div>
      ${panel("Anmeldung der Agents", kv([
    ["Anmeldeschlüssel", `${state.locked ? "in der Demo nicht sichtbar" : r.enroll_key ? copyValue(r.enroll_key) : "—"}<div class="pk-muted">Nur für die Installation. Jeder Agent bekommt danach eigene Zugangsdaten.</div>`],
    ["Server-Adresse", `<span class="pk-mono pk-break--any">${esc(r.server_url || "—")}</span><div class="pk-muted">So erreichen die Agents diesen Server. Ändern unter <a href="/settings" data-go>Einstellungen</a>.</div>`],
    ["Fingerabdruck", `<span class="pk-mono pk-break--any">${esc(r.fingerprint || "—")}</span><div class="pk-muted">Der Agent prüft das Zertifikat dieses Servers anhand des Fingerabdrucks.</div>`],
    ["Version", esc(r.version || "—")],
    ["Agent-Updates", r.auto_update ? `${pill("Aktiv", "green")} <span class="pk-muted">Agents aktualisieren sich selbst auf diese Version.</span>` : `${pill("Deaktiviert")} <span class="pk-muted">Einschalten unter <a href="/settings" data-go>Einstellungen</a>.</span>`],
  ]), { actions: `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-rotate>${icon("key")} Schlüssel neu erzeugen</button>` })}
      ${panel("Agent-Dateien", tableWrap(th("System") + th("Datei") + th("Größe", "pk-table__num") + th("SHA-256", "pk-col-800") + `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`, bins.map((b) => `<tr${b.available ? "" : ' class="pk-table__off"'}><td><b>${b.os === "windows" ? "Windows" : "Linux"}</b><small>${esc(ARCH_LABELS[b.arch] || b.arch)}</small></td>
          <td data-label="Datei" class="pk-mono pk-break--any">${esc(b.file)}</td><td data-label="Größe" class="pk-table__num pk-nowrap">${b.available ? esc(fmtBytes(b.size)) : "—"}</td>
          <td data-label="SHA-256" class="pk-mono pk-col-800 pk-break--any">${b.sha256 ? esc(b.sha256) : NONE}</td>
          <td class="pk-table__act">${state.locked ? "" : b.available ? `<a class="pk-iconbtn" href="/agent/download/${enc(b.os)}/${enc(b.arch)}" download ${tip(`${b.file} herunterladen`)}>${icon("download")}</a>` : pill("Fehlt", "red")}</td></tr>`).join("")),
    { flush: true, foot: "<span>Manuell: <code>PK95PATCH_KEY=SCHLÜSSEL pk95patch-agent install --server URL --fingerprint SHA256</code>. Lokal testen: <code>pk95patch-agent scan</code>.</span>" })}
      ${panel("Eigene Skripte vor und nach Updates", `<div class="pk-stack"><p>Skripte, die du auf dem Client ablegst, laufen bei jeder Installation (auch per Richtlinie und im Patchplan), z. B. um eine Anwendung in den Wartungsmodus zu setzen. PK95 Patch schickt selbst nie Befehle; es führt nur aus, was auf dem Client liegt.</p>${kv([
    ["Linux", '<code>/etc/pk95patch/hooks/pre-upgrade.d/</code>, <code>post-upgrade.d/</code>, <code>pre-reboot.d/</code><div class="pk-muted">ausführbar, Eigentümer root, nicht für Gruppe oder andere beschreibbar</div>'],
    ["Windows", '<code>C:\\ProgramData\\PK95Patch\\hooks\\pre-upgrade.d\\</code> und so weiter<div class="pk-muted"><code>.ps1</code>, <code>.cmd</code>, <code>.bat</code>; nur für Administratoren änderbar</div>'],
    ["Ablauf", "Nach Namen sortiert, je höchstens 10 Minuten. Schlägt ein Vorher-Skript fehl (Exit-Code nicht 0), wird nichts installiert und nicht neu gestartet. Nachher-Skripte laufen immer, Fehler stehen im Auftrag. Umgebung: <code>PK95_PHASE</code>, <code>PK95_PACKAGES</code>, <code>PK95_RESULT</code>."],
  ])}</div>`)}`;
    qs("[data-add]", el).onclick = addHost;
    qs("[data-rotate]", el).onclick = async (e) => {
      const btn = e.currentTarget;
      if (await confirmDialog({ title: "Neuen Anmeldeschlüssel erzeugen?", text: "Der bisherige Schlüssel funktioniert danach nicht mehr für neue Installationen. Angemeldete Agents bleiben verbunden.", button: "Neu erzeugen", tone: "" }))
        run(btn, async () => { await POST("/api/agents/key"); await load(); }, "Neuer Anmeldeschlüssel erzeugt.");
    };
  };
  el.innerHTML = pageHead("Agents & SSH") + loadingPanel();
  await load();
  every(10000, token, async () => {
    const r = await GET("/api/agents"), box = qs("[data-agents]", el);
    if (token === pageToken && box) redraw(box, agentPanel(r));
  });
};
