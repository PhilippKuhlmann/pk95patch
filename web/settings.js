// Settings, updates of PK95 Patch itself, the own account and notifications.
"use strict";

// ---------- tabs with their own address ----------
const linkTabs = (base, tabs, cur, label) => `<div class="pk-tabs" role="tablist" aria-label="${esc(label)}">${tabs.map(([k, l]) => `<a role="tab" href="${base}${k ? "/" + k : ""}" data-go data-tab="${k}" aria-selected="${k === cur}" tabindex="${k === cur ? 0 : -1}">${esc(l)}</a>`).join("")}</div>`;
// bindLinkTabs: the arrow keys open a tab as well; staying (unsaved input) keeps the tab of the page marked
function bindLinkTabs(el, cur) {
  const bar = qs(".pk-tabs", el), all = qsa('[role="tab"]', bar), mark = (t) => all.forEach((x) => { x.setAttribute("aria-selected", String(x === t)); x.tabIndex = x === t ? 0 : -1; });
  const own = all.find((x) => x.dataset.tab === cur);
  bar.addEventListener("click", (e) => { if (e.target.closest("a")) setTimeout(() => mark(own)); }); // after the kit has marked the clicked one
  bar.addEventListener("keydown", (e) => {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!step) return;
    e.preventDefault(); e.stopPropagation();
    go(all[(all.indexOf(own) + step + all.length) % all.length].getAttribute("href")).then(() => { const now = qs('#page .pk-tabs [aria-selected="true"]'); if (now) now.focus(); });
  });
  own.scrollIntoView({ block: "nearest", inline: "center" });
}
const tabOf = (base, tabs) => {
  const k = location.pathname.slice(base.length).replace(/^\//, "").split("/")[0];
  return (tabs.find((t) => t[0] === k) || tabs[0])[0];
};
const switchBtn = (attr, on, label, off = false) => `<button class="pk-switch" type="button" role="switch" ${attr} data-pk-remote aria-checked="${on}" aria-label="${esc(label)}"${off ? " disabled" : ""}></button>`;
const setting = (title, hint, control) => `<div class="pk-setting"><div>${esc(title)}${hint ? `<small>${esc(hint)}</small>` : ""}</div>${control}</div>`;

// ---------- updates of PK95 Patch itself ----------
// The server only asks; a helper with root rights installs (internal/selfupdate). While an update
// runs the panel polls, waits through the restart and reloads the page in the new version.
const UPD_STEPS = { __proto__: null, download: "Die neue Version wird geladen.", verify: "Signatur und Prüfsummen stimmen, die neue Version wird vorbereitet.", restart: "Der Server startet neu." };
async function updatePanel(box, alive) {
  let info = await GET("/api/update"), polling = false, away = false;
  if (!alive()) return;
  const draw = () => {
    const i = info, busyNow = i.phase === "requested" || i.phase === "running", setup = i.available && !i.helper && i.source && !busyNow;
    let phase = "";
    if (busyNow) phase = callout("", `Update auf ${i.phase_version} läuft`, `${away ? UPD_STEPS.restart : i.phase === "requested" ? "Der Update-Helfer beginnt gleich." : UPD_STEPS[i.step] || ""} Die Seite lädt danach von selbst neu.`);
    else if (i.phase === "failed" && i.phase_version !== i.current) phase = callout("red", `Update auf ${i.phase_version} fehlgeschlagen`, `${esc(i.phase_error)} ${i.restored ? `Die bisherige Version ${esc(i.current)} wurde zurückgeholt und läuft.` : `Es läuft weiterhin ${esc(i.current)}.`}`);
    keepView(box, () => { box.innerHTML = phase + panel("PK95 Patch", `<div class="pk-stack">${kv([
      ["Installiert", esc(i.current)],
      ["Neueste Version", i.latest ? `${esc(i.latest)} ${busyNow ? "" : i.available ? pill("Update verfügbar", "yellow") : pill("Aktuell", "green")}${i.released ? ` <span class="pk-muted">vom ${esc(fmtTime(i.released, true))}</span>` : ""}` : '<span class="pk-muted">noch nicht nachgesehen</span>'],
      ["Zuletzt nachgesehen", `${i.checked ? esc(fmtTime(i.checked, true)) : "—"}${i.error ? `<div class="pa-red">${esc(i.error)}</div>` : ""}`],
    ])}
      ${i.available && i.notes ? `<div><b>Neu in ${esc(i.latest)}</b><p class="pa-pre">${esc(i.notes)}</p></div>` : ""}
      ${setup ? (i.container ? `<div><b>Im Container aktualisieren</b><p>Ein Container kann sich nicht selbst austauschen. Im Ordner der compose-Datei ausführen:</p></div>${codeBlock("docker compose pull && docker compose up -d")}`
        : `<div><b>Installation per Klick einrichten</b><p>PK95 Patch darf sein eigenes Programm nicht ändern. Das übernimmt ein Helfer mit Root-Rechten, der nur signierte, neuere Versionen annimmt. Einmalig auf diesem Server als root ausführen, danach die Seite neu laden:</p></div>${codeBlock("pk95patch update-helper install")}`) : ""}
      ${!busyNow && i.reason && (!i.source || (i.available && i.helper && !i.can_install)) ? `<p class="pk-muted">${esc(i.reason)}</p>` : ""}
      <div class="pk-actions pk-actions--end"><button class="pk-btn pk-btn--plain" type="button" data-upd-check${busyNow || !i.source ? " disabled" : ""}>${icon("refresh")} Nach Updates suchen</button>
        ${i.available && (i.helper || !setup) ? `<button class="pk-btn" type="button" data-upd-install${i.can_install ? "" : " disabled"}>${icon("download")} Version ${esc(i.latest)} installieren</button>` : ""}</div></div>`)
      + (i.source ? panel("Automatik", `<div>${setting("Alle 12 Stunden nach neuen Versionen sehen", "Übertragen wird nur die Versionsnummer, an GitHub. Ruht, solange der Abgleich mit OSV.dev und endoflife.date abgeschaltet ist.", switchBtn('data-sw="auto_check"', i.auto_check, "Alle 12 Stunden nach neuen Versionen sehen"))}
        ${i.helper ? setting("Neue Versionen automatisch installieren", "Der Server startet dabei neu und ist etwa eine halbe Minute nicht erreichbar. Startet die neue Version nicht, kommt die bisherige zurück.", switchBtn('data-sw="auto_install"', i.auto_install, "Neue Versionen automatisch installieren")) : ""}
        ${i.helper && i.auto_install ? `${setting("Täglich ab", "Zwei Stunden lang. Laufende Aufträge, ein laufender Proxmox-Patchplan und Sperrzeiten für alle Richtlinien gehen vor, dann klappt es am nächsten Tag.", `<input type="time" class="pk-input pa-time" data-auto-start value="${esc(i.auto_start)}" aria-label="Täglich ab">`)}
          ${i.auto_check ? "" : callout("yellow", "Pausiert", "Ohne die regelmäßige Suche nach neuen Versionen wird nichts automatisch installiert.")}
          ${i.auto_held ? callout("yellow", `Version ${i.latest} wird nicht noch einmal automatisch versucht`, "Der letzte Versuch ist fehlgeschlagen. Du kannst sie oben von Hand installieren, sonst geht es mit der nächsten Version weiter.") : ""}` : ""}</div>`) : ""); });
    const ib = qs("[data-upd-install]", box);
    if (ib) ib.onclick = async () => {
      if (!await confirmDialog({ title: `PK95 Patch ${i.latest} installieren?`, text: "Der Server startet dabei neu und ist etwa eine halbe Minute nicht erreichbar. Startet die neue Version nicht, kommt die bisherige zurück. Danach aktualisieren sich die Agents.", button: "Installieren", tone: "" })) return;
      await run(ib, async () => { info = await POST("/api/update/install"); draw(); poll(); });
    };
    qs("[data-upd-check]", box).onclick = (e) => run(e.currentTarget, async () => { info = await POST("/api/update/check"); draw(); if (!info.error && !info.available) toast("PK95 Patch ist aktuell."); });
    qsa("[data-sw]", box).forEach((b) => b.onclick = () => run(b, async () => {
      const on = b.getAttribute("aria-checked") !== "true", key = b.dataset.sw;
      info = await PUT("/api/update", key === "auto_install" ? { auto_install: on, auto_start: info.auto_start } : { auto_check: on });
      setTimeout(draw);
    }, "Gespeichert."));
    // the time is saved when the field is left: "change" comes with every digit
    const at = qs("[data-auto-start]", box);
    if (at) at.addEventListener("focusout", () => setTimeout(() => {
      if (!at.isConnected || (at.parentElement.contains(document.activeElement))) return;
      if (!at.value) at.value = info.auto_start;
      if (at.value !== info.auto_start) run(null, async () => { try { info = await PUT("/api/update", { auto_start: at.value }); } finally { at.value = info.auto_start; } }, "Gespeichert.");
    }));
  };
  const poll = () => {
    if (polling) return;
    polling = true;
    const before = info.current;
    const next = async () => {
      if (!alive()) return;
      try {
        const n = await GET("/api/update");
        away = false;
        // the helper still watches the new version for some seconds
        if (n.current !== before && n.phase !== "running") { location.reload(); return; }
        info = { ...n, current: before };
        if (n.phase !== "requested" && n.phase !== "running") { polling = false; info = n; draw(); return; }
      } catch (e) {
        if (e.status === 401) return;
        away = true;
      }
      if (!alive()) return;
      draw();
      setTimeout(next, 2000);
    };
    setTimeout(next, 1000);
  };
  draw();
  if (info.phase === "requested" || info.phase === "running") poll();
}

// ---------- settings ----------
const SET_TABS = [["", "Allgemein"], ["update", "Aktualisierung"], ["account", "Anmeldung"], ["system", "System"]];
const SET_PAGES = {};

PAGES["/settings"] = async (el, token) => {
  // older links pointed at the update panel with #update
  if (location.hash === "#update" && location.pathname === "/settings") history.replaceState({}, "", "/settings/update");
  const cur = tabOf("/settings", SET_TABS), r = await GET("/api/settings");
  if (token !== pageToken) return;
  el.innerHTML = pageHead("Einstellungen") + linkTabs("/settings", SET_TABS, cur, "Bereiche der Einstellungen") + `<div class="pk-stack pk-narrow" data-body></div>`;
  bindLinkTabs(el, cur);
  GET("/api/update").then((u) => { const t = qs('[data-tab="update"]', el); if (t && u.available) t.insertAdjacentHTML("beforeend", ' <span class="pk-count pa-count--yellow" aria-label="Update verfügbar">1</span>'); }).catch(() => {});
  await SET_PAGES[cur](qs("[data-body]", el), r, token);
};

SET_PAGES[""] = async (box, r) => {
  const s = r.settings;
  box.innerHTML = panel("Allgemein", `<form class="pk-form" data-general novalidate>${formError()}
      ${field({ name: "instance", label: "Name dieser Installation", value: r.env_instance || s.instance, hint: r.env_instance ? "Gesetzt über PK95PATCH_INSTANCE." : "Erscheint oben neben dem Logo, z. B. der Kundenname.", wide: true })}
      ${field({ name: "public_url", label: "Adresse für Agents", value: r.env_public_url || s.public_url, mono: true, wide: true, placeholder: "https://patch.example.de:8445", hint: r.env_public_url ? "Gesetzt über PK95PATCH_PUBLIC_URL." : "Leer = aus der Adresse im Browser." })}
      ${field({ name: "scan_interval", label: "Clients prüfen alle … Stunden", type: "number", value: s.scan_interval, min: 1, max: 48, hint: "Wie oft Paketlisten und verfügbare Updates gelesen werden." })}
      ${field({ name: "keep_days", label: "Verlauf aufbewahren (Tage)", type: "number", value: s.keep_days, min: 7, max: 3650 })}
      ${field({ name: "agent_update", type: "checkbox", label: "Agents automatisch aktualisieren", value: !s.no_agent_update, wide: true, hint: "Läuft ein Agent mit einer anderen Version als dieser Server, lädt er die neue Version (SHA-256 geprüft), tauscht sich aus und startet neu, nur wenn gerade kein Auftrag läuft." })}
      ${field({ name: "online", type: "checkbox", label: "Sicherheitslücken und Support-Ende abgleichen", value: s.online, wide: true, hint: "Fragt OSV.dev und endoflife.date nach den Versionen der wichtigen Pakete (nur Paketname, Version und Distribution werden übertragen)." })}
      ${saveRow()}</form>`);
  formSubmit(qs("form", box), async (v) => {
    const body = { ...s, ...v, scan_interval: Number(v.scan_interval), keep_days: Number(v.keep_days), no_agent_update: !v.agent_update };
    delete body.agent_update;
    await PUT("/api/settings", body);
    Object.assign(s, body);
    if (!r.env_instance) setInstance(v.instance);
    toast("Gespeichert.");
  });
};

SET_PAGES.update = async (box, r, token) => {
  box.innerHTML = loadingPanel();
  await updatePanel(box, () => token === pageToken);
};

SET_PAGES.account = async (box, r) => {
  const hours = (m) => m < 60 ? `${m} Minuten` : m === 60 ? "1 Stunde" : `${m / 60} Stunden`, sorted = (l) => l.slice().sort((a, b) => a - b);
  box.innerHTML = panel("Passwort ändern", `<form class="pk-form" data-pw novalidate>${formError()}
      ${field({ name: "old", label: "Aktuelles Passwort", type: "password", autocomplete: "current-password", required: true })}
      ${field({ name: "new", label: "Neues Passwort", type: "password", autocomplete: "new-password", required: true, hint: "Mindestens 10 Zeichen. Passkeys bleiben gültig." })}
      ${saveRow("Passwort ändern")}</form>`)
    + `<div class="pk-stack" data-passkeys></div>`
    + panel("Abmeldung", `<form class="pk-form" data-sessions novalidate>${formError()}
      ${field({ name: "idle_minutes", label: "Ohne Benutzung abmelden nach", type: "select", value: r.sessions.idle_minutes, options: sorted(r.session_choices.idle_minutes).map((m) => [m, hours(m)]), hint: "Seiten, die sich selbst aktualisieren, zählen nicht als Benutzung. Zwei Minuten vorher fragt die Oberfläche nach." })}
      ${field({ name: "max_hours", label: "Höchstens angemeldet", type: "select", value: r.sessions.max_hours, options: sorted(r.session_choices.max_hours).map((h) => [h, h % 24 ? `${h} Stunden` : h === 24 ? "1 Tag" : `${h / 24} Tage`]), hint: "Danach ist eine neue Anmeldung nötig, auch bei Benutzung." })}
      ${saveRow()}</form>`);
  const pf = qs("[data-pw]", box);
  formSubmit(pf, async (v) => { await POST("/api/account/password", v); pf.reset(); toast("Passwort geändert."); });
  formSubmit(qs("[data-sessions]", box), async (v) => { await PUT("/api/settings/sessions", { idle_minutes: Number(v.idle_minutes), max_hours: Number(v.max_hours) }); toast("Gespeichert. Gilt sofort für alle Anmeldungen."); });
  await passkeyPanel(qs("[data-passkeys]", box));
};

async function passkeyPanel(box) {
  if (state.locked) { // public demo: one account for everybody
    box.innerHTML = panel("Passkeys", callout("", "In der Demo nicht möglich", "Sonst meldest du dich hier mit Fingerabdruck, Gesicht oder Geräte-PIN an statt mit dem Passwort."));
    return;
  }
  const list = (await GET("/api/account/passkeys")).passkeys || [], problem = passkeyProblem();
  redraw(box, panel("Passkeys", `<div class="pk-pad pk-stack"><p>Anmelden mit Fingerabdruck, Gesicht oder Geräte-PIN statt mit dem Passwort. Das Passwort funktioniert weiterhin.</p>${problem ? callout("yellow", "Hier nicht möglich", esc(problem)) : ""}</div>
    ${list.length ? tableWrap(sortTh("Name") + sortTh("Angelegt") + sortTh("Zuletzt benutzt") + `<th class="pk-table__act"><span class="pk-sr">Aktionen</span></th>`, list.map((p) => `<tr><td class="pk-break--any"><b>${esc(p.name)}</b>${p.origin === location.origin ? "" : `<small>gilt nur für ${esc(p.origin)}</small>`}</td>
      <td data-label="Angelegt" class="pk-nowrap" data-value="${int(p.created)}">${esc(fmtTime(p.created, true))}</td><td data-label="Zuletzt benutzt" data-value="${int(p.last_used)}">${p.last_used ? ago(p.last_used) : "noch nicht"}</td>
      <td class="pk-table__act">${act(`data-pk-del="${esc(p.id)}"`, "trash", `Passkey ${p.name} entfernen`, "pk-iconbtn--red")}</td></tr>`).join("")) : nothing("Noch kein Passkey eingerichtet.")}`,
  { flush: true, actions: problem ? "" : `<button class="pk-btn pk-btn--plain pk-btn--small" type="button" data-pk-add>${icon("plus")} Passkey hinzufügen</button>` }));
  const add = qs("[data-pk-add]", box);
  if (add) add.onclick = () => formDialog({
    title: "Passkey hinzufügen", cls: "", button: "Weiter", text: "Danach fragt dein Browser, wo der Passkey gespeichert wird: auf diesem Gerät, im Passwortmanager oder auf einem Sicherheitsschlüssel.",
    fields: [{ name: "name", label: "Name", value: deviceName(), wide: true, placeholder: "z. B. MacBook", hint: "Damit du ihn später wiedererkennst." },
      { name: "password", label: "Aktuelles Passwort", type: "password", autocomplete: "current-password", wide: true, required: true }],
    submit: async (v) => { await passkeyCreate(v.name, v.password); toast("Passkey hinzugefügt."); passkeyPanel(box).catch(toastErr); },
  });
  qsa("[data-pk-del]", box).forEach((b) => b.onclick = async () => {
    const p = list.find((x) => String(x.id) === b.dataset.pkDel);
    if (await confirmDialog({ title: `Passkey ${p.name} entfernen?`, text: "Damit ist dann keine Anmeldung mehr möglich; alle anderen Geräte werden abgemeldet. Im Passwortmanager oder auf dem Gerät bleibt der Eintrag stehen, dort bitte selbst löschen.", button: "Entfernen", tone: "red" }))
      run(b, async () => { await DEL(`/api/account/passkeys/${enc(p.id)}`); setTimeout(() => passkeyPanel(box).catch(toastErr)); }, "Passkey entfernt.");
  });
}

SET_PAGES.system = async (box, r) => {
  const sys = r.system || {};
  box.innerHTML = (sys.cert_untrusted ? callout("yellow", "Eigenes Zertifikat ohne Vertrauen", "Dieser Server vertraut dem Zertifikat nicht (unbekannte CA, fehlende Zwischenzertifikate oder abgelaufen). Neue Agents merken sich deshalb genau dieses Zertifikat und verlieren nach dessen Erneuerung den Kontakt. Die CA auf Server und Clients hinterlegen, den Server neu starten und erst dann Agents installieren.") : "")
    + panel("System", kv([
      ["Version", `PK95 Patch ${esc(sys.version)}${sys.demo ? " " + tag("Demo") : ""}`],
      ["Rechner", esc(sys.hostname)],
      ["Datenverzeichnis", `<span class="pk-mono pk-break--any">${esc(sys.data_dir)}</span>`],
      ["Zeitzone", `${esc(sys.time_zone)}<div class="pk-muted">Wartungsfenster gelten in dieser Zeit (Umgebungsvariable TZ).</div>`],
      ["HTTPS", sys.tls ? `${pill("Aktiv", "green")}<div class="pk-mono pk-break--any">${esc(sys.fingerprint)}</div>` : "aus (hinter Reverse-Proxy)"],
      ["SSH-Schlüssel", `<span class="pk-mono pk-break--any">${esc(r.key_fingerprint || "in der Demo nicht sichtbar")}</span><div class="pk-muted">Datei ssh_ed25519 im Datenverzeichnis</div>`],
    ]));
};

// ---------- notifications ----------
const NOTIFY_TABS = [["", "Kanäle"], ["events", "Was melden"], ["reports", "Berichte"]];
const NOTIFY_PAGES = {};
const SECRETS = ["smtp_password", "hook_token", "telegram_token"];

PAGES["/notifications"] = async (el, token) => {
  const cur = tabOf("/notifications", NOTIFY_TABS), r = await GET("/api/settings");
  if (token !== pageToken) return;
  el.innerHTML = pageHead("Benachrichtigungen", "Was innerhalb von 30 Sekunden anfällt, kommt als eine Nachricht, nach einem Wartungsfenster also keine Flut.")
    + linkTabs("/notifications", NOTIFY_TABS, cur, "Bereiche der Benachrichtigungen") + `<div class="pk-stack pk-narrow" data-body></div>`;
  bindLinkTabs(el, cur);
  const n = r.settings.notify || {};
  // every tab saves the whole notification settings: its own fields over the stored ones
  // (empty secrets stay unchanged as long as the destination does)
  const save = async (v) => { await PUT("/api/settings/notify", { ...n, ...v }); Object.assign(n, v); toast("Benachrichtigungen gespeichert."); };
  NOTIFY_PAGES[cur](qs("[data-body]", el), r, n, save);
};

NOTIFY_PAGES[""] = (box, r, n, save) => {
  const has = r.has || {}, group = (title, fields) => panel(title, `<div class="pk-form">${fields.map(field).join("")}</div>`);
  box.innerHTML = `<form class="pk-stack" novalidate>${formError()}
    ${group("E-Mail", [
    { name: "mail_enabled", label: "Per E-Mail", type: "checkbox", value: n.mail_enabled, wide: true },
    { name: "smtp_host", label: "SMTP-Server", value: n.smtp_host, mono: true, placeholder: "smtp.example.de" },
    { name: "smtp_port", label: "Port", type: "number", value: n.smtp_port || 587 },
    { name: "smtp_security", label: "Verschlüsselung", type: "select", value: n.smtp_security || "starttls", options: [["starttls", "STARTTLS (587)"], ["tls", "TLS (465)"], ["none", "keine"]] },
    { name: "smtp_user", label: "Benutzer", value: n.smtp_user },
    { name: "smtp_password", label: "Passwort", type: "password", placeholder: has.smtp_password ? "unverändert" : "", autocomplete: "new-password" },
    { name: "mail_from", label: "Absender", value: n.mail_from, placeholder: "patch@example.de" },
    { name: "mail_to", label: "Empfänger", value: n.mail_to, placeholder: "ich@example.de, …", wide: true },
    { name: "mail_links", label: "Knopf „Ansehen“ in Mails", type: "checkbox", value: n.mail_links, wide: true, hint: "Nur sinnvoll, wenn die Empfänger sich bei PK95 Patch anmelden können." }])}
    ${group("Telegram", [
    { name: "telegram_enabled", label: "Per Telegram", type: "checkbox", value: n.telegram_enabled, wide: true, hint: "Bot bei @BotFather anlegen (/newbot), Token eintragen und „Chat-ID ermitteln“. Die Seite nennt dann einen Code, den du dem Bot schickst." },
    { name: "telegram_token", label: "Bot-Token", type: "password", mono: true, placeholder: has.telegram_token ? "unverändert" : "123456789:AA…", wide: true, autocomplete: "new-password" },
    { name: "telegram_chat", label: "Chat-ID", value: n.telegram_chat, mono: true, placeholder: "z. B. 123456789 oder -100…", button: "Chat-ID ermitteln", wide: true },
    { type: "html", name: "telegram_found", wide: true, html: '<div class="pa-found" data-tg-chats></div>' }])}
    ${group("Push", [
    { name: "hook_enabled", label: "Per Push (ntfy, Gotify, Webhook)", type: "checkbox", value: n.hook_enabled, wide: true },
    { name: "hook_kind", label: "Art", type: "select", value: n.hook_kind || "ntfy", options: [["ntfy", "ntfy"], ["gotify", "Gotify"], ["json", "Webhook (JSON)"]] },
    { name: "hook_token", label: "Token", type: "password", placeholder: has.hook_token ? "unverändert" : "", hint: "Optional.", autocomplete: "new-password" },
    { name: "hook_url", label: "URL", value: n.hook_url, mono: true, placeholder: "https://ntfy.sh/mein-thema", wide: true }])}
    <div class="pk-panel pk-savebar"><span class="pk-muted">Die Testnachricht prüft die Eingaben, ohne zu speichern.</span><div class="pk-actions"><button class="pk-btn pk-btn--plain" type="button" data-ntest>Testnachricht senden</button><button class="pk-btn" type="submit">Speichern</button></div></div></form>`;
  const nf = qs("form", box), inp = (k) => qs(`[name="${k}"]`, nf);
  const values = () => { const v = formValues(nf); delete v.tg_pick; delete v.telegram_found; v.smtp_port = Number(v.smtp_port) || 587; return v; };
  formSubmit(nf, async () => {
    await save(values());
    // a saved secret is not kept in the page: empty again means "unchanged"
    SECRETS.forEach((k) => { if (inp(k).value) { inp(k).value = ""; inp(k).placeholder = "unverändert"; } n[k] = ""; });
  });
  qs("[data-ntest]", nf).onclick = (e) => run(e.currentTarget, async () => {
    showErrors(nf, null);
    try { await POST("/api/settings/notify/test", { ...n, ...values() }); toast("Testnachricht verschickt."); } catch (err) { showErrors(nf, err); }
  });
  const tgBtn = qs('[data-fbtn="telegram_chat"]', nf), tgBox = qs("[data-tg-chats]", nf);
  // The chat must prove it is ours: only chats that sent this code count (anyone can write to a bot).
  const tgCode = "pk95-" + Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => "abcdefghijkmnpqrstuvwxyz23456789"[b % 32]).join("");
  tgBtn.onclick = () => run(tgBtn, async () => {
    showErrors(nf, null);
    tgBox.innerHTML = "";
    let res;
    try { res = await POST("/api/settings/telegram/chats", { token: inp("telegram_token").value, code: tgCode }); } catch (err) { showErrors(nf, err); return; }
    const chats = res.chats || [];
    const take = (c) => { inp("telegram_chat").value = String(c.id); inp("telegram_enabled").checked = true; markDirty(nf); tgBox.innerHTML = ""; toast(`Chat „${c.title || c.id}“ übernommen, jetzt speichern.`); };
    if (!chats.length) { tgBox.innerHTML = callout("yellow", "Noch kein Chat mit dem Code", `Schick dem Bot in Telegram diesen Befehl, für eine Gruppe oder einen Kanal dort hinein: <code>/pk95 ${esc(tgCode)}</code>. Dann noch einmal „Chat-ID ermitteln“.`); return; }
    if (chats.length === 1) { take(chats[0]); return; }
    const kind = { __proto__: null, private: "Person", group: "Gruppe", supergroup: "Gruppe", channel: "Kanal" };
    tgBox.innerHTML = field({ name: "tg_pick", label: "Welcher Chat?", type: "radio", options: chats.map((c, i) => [i, c.title || String(c.id), `${kind[c.type] || c.type}, ${c.id}`]) });
    qsa('[name="tg_pick"]', tgBox).forEach((x) => x.onchange = () => take(chats[Number(x.value)]));
  });
};

NOTIFY_PAGES.events = (box, r, n, save) => {
  box.innerHTML = panel("Benachrichtigen bei", `<form class="pk-stack" novalidate>${formError()}<p>Was über die eingerichteten Kanäle gemeldet wird. Alles andere steht nur unter <a href="/events" data-go>Ereignisse</a>.</p>
      ${(r.alert_kinds || []).map((k) => field({ name: k.key, label: k.label, type: "checkbox", value: (n.kinds || {})[k.key], hint: k.hint })).join("")}${saveRow()}</form>`);
  formSubmit(qs("form", box), (v) => save({ kinds: v }));
};

NOTIFY_PAGES.reports = (box, r, n, save) => {
  box.innerHTML = panel("Regelmäßig verschicken", `<form class="pk-form" novalidate>${formError()}
      ${field({ name: "digest", label: "Zusammenfassung", type: "select", value: n.digest || "off", options: [["off", "Nein"], ["daily", "Täglich"], ["weekly", "Wöchentlich (montags)"]], hint: "Stand aller Clients: Sicherheitsupdates, Neustarts, behebbare Lücken, Support-Ende, Fehler und was installiert wurde." })}
      ${field({ name: "digest_hour", label: "Uhrzeit", type: "select", value: n.digest_hour ?? 7, options: [...Array(24).keys()].map((h) => [h, `${String(h).padStart(2, "0")}:00 Uhr`]) })}
      ${field({ name: "report", label: "Monatlichen Patch-Bericht als PDF verschicken", type: "checkbox", value: !!n.report, wide: true, hint: "Am 1. des Monats zur gewählten Uhrzeit: Installationen, aktualisierte Pakete pro Client, Neustarts und offene Punkte des Vormonats als PDF-Anhang (Mail, Telegram)." })}
      ${saveRow()}</form>`)
    + panel("Jetzt", `<div>${setting("Zusammenfassung", "Mit den gespeicherten Einstellungen.", `<div class="pk-actions"><a class="pk-btn pk-btn--plain" href="/api/notify/digest" target="_blank" rel="noopener">${icon("eye")} Ansehen</a><button class="pk-btn pk-btn--plain" type="button" data-dsend>${icon("bell")} Jetzt senden</button></div>`)}
      ${setting("Patch-Bericht", "Ein Monat als PDF, zum Herunterladen oder Verschicken.", `<button class="pk-btn pk-btn--plain" type="button" data-report>${icon("download")} Patch-Bericht (PDF)</button>`)}</div>`);
  formSubmit(qs("form", box), (v) => save({ digest: v.digest, digest_hour: Number(v.digest_hour) || 0, report: !!v.report }));
  qs("[data-report]", box).onclick = () => reportDialog();
  qs("[data-dsend]", box).onclick = (e) => run(e.currentTarget, () => POST(`/api/notify/digest?period=${qs('[name="digest"]', box).value === "weekly" ? "weekly" : "daily"}`), "Zusammenfassung verschickt.");
};
